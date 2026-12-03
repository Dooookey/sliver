# 48 · implant 功能点完善规划（v0.22 基线：`feat/implant-capabilities`）

分支：`feat/implant-capabilities`（sliver `f4da8a72` / implant-cpp `1048290`，均以 `v0.21.0` 为基线）。
本文件只做**排期与决策**，每项的具体实现细节在各自的实现提交里展开。

## 0. 基线：植入体已经有什么

`src/rpc/dispatch.c` 的 `g_handlers[]` 现状（跨平台 + Windows 专属）：

| 类别 | 已实现 |
|---|---|
| 基础 | `PING`、`LS/PWD/CD/RM/MKDIR`、`PS`、`TERMINATE`、`ENV/SET/UNSET`、`CP/MV/CHMOD/CHTIMES` |
| 文件/数据 | `DOWNLOAD/UPLOAD`、`MEMFILES_*`（明确返回 unsupported）、`GREP` |
| 执行 | `EXECUTE`（异步入口 + poll）、`EXECUTE_WINDOWS`、`EXECUTE_CHILDREN`、`SHELL`（含 resize） |
| 网络 | `PORTFWD`、`TUNNEL_DATA/CLOSE`、`IFCONFIG`、`NETSTAT`、`MOUNT` |
| Windows 特权 | `MAKE_TOKEN`、`REV2SELF`、`GETSYSTEM`、`GETPRIVS`、`SCREENSHOT`、`PROCDUMP`、`SPAWN_DLL` |
| 注册表/服务 | `REGISTRY_*`（读/写/建键/子键/值/删）、`SERVICES`、`SERVICE_DETAIL`、`SERVICE_STOP/REMOVE`、`START_SERVICE_BY_NAME` |
| 会话 | `KILL_SESSION`、`RECONFIGURE`、`CURRENT_TOKEN_OWNER`、`CHOWN` |

**四个待补组里，以下 RPC 在 `include/sliver/messages.h` 中完全不存在**：
`IMPERSONATE`、`RUNAS`、`MIGRATE`、`SSH`、`TASK`、`EXTENSION*`、`EXECUTE_ASSEMBLY*`、`SIDELOAD`。
（`START_SERVICE_BY_NAME` 已有，缺的是"带 binPath 创建服务"。）

protobuf 侧的请求/响应消息**基本齐备**（无需改协议）：

| 能力 | 消息（`protobuf/sliverpb/sliver.proto`） |
|---|---|
| 令牌/身份 | `ImpersonateReq`(395)、`RunAsReq`(377)、`InvokeMigrateReq`(506)/`Migrate`(514) |
| 横向/服务 | `SSHCommandReq`(1112)、`StartServiceReq`(707)、`TaskReq`(450) |
| .NET | `InvokeExecuteAssemblyReq`(482)、`SideloadReq`(584)/`Sideload`(598) |
| 扩展 | `RegisterExtensionReq`(1154)、`CallExtensionReq`(1167)、`ListExtensionsReq`(1191) |

> 实现时以 `sliver.proto` 的**实际字段**为准逐条核对（`SaveExtension` 等未在本次列举中出现，
> 若服务端有此 RPC 则同一波次补上）。

## 1. 前置决策（必须先做）：体积预算

**现状**：session/beacon 距 700,000 预算只剩个位数 KB，`size gate` 已贴线。

而这批功能里有两项**结构性增长**：

| 功能 | 增长来源 | 量级 |
|---|---|---|
| .NET in-process 执行 | CLR hosting（`mscoree` 接口声明） | +2～5 KB 代码，但需**宿主进程**或内部 CLR 初始化 |
| Extension/Wasm 执行 | WASM 运行时（wasm3 量级） | **+50～100 KB**，直接撞线 |

**决策（建议）**：为这批功能引入**按能力编译的构建开关**，默认只开轻量项：

```cmake
option(SLIVER_ENABLE_INPROC_CLR   "In-process .NET execution"  OFF)
option(SLIVER_ENABLE_WASM_EXT     "WASM extension runtime"     OFF)
```

- `size gate` 保持 700,000 不变（默认构建仍贴线但可过）；
- 开启重型选项的构建**单独**测量并写入 `size-report`（例如 `target="implant+wasm"` 允许 900,000）；
- 每个发版说明必须列出"本版相对上版的体积增量及来源"（沿用 v0.21 的规矩）。

**估时 0.5 d**，**在 W1 之前完成**——否则 W3/W5 的实施会被 gate 反复打断。

## 2. 四组功能的拆解

### G1 令牌/身份（Impersonate / RunAs / Migrate）

