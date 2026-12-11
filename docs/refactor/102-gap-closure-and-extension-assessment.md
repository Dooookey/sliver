# 102 · 缺口补齐与自定义扩展：深入评估

> 输入：2026-12-11 的验收环境确认与三项决策。
> 结论先行：**7 项"补实现"里 5 项是中小工作量、2 项是大工作量**（ConPTY 与远程桌面）；
> MEMFILES 在 Windows 上**无法与官方对齐**（官方只实现 Linux），必须保持"按名字不支持"。

---

## 1. 验收环境（按你的实际布局）

| 角色 | 路径 / 位置 | 说明 |
|---|---|---|
| Windows 服务端 | `D:\GOPATH\src\C2\sliver\sliver-server.exe` | 自带控制台，植入体拨 `127.0.0.1` |
| Linux 服务端 | WSL：`/home/dokey/sliver-implants/sliver-server-linux-amd64` | 在 WSL 内监听 `127.0.0.1` |
| Windows 靶机 | 当前物理机（杀软已关闭） | 植入体与 Windows 服务端同机 |
| Linux 靶机 | WSL | 植入体与 Linux 服务端同 WSL |

### 1.1 拓扑约束（重要）

- **两条独立链路**：Windows 植入体 → Windows 服务端；Linux 植入体 → WSL Linux 服务端。
  不要交叉（WSL2 是 NAT，Windows 进程访问 WSL 内的监听需要额外端口代理，会让"C2 不通"和"命令不对齐"混在一起）。
- 每条验收单都会写明：**在哪一端执行、期望差异**（例如 `pwd` 的路径分隔符、`ifconfig` 的接口名）。
- 你的验收流程建议：
  1. Windows 端：起 `sliver-server.exe` → `generate --cpp --os windows` → 运行植入体 → 控制台 `sessions` 看到会话；
  2. Linux 端：WSL 起 `sliver-server-linux-amd64` → 生成 linux/amd64 植入体 → 在 WSL 里运行 → `sessions`；
  3. 按命令卡逐条敲，把 4 条结果回填 `PASS` / `FAIL <条号> <输出>`。

### 1.2 需要一个明确答复的前置条件

提权类（`getsystem`/`services`/`registry read-hive`/`migrate` 到系统进程）在**非管理员**下只能验收
"明确拒绝"那一半。请在其中一台机器上确认：植入体是否以管理员运行（`whoami /groups` 里
`BUILTIN\Administrators` 是否 `Enabled`）。若不是管理员，这些命令的成功路径会标为
`未验收-需管理员`，不与"通过"混为一谈。

---

## 2. 七项补实现的逐项评估

工作量口径：**S** ≤1 轮、**M** 2～3 轮、**L** 4～6 轮、**XL** ≥8 轮（1 轮 ≈ 一次实现 + 双端构建 + 断言回归）。

