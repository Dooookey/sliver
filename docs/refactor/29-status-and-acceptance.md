# 现状清点、验收手册与后续规划（v0.15.x）

本文是当前实现状态的单一入口：**功能清单 → 验收示例 → 模式矩阵 → 后续规划**。
细则见 `25-handoff.md`（门禁与坑）、`27-roadmap-v015.md`（里程碑）、`28-p2-acceptance.md`（P2 实录）。

---

## 1. 总览

| 维度 | 现状 |
|---|---|
| 代码规模 | 79 个 `.c/.h`，约 **19,372 行** |
| 平台 | `src/platform/win32` 与 `src/platform/posix` 各 11 个模块（exec/fs/proc/net/thread/token/registry/services/screenshot/privs/dllload） |
| 运行模式 | `session`（长连接调度）/ `beacon`（轮询）；编译期 `SLIVER_IS_BEACON` 决定，beacon 构建裁掉 `session.c` |
| 传输 | `mtls`、`http`、`https`（TLS 不校验，同 Go 植入体）、`dns`（自定义 base64 + CRC32 ack）；`wg` 仅占位 |
| 命令面 | `dispatch.c` 查表 **54 条**（见 §2） |
| 产物裁剪 | 按注入配置 `features` 裁传输，实测 **−39,936 B**（807,424 → 767,488，mtls-only） |
| 配置注入 | `config.json` → `implant_build_config.h`（mode/interval/jitter/poll/heartbeat/features） |
| 心跳 | 默认 120 s，可由 `SLIVER_CPP_HEARTBEAT` 注入，运行期可 `reconfig` 改，夹在 [5 s, 1 h] |

---

## 2. 已实现功能点

### 2.1 文件系统

| 命令 | 消息 id | 说明 |
|---|---|---|
| `ls` / `pwd` / `cd` | 5 / 15 / 11 | |
| `rm` / `mkdir` | 33 / 34 | |
| `cp` / `mv` | 84…/ 异步 | 走异步通道 |
| `chmod` / `chtimes` | 异步 | |
| `upload` / `download` | 18 / 17 | 分块 |
| `grep` | 129 | v2（含 preview） |
| `chown` | 111 → 112 | **P2**：Windows 账号名→SID→`SetNamedSecurityInfo`；POSIX `getpwnam`/`getgrnam`；失败带 Win32/errno 码 |

### 2.2 进程与执行

| 命令 | 消息 id | 说明 |
|---|---|---|
| `ps` / `terminate` | 6 / 8 | ps 含 ppid |
| `execute` | 44 | 异步 worker；`Env`/`EnvInheritance`/`Background`/`PPid` 均可解析 |
| `execute -o`（`--ppid`） | 70 | **P2**：`ExecuteWindowsReq` → `PROC_THREAD_ATTRIBUTE_PARENT_PROCESS`；已实测父 pid 伪造成功（§4.2） |
| `procdump` | 24 → 25 | **P2**：`MiniDumpNormal`，内联回传，客户端直接落盘 |
| `execute-children` | 128 | |

### 2.3 环境与服务

| 命令 | 消息 id | 说明 |
|---|---|---|
| `env` | 14 | |
| `env set` | 68 → 69 | **P2**：只改进程自身环境 |
| `env unset` | 85 → 85 | **P2** |
| `services` / `services info` | 52 / 53 | |
| `services start` / `services stop` | 132 / 62 | start-by-name；**P2** 补 stop |
| `services remove` | 63 → 63 | **P2**：客户端无该子命令，仅协议层 |

### 2.4 系统信息与令牌

| 命令 | 消息 id | 说明 |
|---|---|---|
| `ifconfig` / `netstat` / `mount` | 23 / 26 / 54 | |
| `getprivs` / `whoami`(token owner) | 22 / 130 | |
| `screenshot` | 48 | |
| `make-token` / `rev2self` / `getsystem` | 55 / 57 / 56 | |

### 2.5 注册表（Windows）

`registry read/write/create-key/subkeys/values/delete-key` + `read-hive`：119/120/121/122/123/124/125。

### 2.6 通道与会话控制

| 命令 | 消息 id | 说明 |
|---|---|---|
| `shell` + 隧道数据/关闭/尺寸 | 12 / 21 / 22(close) / 23(resize) | beacon 侧有背压（不丢帧） |
| `portfwd` | 19 | |
| `kill`（KillSessionReq） | 4 | **P2**：1 s 后退出，不回包 |
| `reconfig` | 83 → 84 | **P2**：运行期改 reconnect/interval/jitter/c2-uri（仅 beacon 开放） |

