# 105 · 会话交接与上下文快照（2026-12-11）

> **用途**：这个文件是"当前状态唯一可信的快照"。后续每轮开始先读它，再读被它点名的文件；
> 不要在聊天记录里翻状态，也不要凭记忆改结论。状态类信息只有两处会更新：本文件 §4 和
> `104-acceptance-sheets.md`（逐条验收结果）。

---

## 1. 现在在做什么（两条线，第二条是当前主线）

| 线 | 内容 | 状态 |
|---|---|---|
| A. 命令覆盖率（已完成） | `feat/implant-commands` 分支：63/63 条 RPC 路由各有专属断言，5 个共享标记全部退役，`check-all` 全绿，tag `v0.33.0` | **已完成并推送** |
| B. 逐命令对齐（当前） | 以官方服务端/植入体/控制台为准，一条命令一条验收；改动只动该命令，双端编译，`PASS` 才合入 | **进行中（4 条已验收）** |

分支与远端：主仓库 `feat/implant-commands`（origin `Dooookey/sliver`），子模块 `implant-cpp`
（origin `Dooookey/sliver-implant-cpp`）。**铁律**：子模块每次提交后，主仓库补一次指针 bump 提交；
所有提交都 push，并用 `git ls-remote` 核对本地与远端一致。

---

## 2. 工作流（每条命令固定 7 步，不得跳步）

1. **差异报告**：读官方三处（`implant/sliver/handlers/*`、`server/rpc/*`、`client/command/*`），
   写「官方行为 / 我方行为 / 差异」。
2. **验收单**（7 段式，模板见 `104` 头部）：① 会话与前置 ② 技术对照 ③ **命令与参数** ④ **对照表
   （逐字期望 + 判定 + 实测回填列）** ⑤ 反例 ⑥ 定位 ⑦ 判定。
3. **命令名核对**：验收单里每条命令必须在 `client/command/**` 的 cobra 定义里存在、参数个数正确
   （`set/unset` 是 `env` 的子命令，不是顶层 `setenv`——踩过）。
4. **实现**：只改该命令 + 必要平台层；同步加/改 harness 断言（`P2 <CMD> ok` 必须打印事实）。
5. **双端验证**：Windows msvc 构建 + `inject-config-selftest`；WSL `-Werror` 构建 + `ctest`。
6. **你验收**：真机（VM）+ WSL，回 `PASS` / `FAIL <条号> <原文>`。
7. **合入**：子模块提交 → 主仓库 bump → 文档（`97` 缺陷、`104` 结果、`101` 账本）→ push + `ls-remote`。

---

## 3. 环境（实测，不是听说）

| 角色 | 位置 / 凭据 | 备注 |
|---|---|---|
| Windows 服务端 | `D:\GOPATH\src\C2\sliver\sliver-server.exe` | 起在宿主时要以 **`192.168.109.1`** 监听，VM 才连得上 |
| Linux 服务端 | WSL：`/home/dokey/sliver-implants/sliver-server-linux-amd64` | 与 Linux 植入体同在 WSL，127.0.0.1 |
| Windows 靶机 | VMware：`F:\Windows10-x64-免杀测试环境（金山毒霸）\…vmx`，账户 `Dokey` / `123465.`，管理员 | NAT（VMnet8，宿主 `192.168.109.1`）；杀软关闭 |
| Linux 靶机 | WSL Ubuntu（`dokey`） | — |
| 我的 VM 能力 | `D:\VMware\vmrun.exe`（Workstation 17）：start/stop/snapshot/`captureScreen`、`copyFileFrom*`、`runProgramInGuest` | guest 内执行**不回显 stdout**：传 .bat → 重定向到文件 → 拷回；guest 执行身份是 **High IL / Administrators** |
| 本机沙箱事实 | 我启动的 .exe 是 **Low 完整性**（`whoami /groups` 可证）；WSL 正常 | 影响：注册表写入只在 `…\LowRegistry` 成功；服务控制多半被拒；进程表被过滤（`tasklist` 68/331） |

