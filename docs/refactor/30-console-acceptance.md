# 服务端控制台验收手册（无脚本）

全部步骤都在 **sliver 服务端控制台**里完成：开监听 → `generate-cpp` 生成 → 运行产物 →
`sessions`/`beacons` 确认上线 → 逐条命令验收。宿主侧只在两处需要看一眼（dump 文件、进程父 pid），
其余判据都在控制台输出里。

> 已知控制台语法坑（照抄本文可以避开）：
> - `-o` 是 `--output`，**ppid 的 flag 是 `--ppid`**；
> - 参数里带 `-` 开头的要用 `--` 结束 flag 解析：`execute --ppid 1234 -- powershell -NoProfile ...`；
> - 路径用正斜杠 `D:/x/y`（反斜杠会被控制台吃掉）；
> - `procdump -s` 也用正斜杠；
> - `kill` 是 TUI 确认框，要在真实终端里回车。

---

## 0. 准备（一次）

```
sliver > version
[server] v1.7.x ...            # 能打印版本即可

sliver > jobs                   # 确认没有遗留监听占着端口
```

`generate-cpp` 需要宿主上有 **cmake + MSVC**，且以下环境变量已设置（在启动 server 的那个终端里）。
产物是**控制台程序**（`--format exe` + `--debug`），请从 cmd/PowerShell 里启动它，
这样植入体侧日志（`heartbeat every ...`、`dns: using N system resolver(s)`、
`exec: spoofing parent pid ...` 等）能直接看到：

| 变量 | 作用 |
|---|---|
| `SLIVER_CPP_SRC` | `implant-cpp` 源码目录 |
| `SLIVER_SLIVERS_DIR` | 产物目录，**必须在 `SLIVER_ROOT_DIR` 之下** |
| `SLIVER_CMAKE` | `cmake.exe` 的完整路径 |
| `SLIVER_CPP_HEARTBEAT`（可选） | 例如 `10s`，覆盖植入体心跳间隔 |

---

## 1. 最小验收（约 10 分钟，mtls × session）

```
sliver > mtls --lport 31337
[*] Successfully started job #1

sliver > generate-cpp --mtls 127.0.0.1:31337 --os windows --arch amd64 --format exe --debug --name acc-mtls
[*] Generating new windows/amd64 C/C++ implant (EXECUTABLE)
[*] Build completed in 57s
[*] Implant saved to ...\acc-mtls.exe
```

在宿主上运行 `acc-mtls.exe`（双击或 `start`），随后：

```
sliver > sessions
 ID          Name       Transport   Remote Address     Hostname          Username
 1f8deefb    acc-mtls   mtls        127.0.0.1:5xxxx    DESKTOP-XXXX      dell

sliver > use 1f8deefb
[*] Active session acc-mtls (1f8deefb-...)
```

**判据**：`sessions` 里出现该 session，`use` 后提示 Active session。
到这里传输、注册、签名、会话调度全部通过。

---

## 2. 八组合矩阵（传输 × 模式）

每条都是"开监听 → 生成 → 运行 → 确认上线"。端口自己换，别复用。

### 2.1 session × mtls
```
sliver > mtls --lport 31337
sliver > generate-cpp --mtls 127.0.0.1:31337 --os windows --arch amd64 --format exe --debug --name acc-mtls
（运行产物）
sliver > sessions          → 出现 acc-mtls
```

### 2.2 session × http
```
sliver > http --lhost 127.0.0.1 --lport 8080 --domain 127.0.0.1
sliver > generate-cpp --http http://127.0.0.1:8080 --os windows --arch amd64 --format exe --debug --name acc-http
（运行产物）
sliver > sessions          → 出现 acc-http
```

### 2.3 session × https
```
sliver > https --lhost 127.0.0.1 --lport 8443 --domain 127.0.0.1
sliver > generate-cpp --http https://127.0.0.1:8443 --os windows --arch amd64 --format exe --debug --name acc-https
（运行产物）
sliver > sessions          → 出现 acc-https
```
**注意**：`--http` 不带 scheme 时默认按 **https** 处理，所以 http 场景要显式写 `http://`。

