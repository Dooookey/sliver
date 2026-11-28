# 交接文档（v0.15.0）— 新会话从这里开始

本文是给"接替工作"的新会话准备的**唯一入口**。读完本文 + `23-http-c2-protocol.md` 即可动手，
不需要重新翻 Go 源码。**排期与差距分析看 `27-roadmap-v015.md`**（本文只讲"是什么/怎么做"，
27 讲"下一步做什么/为什么这个顺序"）。

---

## 1. 仓库与分支

| 角色 | 路径 | 分支 | v0.15.0 指向 |
|---|---|---|---|
| 服务端（Go，含 generate-cpp） | `D:\GOPATH\src\C2\sliver` | `feat/beacon` | 见 §8 |
| C/C++ 植入体（子模块） | `D:\GOPATH\src\C2\sliver\implant-cpp` | `feat/beacon` | `8ca9c93` |

**铁律**：任何 implant-cpp 的提交，都必须在 sliver 里 `git add implant-cpp` 再提交一次（更新子模块指针）。
历史上两次"改了没生效"都是漏了这一步。

---

## 2. 实测可用矩阵（v0.14.0）

| 组合 | 上线 | 请求/响应命令 | 交互 shell | 大响应 |
|---|---|---|---|---|
| session × mtls | ✅ | ✅ | ✅ | ✅ |
| beacon × mtls | ✅ | ✅ | ⛔（能力位拒绝） | ✅ |
| beacon × http(s) | ✅ | ✅ | ⛔ | ✅ |
| session × http | ✅ | ✅ | ✅（逐帧 POST，延迟较高） | ✅（66KB 实测） |

生成命令：
```powershell
generate-cpp --mtls 127.0.0.1:8888 --os windows --arch amd64 --format exe --debug
generate-cpp beacon --mtls 127.0.0.1:8888 --os windows --arch amd64 --format exe --debug --seconds 10 --jitter 3
generate-cpp --http http://127.0.0.1:80 --os windows --arch amd64 --format exe --debug
generate-cpp beacon --http http://127.0.0.1:80 --os windows --arch amd64 --format exe --debug --seconds 10 --jitter 3
```
> listener 是明文时必须写 `http://`；写成 `https://` 会得到 `tls: handshake failed rc=-0x7200`。

---

## 3. 代码地图（改哪找哪）

```
src/entry/main.c          CLI/自检/GUI 入口；--selftest-all
src/modes/implant.c       config 装配(sliver_session_config_build) + is_beacon 分派
src/modes/session.c       长连接调度（register→accept 循环→teardown）+ 能力位
src/modes/beacon.c        短连接调度（register→checkin→pending 队列→jitter）
src/modes/shell.c         隧道子进程（20/21/22/23/135）
src/modes/portfwd.c       TCP 中继（80/81）
src/rpc/dispatch.c        请求→响应表；-2 = 异步；能力位实现
src/proto/proto.c         核心编解码 + beacon 编解码
src/proto/domain_enc.c    文件/进程/网络/权限/服务/注册表 编码器
src/wire/frame.c          签名帧（74B minisign + u32 len + payload）
src/wire/yamux.c          多路复用（仅 STREAM）
include/sliver/channel.h  信道接口（STREAM/POLL、send/recv/poll/close、dial）
src/transport/channel.c   按 scheme 分派：mtls→channel_mtls，http(s)→channel_http，dns/wg→接缝
src/transport/channel_dns.c  POLL 接缝（未实现，明确报错；计划见 26 文档）
src/transport/channel_wg.c   STREAM 接缝（同上）
src/transport/channel_mtls.c  TLS+MUX/1+yamux+frame（原 session.c 的管道）
src/transport/channel_http.c  POLL 通道（vtable 已指向 http_session）
src/transport/http_session.c  真实 listener 会话：age 交换+cookie+cipher+encoder+长轮询
src/transport/tls_client.c     TLS（mTLS 与 plain/insecure 两用）
src/crypto/gzip.c         gzip（stored 压缩 + 完整 DEFLATE inflate）
src/crypto/cipher.c       CipherContext 帧：nonce12‖AEAD(gzip)
src/crypto/age.c          age v1（stanza 已按 epk‖rp 修正）
src/crypto/age_keyex.c    AgeKeyExToServer + peer 公钥派生
src/crypto/encoders.c     nop/hex/base64/base32/gzip（Sliver 自定义字母表）
src/crypto/minisign.c     签名/验签
src/core/config.c         注入配置访问器（含 http profile、encoder id）
cmake/SliverConfigGen.cmake  JSON→宏 + implant_secrets.c + implant_http_c2.c
```