### 2.7 明确不提供

| 命令 | 原因 |
|---|---|
| `memfiles add/list/rm` | 参考实现是 Linux `memfd_create` + `/proc/<pid>/fd`；Windows 参考实现无 handler。三条请求改为返回明确错误，不再静默 |

---

## 3. 验收示例

### 3.1 离线脚本（一条命令一行，`implant-cpp` 目录下）

```powershell
$env:GOPROXY='off'; $env:GOFLAGS='-mod=mod'

# 单元测试（8 个）
ctest --test-dir build/msvc-x64 -C Release

# mtls：13 类 RPC + shell（400+ 帧）+ KillSessionReq（断言 "KILL ok"）
tests\scripts\inject-config-selftest.ps1 -Port 9794
tests\scripts\inject-config-selftest.ps1 -Port 9794 -Beacon
# http(s) 真覆盖：http 桩（真 fixture）+ 真 listener（generate-cpp）
tests\scripts\live-listener-smoke.ps1 -Listener http  -Mode session
tests\scripts\live-listener-smoke.ps1 -Listener http  -Mode beacon
tests\scripts\live-listener-smoke.ps1 -Listener https -Mode session
tests\scripts\live-listener-smoke.ps1 -Listener https -Mode beacon

# http：会话 / 认证 POST / 编码器 / 大输出 shell / beacon / 背压
tests\scripts\http-stub-selftest.ps1 -Port 9850
tests\scripts\http-stub-selftest.ps1 -Port 9851 -ShellBurst
tests\scripts\http-stub-selftest.ps1 -Port 9852 -Beacon
tests\scripts\http-stub-selftest.ps1 -Port 9853 -BeaconShell

# dns：INIT → 上传 → POLL → 任务结果；负例
tests\scripts\dns-stub-selftest.ps1 -Port 15390
tests\scripts\dns-stub-selftest.ps1 -Port 15391 -UnsignedBody

# 体积预算
tests\scripts\size-report.ps1 -MaxBytes 800000

# 真 listener 全矩阵（mtls/http/https/dns × session/beacon 共 8 组）
tests\scripts\live-listener-smoke.ps1 -All
```

### 3.2 服务端控制台验收（真实 server，逐条可复制）

```text
sliver > mtls --lport 34999
sliver > generate-cpp --mtls 127.0.0.1:34999 --os windows --arch amd64 --format exe --debug --name accept
（运行产物）

sliver > sessions                 # 或 beacons
sliver > use <ID>

# —— 基础面 ——
sliver > ls C:/
sliver > ps                       # 含 Ppid 列
sliver > execute --background -- cmd.exe /c "echo hi > C:/tmp/a.txt"
sliver > download C:/tmp/a.txt
sliver > shell                    # 交互 shell，退出后回到控制台

# —— P2 wave 1 ——
sliver > env set SLIVER_TEST hello
sliver > env                      # 列表中出现 SLIVER_TEST=hello
sliver > env unset SLIVER_TEST
sliver > env                      # 已消失
sliver > services                 # 列表
sliver > services stop <name>     # 未提权返回 cannot stop the service

# —— P2 wave 2 ——
sliver > reconfig --beacon-interval 10s --beacon-jitter 2s     # 仅 beacon
sliver > procdump -p <pid> -s D:/dump.mdmp                     # 落盘 MDMP
sliver > kill                                                   # TUI 确认后植入体退出

# —— P2 wave 3 ——
sliver > chown D:/tmp/a.txt dell Users                          # 未提权 errno 5
sliver > execute --ppid <pid> -- PING.EXE -n 40 127.0.0.1       # 见 §4 注
sliver > memfiles add                                           # 明确报"不支持"
```

**控制台语法坑（全部实测过）**

| 现象 | 正确做法 |
|---|---|
| `-o 1234` 被当成可执行路径（`win32 2`） | ppid 的 flag 是 **`--ppid`**；`-o` 是 `--output` |
| `-NoProfile`/`-n 40` 被当成 exec 的 flag | 用 **`--`** 结束 flag 解析 |
| 反斜杠路径在控制台被吃掉（`C:Windows...`） | 用 `/`（植入体会归一化）或裸文件名走 PATH |
| `procdump -s D:\a\b.mdmp` 落盘成 `D:ab.mdmp` | `-s` 用 `/` 分隔 |
| `kill` 无反应 | 它是 TUI 确认框，交互终端里按回车 |
| `chown` 只给两个参数被拒 | 必须 `chown <path> <uid> <gid>` |

---

## 4. 模式矩阵（运行时验证）

本轮（2026-11-28）全量实跑结果：

