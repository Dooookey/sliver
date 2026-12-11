# 101 · 命令对齐计划（一命令一验收）

> 目标：把 63 条 implant 命令**逐条**对齐 sliver 官方实现（Go 植入体 + Go 服务端 + 控制台渲染），
> 每条都能双端编译运行，并且每条都有一份**你可以照着敲的验收示例**；你验收通过，才进入下一条。
>
> 与 `100-plan-implant-commands.md` 的关系：`100` 解决的是"每条命令有没有会失败的断言"（已完成，
> 63/63 专属断言）。`101` 解决的是"这条命令的行为是否与官方一致"。断言是工具，对齐是目的。

---

## 1. 单条命令的流水线（固定 7 步）

| 步 | 做什么 | 产物 |
|---|---|---|
| 1 | **对齐调研**：读官方三处实现，写出差异清单 | 命令卡（见 §3）里的「官方行为 / 当前行为 / 差异」 |
| 2 | **写验收示例**：控制台可直接粘贴的命令 + 期望 + 反例 | 命令卡「验收单」，交给你 |
| 3 | **你验收**（在真实服务端 + Windows & Linux 靶机上） | 通过 / 不通过 + 观察输出；不通过则回到第 1 步 |
| 4 | **改实现**：只改这一条命令的实现与其平台层 | 子模块提交（只含该命令） |
| 5 | **双端编译**：Windows msvc + WSL posix（含 `-Werror` / ASan） | 两端构建通过 |
| 6 | **断言回归**：该命令的 harness 标记 + 相关 ctest | 标记打印证据、ctest 绿 |
| 7 | **记录与推送**：`97`（发现的缺陷）、`66`（判据文本）、状态账本 | 子模块提交 + 主仓库 bump + 文档 + push，`ls-remote` 核对 |

### 每条命令的完成判据（DoD）

1. **行为对齐**：请求/响应字段、错误文本、异步/同步语义与官方一致；不一致处必须有书面理由。
2. **双端**：Windows 与 Linux 都能编译；有平台差异的命令，两端各自的行为都要写清（不支持的一侧必须**按名字明确拒绝**，不能假成功）。
3. **可观察**：`inject-config-selftest` 里该命令的标记打印的是**事实**（字段值、字节数、前后对比），不是"没报错"。
4. **你的验收单**：3～5 条控制台命令，贴进真实控制台就能判断通过与否。
5. **账本**：`97` 有对应行（若有缺陷）、状态账本置为 `已验收`。

---

## 2. 排期（12 个波次）

顺序原则：先跑通流程 → 高频/低风险 → 高频/有已知差异 → 平台专属 → 注入类 → 收口。
每波结束我跑一次 `check-all` + `inject-config-selftest`，并更新 `66`。