**分层约束**：`entry → modes → rpc → proto/wire → transport → crypto`，`core/platform` 横切。
`modes/` 内禁止出现 `sliver_yamux_*` / `sliver_tls_*`。

---

## 4. 回归门禁（每次改动都要跑）

```powershell
cd D:\GOPATH\src\C2\sliver\implant-cpp
# 1) 单元/对拍测试（与 Go 逐字节对拍）
ctest --test-dir build/msvc-x64 -C Release            # 期望 7/7

# 2) HTTP 全链路（离线桩：握手→注册→任务→结果）
tests\scripts\http-stub-selftest.ps1 -Port 9796       # 期望 "http stub selftest passed"

# 3) mtls 全量（13 类 RPC + shell 400+ 帧 + 3 轮重连）
tests\scripts\inject-config-selftest.ps1 -Port 9794
tests\scripts\inject-config-selftest.ps1 -Port 9794 -Beacon

# 4) HTTP 编码器矩阵（AUTO/nop/base64/hex/base32/gzip，各跑一遍桩）
tests\scripts\http-encoder-selftest.ps1

# 5) HTTP 下行验签（未签名体必须被拒 → 签名体必须通）
tests\scripts\http-signature-selftest.ps1

# 6) HTTP 批式 flush（shell 突发帧，断言多帧一批 + keep-alive）
tests\scripts\http-stub-selftest.ps1 -Port 9797 -ShellBurst

# 7) beacon×http（register → check-in → task → result）
tests\scripts\http-stub-selftest.ps1 -Port 9798 -Beacon

# 7b) beacon 缓冲式 shell（背压：帧数超队列深度、sequence 无空洞、能收到 TunnelClose）
tests\scripts\http-stub-selftest.ps1 -Port 9799 -BeaconShell

# 7c) DNS 通道离线全链（INIT → 上传 → POLL → 任务结果）
tests\scripts\dns-stub-selftest.ps1 -Port 15353
tests\scripts\dns-stub-selftest.ps1 -Port 15354 -UnsignedBody   # 负例：不签名必须被拒

# 7d) 体积预算 / 裁剪实测（省 ~39KB）
tests\scripts\size-report.ps1 -MaxBytes 800000

# 7e) 心跳可配置（F3）
tests\scripts\inject-config-selftest.ps1 -Port 9794 -HeartbeatSeconds 10
tests\scripts\http-stub-selftest.ps1 -Port 9850 -HeartbeatSeconds 5

# 8) **真实 listener**（需要 sliver-server.exe；mtls/http/dns × session/beacon）
tests\scripts\live-listener-smoke.ps1 -All
tests\scripts\live-listener-smoke.ps1 -Listener dns -Mode session
```
> PowerShell 执行策略会拦脚本：用
> `powershell -NoProfile -ExecutionPolicy Bypass -File <脚本> -Port N`（本机没有 `pwsh`）。
> 首次跑桩需要 `filippo.io/age` 在模块缓存里，离线（`GOPROXY=off`）失败时先用默认 proxy 构建一次。
Go 工具离线构建（依赖已在 GOMODCACHE）：
```powershell
$env:GOPROXY='off'; $env:GOFLAGS='-mod=mod'
```