验证命令（在 `implant-cpp` 下）：
`powershell -File .\tests\scripts\inject-config-selftest.ps1`（约 4 min）；
`powershell -File .\tests\scripts\check-all.ps1`（约 25 min，28+1 步）；
WSL：`cmake -S … -B /tmp/werr-c -DIMPLANT_WERROR=ON && cmake --build /tmp/werr-c -j8 && (cd /tmp/werr-c && ctest)`；
重新生成 `66`：`wsl python3 tests/scripts/command_verification.py`。

---

## 4. 状态账本（逐条）

| # | 命令（控制台） | RPC | 状态 | 结果文件 |
|---|---|---|---|---|
| 1 | `pwd` | 12→13 | **已验收 2026-12-11（双端）** | `104` §1⑧ |
| 2 | `cd` | 11→13 | **已验收 2026-12-11（双端）** | `104` §2⑧ |
| 3 | `env` | 66→67 | **已验收 2026-12-11（双端）** | `104` §3⑧ |
| 4 | `env set` | 68→69 | **已验收 2026-12-11（双端；Linux 第 3 条因客户端 `-c` 被吞，不属本条）** | `104` §4⑧ |
| 5 | `env unset` | 85→85 | **已验收 2026-12-11（双端）** | `104` §5⑧ |
| 6 | `ls` | 5→6 | **已验收 2026-12-11（双端）**；5 处缺陷 #54–#58 | `104` §6⑩ |
| 7 | `download`（入口 `download`/`cat`/`head`/`tail`） | 7→8 | **已验收 2026-12-11（双端）** | `104` §7⑨-3 |
| 8 | `upload` | 9→10 | **已验收 2026-12-11（双端）** | `104` §8⑧ |
| 9 | `mkdir` | 16→17 | **已验收 2026-12-11（双端）** | `104` §9⑧ |
| 10 | `rm` | 14→15 | **已验收 2026-12-11（双端）** | `104` §10 |
| 11 | `cp` / `mv` | 127→128 / 98→99 | **已验收 2026-12-11（双端）** | `104` §11 |
| 12 | `chmod` | 109→110 | **已验收 2026-12-11（双端）** | `104` §12 |
| 13 | `chown` | 111→112 | **已验收 2026-12-11（双端）** | `104` §13 |
| 14 | `chtimes` | 113→114 | **已验收 2026-12-12（双端）** | `104` §14 |
| 15 | `screenshot` | 47→48 | **已验收 2026-12-12（双端）** | `104` §15 |
| 16 | `whoami` | 100→101（+注册字段） | **已验收 2026-12-12（双端）** | `104` §16 |
| 17 | `getprivs` | 87→87 | **已验收 2026-12-12（Windows）** | `104` §17 |
| 18 | `rev2self` / `make-token` | 31→31 / 64→65 | **已验收 2026-12-12（Windows，含 LOGON_INTERACTIVE 身份切换与密码校验）** | `104` §18 |
| 19 | `impersonate` | 26→27 | **已验收 2026-12-12（Windows）** | `104` §19 |
| 20 | `getsystem` | 32→33 | **暂挂**：yamux 流生命周期缺陷（#94） | `104` §20 |
| 21 | `ps` | 18→19 | **已验收 2026-12-12（双端）** | `104` §21 |
| 22 | `netstat` | 20→21 | **已验收 2026-12-12（双端）** | `104` §22 |
| 23 | `ifconfig` | 16→17 | **已验收 2026-12-12（双端）** | `104` §23 |
| 24 | `getsystem` | 32→33 | **已验收 2026-12-12（机制/权限/错误处理；成功路径待无自保护驱动环境）** | `104` §24 |
| 24… | 其余 42 条植入体条目 + `rportfwd`/`socks5` + 编排类 | — | 待对齐 | `103` §3 队列 |

完整队列与轮次预算见 `103` §3；63 条路由的验收口径见 `66`。

---

## 5. 缺陷总账（索引，详情在 `97`）