| 波次 | 命令数 | 命令 | 主要对齐风险 |
|---|---|---|---|
| W0 基线 | 1 | `PWD` | 无（用来跑通"一命令一验收"的节奏） |
| W1 目录与环境 | 6 | `CD` `LS` `ENV` `SET_ENV` `UNSET_ENV` `MKDIR` | `LS` 缺 `timezone`/`timezoneOffset`；`MKDIR` 不建父目录（官方 `os.MkdirAll`） |
| W2 文件读写与元数据 | 9 | `RM` `CP` `MV` `CHMOD` `CHTIMES` `CHOWN` `UPLOAD` `DOWNLOAD` `GREP` | `UPLOAD` 目录上传(tar.gz)/`FileName` 语义缺失；`DOWNLOAD` 目录下载/`MaxLines`/`RestrictedToFile` 缺失；`GREP` 递归与上下文行需逐字段对 |
| W3 进程 | 4 | `PS` `TERMINATE` `EXECUTE_CHILDREN` `PROCESS_DUMP` | `PROCESS_DUMP` 的 `Timeout`/minidump 选项；`PS` 字段齐全度 |
| W4 执行 | 6 | `EXECUTE` `EXECUTE_WINDOWS` `TASK` `SHELL` `SHELL_RESIZE` `SSH_COMMAND` | `SHELL_RESIZE` 不回填尺寸（官方 Windows 走 ConPTY）；`TASK` 编码执行；`SSH_COMMAND` 的 sshpass 依赖 |
| W5 网络 | 4 | `IFCONFIG` `NETSTAT` `MOUNT` `PORTFWD` | `PORTFWD` 只有 dial 没有 bind；`IFCONFIG` 协议无 MTU/掩码（需确认是否扩展） |
| W6 令牌与提权 | 7 | `CURRENT_TOKEN_OWNER` `GETPRIVS` `REV_TO_SELF` `MAKE_TOKEN` `IMPERSONATE` `INVOKE_GETSYSTEM` `RUNAS` | 提权路径需管理员/服务账号环境才能验收 |
| W7 注册表 | 7 | `REGISTRY_READ` `REGISTRY_WRITE` `REGISTRY_CREATE_KEY` `REGISTRY_SUBKEYS_LIST` `REGISTRY_LIST_VALUES` `REGISTRY_DELETE_KEY` `REGISTRY_READ_HIVE` | `read-hive` 成功分支需 `SeBackupPrivilege` |
| W8 服务 | 6 | `SERVICES` `SERVICE_DETAIL` `START_SERVICE` `START_SERVICE_BY_NAME` `STOP_SERVICE` `REMOVE_SERVICE` | 需管理员；`START_SERVICE` 创建后启动的语义要对 |
| W9 扩展与内存文件 | 6 | `MEMFILES_LIST` `MEMFILES_ADD` `MEMFILES_RM` `REGISTER_EXTENSION` `LIST_EXTENSIONS` `CALL_EXTENSION` | `MEMFILES_*` 官方在 Linux 用 memfd 实现，当前是"明确不支持"——这是功能缺口而非对齐 |
| W10 注入与迁移 | 4 | `INVOKE_EXECUTE_ASSEMBLY` `SIDELOAD` `SPAWN_DLL` `INVOKE_MIGRATE` | 当前多为"显式拒绝远程注入"，需按官方补实现或明确记为不支持 |
| W11 系统杂项与收口 | 3 | `SCREENSHOT` `RECONFIGURE` `KILL_SESSION` | 多显示器/DPI；`RECONFIGURE` 只改重连间隔 |

**轮次预算**：简单只读命令 1 轮；有已知差异的 2～3 轮（`LS`、`UPLOAD`、`DOWNLOAD`、`GREP`、`SHELL`、
`SHELL_RESIZE`、`EXECUTE_WINDOWS`、`PROCESS_DUMP`、`REGISTRY_READ_HIVE`）；注入类 2～3 轮。
合计约 **90～110 轮**实现 + **63 次你的验收**。日历进度取决于你的验收节奏（每波我会一次性把该波
全部命令卡交给你，你可以按顺序逐条回"通过/不通过"）。

---

## 3. 命令卡模板（每条命令一份）

格式已升级为 **7 段式**，模板与第一份实例见 `104-acceptance-pwd.md`：

1. 会话与前置（哪一端、启动目录、如何得到期望值）
2. 技术对照（请求/响应字段、官方控制台打印函数）
3. **命令与参数**（可直接复制，参数含空格时的引号写法）
4. **验收对照表**：`# | 控制台输入 | 期望输出（逐字/格式）| 判定标准 | 实测（回填）`
5. 反例与错误文本（期望的错误原文 / 不允许出现的现象）
6. 不通过时的定位（先查哪一层）
7. 判定：`PASS` / `FAIL <条号> <原文>`

---

## 4. 命令账本（63 条，状态栏由我逐条更新）

> 状态：`待对齐` → `已交验收单` → `已验收` → `已合入`