---

## 5. 已知坑（踩过的，别再踩）

| 坑 | 现象 | 处置 |
|---|---|---|
| 增量构建链接旧 `sliver_core.lib` | 产物 385KB、无 `MUX/1`、不上线 | 改源文件列表后删构建目录 |
| LTO 默认曾为 ON | 同上（现已默认 OFF） | 勿随意改回 |
| `crypto=OFF` + exe | 产物不连网 | 已改 configure 期 FATAL_ERROR |
| beacon 注册日志假成功 | `beacon: registered` 但没上线 | 已修（检查 send 返回值） |
| PowerShell `git commit -m "带引号"` | 参数被拆坏 | 用 `-F 消息文件` |
| HTTP 请求缺 nonce | 服务端 404 | `session_target()` 已自动加，勿删 |
| poll 响应带 74B 签名头 | 解密失败 | 已改为**强制验签**后解密（见下条） |
| 以为"上传也要带签名头" | 服务端 404 | **错**：上行必须裸 `nonce‖AEAD`，服务端 `Decrypt` 不剥 74B；签名只在**下行**，见 23-protocol §2 |
| 忘记剥 74B 再 `encoder.Encode` | 换 base64/hex 后解密失败 | 服务端是"先签名后编码"，故解码后才是 `[74B][cipher]`；桩已按此顺序实现 |
| PowerShell `$array -notmatch "x"` | 明明有日志却报 MISSING | 数组上是**过滤**语义，先用 `| Out-String` 拼成字符串 |
| 脚本被 ExecutionPolicy 拦 | `禁止运行脚本` | `powershell -NoProfile -ExecutionPolicy Bypass -File ...` |
| session over http 静默退出 | 无日志 | 已修（mTLS 前置检查仅对 mtls://） |

**真实 listener 路径的坑（live-listener-smoke.ps1 已全部处理，换环境重做时照抄）**

| 坑 | 现象 | 处置 |
|---|---|---|
| `SLIVER_SLIVERS_DIR` 不在 `SLIVER_ROOT_DIR` 之内 | 服务器日志 `invalid path ... is not a subdirectory of ...`，构建记录没入库 | 产物目录放 root 下；否则 listener 认不出植入体签名密钥，会话被立刻断开（`unknown implant signature key`，植入体侧只看到 connection closed） |
| 旧植入体进程没退 | cppbuild `collect artifact: ... being used by another process` | 每次运行用唯一 `--name`（脚本加随机后缀），开跑前清扫 `smoke-*` 进程 |
| 服务器持久化 listener | 复用 root 时 `mtls --lport N` 报 `port N is in use`（旧 listener 自动重启） | 每次运行删掉 `<root>/sliver.db*`（脚本默认），别整个删 root（要重建 240MB 工具链） |
| `beacon --seconds` 太小 | `beacon interval must be 5s or greater` | 用 `--seconds 5 --jitter 1` |
| 控制台输出不主动 flush | 等 banner 等 300s 也没动静 | 发一条 `version` 探活，有回显即就绪 |
| 受限 shell 下 MSBuild 写不了 `%TEMP%` | `cmake -S: exit status 1` + `MSB6003 ... Access is denied` | 起服务器前把 `TEMP`/`TMP` 指到工作区目录 |
| 会话 id 不是 UUID | 解析失败 | 是 8 位 hex（`eb2e3cab`），匹配 `Session <id> <name>` 或表格首列 |
| 输出回调跨 runspace 写字符串 | 内容凭空丢失（banner 像没打印） | 用 `ConcurrentQueue` + 主线程 drain，别在事件里 `+=` |

**beacon 缓冲式 shell 的坑（F1 已处理）**