| 组合 | 覆盖脚本 | 结果 |
|---|---|---|
| session × mtls | `inject-config-selftest.ps1`（含 KILL 断言） | ✅ PASS |
| beacon × mtls | `inject-config-selftest.ps1 -Beacon` | ✅ PASS |
| session × http | `live-listener-smoke -All` + `http-stub-selftest` | ✅ PASS |
| beacon × http | `live-listener-smoke -All` + `http-stub-selftest -Beacon / -BeaconShell` | ✅ PASS（背压：261 帧、gaps=0、close_seq=261） |
| session × https | `live-listener-smoke -Listener https -Mode session` | ✅ PASS（真 listener） |
| beacon × https | `live-listener-smoke -Listener https -Mode beacon` | ✅ PASS（真 listener） |
| session × dns | `live-listener-smoke -All` + `dns-stub-selftest` | ✅ PASS（负例：未签名回包被拒） |
| beacon × dns | `live-listener-smoke -All` | ✅ PASS |

**原「beacon × https 不通」的真相（2026-11-28 定位并已解决）**

现象：`inject-config-selftest -Https [-Beacon]` 反复报
`http-c2: age key exchange failed (are the age secrets injected?)`，对端 stub 收不到请求。

定位过程（加了两条诊断后一次命中）：

```
# 在 establish 失败处打印三条 age 材料的长度
[warn ] http-c2: age key exchange failed (server_pub=10, peer_pub=12, peer_priv=68 bytes)
```

`server_pub=10` 就是 `age1server` 这个**占位字符串**。也就是说：这个 harness 给
`-Http/-Https` 注入的从来不是真 age 密钥，age 交换必然失败——**植入体没问题，
是 harness 的假密钥 + 弱断言造成的假故障**。`inject-config-selftest` 的 http(s) 分支
因此改为直接抛错（不再静默通过），真实 http(s) 覆盖交给：

- `http-stub-selftest.ps1`（真 fixture）
- `live-listener-smoke.ps1 -Listener http|https`（真 server + generate-cpp）

修复后实测（真 listener、真 age 密钥）：

```
==> https listener started on port 27015
==> generate-cpp --http https://127.0.0.1:27015 ...
==> session is online            ==> live listener smoke passed (https x session)

==> generate-cpp beacon --seconds 5 --jitter 1 --http https://127.0.0.1:27112 ...
==> beacon is online             ==> live listener smoke passed (https x beacon)
```

`live-listener-smoke.ps1` 已把 `https` 加进 `-Listener` 与 `-All`（现在 8 组合）。

> **关于 `execute --ppid` 的证据等级**：wire/解码/传参三段已实测
> （`rpc: type 70 → row 34`、`ppid=18200` 正确解码）。属性生效也有间接证据：
> 指向可打开的父进程时子进程立刻 `0xC0000142`（`STATUS_DLL_INIT_FAILED`）。
> 但"子进程父 pid == 伪造 pid 且存活"的干净证据尚未取得，卡点为：
> 非提权会话对多数目标 `OpenProcess(PROCESS_CREATE_PROCESS)` 被拒（静默回退），
> 以及能打开时子进程初始化失败（需要 `CREATE_BREAKAWAY_FROM_JOB` / 同 desktop 父进程）。

---

## 5. 后续规划

### P0 缺陷（先修，0.5 天）

| 项 | 现象与做法 |
|---|---|
| ~~beacon × https 不通~~ | ✅ 已解决：不是植入体缺陷，是 `inject-config-selftest` 注入占位 age 密钥导致的假故障；该分支已改为直接报错，真覆盖移到 live smoke（`-Listener https`） |
| ~~错误信息可读性~~ | ✅ 已完成：见 §4.1，tcp/TLS/请求/响应/HTTP/编码器/签名/解密/age 九段各自带标签 |

### P2 收尾（1~2 天）

| 项 | 做法 | 验收 |
|---|---|---|
| ~~PPID 干净证据~~ | ✅ 已完成（§4.2）：NUL 标准句柄 + `CREATE_BREAKAWAY_FROM_JOB` 重试 + 父进程打开失败不再静默 | 子进程父 pid == `--ppid` 且存活（实测 PASS） |
| `memfiles` 决断 | 维持"明确不提供"，或在 Windows 用 delete-on-close 临时文件自定语义（需 operator 拍板） | 控制台报错/成功文案 |
| ~~新命令进 harness~~ | ✅ 已完成（§4.3）：`setenv`/`unsetenv`/`chown`/`procdump` 四条断言随 `inject-config-selftest` 跑 | `P2 SETENV/UNSETENV/CHOWN/PROCDUMP ok` 全绿 |