- `#31` 拨 IP 的 mTLS 全部握手失败（`set_hostname` 未调用）→ 已修 + 门禁新增 tls-selftest 步
- `#32` `mkdir` 把"已存在的文件"当成功 → 已修
- `#33` `cd/rm/mkdir` 失败无原因 → 已修（`#50` 又修了路径截断）
- `#34` `upload` 忽略 gzip → 已修；`#35` 无 overwrite 时追加 → 已修
- `#36` `rm` 无卷根保护 → 已修；`#37` `cp` 目录读错误被当 EOF → 已修
- `#38` DNS 重试用固定 20 s 窗口 → 已修（等事件）
- `#39` `read-hive` 保存错键、未启用 `SeBackupPrivilege` → 已修
- `#40` 门禁看不见 `P2 <CMD> FAIL` → 已修；`#41` 旧注册表断言读错字段 → 已修
- `#42` 后台执行子进程管道读端被关（POSIX SIGPIPE） → 已修（未先红，已注明）
- `#43` 进程表被沙箱过滤 → 环境事实；`#44` 服务动作错误无原因 → 已修；`#45` `P2 SVC ok` 覆盖 6 条 → 已修
- `#46` `P2 MISC ok` 覆盖 15 条、NOTE 永不变红 → 已修；`#47` `MARKER` 里 `LS` 重复键 → 已修
- `#48` `env <未设置>` 不打印 → 已修；`#49` Windows 大小写/键回显 → 已修
- `#50` `cd` 错误路径被截断（我自己引入的回归） → 已修
- `#51` 环境值定长 4096 导致长值回读为空 → 已修；`#52` `env set` 4096 上限 + "missing variable" → 已修
- `#53` `execute` 子进程 stdin 是常开管道（官方 /dev/null）+ 客户端 `-c` 被吞 → **待 execute 回合修**

---

## 6. 已知待办（按优先级）

1. **`env unset`**（第 5 条，下一条）。
2. **`execute` 回合**要处理：① 子进程 stdin 改 NUL/`/dev/null`；② 验收单用 `--` 传 `-c`；
   ③ 顺手核对 `--background`/`--ppid`/`--env` 的语义。
3. **补实现**（`102` 有逐项评估）：`MEMFILES_*`（Linux memfd，Windows 保持"按名字不支持"）、
   `SHELL`+`SHELL_RESIZE`（ConPTY/PTY，最大一块）、`PROCESS_DUMP`、注入四件套。
4. **新缺口**：`rportfwd`（需新增监听 API）、`socks5`（含流控，5 轮）。
5. **远程桌面**（方案 A：植入体内置最简 RFB/VNC，走现有隧道；M1 画面 → M4 剪贴板）。
6. `GREP` 的递归/上下文行对齐（不在原批次里，但 `66` 的判据已写好）。
7. **大文件/大目录下载（自定义扩展，非对齐项）**：官方协议没有分块续传，需要自定一条
   `Download` 分块协议（Start/Stop 续传 + 校验），当前 6 MiB 单消息上限下超限即报错。
   同一套分块也要用于 `upload` 大文件。

---

## 7. 文档地图

| 文件 | 内容 |
|---|---|
| `66-command-verification.md` | 63 条路由的验收表（脚本生成，勿手改） |
| `97-field-issues-and-fixes.md` | 缺陷总账（#31–#53） |
| `100-plan-implant-commands.md` | 命令覆盖率计划与结果（已完成） |
| `101-plan-command-alignment.md` | 逐命令对齐方法与 63 行账本 |
| `102-gap-closure-and-extension-assessment.md` | 7 项补实现评估 + 远程桌面/MEMFILES 边界 |
| `103-command-surface-plan.md` | 官方 69 条控制台命令 → 65 个植入体条目的映射与队列 |
| `104-acceptance-sheets.md` | 验收单（pwd / cd / env / env set 已 PASS） |
| **`105-session-handover-2026-12-11.md`** | 本文件（状态快照） |

## 8. 防漂移约定

1. 每轮先把本文件 §4 与 `104` 的最新一条对齐，再动手；不要从聊天记录里推断状态。
2. 任何"已完成/已修复"的说法必须有：命令 → 代码位置 → 证据（harness 行 / ctest / 你的 PASS）。
3. 未验证就写"未验证 + 原因"；环境限制写成事实（如 Low IL、进程表过滤），不上升为"缺陷"。
4. 一轮只推进一条命令；附带发现的别的命令问题，记进 `97`/`103` 排队，不顺手改。