| 坑 | 现象 | 处置 |
|---|---|---|
| 想给结果队列加背压 | beacon 主循环也 push 结果，一阻塞就把唯一 drain 线程锁死 | 结果 **非阻塞** push、只有 shell reader 走 `pending_push_blocking` |
| 编码队列时不上锁 | 生产者并发 push 导致编码读到撕裂的条目 | `pending_take()` 在锁内快照 |
| `cmd.exe /K` 收到 stdin 关闭不退出 | reader 永远等不到 EOF，发不出 `MsgTunnelClose` | 测试里发 `exit\r\n` 让子进程自己退出 |
| 以为一帧 16KB | 实测子进程管道小读 → 每帧只有 ~113 字节，200KB 输出就是 ~1800 帧 | 算 beacon 需几次 check-in 时按 ~113 字节估；后续可在 reader 侧合并相邻读 |

---

## 6. 剩余工作（按优先级，含落点）

> **进度（2026-11-26）**：A ✅、B ✅（方向已纠正为下行验签）。C/D/E/F 未动。

### A. ✅ 已完成 — 3.2 编码器实测
- `src/transport/http_session.c`：`SLIVER_HTTP_SESSION_ENCODER` 改为构建期可钉（`-1` = 运行期选），
  运行期顺序 base64 → hex → base32 → nop（按 `config.encoders` 里实际有的 id）；
  `cmake/SliverOptions.cmake` 新增 `SLIVER_HTTP_ENCODER=AUTO|NOP|BASE64|HEX|BASE32|GZIP`，
  CMake 侧翻译成 `SLIVER_HTTP_SESSION_ENCODER=<ordinal>`（ordinal 见 `include/sliver/crypto.h`）。
- 回归网：`tests/scripts/http-encoder-selftest.ps1` 把 6 种配置各跑一遍桩；
  `http-stub-selftest.ps1 -Encoder <NAME>` 跑单个。桩会打印 `STUB ENCODER <name>`，
  harness 断言这个值——否则"静默回落 nop"也会假通过。
- 实测：AUTO/nop/base64/hex/base32/gzip 六种全绿。

### B. ✅ 已完成 — 3.4 签名头（**方向与原始描述相反**）
- 原描述"上传侧加 74B 签名头"是错的：服务端 `CipherContext.Decrypt` 不从第 0 字节之外找 nonce，
  上行带签名会 404（见 23-protocol §2）。
- 真正缺的是**下行验签**：`sliver_http_session_recv()` 原先"跳过 74B 就当没事"，
  等于接受任何未签名体。现在按 Go implant 的 `CipherContext.Decrypt` 实现：
  长度不足 74+12+16 → 拒；`sliver_minisign_raw_verify()` 失败 → 拒；通过才解密。
- 桩补真实签名：`tests/gzipfix/signer.go` 从 age identity 派生 ed25519（与 mtls-testserver 同法），
  按服务端顺序输出 `encoder.Encode([74B sig][nonce‖AEAD])`，并写 `stub-signer.pub` 供配置注入。
  `STUB_SIGN=0` 时发全零头，用于负向回归。
- 回归网：`tests/scripts/http-signature-selftest.ps1`（未签名必须被拒 → 签名必须通）。

### A0. 原始待办（保留原文，供对照）
1. `src/transport/http_session.c` 顶部 `#define SLIVER_HTTP_SESSION_ENCODER SLIVER_ENCODER_NOP`
   改为 `SLIVER_ENCODER_BASE64`；
2. 跑桩：`$env:STUB_ENC_MAP="101:base64"`（id 需与测试配置 `encoders.base64` 一致），
   执行 `http-stub-selftest.ps1`；
3. 依次换 `HEX`(104) / `BASE32`(103) / `GZIP`(106) 各跑一遍；
4. 全绿后把默认值改成运行时选择："优先 base64，缺失则 hex，最后 nop"。
> **风险**：编码不一致会 404；**收益**：摆脱 NoEncoder 恒等编码。