| # | 项 | 官方实现要点 | C 端现状 | 实现路径 | 量 | 主要风险 |
|---|---|---|---|---|---|---|
| 1 | `MEMFILES_*`（Linux） | `unix.MemfdCreate(name, MFD_CLOEXEC)` 拿 fd；list 扫 `/proc/self/fd` 只列 `link` 含 `/memfd:` 的项；rm 校验是 memfd 后 `close(fd)` | 三个入口都回"明确不支持" | `syscall(SYS_memfd_create)`（x86_64=319、aarch64=279）+ `/proc/self/fd` 遍历 + `readlink` + `close`；`MemfilesAdd` 返回 `Fd=1` | **S** | 无（纯 Linux 系统调用）；**Windows 侧官方没有实现**，必须继续"按名字不支持" |
| 2 | `PROCESS_DUMP` | `procdump` 包：`MiniDumpWriteDump` + 超时；`ProcDumpReq{Timeout}` | 已返回 `MDMP` 头并通过断言，`Timeout` 语义未对 | 核对官方 `procdump.WriteDump` 的 dump 类型/超时/失败码，补齐参数与错误文本 | **S–M** | 受保护进程拿不到句柄（官方同）；dump 体积大时传输预算 |
| 3 | `EXECUTE_ASSEMBLY`（fork&run） | **服务端已把 assembly 用 donut 编成 shellcode**（`generate.DonutFromAssembly`）；植入体只做：起牺牲进程（管道捕获 stdout/stderr）→ `DuplicateHandle(currentProcess→target)` → 注入 shellcode → 等线程结束 → kill → 返回捕获输出 | 当前只支持"进程内/远程注入都是拒绝"的拒绝路径 | 复用 `exec.c` 的带管道 spawn + `inject.c` 的注入器，补：句柄复制、等待、超时、PPid 伪造、返回 `Output` | **M** | ① 官方那步 `DuplicateHandle(currentProcess)` 的作用需要先确认（donut 宿主约定还是历史遗留），复制错等于注入后无输出；② 32/64 位 donut（`x84`）跨架构；③ 走 `WriteConsole` 的 assembly 捕获不到输出（官方同样） |
| 4 | `SIDELOAD` | 需先逐行读官方 `sideload`（`taskrunner.SpawnDll` 同族）；粗略是：起宿主进程 → 写入 DLL/装载器 → 调用导出 | 当前"远程注入未实现"拒绝；本机 self-load 走 loader | 先读官方三条路径（DLL 导出 / 注入 / 自加载）再定实现；若与 `SPAWN_DLL` 共用装载器则合并一次 | **M** | 与 `SPAWN_DLL` 有重叠，先做差的、后做共用的，避免两次返工 |
| 5 | `SPAWN_DLL` | 自加载：`LoadLibrary` + `GetProcAddress` + 调导出，或注入到自身新线程 | 已有"本机加载失败给 loader 错误码"的路径，**成功路径未实现** | 补 `sliver_dllload_run` 的成功分支（真实 DLL + 导出名），并把参数/返回值编码对 | **M** | 需要真 DLL 做验收样本（可用 `tests/fixtures` 造一个导出函数已知的 DLL） |
| 6 | `INVOKE_MIGRATE` | `MigrateReq{Pid, Data, ...}`：把 shellcode 注入目标进程并运行 | `migrate.c` 是 16 行 stub，`inject.c` 的注入器可用 | 接上 `sliver_inject_shellcode` + 目标校验（存在、可打开、位数）+ 错误文本 | **M** | 目标位数（x86 目标要 32 位 shellcode）；杀软对 `CreateRemoteThread` 敏感（你说已关，线上未必） |
| 7 | `SHELL_RESIZE` + ConPTY | Windows：`CreatePseudoConsole` + `STARTUPINFOEX` + `ResizePseudoConsole`；Linux：`openpty`/`forkpty` + `TIOCSWINSZ` | `shellhost.c` 两端都是 11 行 stub；SHELL 目前是管道壳，resize 只回空响应 | 新增 shell host：Windows 动态加载 `CreatePseudoConsole`（**保持 `_WIN32_WINNT=0x0601`，Win7 上降级为管道壳**），Linux 用 `openpty`；把 `shell.c` 的隧道 I/O 切到 PTY | **L** | ① ConPTY 只在 Win10 1809+；必须动态 `GetProcAddress`，否则 Win7 构建/运行崩；② 与现有 shell 隧道线程模型耦合（读写/关闭/尺寸三类事件）；③ 降级路径要可测 |

### 2.1 关于 `MEMFILES_*` 的直说

你说"补实现"，但**官方只在 Linux 实现**（`handlers_linux.go` 注册，Windows 侧没有对应 handler）。
所以：
- Linux：按官方实现（memfd），这是真正补齐；
- Windows：继续"explicitly unsupported"，这才是**与官方对齐**；若强行实现（比如临时文件冒充 memfd），
  反而制造了与官方不一致的行为。验收单里 Windows 一项写"必须明确不支持"。

---

## 3. 对 63 条主线排期的影响

`101` 的 W9/W10 从"记为不支持"改为"补实现"，并插入两项：

| 波次 | 变化 | 命令 |
|---|---|---|
| W9 扩展与内存（原） | Linux memfd 实现 + Windows 明确不支持；扩展三条按现状对齐 | `MEMFILES_LIST/ADD/RM`、`REGISTER/LIST/CALL_EXTENSION` |
| **W9.5 新增：进程转储** | 与 W3 合并更省事，改为在 W3 里做 | `PROCESS_DUMP` |
| W10 注入与迁移（原） | 四条全部补实现，拆成两小步：先 `MIGRATE`+`SPAWN_DLL`（共用装载/注入），再 `SIDELOAD`+`EXECUTE_ASSEMBLY`（共用 fork&run） | `INVOKE_MIGRATE`、`SPAWN_DLL`、`SIDELOAD`、`INVOKE_EXECUTE_ASSEMBLY` |
| **W4 扩展** | `SHELL` 与 `SHELL_RESIZE` 合并为一个"PTY 重构"工作项（一次改两端 shell host） | `SHELL`、`SHELL_RESIZE` |

