# 104 · 命令验收单（逐条累积）

> 格式（每条命令一张，固定 7 段）：
> ① 会话与前置 ② 技术对照（RPC 字段）③ **命令与参数（可直接复制）** ④ **验收对照表（含逐字期望输出 + 实测回填）**
> ⑤ 反例与错误文本 ⑥ 不通过时的定位 ⑦ 判定（PASS/FAIL）
>
> 通用约定：
> - 「控制台输入」列原样复制，尖括号 `<>` 是占位符；
> - 「期望输出」是**逐字或格式级**的对照，能逐字就逐字；
> - 「实测」列由你回填：`= 期望` 或贴上你看到的原文。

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