### B0. 原始待办（已作废，方向错误，勿照做）
- 原描述：请求体改 `[74B minisign][nonce‖AEAD]`，理由是"服务端 `CipherContext.Decrypt` 会剥 74 字节"。
- **实际**：服务端不剥（`server/cryptography/cryptography.go:216`），上行带签名 = 服务端解不出 nonce = 404；
  签名只在**下行**，且 implant 必须验。见本节 B（已完成）与 23-protocol §2。

### C. ✅ 已完成 — 隧道帧批量 flush（性能）
- 现状（改前）：session×http 下每帧隧道数据一次 POST，且每次 POST 都新建 TCP 连接
  （`Connection: close`），交互延迟明显；
- **约束（实测）**：一个 POST 只能装一个信封（服务端整条明文 `proto.Unmarshal` 成单 Envelope，
  `server/c2/http.go:697-703`），所以"多信封攒一个 POST"不成立；
- 实现（`http_session.c` + `http_session.h`）：三件事
  1. **keep-alive 连接池**：POST 一条、长轮询 GET 另一条（互不阻塞），自带
     响应解析（Content-Length / chunked / 204 无体 / 读到 EOF 才结束）；
  2. **微批流水线**：`send()` 把已编码的**完整 HTTP 请求**压进队列，达到 8 帧或攒满
     5 ms（`HTTP_SESSION_FLUSH_WINDOW_MS`）后**一次性 write 出去**，再顺序 drain 响应
     ——N 个 RTT 压成 1 个；`recv()` 前先 flush，`close()` 结束前尽力 flush；
  3. **beacon 不攒批**（`sliver_config_is_beacon()`）：checkin 必须立刻上线，
     不能等窗口；
- 返回码语义也理顺了：`recv()` 0=有信封 / 1=空闲或丢弃坏体（链路仍活）/ -1=需重建，
  `channel_http.c` 映射成调度器的 -1（继续循环）/ 1（重连）；
- 实测（离线桩，`-ShellBurst`）：shell 一次命令产生 **1102 个 TunnelData 帧**，
  改前是 1102 次 TCP 连接 + 1102 个 RTT，改后是 **1 条 TCP 连接、每批 8 帧**；
- 回归网：`http-stub-selftest.ps1 -ShellBurst`（断言 `STUB BURST ok` 的 `peak_per_conn>=2`
  与植入体日志里的 `flushed N frames`，N>=2）；
- **不要动** `shell.c`（本次一行没碰）。

### D. ✅ 已完成 — 桩补 beacon 模式
- 桩实现 `BeaconRegister(93)` / `BeaconTasks(94)`：
  - register → 记 id，打 `STUB BEACON REGISTER ok: id=... interval=... jitter=...`；
  - 第一次「0 results」的 check-in → 排一个 `BeaconTasks{ID, Tasks=[Ls(id=7,type=5)], NextCheckin=1}`，
    打 `STUB BEACON TASK queued`；
  - 后续带结果的 check-in → 打 `STUB BEACON RESULT ok: results=N`；
- 门禁：`http-stub-selftest.ps1 -Beacon`（beacon×http 现在有离线回归了）；
- 注意：上行 check-in 的 field 2 是**结果**，不是任务（与 mtls-testserver 打印
  `BEACON CHECKIN ok: tasks=N` 的口径一致：那个 N 也是上行的结果数）。

### E. 部分完成 — 3.6 DNS / WG 通道
#### DNS ✅ 已完成（wire + 离线桩 + 真 listener 实测）
- 代码：
  - `include/sliver/dns_proto.h` + `src/proto/dns_proto.c`：dnspb.DNSMessage 编解码；
  - `src/transport/channel_dns.c`：POLL 通道全实现（UDP、TXT/A 查询、分包、init、
    poll→manifest→分片下载、74B 验签、CLEAR、URL 解析 `dns://<parent>?resolvers=ip[:port]`）；
  - `src/modes/implant.c`：scheme 校验放开 `dns://` / `wg://`，DNS 的 host 解析到 `?` 为止；
  - 平台层：`sliver_udp_open()`（win32/posix）。