重排后的轮次预算：主线 **90～110 轮** → **约 105～130 轮**（ConPTY +18、注入四件套 +8、memfd +2、
其余不变），另加你的 **63 次逐条验收**。

---

## 4. 自定义扩展：Windows 远程桌面

### 4.1 三种技术路线

| 方案 | 做法 | 客户端工作 | 量 | 结论 |
|---|---|---|---|---|
| **A. 植入体内置 RFB(VNC) 服务端** | 植入体监听（或直接挂隧道）跑一个最小 RFB 3.8 服务端；运维用任意 VNC 客户端，经 `portfwd`/`socks5` 连过去 | **零**（复用现成 VNC 客户端） | **XL** | **推荐**：不动 Go 服务端/客户端，验收也简单（本机 VNC 客户端连 `127.0.0.1:5900`） |
| B. 自定义 RPC + 自研 viewer | 新增消息族 + 新 GUI 工具 | 需要改 `server/rpc`、`client/command` 和一个新二进制 | **XL+** | 跨仓库、跨语言，验收成本最高；除非要做产品化 UI |
| C. 截图轮询 | 现有 `screenshot` 定时拉取 | 零 | **S** | 只能做"看"，没有输入、帧率低；适合先验证通道 |

### 4.2 方案 A 的里程碑

| 里程碑 | 内容 | 量 | 验收 |
|---|---|---|---|
| M1 画面 | RFB 3.8 握手（None 认证）+ Raw 编码 + 单屏捕获（复用 `screenshot` 的 GDI 路径）+ 5–10 fps | L | 本机 VNC 客户端看到桌面 |
| M2 输入 | `PointerEvent`/`KeyEvent` → `SendInput`；键位映射表 | M | 在 VNC 里点开始菜单、打字 |
| M3 体验 | 脏矩形、ZRLE/Tight 之一、多显示器选择、缩放 | L | 720p 下 CPU/带宽可接受 |
| M4 可选 | 剪贴板、Ctrl+Alt+Del（需 SYSTEM/`SendSAS`） | M | 按需 |

**前置条件与边界**（必须写进验收单）：
- 需要**交互式会话**：Session 0 隔离意味着服务上下文拿不到用户桌面；WSL 靶机没有 Windows 桌面，
  该扩展只在 Windows 交互式会话上验收。
- 远程桌面是"现代化后渗透组件"的第一个，后续同类（键盘记录、剪贴板、摄像头）共用同一套
  "隧道 + 小协议"骨架，所以 **M1 的骨架要按可复用设计**（不是一次性代码）。

---

## 5. 风险清单（按需要你决策的优先级）

| # | 风险 | 影响 | 建议 |
|---|---|---|---|
| R1 | ConPTY 静态链接会破坏 Win7 兼容 | 构建/运行崩 | 动态加载 + 管道壳降级；`_WIN32_WINNT` 保持 0x0601 |
| R2 | execute-assembly 的 `DuplicateHandle(currentProcess)` 语义未确认 | 注入后无输出 | 实现前先用最小 shellcode 验证这一步是否必要；不确定就按官方原样复制 |
| R3 | 32/64 位跨架构注入 | x86 目标失败 | 验收矩阵明确"同位数优先"，跨位数标 `未验收` |
| R4 | 注入类对 EDR 敏感 | 线上可用性 | 本计划只做功能对齐，免杀单独立项（不进 63 条） |
| R5 | 远程桌面 CPU/带宽 | 体验 | M1 先做 Raw + 5fps，M3 再优化；用隧道限速参数控制 |
| R6 | 你的验收串行化 | 进度 | 我按"你在验 N，我做 N+1 的调研+验收单"并行推进 |

---

## 6. 需要你确认的三点（确认后我把 101 的 W9/W10 改掉并开始 W0）

1. **管理员**：执行植入体的账号是否管理员？（决定提权/服务/注入类能否验收成功路径）
2. **远程桌面路线**：选 A（内置 VNC 服务端 + 现成客户端）还是先 C（截图轮询）验证通道？
3. **验收节奏**：一次给你一条命令的验收单（严格串行），还是一波一次性给你（你按顺序回填）？
   我建议**一波一次**（你批量验、我批量改），但最终以你的节奏为准。