### 2.4 session × dns
```
sliver > dns --domains acc.test --lhost 127.0.0.1 --lport 15353
sliver > generate-cpp --dns "dns://acc.test?resolvers=127.0.0.1:15353" --os windows --arch amd64 --format exe --debug --name acc-dns
（运行产物）
sliver > sessions          → 出现 acc-dns
```
**多 resolver 并发**（死的第一路不应拖住）：
```
generate-cpp --dns "dns://acc.test?resolvers=127.0.0.1:9,127.0.0.1:15353" ...
```
**系统 resolver 发现**（不写 `?resolvers=`）：植入体启动时会打印
`dns: using N system resolver(s), first <ip>:53`；若主机没有任何 DNS 配置，
则报 `dns: no resolver configured ...`。

### 2.5 beacon × mtls / http / https / dns

`generate-cpp` 前加 `beacon`，并给间隔（服务端要求 ≥5s）：

```
sliver > mtls --lport 31437
sliver > generate-cpp beacon --seconds 5 --jitter 1 --mtls 127.0.0.1:31437 --os windows --arch amd64 --format exe --debug --name acc-b-mtls
（运行产物）
sliver > beacons
 ID          Name         Transport   Interval   Jitter
 7a42262c    acc-b-mtls   mtls        5s         20%

sliver > use 7a42262c
[*] Active beacon acc-b-mtls (7a42262c-...)
```

另外三条同理：`--http http://127.0.0.1:8080` / `--http https://127.0.0.1:8443` /
`--dns "dns://acc.test?resolvers=127.0.0.1:15353"`。

**判据**：`beacons` 列表出现且 `use` 成功；`reconfig` 后（见 §3.5）下一次 check-in 仍在线。

---

## 3. 命令级验收（在 `use <id>` 之后）

### 3.1 基础面
```
sliver > ls C:/
sliver > ps                      → 表格含 Pid / Ppid / Executable
sliver > execute --background -- cmd.exe /c "echo hi > C:/Users/Public/acc.txt"
sliver > download C:/Users/Public/acc.txt
sliver > shell                   → 进交互 shell，exit 返回
```

### 3.2 `env`（SetEnv / UnsetEnv）
```
sliver > env set SLIVER_ACC hello
[*] Set SLIVER_ACC to hello

sliver > env
... SLIVER_ACC=hello ...          ← 列表里能看到

sliver > env unset SLIVER_ACC
[*] Successfully unset SLIVER_ACC

sliver > env
... （SLIVER_ACC 消失）...
```
**判据**：set 后 `env` 里出现，unset 后消失。只影响植入体进程自身环境。

### 3.3 `services`
```
sliver > services                       → 服务列表
sliver > services info <服务名>         → 详情
sliver > services stop no-such-service
[!] rpc error: code = FailedPrecondition desc = service-stop: cannot stop the service
```
**判据**：不存在/未提权时返回这条明确错误（未提权时对真实服务也会是这条）；
提权会话（先 `getsystem`）对真实服务应返回成功。

### 3.4 `procdump`（含下载链路）
先拿一个 pid：`ps` 里挑一个，比如 `explorer.exe` 的 4321。
```
sliver > procdump -p 4321 -s D:/dumps/explorer.mdmp
[*] Process dump stored in: D:/dumps/explorer.mdmp
```
**判据（宿主侧一条命令）**：`Get-ChildItem D:/dumps/explorer.mdmp` 存在，且文件头是 `MDMP`
（记事本打开也能看到前 4 个字符）。

### 3.5 `reconfig`（仅 beacon）
```
sliver > reconfig --beacon-interval 10s --beacon-jitter 2s
[*] Tasked beacon acc-b-mtls (7a42262c)
```
**判据**：植入体侧日志出现 `runtime: beacon interval -> 10000000000 ns` 与
`runtime: beacon jitter -> 2000000000 ns`；随后 beacon 仍按新节奏 check-in。
对 session 执行会被拒：`Command reconfig is only available for: beacon`。

### 3.6 `chown`
```
sliver > chown D:/Users/Public/acc.txt dell Users
[!] rpc error: code = FailedPrecondition desc = chown: cannot change the owner/group (win32/errno 5)
```
**判据**：未提权 = `win32/errno 5`（拒绝访问，改属主需要 SeRestorePrivilege）；
提权会话对**自己拥有**的文件应返回成功。账号写错会得到 `win32/errno 1332`（无此映射）。