- 协议要点（实测钉死）：
  - 查询名 = base32(DNSMessage) 分 ≤63 字符标签 + `.parent`（parent 规范成 `.parent.`）；
  - 子数据空间 = `254 - len(parent) - (1 + (254-len(parent))/64)`；
  - **TXT 应答体是 Sliver 自定义 base64**（`SLIVER_ENCODER_BASE64`），多条 character-string 拼接后解码；
  - A 应答只带 CRC32 ack；INIT 的非末尾分片只回空成功（客户端**不得**要求载荷）；
  - 会话 id = msgID 低 24 位（`msgCount<<24 | sessionID`）；POLL 用裸 sessionID；
  - 下行密文带 74B minisign 签名（与 HTTP 一致），必须验签再解密。
- 回归网：
  - `tests/gzipfix/dns_stub.go`（Go UDP DNS 桩，真 age keyex + CipherContext + 签名 + base32/base64）；
  - `tests/scripts/dns-stub-selftest.ps1`（正例：INIT→上传→POLL→任务结果；`-UnsignedBody` 负例）；
  - `live-listener-smoke.ps1 -Listener dns`（真实 server 的 `dns --domains smoke.test` listener，
    `dns × session` 与 `dns × beacon` 均实测通过）。
- **仍缺**：系统 resolver 自动发现（当前必须 `?resolvers=`）；多 resolver/worker 并发
  （现在是单 resolver 同步查询，功能等价但吞吐低）。

#### WG ⏸ 仅接缝
- `channel_wg.c` 仍明确报未实现；隧道内部可复用 `channel_mtls.c` 的 `MUX/1 + yamux + 签名帧`，
  缺的是 TCP key-exchange bootstrap + Noise_IK + L3 载体（见 `26-dns-wg-transport-plan.md` §3）。

### F. 部分完成 — 可选
#### F1. beacon 缓冲式 shell（背压）✅ 已完成
- 平台层新增 `sliver_cond_t`（win32 `CONDITION_VARIABLE` / posix `pthread_cond_t`）：
  `sliver_cond_create/destroy/wait/signal/broadcast`（`platform.h` + 两个 `thread.c`）。
- `beacon.c` 的结果队列改成双生产者模型：
  - **check-in 循环**（RPC 结果）用**非阻塞** push —— 它是唯一 drain 的线程，阻塞就是自锁；
  - **shell reader**（TunnelData 帧）用 `pending_push_blocking()`，队列满时挂起；
  - `pending_drop()` 之后 `cond_broadcast` 唤醒生产者；`pending_stop()` 释放挂起者。
- 顺手修掉一个真竞态：`beacon_checkin()` 原来不加锁直接读 `g_pending[]` 去编码，
  现在 `pending_take()` 在锁内做快照。
- 能力位拆分：`SLIVER_CAP_TUNNEL`（双工）之外新增 `SLIVER_CAP_SHELL_BUFFERED`，
  beacon 只给后者，所以 shell 放行、portfwd 仍然拒绝。
- 回归网：
  - `ctest` 第 8 项 `beacon_queue`（`implant --beacon-queue-selftest`）：
    容量上界、阻塞生产者停车、FIFO、stop 释放，全部确定性断言；
  - `http-stub-selftest.ps1 -BeaconShell`：桩驱动一条 beacon shell，输出 ~25KB →
    **261 帧（>64 队列深度，背压必然触发）、gaps=0、close_seq=261**，
    即"帧没丢、reader 跑到 EOF 并发出 TunnelClose"。
- 连带改动：`inject-config-selftest -Beacon` 原来用 `shell` 任务当"应被拒"的探针，
  现在 beacon 允许 buffered shell（会真的拉起子进程、把输出塞进后续 check-in），
  所以 `mtls-testserver` 改成用 `portfwd` 任务当"应被拒"探针（能力位在解码前就拒绝，
  不产生子进程），断言仍是 `tasks=2`。