| # | 波次 | 命令 | MSG | 平台 | 已知风险 | 状态 |
|---|---|---|---|---|---|---|
| 1 | W0 | `PWD` | 12→13 | 双端 | — | **已验收（2026-12-11，双端 PASS；证据见 104 §1⑧）** |
| 2 | W1 | `CD` | 11→13 | 双端 | 长路径错误文本截断（已修+断言） | **已验收（2026-12-11，双端 PASS；104 §2⑧）** |
| 3 | W1 | `LS` | 5→6 | 双端 | 同上（5 处缺陷 #54–#58） | **已验收（2026-12-11，双端 PASS；104 §6⑩）** |
| 3 | W1 | `ENV` | 66→67 | 双端 | 空值语义 + Windows 大小写不敏感（均已修） | **已验收（2026-12-11，双端 PASS；104 §3⑧）** |
| 4 | W1 | `env set`（SET_ENV） | 68→69 | 双端 | 值上限 4096→32768、错误文本、错误码（已修） | **已验收（2026-12-11，双端 PASS；104 §4⑧）** |
| 5 | W1 | `env unset`（UNSET_ENV） | 85→85 | 双端 | 不存在即成功、错误码、大小写（已修/已断言） | **已验收（2026-12-11，双端 PASS；104 §5⑧）** |
| 7 | W1 | `MKDIR` | 16→17 | 双端 | 官方 `MkdirAll` 建父目录，当前不建 | 待对齐 |
| 8 | W2 | `RM` | 14→15 | 双端 | 卷根保护已补；`Force` 语义 | 待对齐 |
| 9 | W2 | `CP` | 127→128 | 双端 | 目录/大文件/错误路径 | 待对齐 |
| 10 | W2 | `MV` | 98→99 | 双端 | 跨卷回退已实现，需验收 | 待对齐 |
| 11 | W2 | `CHMOD` | 109→110 | 双端 | Windows 无权限位，官方同样为 no-op | 待对齐 |
| 12 | W2 | `CHTIMES` | 113→114 | 双端 | 已能回读 mtime | 待对齐 |
| 13 | W2 | `CHOWN` | 111→112 | 双端 | 需特权 | 待对齐 |
| 14 | W2 | `UPLOAD` | 9→10 | 双端 | 目录上传(tar.gz)/`FileName` 缺失 | 待对齐 |
| 15 | W2 | `DOWNLOAD` | 7→8 | 双端 | 目录下载/`MaxLines`/`RestrictedToFile` 缺失 | 待对齐 |
| 16 | W2 | `GREP` | 129→129 | 双端 | 递归、上下文行、二进制文件处理 | 待对齐 |
| 17 | W3 | `PS` | 18→19 | 双端 | Owner/CmdLine 受保护进程为空（官方同） | 待对齐 |
| 18 | W3 | `TERMINATE` | 45→46 | 双端 | `Force` 语义 | 待对齐 |
| 19 | W3 | `EXECUTE_CHILDREN` | 136→136 | 双端 | 沙箱进程表过滤（环境） | 待对齐 |
| 20 | W3 | `PROCESS_DUMP` | 24→25 | Windows | `Timeout`、minidump 选项 | 待对齐 |
| 21 | W4 | `EXECUTE` | 44→44 | 双端 | 退出码/输出已断言 | 待对齐 |
| 22 | W4 | `EXECUTE_WINDOWS` | 70→70 | Windows | 与 `execute -o` 的差异需确认 | 待对齐 |
| 23 | W4 | `TASK` | 2→2 | 双端 | 编码执行路径 | 待对齐 |
| 24 | W4 | `SHELL` | 20→21 | 双端 | 隧道 id、乱序帧已断言 | 待对齐 |
| 25 | W4 | `SHELL_RESIZE` | 135→0 | 双端 | 不回填尺寸（无 ConPTY） | 待对齐 |
| 26 | W4 | `SSH_COMMAND` | 86→86 | 双端 | Linux 依赖 sshpass | 待对齐 |
| 27 | W5 | `IFCONFIG` | 42→43 | 双端 | 协议无 MTU/掩码 | 待对齐 |
| 28 | W5 | `NETSTAT` | 49→49 | 双端 | UDP/TCP 字段与 pid | 待对齐 |
| 29 | W5 | `MOUNT` | 134→134 | 双端 | 容量字段已断言 | 待对齐 |
| 30 | W5 | `PORTFWD` | 80→81 | 双端 | 只有 dial，官方有 bind | 待对齐 |
| 31 | W6 | `CURRENT_TOKEN_OWNER` | 100→101 | 双端 | Linux 返回 uid/gid 形态 | 待对齐 |
| 32 | W6 | `GETPRIVS` | 87→87 | 双端 | Linux 返回 euid/capabilities | 待对齐 |
| 33 | W6 | `REV_TO_SELF` | 31→30 | Windows | Linux 明确拒绝 | 待对齐 |
| 34 | W6 | `MAKE_TOKEN` | 64→65 | Windows | 需真实账号验收成功路径 | 待对齐 |
| 35 | W6 | `IMPERSONATE` | 26→27 | Windows | 需 token 句柄 | 待对齐 |
| 36 | W6 | `INVOKE_GETSYSTEM` | 32→33 | Windows | 需管理员验收成功路径 | 待对齐 |
| 37 | W6 | `RUNAS` | 28→29 | Windows | 需凭据 | 待对齐 |
| 38 | W7 | `REGISTRY_READ` | 71→71 | Windows | Linux 明确拒绝 | 待对齐 |
| 39 | W7 | `REGISTRY_WRITE` | 72→72 | Windows | 同上 | 待对齐 |
| 40 | W7 | `REGISTRY_CREATE_KEY` | 73→73 | Windows | 同上 | 待对齐 |
| 41 | W7 | `REGISTRY_SUBKEYS_LIST` | 88→88 | Windows | 同上 | 待对齐 |
| 42 | W7 | `REGISTRY_LIST_VALUES` | 89→89 | Windows | 同上 | 待对齐 |
| 43 | W7 | `REGISTRY_DELETE_KEY` | 97→97 | Windows | 同上 | 待对齐 |
| 44 | W7 | `REGISTRY_READ_HIVE` | 133→133 | Windows | 成功分支需 `SeBackupPrivilege` | 待对齐 |
| 45 | W8 | `SERVICES` | 130→130 | 双端 | 需 256 条上限语义确认 | 待对齐 |
| 46 | W8 | `SERVICE_DETAIL` | 131→131 | 双端 | — | 待对齐 |
| 47 | W8 | `START_SERVICE` | 60→60 | 双端 | 创建+启动语义 | 待对齐 |
| 48 | W8 | `START_SERVICE_BY_NAME` | 132→132 | 双端 | 需管理员验收 | 待对齐 |
| 49 | W8 | `STOP_SERVICE` | 62→62 | 双端 | Linux 当前明确拒绝 | 待对齐 |
| 50 | W8 | `REMOVE_SERVICE` | 63→63 | 双端 | 需管理员验收 | 待对齐 |
| 51 | W9 | `MEMFILES_LIST` | 115→6 | Linux | 官方 memfd 实现，当前明确不支持 | 待对齐 |
| 52 | W9 | `MEMFILES_ADD` | 116→117 | Linux | 同上 | 待对齐 |
| 53 | W9 | `MEMFILES_RM` | 118→119 | Linux | 同上 | 待对齐 |
| 54 | W9 | `REGISTER_EXTENSION` | 90→90 | 双端 | wasm 门控构建 | 待对齐 |
| 55 | W9 | `LIST_EXTENSIONS` | 92→92 | 双端 | 同上 | 待对齐 |
| 56 | W9 | `CALL_EXTENSION` | 91→91 | 双端 | 同上 | 待对齐 |
| 57 | W10 | `INVOKE_EXECUTE_ASSEMBLY` | 34→36 | Windows | 远程/进程内注入未实现 | 待对齐 |
| 58 | W10 | `SIDELOAD` | 38→39 | Windows | 远程注入未实现 | 待对齐 |
| 59 | W10 | `SPAWN_DLL` | 40→41 | Windows | 同上 | 待对齐 |
| 60 | W10 | `INVOKE_MIGRATE` | 37→37 | Windows | 当前明确拒绝 | 待对齐 |
| 61 | W11 | `SCREENSHOT` | 47→48 | Windows | 多显示器/DPI | 待对齐 |
| 62 | W11 | `RECONFIGURE` | 83→84 | 双端 | 只改重连间隔 | 待对齐 |
| 63 | W11 | `KILL_SESSION` | 4→— | 双端 | `Force` 语义 | 待对齐 |