### `shell` / PTY（2026-12-12 进度）

- **步骤 1 完成**：`include/sliver/pty.h` + `src/platform/{posix,win32}/pty.c`（POSIX `/dev/ptmx`；Windows
  ConPTY 通过 `GetProcAddress` 运行时加载 `CreatePseudoConsole`/`ResizePseudoConsole`/`ClosePseudoConsole`），
  已加入 CMake，双端编译通过、`ctest` 14/14。提交 `3aca13d`。
- **步骤 2 完成（待用户验收，未提交）**（`src/modes/shell.c`）：
  1. `shell_tunnel_t` 增加 `int use_pty; sliver_pty_t pty;`，`tunnel_write_input()` 统一"敲键"方向；
  2. `sliver_rpc_handle_shell`：`ShellReq.EnablePTY` 且 `sliver_pty_available()` 且 `sliver_pty_spawn() == 0`
     → 走 PTY，否则回落管道（管道路径一字未改）；应答里的 `Shell.EnablePTY` **如实**写实际载体；
  3. `shell_reader` 走 `sliver_pty_read`：`-2` 睡 10 ms 再轮询、`0`（EOF）发 `MsgTunnelClose` 并收摊；
  4. `sliver_rpc_handle_shell_resize` 解码 `ShellResizeReq{Rows=1,Cols=2,TunnelID=8}` → `sliver_pty_resize`
     （管道隧道忽略；解码失败/未知隧道仍回空应答，保持 unary RPC 不超时）；
  5. 隧道关闭/读线程退出 → `sliver_pty_close`（PTY 自带终结）。
- **步骤 3 完成（待用户验收，未提交）**：两个单测 —— `tests/unit/test_pty.c`（ctest `pty_units`：spawn/echo/
  spawn 几何/resize 几何/EOF/close）与 `tests/unit/test_shell_pty.c`（ctest `shell_pty_wiring`：`ShellReq{EnablePTY}`
  → 终端 → 隧道回显 → `ShellResizeReq` → `MsgTunnelClose`，7 条断言）；harness 新断言 `P2 SHELL-PTY`
  （`EnablePTY=1` → 应答说哪个载体就必须用哪个跑通 echo；载体=PTY 时再用 `mode con` 验 50x132）。
- **控制台口径（现场踩到，见 `97` #122）**：客户端**没有 `--pty`**，只有 `-y/--no-pty`；且 `shell.go` 按**目标 OS**
  决定：非 linux/darwin 目标 `noPty = true`（Windows 目标恒管道）。所以控制台里"Windows 上验 PTY"不成立，
  PTY 只能用 Linux 目标验；Linux 客户端若不在真终端里，`term.MakeRaw(0)` 失败 → `Failed to save terminal state`
  → 直接 detached（一个字节都不转发）。真值看植入体日志 `shell: tunnel ... pty=1|0`，不是 `shell ls` 的 PTY 列。
- **主机侧限制（重要，见 `97` #118）**：本机（Windows 11 24H2，且进程创建路径上有安全产品）上
  ConPTY **子进程 stdio 不进 master**——子进程确实挂在伪控制台上（`mode con` 报请求的尺寸），但标准
  句柄仍是调用方的，`cmd /K` 约 100 ms 退出、输出进调用方控制台。微软样例等价的最小探针同样复现，
  所以加了功能自检 `sliver_pty_available()`：不通就回落管道并回答 `EnablePTY=0`，绝不"活着但没输出"。
  真正的终端语义（回显/几何）目前只在 POSIX 侧端到端证明；Windows 侧要在能跑通的主机上补测。
- 隧道层（`Sequence`/`Ack`/乱序重组）已存在并有 `P2 SHELL order ok` 断言，接线时直接复用。

### `shell`（2026-12-12 收尾）