- 已知取舍：子进程管道按小块读（实测 ~113 字节/帧），一帧一次结果投递，
  beacon 下每 64 帧一次 check-in。**后续优化**：reader 侧合并相邻读（会动 `shell.c`，
  属于 P1 之后的性能项）。
#### F1-旧设计方案（保留供对照）
- 现状（改前）：`beacon.c` 只注册 rpc sender，`g_send`（shell sender）为 NULL，所以
  `sliver_rpc_handle_shell()` 直接返回 "shell is not available in beacon mode"。
- 目标：beacon 下也能开 shell——输出进 pending 队列，随 check-in 批量上交。
- 做法（本会话已确认过的约束都在这）：
  1. `beacon.c` 加 `beacon_shell_send(type, data, len)`：把 `TunnelData` 包成 envelope
     （id=0）后 `pending_push`；**队列满时阻塞**而不是丢弃（丢一帧就永久打乱隧道
     sequence，见 `shell.c` 的 `sequence/read_sequence` 语义）；
  2. **platform.h 没有条件变量**（只有 mutex/thread/sleep）。两条路：
     (a) 加 `sliver_cond_t`（win32 `CONDITION_VARIABLE` + posix `pthread_cond_t`）——干净；
     (b) 生产者每 20 ms 重查队列 + 检查 stop 标志——零平台改动，但要多写一个停止路径。
     **建议 (a)**，因为 F1 之后 portfwd 也要同一套背压；
  3. 能力位拆开：`SLIVER_CAP_TUNNEL`（双工）之外加 `SLIVER_CAP_SHELL_BUFFERED`，
     `shell.c` 改成 `if (!TUNNEL && !SHELL_BUFFERED) refuse;`——否则 beacon 下
     portfwd 会跟着被放行，而 portfwd 没有缓冲实现；
  4. 退出路径：beacon 结束前必须 `sliver_shell_shutdown()`（terminate 子进程 + 唤醒等待者），
     否则 reader 线程会卡在背压等待里；
  5. **会破的现有断言**：`inject-config-selftest.ps1 -Beacon` 现在把 shell 任务当作
     "应被能力位拒绝"（`mtls-testserver` 打印 `shell` 任务 + `BEACON CHECKIN ok: tasks=2`）。
     改成放行后，shell 结果 + 若干 TunnelData 帧会进后续 check-in，`tasks=` 计数会变，
     必须同步改断言，并新增一个"背压不丢帧"的用例（子进程狂输出 → 检查 sequence 连续）。
#### F2. 产物裁剪 ✅ 已完成（按传输裁，不按调度器裁）
- **实测结论（先测后改）**：只裁调度器**没有收益** —— 静态库 + `/OPT:REF` 本来就会丢掉
  未引用的对象（beacon 构建反而 +512B，纯噪声）。
- 真正的大头是**通道**：按注入配置的 `features` 裁掉用不到的传输。
  - `CMakeLists.txt` 读 JSON 的 `features.{http,dns}`，从 `sliver_core` 源列表里移除
    `channel_http.c` + `http_session.c` / `dns_proto.c` + `channel_dns.c`；
  - `channel.c` 用 `SLIVER_FEATURE_HTTP` / `SLIVER_FEATURE_DNS` 包住分派分支；
  - 顺带把 `main.c` 的 `--mtls` 开发入口用 `!SLIVER_IS_BEACON` 包住（beacon 构建不链 session.c），
    并给 `implant` 目标补了生成头目录。
- **实测**（`tests/scripts/size-report.ps1`，`config/dev.json` = 仅 mtls）：
  `807,424 → 767,488` bytes，**省 39,936 字节（约 39 KB）**；session/beacon 两种模式体积相同。