| # | 任务 | 平台 | 估时 | 验收 |
|---|---|---|---|---|
| G1.1 | `IMPERSONATE`：复用现有 `MAKE_TOKEN` 的令牌，存入**会话级令牌表**（id → HANDLE），`ImpersonateLoggedOnUser` | Win | 0.5 d | harness：make-token → impersonate → `whoami` 输出为令牌用户；`REV2SELF` 可回退 |
| G1.2 | `RUNAS`：`CreateProcessWithLogonW`（无令牌）/ `CreateProcessAsUser`（有令牌），输出走既有 execute 管线 | Win | 0.5 d | harness：以另一用户跑 `cmd /c whoami`，输出与预期一致；失败路径有明确错误 |
| G1.3 | `MIGRATE`：`OpenProcess` + `VirtualAllocEx` + `WriteProcessMemory` + `CreateRemoteThread`（优先 `NtCreateThreadEx`），携带**迁移 stub**（位置无关、能重建会话？） | Win | 2.0 d | harness：迁移到同权限进程后 ping 仍通；目标进程退出后会话不崩 |
| G1.4 | 夹具与门禁 | — | 1.0 d | 3 个 handler 全部进 `inject-config-selftest`（或新 mtls 用例），`check-all` 增步 |

**关键设计问题（W1 第一件事）**：迁移后**会话如何延续**——C 植入体是单进程模型，
迁移必须解决"谁持有 yamux/HTTP 会话"。选项：
(a) 迁移 = 在目标进程里**新建**一条会话（旧会话关闭）——最简单，服务端看到新 session；
(b) 迁移 = 移植现有 socket/状态——几乎不可行。
**建议 (a)**，并在服务端文档里注明"migrate 表现为新 session"。

### G2 横向/服务（SSHCommand / StartService / TaskReq）

| # | 任务 | 平台 | 估时 | 验收 |
|---|---|---|---|---|
| G2.1 | `START_SERVICE`（带 binPath 创建）：`CreateService` + `StartService` | Win | 0.5 d | harness：创建临时服务 → 启动 → 查询状态 → 删除（一条完整链） |
| G2.2 | 同上 POSIX：`systemd`（`systemctl`）或 `/etc/init.d` 脚本 | POSIX | 0.5 d | WSL 用例：写入 systemd unit（或 rc 脚本）→ 启动 → 状态 |
| G2.3 | `TASK`：`schtasks /create /tn /tr /ru /sc once /st` + 查询/删除 | Win | 0.5 d | harness：创建 → 查询存在 → 删除 |
| G2.4 | 同上 POSIX：`crontab` 增删（带标记行，避免破坏用户 crontab） | POSIX | 0.5 d | WSL 用例：写入带标记的行 → 列出现 → 删除后标记消失 |
| G2.5 | `SSH_COMMAND`：**不引入 libssh2**（体积/依赖），优先调用系统 `ssh`（Win10+ / POSIX 皆有），支持密码（`sshpass` 若存在）与密钥文件 | 双 | 1.0 d | harness：对本机 sshd 或 `-o` 无操作命令，验证输出/错误透传 |
| G2.6 | 夹具与门禁 | — | 1.0 d | 4 个 handler 进 harness |

> `SSH_COMMAND` 的取舍要写明：**调用系统 ssh 而非内嵌协议栈**，与 C 植入体"小而直接"的定位一致；
> 若目标环境无 `ssh`，返回明确错误而不是静默失败。

### G3 .NET 执行（InvokeExecuteAssembly ×2 / Sideload）

| # | 任务 | 估时 | 验收 |
|---|---|---|---|
| G3.1 | `EXECUTE_ASSEMBLY`（**out-of-process**）：把 assembly 写入临时文件 → `powershell -NoProfile -Command [Reflection.Assembly]::LoadFile(...)` 或 `-EncodedCommand` 加载 → 捕获 stdout/stderr | 1.0 d | harness：用一个**自带的测试 assembly**（构建期用 `csc` 若可用，否则用 PowerShell 脚本模拟入口）验证输出回传 |
| G3.2 | `EXECUTE_ASSEMBLY`（**in-process**，可选 `SLIVER_ENABLE_INPROC_CLR`）：`ICorRuntimeHost` 加载并调用入口；同上输出捕获 | 1.5 d | 同上，且需验证"不崩进程"（异常必须被捕获） |
| G3.3 | `SIDELOAD`：`LoadLibrary` + 指定导出（现有 `SPAWN_DLL` 可复用参数解析） | 0.5 d | harness：加载一个导出 `Test()` 的测试 DLL，输出被回传 |
| G3.4 | 夹具与门禁（含测试 assembly 的构建脚本） | 1.5 d | 3 个 handler 进 harness；构建脚本进 `tests/` |

**"×2" 的落实**：G3.1（进程外）与 G3.2（进程内）是两条独立路径，分别可启用、分别测试。

### G4 扩展框架（Extension/Wasm，6 条 RPC）