---

## 5. 第一条命令的验收单（W0）

### 1. `pwd`（MSG 12 → 13，双端）

**对齐基线**
- 植入体：`implant/sliver/handlers/handlers.go:pwdHandler`
- 服务端：`server/rpc/rpc-filesystem.go:Pwd`（GenericHandler 直通）
- 控制台：`client/command/filesystem/pwd.go`
- 官方行为：返回 `os.Getwd()` 的绝对路径；失败时 `Response.Err` 非空。
- 当前行为：返回 `GetCurrentDirectoryA` / `getcwd` 的绝对路径；失败时进程没有可回答的错误路径（仅当系统调用失败返回空响应）。
- 差异：无（字段 `Path=1` 一致）。

**双端**
- Windows：`D:\GOPATH\src\C2\sliver\implant-cpp` 形式（盘符 + 反斜杠）。
- Linux：`/home/user/...` 形式（斜杠）。

**验收单（在 sliver 控制台粘贴）**
1. `pwd`
   期望：输出一个**绝对路径**，与植入体进程的工作目录一致；路径分隔符符合该平台。
2. `cd C:\Windows`（Windows 靶机）或 `cd /etc`（Linux 靶机），再 `pwd`
   期望：返回 `C:\Windows` / `/etc`。
3. 反例：`cd C:\NoSuchDir_w33`（或 `cd /no-such-dir-w33`）
   期望：报错且错误里**包含该路径**（我们的实现还会带系统原因，如「系统找不到指定的文件」）。