- 用法：`tests\scripts\size-report.ps1 -MaxBytes 800000` 可当体积预算门禁用。
- 注意：`features` 必须和实际 C2 URL 一致，否则植入体会带着一个用不到的 URL 编译却在 dial 时报
  "unsupported transport"。
#### F3. 心跳间隔可配置 ✅ 已完成
- **前置已解决**：`clientpb.ImplantConfig` 没有心跳字段（加字段要重新生成 protobuf），
  所以把开关放在服务端环境变量：`SLIVER_CPP_HEARTBEAT=60s`（Go duration），
  `cppbuild.heartbeatFromEnv()` 写进 config.json 的 `heartbeat_interval_ns`。
- C 侧：`SliverConfigGen` 生成 `SLIVER_HEARTBEAT_INTERVAL_NS` → `sliver_config_heartbeat_interval_ns()`
  → `session.c::heartbeat_interval_ms()`（0 = 内置 120 s，**夹在 [5 s, 1 h]**）。
  `session.c` 启动时打 `session: heartbeat every <ms> ms`，便于断言。
- 回归：
  - `inject-config-selftest.ps1 -HeartbeatSeconds 10` 断言日志里的生效值（mtls 对端几秒就关，
    数 ping 不可靠，所以这里验"配置到位"）；
  - `http-stub-selftest.ps1 -Port N -HeartbeatSeconds 5` 断言**真实 ping ≥ 2 次**
    （桩保持会话 15 s，5 s 间隔能打出 2~3 个）。
- 后续（可选）：per-implant 的可视化开关需要给 `clientpb.ImplantConfig` 加字段（protobuf 变更）。

---

## 7. 关键设计约束（改动守则）

1. `modes/` 只经 `channel.h` 访问传输；
2. 禁止文件级 static 的 yamux/tls/transport/channel 实例；
3. beacon 不得复用 `session_tx_t` / `g_tx`；
4. 两模式的 sender 各自注册，不共享 static 适配器；
5. 新增命令：`proto.h` 加 id → `proto.c`/`domain_enc.c` 编解码 → `dispatch.c` 加表项；
   需要隧道的在 handler 顶部检查 `SLIVER_CAP_TUNNEL`；
6. 每次改动：ctest + 对应 harness；HTTP 相关再加真实 listener 实测。

---

## 8. 版本历史（里程碑）

| tag | implant-cpp | sliver | 含义 |
|---|---|---|---|
| v0.11.0 | `f79ce2e` | `de13a0a9` | 纯 session 基线（阶段一收口） |
| v0.12.0 | `98ef2db` | `836dda68` | session + beacon（mtls） |
| v0.13.0 | `5e6283f` | `7beb0d16` | + beacon×http(s)（**session×http 尚未修**） |
| v0.14.0 | `1c216f3` | `bf33a98b` | 四模式全绿 + 离线 HTTP 回归网 |
| **v0.15.0** | **`32e9ffa`** | **本条提交（tag 指向它）** | **A+B+C+D 完成 + E 接缝 + F 设计 + 真实 listener 四组合回归脚本化** |

> 完成度（2026-11-26 ~ 11-27）：
> A ✅ 编码器矩阵 6/6 / B ✅ 下行强制验签（方向已纠正）/ C ✅ keep-alive + 批式 flush /
> D ✅ beacon 桩 / E ⚠️ 仅接缝（wire 见 `26-dns-wg-transport-plan.md`）/
> F ⏸ 设计定稿未实现（`25-handoff §6 F`）。
> **门禁 9 道全绿**：ctest 7/7、http-stub(AUTO)、-Beacon、-ShellBurst、http-signature、
> http-encoder 矩阵、inject-config session + beacon、**live-listener-smoke -All（4/4）**。
> 排期看 `27-roadmap-v015.md`：下一步是 P1（DNS wire 优先、beacon 缓冲式 shell）。