| # | 任务 | 估时 | 验收 |
|---|---|---|---|
| G4.1 | 扩展**注册表**：`REGISTER_EXTENSION` 存 `{name, version, wasm bytes}` 到内存+磁盘（`%TEMP%/sliver-ext/` 或 `SLIVER_ROOT` 下），`LIST_EXTENSIONS` 返回元数据 | 1.0 d | harness：register → list 可见 → 进程重启后仍可见（磁盘持久化） |
| G4.2 | `CALL_EXTENSION` 的**桩**：无运行时则返回明确 `unsupported`（与 `MEMFILES_*` 同风格），保证服务端不 hang | 0.3 d | harness：call 返回 unsupported，会话存活 |
| G4.3 | WASM 运行时接入（`SLIVER_ENABLE_WASM_EXT`）：优先 wasm3（C、无依赖、~60 KB）；提供 `dns`/`http` 两个宿主函数（与 Sliver 扩展 ABI 对齐） | 2.0 d | 单元测试：一个返回固定字节的 wasm 模块；`CALL_EXTENSION` 返回其结果 |
| G4.4 | 扩展 ABI 与 Sliver 服务端对齐（导出名、内存约定、参数编码） | 1.0 d | 用同一 wasm 模块在**服务端参考实现**与 C 植入体上得到相同输出 |
| G4.5 | 夹具与门禁 + 体积测量（开启 wasm 时的独立预算） | 1.0 d | harness：register/call/list 三件套；`size-report` 两种构建都记录 |

**六条 RPC 的映射**（实现时逐条核对 protobuf）：`RegisterExtension`、`CallExtension`、
`ListExtensions`、`SaveExtension`（若存在）、`RemoveExtension`（若存在）、beacon 变体（若有）。

## 3. 波次排期

| 波次 | 内容 | 估时 | 出口 |
|---|---|---|---|
| **W0** | 体积预算与构建开关（§1） | 0.5 d | 两种构建都能过各自的门禁；`size-report` 覆盖 |
| **W1** | G1.1 Impersonate + G2.1 创建服务（都复用现有代码，风险最低） | 1.5 d | 2 个 handler + harness 用例 + `whoami` 断言 |
| **W2** | G1.2 RunAs + G2.3 TaskReq + G2.2/G2.4 POSIX 对应实现 | 2.0 d | 4 个平台对 + harness |
| **W3** | G3.1 进程外 execute-assembly + G3.3 Sideload | 1.5 d | 2 个 handler + 测试 assembly |
| **W4** | G1.3 Migrate（含迁移 stub 与"新会话"语义） | 2.0 d | 迁移后 ping 通；目标进程退出不影响会话 |
| **W5** | G4 扩展框架（G4.1/G4.2 先落地，G4.3/G4.4 在开关下） | 4.0 d | 注册/列表/调用三件套 + wasm 执行（开关内） |
| **W6** | G2.5 SSHCommand + G3.2 in-process CLR（开关内） | 2.5 d | 2 个 handler + 开关构建测量 |
| **W7** | 全量回归、`check-all` 扩步、发版 v0.22.0 | 1.5 d | 门禁全绿 + 发行说明（含体积增量表） |

合计约 **15.5 人日**（不含等待）。每周 5 天 → **3.5 周**左右，留 0.5 d/周缓冲。

## 4. 门禁与夹具策略

- 复用 `tests/mtls-testserver` 的**会话尾部单 router**（v0.19 已收口）：新 RPC 的等待必须
  `Register → send → Wait`，禁止"发送后注册"；
- 每个 handler 至少一个断言用例，断言**内容**而不只是"有回复"（例如 `whoami` 必须等于令牌用户）；
- Windows 专属项在 POSIX 上必须有**明确 unsupported 回复**（不能超时）；
- `check-all` 扩步顺序：把新用例按"便宜→昂贵"排列，避免门禁时长失控（当前 16 步约 20 分钟）。

## 5. 风险

| 风险 | 影响 | 应对 |
|---|---|---|
| 体积撞线 | 高 | W0 先决策；重型能力走编译开关 + 独立预算 |
| Migrate 的会话语义 | 高 | 明确"迁移=新会话"，先在 harness 里用两个 session 验证 |
| .NET 宿主可用性（目标机无 PowerShell/CLR） | 中 | 返回明确错误；文档写明依赖 |
| WASM 运行时与 Sliver 扩展 ABI 不完全一致 | 中 | G4.4 用**同一模块双端比对**，先对齐 ABI 再做功能 |
| 新用例把门禁拖到 40 分钟以上 | 中 | 用例分组，重型项进 nightly 而非 `check-all` |
| POSIX 实现被"顺手跳过" | 中 | 每个 Windows 项在同一波次内有 POSIX 对应项或 unsupported 断言 |

## 6. 完成定义（DoD）

1. 四个组的所有 handler 在 `g_handlers[]` 中注册，Windows/POSIX 行为明确；
2. 每个 handler 有 harness 断言，且进入 `check-all` 或 nightly；
3. `size-report` 对"默认构建 / 重型开关构建"分别记录，发行说明列出增量；
4. `v0.22.0` 发行说明包含：能力清单、开关矩阵、已知限制（如 migrate 新会话、ssh 依赖系统二进制）。