- **已验收（PASS，PTY 通路）**：PTY 载体（ConPTY / `/dev/ptmx`）、80×24 兜底、帧合并、默认 bash 全部落地并真机验证；详见 `104` §31。
- **已知限制**：resize 依赖客户端上报尺寸，而客户端 `term.GetSize` 在其环境下失败 → 始终 80×24。小修位置：`client/command/shell/shell.go:296-306`（以及 `startPtyResizeWatcher`），修完需重编客户端与服务端。
- 客户端已有一处有意偏离上游：`term.MakeRaw/ Restore` 改用 `os.Stdin.Fd()`（提交 `20abeb99`，含回退命令）。

### `socks5`（2026-12-13 调研结论，未实现）

官方实现是 `implant/sliver/handlers/tunnel_handlers/socks_handler.go`（约 2000 行），要点：

| 项 | 内容 |
|---|---|
| 消息 | 只有 **`MsgSocksData`**（`SocksData{Data=1, CloseConn=2, Username=3, Password=4, Sequence=5, Ack=6, Capabilities=7, TunnelID=8, Request=9}`）；隧道由客户端先建好，数据帧走这条消息 |
| 流控 | 能力位 **`IMPLANT_CAPABILITY_SOCKS_FLOW_CONTROL_V1 = 4`**（`Socks.Capabilities`）。客户端按能力协商：植入体不宣告该位时按**无流控**模式工作（这正是分阶段实现的入口） |
| 流控语义 | `Ack` = 已完整消费的下一序号；ack 以"批"发送（`SocksFlowControlAckBatchV1`），并有 `closeWindow` 超时 |
| 客户端 | `client/command/socks/`（`socks-start.go`/`socks-stop.go`）：控制台本地起 SOCKS5 服务，每个连接映射成一条隧道，植入体只做**原始 TCP 中继** |

建议分两阶段（与上游演进一致）：

1. **V0（先做）**：解码 `SocksData`，按 `TunnelID` 建立到 `Data` 中目标的 TCP 连接并双向中继，`CloseConn` 关闭；**不宣告** `SOCKS_FLOW_CONTROL_V1` → 客户端走无流控路径。可复用 `shell.c` 的隧道表与帧合并经验。
2. **V1（后做）**：实现 `Sequence/Ack` 批量确认与 `closeWindow`，再宣告能力位。

注意：`MsgSocksData` 的数值需从 `protobuf/sliverpb/constants.go` 顺序表确认（`MsgSocksData` 在 `MsgTunnelClose` 之后），我方 `proto.h` 需补常量；平台层需要一个"TCP 拨号 + 非阻塞双向中继"的能力（现有 socket 助手只覆盖 C2 传输）。

### `socks5` 中继实现清单（2026-12-13，V0 已完成前两步）

已完成（提交 `2883224`、`95b4ff8`）：
- `SLIVER_MSG_SOCKS_DATA = 82`；`sliver_socks_data_decode()`（Data/CloseConn/Username/Password/Sequence/Ack/Capabilities/TunnelID）；
- 分发表 `{SLIVER_MSG_SOCKS_DATA, 0, handle_socks_data}`；
- handler 解析目标（`Username`=host、`Password`=port），用 **`sliver_tcp_connect()`** 拨号验证并打印 `dial ok` / `unreachable`。

剩余（中继）需要的东西都已确认存在：

| 用途 | 现成 API | 位置 |
|---|---|---|
| 拨号 | `sliver_socket_t *sliver_tcp_connect(const char *host, uint16_t port)` | `platform.h` |
| 收发 | `sliver_socket_send/recv`、`sliver_socket_close`、`sliver_socket_set_recv_timeout` | `platform.h` |
| 线程 | `sliver_thread_create(fn, arg)` + `sliver_thread_detach` | `platform.h` |
| 互斥 | `sliver_mutex_create/lock/unlock` | `platform.h` |
| **发帧（关键）** | `sliver_shell_set_sender(sliver_shell_send_fn fn)`，回调签名 `(uint32_t type, const void *data, size_t len)`；`shell.c:219` 即 `g_send(SLIVER_MSG_TUNNEL_DATA, msg.data, msg.len)` | `rpc.h` + `shell.c` |
| 编码 | `sliver_tunnel_data_encode(&msg, data, len, closed, seq, tunnel_id, ack)` 的写法可直接照抄成 `sliver_socks_data_encode()` | `proto.h` |