4. 反例后紧跟 `pwd`
   期望：仍是上一条成功 `cd` 后的目录（失败的 `cd` 不得改变工作目录）。

**通过标准**：4/4 与期望一致。
**回填**：`PASS`，或 `FAIL <第几条> <你看到的输出>`。

---

## 6. 自定义扩展的接入点（后置议题）

新命令要走同一套流水线，并额外固定在 5 个位置：

1. `include/sliver/proto.h`：`SLIVER_MSG_<NAME>_REQ` 编号（不得与官方冲突，建议从 200 起）。
2. `src/rpc/dispatch.c` 处理器表：`{REQ, RESP, handler}`。
3. `src/rpc/<domain>_rpc.c` + 平台层：`src/platform/{win32,posix}/...`。
4. `tests/mtls-testserver/main.go` + `inject-config-selftest.ps1` 标记 + `command_verification.py` 的 `MARKER`。
5. `97`（若有缺陷）+ 账本新增一行。

**注意**：自定义命令若需要服务端认识它（`server/rpc`、`client/command`），就不是植入体单侧工作，
要单独立项——本计划只覆盖"植入体对官方协议的对齐"。

---

## 7. 需要你配合的三件事

1. **验收环境**：一台真实 sliver 服务端（官方版本）+ Windows 靶机 + Linux 靶机；每波我把命令卡给你，
   你按顺序回 `PASS` / `FAIL <编号> <输出>`。
2. **平台取舍**：`MEMFILES_*`、`SHELL_RESIZE`（ConPTY）、`PROCESS_DUMP`、注入类是"补实现"还是"明确记为不支持"，
   需要你在对应波次前给一句话结论。
3. **自定义扩展**：等 63 条对齐完成后再排，避免协议编号和验收口径中途变动。

---

## 8. 决策更新（2026-12-11）

1. **验收环境已确认**：Windows 服务端 `D:\GOPATH\src\C2\sliver\sliver-server.exe`（靶机=本机，
   杀软关闭）；Linux 服务端 `WSL:/home/dokey/sliver-implants/sliver-server-linux-amd64`（靶机=WSL）。
   两条链路各自 127.0.0.1，不交叉。
2. **W9/W10 由"记为不支持"改为"补实现"**：`MEMFILES_*`（Linux memfd；Windows 仍按官方保持不支持）、
   `SHELL_RESIZE`（ConPTY/PTY）、`PROCESS_DUMP`、注入四件套（`EXECUTE_ASSEMBLY` `SIDELOAD`
   `SPAWN_DLL` `MIGRATE`）。逐项评估、里程碑与风险见 `102-gap-closure-and-extension-assessment.md`。
3. **自定义扩展定性**：Windows 远程桌面及后续现代化后渗透组件，排在 63 条对齐之后；技术路线与
   里程碑见 `102` §4。
4. **排期修订**：主线轮次预算 90～110 → 约 105～130（PTY 重构 +18、注入四件套 +8、memfd +2）。
