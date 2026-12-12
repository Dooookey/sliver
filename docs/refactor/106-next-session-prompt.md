# 106 · 新会话交接提示词（直接粘贴给下一个对话）

> 用法：把下面整段（从「你在…」到结尾）粘贴到新对话的第一条消息。它会带着全部必要上下文接手。
> 权威状态文档：`docs/refactor/105-session-handover-2026-12-11.md`（进度、缺陷索引、backlog）
> 验收单与验收结论：`docs/refactor/104-acceptance-sheets.md`
> 缺陷账本：`docs/refactor/97-field-issues-and-fixes.md`（#1–#115）
> 命令队列与编号：`docs/refactor/101-plan-command-alignment.md`、`103-command-surface-plan.md`

---

你在 `D:\GOPATH\src\C2\sliver`（主仓库，分支 `feat/implant-commands`）和它的子模块 `implant-cpp` 里工作。
目标：**把 C 植入体的每一条控制台命令逐条对齐官方 Sliver Go 服务端**，一条一条来，不要混批；
每条都要先给差异报告 → 实现+自测 → 给你一份 7 段式验收单（会话/前置、技术对比、带参数的命令、期望⇄实测表、
错误用例、排障、判定），**你测试通过（PASS）之后才允许提交**。

## 当前状态（2026-12-12）

- 分支：`feat/implant-commands`；子模块最新 `3aca13d`，主仓库最新 `156a1185`，均已推送。
- **已验收 29 条命令**：`pwd` `cd` `env` `env set` `env unset` `ls` `download`（含目录 tar.gz、80 MiB 大文件）
  `upload`（含目录） `mkdir` `rm` `cp`/`mv` `chmod` `chown`（含递归） `chtimes` `screenshot` `whoami`
  `getprivs` `rev2self` `make-token` `impersonate` `ps` `netstat` `ifconfig` `getuid` `getgid` `getpid`
  `execute`；`getsystem` 已按"机制/权限/错误处理"通过（成功路径受测试机安全软件限制）。
- **未完成 3 项**（详见 `105` backlog）：
  1. `shell` 的 PTY 接线（PTY 层已完成，见下）；
  2. `download` 超过 192 MiB 时**应报错而不是静默截断**；
  3. `migrate` 会话语义待决策（我方：会话跟随新进程；官方：注入新植入体→新会话）。
- 队列里还有 ~34 条（`registry` 6 条、`sideload`/`spawn-dll`/`execute-assembly` 等），
  以及你明确要求必须实现的 **`socks5`（要带流控）**、`rportfwd`、远程桌面（已排期，暂不做）。

## 立刻要做的下一步：`shell` PTY 步骤 2

`src/modes/shell.c` 现在用 `sliver_child_spawn`（管道）建隧道，`shell_tunnel_t` 持有 `sliver_child_t *`。
PTY 层已就绪：`include/sliver/pty.h`（`sliver_pty_spawn/read/write/resize/close`），
`src/platform/posix/pty.c`（`/dev/ptmx`）、`src/platform/win32/pty.c`（ConPTY，`GetProcAddress` 运行时加载）。
接线方式：

1. `shell_tunnel_t` 增加 `sliver_pty_t pty; int use_pty;`；
2. `sliver_rpc_handle_shell`：`ShellReq.EnablePTY == true` 且 `sliver_pty_spawn(...) == 0` → 走 PTY，
   否则**回落到现有管道**（不许让已工作的路径回归）；
3. `shell_reader` 改读 `sliver_pty_read`：返回 `-2` 表示暂无数据（继续轮询），`0` 表示 EOF（关闭隧道）；
4. `sliver_rpc_handle_shell_resize` → `sliver_pty_resize`；
5. 隧道关闭 → `sliver_pty_close`；
6. harness 加 PTY 用例（`echo` 有回显、`stty size` 等于请求的行列），再交验收（跑 `vim`/`top`）。

隧道层（`Sequence`/`Ack`/乱序重组）已实现并有 `P2 SHELL order ok` 断言，直接复用，不要重写。

## 验证栈（改完必须自己先跑，跑过再交单）

- Windows 构建：`cmake --build build\injected --config Release`（需 `SLIVER_TOOL_PATHS=D:\dev\CMake`，
  `TEMP/TMP` 指到 `build\tmp`）