实现步骤：
1. `proto.c` 加 `sliver_socks_data_encode(out, data, len, close_conn, seq, tunnel_id)`（字段 1/2/5/8，Sequence/Ack 用 varint）；
2. `dispatch.c`（或新建 `src/modes/socks.c`，需在 `CMakeLists.txt` 加一行）建 8 条隧道的小表：`{id, sock, stop, mutex, sequence}`；
3. 首帧：拨号 → 存 socket → 起读线程；
4. 后续帧：`sliver_socket_send(sock, sd.data, sd.data_len)`；
5. 读线程：`sliver_socket_recv` → `sliver_socks_data_encode` → 通过 `sliver_shell_set_sender` 注册的同一个回调发出（type=`SLIVER_MSG_SOCKS_DATA`），`sequence++`；
6. `CloseConn` 或读 EOF → 关 socket、清表项；
7. 不宣告 `SOCKS_FLOW_CONTROL_V1`（V1 再加 ack 批处理）。

验收：`curl --socks5 127.0.0.1:1080 http://<内网地址>/` 成功；并发 3 条连接不串流；`kill` 隧道后无残留 socket/线程。

#### `socks5` 协议纠正（2026-12-13，重要）

前面按"`Username`=目标主机、`Password`=目标端口"实现拨号是**错的**。核对客户端后确认：

| 事实 | 证据 |
|---|---|
| `SocksData.Username/Password` 是**本地 SOCKS 代理自身的认证凭据**（控制台 `socks5 start -u` 或随机生成），随隧道下发给植入体，用于校验连接本地代理的客户端 | `client/command/socks/socks-start.go:72-73`（`TcpProxy{Username,Password}`）、`client/core/socks.go:679-680/762-763/995-996` |
| **目标地址不在字段里**，而是**客户端把本地应用的原始字节直接塞进 `Data`**，由**植入体充当 SOCKS5 服务端**：GREETING → （可选）用户名/密码认证 → CONNECT（解析 ATYP/ADDR/PORT）→ 拨号 → 双向中继 | 官方 `implant/sliver/handlers/tunnel_handlers/socks_handler.go` 约 2000 行，含认证与地址解析 |
| 控制台监听端口默认 **1081**（`-P/--port`），主机 `-H/--host` 默认 127.0.0.1 | `client/command/socks/commands.go:40-42` |

**因此 V0.2 要做的是**：在 `src/modes/socks.c` 里实现 SOCKS5 服务端状态机（每隧道一份）：
1. 首帧 `Data` 起是 GREETING：`05 NMETHODS METHODS…`；回 `05 00`（无认证）或 `05 02`（走用户名/密码）；
2. 若配置了凭据：`01 ULEN USER PLEN PASS` → 回 `01 00/01`；凭据取自 `SocksData.Username/Password`；
3. `05 01 00 01|03|04 ADDR PORT`（CONNECT）→ 解析目标 → `sliver_tcp_connect` → 回 `05 00 00 01 0.0.0.0 0`（BND）；
4. 之后 `Data` 即原始字节，直接写连接；读线程回程不变（已实现）；
5. 失败回 `05 <REP> 00 01 0 0 0 0`（REP：1 通用失败 / 3 网络不可达 / 5 连接被拒）。

现有代码（隧道表、读线程、`socks_send_frame`、sender 注册）都可直接复用，只需要把"首帧当目标"改成"首帧当 SOCKS5 握手"。

### `socks5` 收尾（2026-12-13）

**V0 已验收 PASS（双端）**：`curl --socks5 127.0.0.1:1080 http://<内网>/` 返回页面。剩余可选增强：

| 项 | 说明 |
|---|---|
| V1 流控 | 实现 `Sequence/Ack` 批确认后宣告 `SOCKS_FLOW_CONTROL_V1`（高吞吐才需要） |
| 严格认证 | 目前凭据收到但未校验（`-u` 场景应拒绝错误密码） |
| 隧道上限 | 8 → 可配；大并发需评估内存 |