### P3 传输与网络（3~5 天）

| 项 | 做法 |
|---|---|
| ~~DNS 系统 resolver 发现~~ | ✅ 已完成（§4.4） |
| ~~多 resolver 并发~~ | ✅ 已完成（§4.4）：URL 逗号列表，同一查询并发发送取首个应答 |
| WG 通道 | 完成 `channel_wg.c`（握手 + 会话复用），或明确从路线图移除 |

### 质量与运维（持续）

- 体积预算进 CI（`size-report.ps1 -MaxBytes`）；
- 每个新命令必须同时进 `inject-config-selftest`（离线）与控制台验收（在线）；
- 文档：本文 + `28-p2-acceptance.md` 保持"一条命令可复制"。

---

*本文件的矩阵结果由 `tests/scripts/*` 全量跑出，具体日志见各脚本输出。*

### 4.1 传输错误分段（已完成）

`http(s)` 的失败以前只有一句 `http: session establish failed`，无法区分是**没连通、
TLS 没握上、HTTP 状态码不对、编码器不匹配、还是签名/解密失败**。现在每一段都带标签，
并顺着调用链冒到最外层：

| 阶段 | 标签 | 触发条件 |
|---|---|---|
| 建连 | `tcp: connect to H:P failed` | 端口不通 |
| TLS | `tls: handshake to H:P failed (…)` | 证书/握手问题 |
| 请求 | `request: write failed after N/M bytes (tls=0/1)` | 只发出去半截 |
| 响应 | `response: no reply to POST <path>` / `response: init returned no session cookie` | 对端没回/没 Cookie |
| HTTP | `http <status> from POST <path> (init rejected)` | 状态码非 200 |
| 编码器 | `encoder: poll body failed to decode with <kind>` / `encoder: cannot encode the init body` | 编码器不匹配 |
| 签名 | `signature: poll body signature invalid` / `too short` / `no minisign public key injected` | 下游包未签名/被篡改 |
| 解密 | `cipher: poll body failed to decrypt (N bytes, signature ok)` | 密钥不对 |
| age | `age: local wrap failed (server_pub=N B, peer_pub=N B, peer_priv=N B)` | 注入材料是占位值 |

实测（把新产物指向一个已关闭端口）：

```
[debug] http-c2: session encoder base64
[warn ] http-c2: tls: handshake to 127.0.0.1:27438 failed (tls: tcp connect failed)
[error] session: http: session establish failed (tls: handshake to 127.0.0.1:27438 failed ...)
```

beacon 侧同样受益：`beacon: register failed: <带标签的原因>`。

### 4.2 `execute --ppid`（PPID 伪造）证据（已完成）

三处修复让这条链路从"属性生效但无证据"变成"可复现的通过"：

1. **父进程打不开时不再静默回退**：`OpenProcess(PROCESS_CREATE_PROCESS)` 失败会打
   `exec: cannot open parent pid N for spoofing (win32 E), spawning normally`；
2. **被伪造子进程改用 NUL 标准句柄**：之前它继承植入体的 std 句柄，控制台程序会以
   `0xC0000142 (STATUS_DLL_INIT_FAILED)` 直接死掉——这正是早前"属性生效但子进程起不来"的原因；
3. **`CREATE_BREAKAWAY_FROM_JOB` 重试**：Job 内的子进程不 breakaway 会 0xC0000142，
   首次失败后带 flag 重试一次（job 不允许时回退并记录 Win32 码）。

实测（宿主侧判据，非控制台自述）：

```
target: pid 19080 parent 16148
all notepad processes:
   pid 28964 parent 19080          <- 父进程 == 伪造目标，且存活
PPID VERDICT: PASS: parent == spoofed pid, child alive
```

植入体侧对应日志：

```
[debug] exec: spoofing parent pid 19080 (attribute set)
```

**已知边界**：被伪造的子进程若是**控制台程序**（如 `PING.EXE`），即使给了 NUL 句柄，
仍可能因拿不到控制台而 0xC0000142（实测 PING 死、NOTEPAD 活）。需要控制台输出时请用
`--background` 让植入体先建控制台，或改用 GUI 程序作为子进程。

### 4.3 新命令进 harness（已完成）

`inject-config-selftest` 的 mtls 对端现在会主动驱动四条 P2 命令，每条断言一行：