### 3.7 `execute --ppid`（父进程伪造）
```
sliver > execute --background -- PING.EXE -n 60 127.0.0.1
sliver > ps
 Pid     Ppid    Executable
 12345   6789    PING.EXE          ← 记下 12345

sliver > execute --ppid 12345 -- NOTEPAD.EXE
sliver > ps
 Pid     Ppid    Executable
 23456   12345   notepad.exe       ← 父 pid == 伪造目标
```
**判据**：notepad 的 `Ppid` 等于 `--ppid` 填的值，且进程存活。
**注意**：控制台程序（如 `PING.EXE`）作被伪造子进程可能因拿不到控制台而
`0xC0000142` 起不来（实测 PING 死、NOTEPAD 活）；要控制台输出请用 `--background` 的 GUI 程序。
父 pid 打不开时会打印 `exec: cannot open parent pid N for spoofing (win32 E), spawning normally`。

### 3.8 `kill`
```
sliver > kill
⚠️  WARNING: This will kill the remote implant process
（回车确认）
[*] Killed acc-mtls (1f8deefb)
sliver > sessions
（该 session 消失）
```
**判据**：控制台提示 Killed，`sessions` 里不再有它，宿主任务管理器里植入体进程结束。

### 3.9 `memfiles`（明确不提供）
```
sliver > memfiles add
[!] rpc error: ... memfiles are not supported on this build (the reference implements them with memfd on Linux)
```

### 3.10 心跳（可选）
启动 server 的那个终端里先设 `SLIVER_CPP_HEARTBEAT=10s` 再生成植入体；运行后植入体侧日志：
```
[info ] session: heartbeat every 10000 ms
[debug] session: heartbeat ping sent
```
**判据**：间隔等于设置值，且真机上每 10s 出现一次 ping。

---

## 4. 一页速查表

| 能力 | 控制台命令 | 通过判据 |
|---|---|---|
| 传输注册 | `<listener> --lport N` + `generate-cpp` + 运行 | `sessions`/`beacons` 出现 |
| beacon 调度 | `generate-cpp beacon --seconds 5 --jitter 1` | `beacons` 里 Interval=5s |
| 文件/进程 | `ls` / `ps` / `download` / `execute` / `shell` | 正常输出 |
| 环境变量 | `env set` / `env` / `env unset` | set 可见、unset 消失 |
| 服务 | `services` / `services stop <name>` | 列表正常；错误信息带 `service-stop:` |
| dump | `procdump -p <pid> -s D:/x.mdmp` | 落盘且文件头 `MDMP` |
| 运行期改参 | `reconfig --beacon-interval 10s` | `Tasked beacon` + 植入体日志 |
| 改属主 | `chown <path> <uid> <gid>` | 未提权 `win32/errno 5` |
| 父进程伪造 | `execute --ppid <pid> -- <exe>` | `ps` 里子进程 `Ppid` == 填的值 |
| 退出 | `kill` + 回车 | 控制台 Killed，session 消失 |
| memfiles | `memfiles add` | 明确"不支持"错误 |
| 心跳 | `SLIVER_CPP_HEARTBEAT=10s` | 日志 `heartbeat every 10000 ms` |

---

## 5. 常见失败与处理

| 现象 | 原因 / 处理 |
|---|---|
| `port N is in use` / `already exists` | 旧监听残留：`jobs` 查编号后 `jobs -k <id>`（或 `jobs -K` 全杀）；仍不行就换端口，最后手段删 `sliver.db*` 重启 |
| `generate-cpp` 卡住或报 cmake 错 | 宿主缺少 MSVC 组件，或 `SLIVER_CMAKE` 没指到 `cmake.exe` |
| 产物在，`sessions` 里不出现 | 检查 `SLIVER_SLIVERS_DIR` 是否在 `SLIVER_ROOT_DIR` 之下（否则构建记录缺失 → `unknown implant signature key`）；再看植入体侧日志的 `age`/`tls`/`http` 分段错误 |
| 植入体报 `%TEMP%` 相关错误 | 某些受控主机禁写 `%TEMP%`；`procdump` 已自动回退到当前目录 |
| `execute` 参数被当成 flag | 用 `--` 结束 flag：`execute --ppid 1234 -- powershell -NoProfile ...` |
| 路径变成 `D:abc` | 反斜杠被吃掉，改正斜杠 |
| `kill` 没反应 | 它是 TUI 确认框，要在真实终端回车 |

> 需要"一条命令跑完全部离线回归"时（不属于本手册范围）：
> `tests\scripts\live-listener-smoke.ps1 -All` 与各 `*-selftest.ps1`，见
> `docs/refactor/29-status-and-acceptance.md` §3.1。