- Linux/WSL 构建 + 单测：`wsl.exe -- bash -c "cmake --build /tmp/werr-c -j8"`（`-Werror`）与 `ctest`（当前 14/14）
- zig/musl 交叉构建目录（用户会用）：`builds\linux-amd64-zig-RESPECTIVE_MONITOR\build`
- 端到端 harness：`powershell -NoProfile -ExecutionPolicy Bypass -File .\tests\scripts\inject-config-selftest.ps1`
  （需要 `GOPROXY=off`、`SLIVER_ROOT_DIR=build\sliver-root`；证据在 `build\inject-server.log` 与
  `build\implant-stderr.log`，断言以 `P2 <CMD> ok` 形式打印）
- Go 对端：`tests/mtls-testserver/main.go`（新断言加在这里，`gofmt -w` 后 `go build -o ..\..\build\mtls-testserver.exe .`）

## 已知的传输层限制（别再踩）

| 常量 | 值 | 位置 |
|---|---|---|
| `SLIVER_FRAME_MAX_ENVELOPE` | 256 MiB | `include/sliver/frame.h` |
| `SLIVER_DOWNLOAD_MAX_BYTES` | 192 MiB | `include/sliver/proto.h`（超限目前是静默截断，待修） |
| `SLIVER_YAMUX_MAX_FRAME` | 1 MiB | `include/sliver/yamux.h`（只有 mtls 用 yamux） |
| `SLIVER_YAMUX_MAX_BUFFERED` | 32 MiB | 同上 |
| DNS 单条上限 | 48 KiB | `src/transport/channel_dns.c`（经 `sliver_rpc_set_reply_limit()` 反馈给 handler） |

## 环境（验收用）

- Windows 靶机：VMware VM `F:\Windows10-x64-免杀测试环境（金山毒霸）\…vmx`（NAT，宿主 `192.168.109.1`；
  账号 `Dokey` / `123465.`）。**里面装着金山毒霸/天融信/奇安信**，会拦跨进程写（`WriteProcessMemory` 返回 5）、
  影响 `getsystem`。
- 服务端：Windows `sliver-server.exe`（宿主）；Linux 侧 WSL `/home/dokey/sliver-implants/sliver-server-linux-amd64`。
- VM 客户机操作：`D:\VMware\vmrun.exe`（guest 输出不回传，用 .bat 重定向到文件再拷回）。
- 改 `implant-cpp` 只需重发植入体；改 Go 才需要重编 `sliver-server`/`sliver-client`。

## 仓库硬规则

- 控制台/错误文案**只用 ASCII**（`check-ascii.py` 会查）；`src/rpc` 里**不许出现平台条件分支**，
  平台差异放 `src/platform/{win32,posix}/`，通过头文件函数暴露（例如 `sliver_exe_name_equal`）。
- 新函数要先在头文件声明；C11 + `-Wall -Wextra -Wpedantic -Wshadow -Wmissing-prototypes`，
  WSL 侧按 `-Werror` 编译，任何 `format-truncation`/`shadow` 都要修干净。
- **类型不兼容警告（C4133/C4172 类）一律当错误处理**——曾因此让 `getprivs` 在管理员令牌下崩掉。
- 提交：先 `git commit -F <文件>` 传消息，子模块与主仓库**都要**推，最后用 `git ls-remote` 核对哈希。
- 工具：改源码用 `write`/`edit` 工具；批处理用**写成 `.py` 文件再执行**（PowerShell 会把内联 heredoc 弄坏），
  不要在 PowerShell 里内联长 Python。

## 工作方式（重要）

- 一条命令一条命令推进，**不要合并验收**；命令名与位置参数顺序必须照抄 `client/command/**` 的 cobra 定义
  （历史踩坑：`env set` 不是 `setenv`、`chmod <path> <mode>`、`chown <path> <uid> <gid>`、`head --lines`、
  `rm C:/` 要带斜杠、`make-token -u … -p …` 全是 flag）。
- 交单前先自己跑通（构建 + harness + ctest），跑不通不发单；跑不通要说清楚卡在哪。
- 只有"用户测试 PASS"才提交；`getsystem` 这类受环境限制的，按"机制/权限/错误处理"分段验收。
- 用户会贴控制台输出与植入体日志；日志里 `[debug] rpc:` / `[debug] frame:` / `[debug] yamux:` 是定位关键。
- 遇到底层缺陷（如信封上限）先修传输层再回到命令，并把结论写进 `97`（含**撤回错误结论**的记录方式）。