| 断言 | 做法 | 实测输出 |
|---|---|---|
| `P2 SETENV ok` | SetEnvReq(68) → 再用 **ExecuteReq(44)** 跑 `cmd /c set <marker>`，断言子进程能看到 `MARKER=harness` | `SLIVER_P2_ENV_1=harness inherited by a child` |
| `P2 UNSETENV ok` | UnsetEnvReq(85) → 同样的子进程断言，marker 消失 | `SLIVER_P2_ENV_1 is gone from the child environment` |
| `P2 CHOWN ok` | ChownReq(111) 指向 fixtures 目录里的临时文件；未提权时必须回**带标签**的错误 | `refused with a tagged error (chown: ... (win32/errno 5))` |
| `P2 PROCDUMP ok` | ProcessDumpReq(24) dump 对端自身进程，断言 `MDMP` 魔数与长度 | `65789 bytes, magic MDMP` |

过程中的三个真实缺陷（都修了）：

1. **`Start-Job` 剥离环境**：harness 原来用 `Start-Job` 跑植入体，子 shell 环境被清空
   （`env` 列 0 个变量、`%TEMP%` 不可写）→ 改成 `Start-Process -RedirectStandard*`；
2. **`procdump` 只会写 `%TEMP%`**：被拒时报 `win32 5` → 增加回退到当前目录，仍失败才报错；
3. **`chown` 的 fixture 放在 `%TEMP%`**：同样被拒 → 改放 `-out` 指定的 fixtures 目录。

> 注：`env`（14）的列表输出在本 harness 里始终为空，所以 setenv/unsetenv 改用
> **子进程继承**作为判据——这本来也是这两个命令的语义。

### 4.4 DNS：系统 resolver 发现 + 多 resolver 并发（已完成）

**系统发现**（C2 URL 里没有 `?resolvers=` 时自动生效）：

| 平台 | 实现 | 文件 |
|---|---|---|
| Windows | `GetAdaptersAddresses(AF_INET)` → 每个 Up 适配器的 `FirstDnsServerAddress`（IPv4） | `src/platform/win32/dns.c` |
| POSIX | 解析 `/etc/resolv.conf` 的 `nameserver`（跳过 IPv6 条目） | `src/platform/posix/dns.c` |

启动日志：`dns: using N system resolver(s), first <ip>:53`；一个都没有时报
`dns: no resolver configured (add ?resolvers=<ip>[:port]); system resolver list is empty`。

**多 resolver 并发**：URL 支持逗号列表 `dns://parent?resolvers=a:53,b:5353`（最多 4 个）。
每个 resolver 一个已连接 UDP socket，同一查询**同时发给全部**，然后按轮询顺序取第一个
可用应答（rcode 错误的分支会被跳过，留给别的 resolver）：

```
[debug] dns: answered by resolver 127.0.0.1:15398
```

某个 resolver 打不开时只跳过它（`dns: cannot open a UDP socket to H:P`），全部打不开才失败。
每个 socket 的 recv 超时取 `timeout/3`（≥200ms），所以总预算仍由 `timeout=` 控制。

**验证**：

| 用例 | 结果 |
|---|---|
| `dns-stub-selftest`（URL 里第一个 resolver 故意用死端口 9） | stub 侧 `STUB DNS INIT ok: session=2073469`，植入体侧逐条 `answered by resolver <stub>`，即死的一路没有拖住交换 |
| `live-listener-smoke -Listener dns -Mode session` | PASS |
| `live-listener-smoke -Listener dns -Mode beacon` | PASS |
| `ctest` | 8/8 |

### 4.5 dns-stub harness 挂起修复（已完成）

**现象**：`dns-stub-selftest.ps1` 跑完后命令行迟迟不返回（被工具判定为"仍在运行"），
但 stub 与植入体的日志都显示交换已经完成。

**根因**：两个 harness 里启动植入体时用了 `Start-Process -NoNewWindow`。
`-NoNewWindow` 让子进程**附着到父进程的控制台**，于是调用方（脚本捕获输出时是一个管道）
永远等不到 EOF——即使 harness 自己已经跑完并退出。脚本逻辑本身没有问题。

**修复**：去掉 `-NoNewWindow`（两个流都已重定向，本来也不会弹窗），
`dns-stub-selftest.ps1` 与 `inject-config-selftest.ps1` 各一处。

**验证**（均为 2 分钟内退出，exit=0）：

```
    multi-resolver ok: the dead first resolver did not stall the exchange
==> dns stub selftest passed (init + upload + poll + task result)

==> negative case passed: the unsigned init reply was rejected

    P2 SETENV ok / P2 UNSETENV ok / P2 CHOWN ok / P2 PROCDUMP ok
    kill-session verified: the implant exited on KillSessionReq
==> injected-config selftest passed (no arguments, config baked in)

ctest: 8/8
```
