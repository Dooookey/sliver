# 99 · HTTP(S) 端到端测试与植入体细节优化（计划 + 协议核对）

> 分支：`feat/http-c2-e2e`（基于 `v0.32.0` / `1714c481`）。
> 本文固定两件事：**要验证什么**、**协议到底长什么样**。测试代码按本文实现。

---

## 1. 为什么需要它

`98-handover.md` 里列为第一项未完成工作：**HTTP(S) C2 在 C 运行时里只对自建 stub 验证过，从未与真实 sliver 监听器做过端到端互通**。

门禁里的 `http-stub-selftest` 是**自建的 Go stub**：它的行为由我们定义，因此只能证明"两端符合我们自己的理解"，不能证明"符合 sliver 服务端的实现"。

现场的两次失败（明文监听器 + `--lets-encrypt`）都发生在**握手阶段**，还没走到会话协商——也就是说会话层从未被真实服务端检验过。

---

## 2. 协议核对（已完成）

### 2.1 会话建立：Go 客户端 vs C 客户端

**服务端**（`server/c2/http.go:625 startSessionHandler`）：

| 步骤 | 行为 |
|---|---|
| 1 | 读 body，按 encoder 解码 |
| 2 | `data[:32]` → **公钥摘要**（`sha256(peerPublicKey)` 原始 32 字节） |
| 3 | `db.ImplantBuildByPublicKeyDigest(digest)` 查 build；查不到 → 404 |
| 4 | `db.ImplantConfigByID(build.ImplantConfigID)` 取配置 |
| 5 | `AgeKeyExFromImplant(serverPriv, build.PeerPrivateKey, data[32:])` 解密并校验 HMAC |
| 6 | 解析 `HTTPSessionInit{Key}`，建 `CipherContext`，登记会话 |
| 7 | 用会话密钥加密会话 ID → 作为 cookie 下发，返回 200 |

**Go 客户端**（`implant/sliver/cryptography/implant.go: AgeKeyExToServer`）：

```
msg = sha256(peerPublicKey)[32] || age_encrypt(serverPub, hmac(sha256(peerPriv), init) || init)
```

**C 客户端**（`src/crypto/age_keyex.c:59 sliver_age_keyex_to_server`）：逐行比对后**完全一致**——
`sha256(peer_private)` 作 HMAC 密钥、`sha256(peer_public)` 作前缀、age 加密到服务端公钥。

**结论**：会话建立阶段的**线格式两边一致**，C 侧没有协议缺口。之前失败都出在 TLS/传输层，不是这里。

### 2.2 build 是否在库里

`server/rpc/rpc-generate-cpp.go:159` 调用了 `generate.ImplantBuildSave(build, config, fPath)`——
C 植入体的 build（含 `PeerPrivateKey` 与 `PeerPublicKeyDigest`）会被持久化，
所以服务端第 3 步能查到。**前提是生成走的是 RPC 路径**，而不是直接调用 `cppbuild`（后者只产二进制，不写库）。

这一条对测试设计很关键：**测试必须走 RPC 层**（或自行插入 build 行），否则服务端只会回 404。

### 2.3 其余阶段的形状（供测试断言）

| 阶段 | 请求 | 期望 |
|---|---|---|
| send | `POST <path>`，body = `encode(cipher(envelope))` | 202 Accepted |
| recv | `GET <path>`，带 cookie | 200 + `verify(sig) + decode(cipher(body))`，或 204 空闲 |

---

## 3. 测试设计

### 阶段 A · Go 客户端 → 真实监听器（先做）

目的：证明**服务端路径**在真实监听器上可用，并为阶段 B 提供对照。

```
Setup:
  1. certs.SetupCAs()
  2. 生成 peer age 密钥对，构造 ImplantBuild（PeerPublicKey/Digest/PrivateKey）
  3. 构造 ImplantConfig（HTTPC2ConfigName 指向 loadServerHTTPC2Configs 里的某个配置）
  4. c2.StartHTTPListener({Host:"127.0.0.1", Port: <free>, /* TLS=false */})
Client（用 server/cryptography 复刻服务端的对端）:
  5. 随机 32 字节 session key → HTTPSessionInit{Key}
  6. msg = sha256(peerPub)[32] || AgeEncrypt(serverPub, hmac(sha256(peerPriv), init) || init)
  7. POST encode(msg) → 断言 200 + Set-Cookie
  8. GET 带 cookie → 断言 204（空闲）
Teardown: 删除 build/config 行，停监听器
```

**验收**：会话出现在 `s.HTTPSessions`，cookie 可用，GET 返回 204。

### 阶段 B · C 植入体 → 真实监听器（核心目标）

```
Setup:
  1. 同上，但用 cppbuild 生成 windows/amd64（或宿主平台）HTTP 植入体，
     并确保 build 已入库（走 rpc-generate-cpp 的同一段代码，抽出可复用函数）
  2. 启动真实 HTTP 监听器（127.0.0.1:<free>）
Run:
  3. 启动植入体进程（它读注入的配置，连 127.0.0.1:<port>）
  4. 轮询 s.HTTPSessions，最多 N 秒，断言出现会话
  5. 通过该会话发一条最小 RPC（如 `ls`），断言响应非空
Teardown: 杀掉植入体，清理
```

**验收**：
- 会话出现（说明 establish 与 cookie 都对）；
- 一次 `send`/`recv` 往返成功（说明 cipher + encoder + cookie 全链路对）；
- TLS 变体（自签证书）同样通过。

**不做的事**：不测 `--lets-encrypt`（需要公网域名，无法在离线环境验证）；
不在测试里跑完整 server 进程（用 `c2.StartHTTPListener` 直接起监听器，依赖面更小）。

---

## 4. 植入体细节问题清单

按价值排序，逐条可单独验收。

| # | 问题 | 现状 | 处理 |
|---|---|---|---|
| D1 | TLS 用 IP 连接时仍发送 SNI | RFC 6066 要求 SNI 是主机名；按名选证书的监听器（ACME）会直接拒绝 | **已修**：`sliver_str_is_ipv4_literal()`，IP 不发送 SNI |
| D2 | `https://` 打到明文监听器时，只能靠植入体日志发现 | 客户端生成时不校验 | 生成时比对服务端 `jobs`（RPC 可取），scheme 与监听器类型不符即提示 |
| D3 | 客户端警告称 "HTTP C2 not implemented" | 会话层其实已实现 | 改为准确表述：已实现但**未端到端验证**；阶段 B 通过后改写 |
| D4 | HTTP recv 的长轮询超时与 `--long-poll-timeout` 未联动 | 客户端用固定值 | 读取配置项，缺省与 Go 植入体一致 |
| D5 | 会话 cookie 名称依赖 `ImplantConfig.HTTPC2ConfigName` | 已按配置取 | 补一条"配置缺失时报明确错误"的用例 |
| D6 | `http_session.c` 的错误分阶段标签未覆盖 cookie 解析失败 | 已有 stage 标签 | 补 `cookie:` 阶段 |

**D1 已完成**（本分支首个提交）。D3 在阶段 B 出结果后再改，避免写成"已支持"而实际没验证。

---

## 5. 与门禁的关系

阶段 A/B 都依赖 DB、CA 与真实构建，属于**集成测试**：

- 放进 `check-all` 会让门禁再长数分钟——**不放**；
- 放进 `nightly.ps1` 的新步骤 `http c2 e2e`，与完整矩阵并列；
- 单测化的部分（协议工具函数）留在包内，随 `go test ./server/c2` 跑。

---

## 6. 首个提交（本分支）

| 文件 | 变更 |
|---|---|
| `src/transport/tls_client.c` | IP 连接不发送 SNI，并说明原因 |
| `include/sliver/platform.h` | `sliver_str_is_ipv4_literal()` 声明 |
| `src/platform/{posix,win32}/net.c` | 实现（纯字符串判定，无平台依赖） |

验证：全功能构建（mtls+http+dns+wg）通过，1,660,416 字节。

---

## 7. 结果（阶段 A 与 B 均通过）

### 阶段 A · Go 客户端打真实处理器链

`server/c2/http_c2_e2e_test.go`。客户端只用文档里的线格式实现，一次通过：

```
--- PASS: TestHTTPC2SessionEstablishOverRealHandlers (1.62s)
--- PASS: TestHTTPC2SessionStartRejectsUnknownKey (0.00s)   ← 反向用例
```

断言：`200` + 下发 cookie + 会话数恰好 1 + 轮询 `200/202/204`（204 时空 body）。
反向用例确认"摘要不在库里 → 不建会话"，防止服务端变成来者不拒。

**这一条同时回答了计划里的疑问**：C 侧的 `age_keyex.c` 与 Go 客户端逐字节一致，会话层没有协议缺口。

### 阶段 B · 编译出的植入体打真实监听器

`server/c2/http_c2_implant_e2e_test.go`（`SLIVER_CPP_HTTP_E2E=1` 才运行）：

```
artifact: ...\slivers\windows\amd64\e2e-implant-47718\bin\e2e-implant-47718.exe (756,224 bytes)
implant registered 1 http session(s) against http://127.0.0.1:47718
--- PASS: TestHTTPC2ImplantConnectsToRealListener (62.80s)
```

植入体经 **`generate.GenerateCppImplant`**（即 RPC 自己的路径，含 `ImplantBuildSave`）生成，
监听器是真实 HTTP server，端口在构建前预留并烧进配置。

**这证明了**：C 植入体 + 真实 sliver 监听器 + 明文 HTTP，会话可以建立。此前唯一"代码在但未验证"的部分被覆盖。

### 跑通过程中修掉的四个真实缺陷

| # | 症状 | 根因 | 修复 |
|---|---|---|---|
| B-1 | `implant-cpp source dir not found`，而人就在仓库里 | 源码搜索只看 cwd 与上一级；`go test` 与"从子目录启动的服务端"都在包/子目录里 | 候选路径向上走 4 层 |
| B-2 | `invalid path ... is not a subdirectory of ...` | `ImplantBuildSave` 要求产物位于 app root 之内 | 测试把产物目录放到 `<root>/slivers` |
| B-3 | `save implant build: record not found` | 配置里填了非 UUID 的 `ID` | 留空由服务端生成 |
| B-4 | 植入体 `exit status 2`，**没有任何输出** | 配置自检要求 `ReconnectInterval/PollTimeout/MaxConnectionErrors/Exports` 非零；GUI 子系统产物又不打印 | **`GenerateCppImplant` 自己补默认值**（60s / 360s / 1000 / `StartW`） |

B-4 是产品级修复而非测试技巧：任何调用方（含未来的 RPC 分支）都不会再产出一个"启动即退出、且不说为什么"的产物。

### 仍未覆盖

- **TLS 变体**：自签证书下的同一流程；
- **send/recv 往返**：目前只断言"会话建立"，没有断言一条 RPC（如 `ls`）走完整条链；
- **真实 server 进程**：用 `StartHTTPListener` 直接起监听器，未跑完整 `sliver-server`。

这三项是阶段 C 的范围。

---

## 8. 阶段 C 结果（往返 + TLS）

### 判据从"通了"升级为"能干活"

阶段 B 只证明会话建立。阶段 C 加了 `server/c2e2e`（独立包，因为 `server/c2` 的测试不能引入 `server/transport`——
`transport` → `rpc` → `c2` 会形成 import cycle），并把断言推进到**一条真实 RPC**：

```
TestHTTPC2PingRoundTripPlaintext   PASS  47.16s   ping round trip ok over session 361db9ed-…
TestHTTPC2PingRoundTripTLS         PASS  46.80s   ping round trip ok over session 8fb0d3be-…
```

每个用例都：预留端口 → 经 `generate.GenerateCppImplant`（RPC 的同一路径，含入库）生成植入体 →
真实 `StartHTTPListener` 在该端口服务 → 启动产物 → 等 `core.Sessions` 出现（**注册信封**到达，不是传输层会话）→
起进程内 gRPC → `Ping` → 断言 nonce 回显。

**这证明**：命令能穿过 HTTP 传输——请求走植入体的 poll 出去，应答走 POST 回来。明文与自签 TLS 两条都通。

### 顺带修掉的两处

| # | 问题 | 处理 |
|---|---|---|
| C-1 | 客户端每次生成 HTTP 植入体都警告"HTTP C2 未实现、真实监听器会回 404" | 已**删除**：该结论不成立。换成就实际踩过两次的提示——`https://` 必须配 `https` 监听器 |
| C-2 | 这条链路只在手工跑时验证 | 进 `nightly.ps1` 新步骤 `http e2e`（`-SkipHttpE2E` 可跳过），结论并入日志行 |

### 剩余

- 完整 `sliver-server` 进程（现在用 `StartHTTPListener` 直接起监听器，依赖面更小）；
- `--lets-encrypt` 变体（需要公网域名，离线环境无法验证）。

---

## 9. 阶段 C · 完整 server 进程（已通过）

`server/c2e2e/full_server_test.go`（`SLIVER_FULL_SERVER_E2E=1`），走的是运维真实路径：

```
sliver-server operator --name e2e --permissions all --save <cfg>   （CLI 签发操作员证书）
-> sliver-server daemon --lhost 127.0.0.1 --lport <port>
-> assets.ReadConfig + client/transport.MTLSConnect                 （mTLS 连服务器）
-> RPC StartHTTPListener -> RPC GenerateCpp -> 跑植入体
-> RPC GetSessions -> RPC Ping
```

实测：

```
using the server binary at ...sliver-server-e2e.exe
asset version pinned to 5fba9abd...
http listener started on http://127.0.0.1:50115
generated e2e-full-50115 with msvc from D:\GOPATH\src\C2\sliver\implant-cpp
ping round trip ok through the server process, session 9cfae91a-...
--- PASS: TestFullServerProcessHTTPImplant (61.03s)
```

覆盖了前面几层故意跳过的部分：进程启动、multiplayer TLS 监听、操作员权限、`generate-cpp` RPC 的完整实现、
以及服务端自己启动 HTTP 监听器。

### 启动服务端的两条经验（写进了测试注释）

| 现象 | 处理 |
|---|---|
| 冷 root 首次启动要解包资源并生成 multiplayer 证书，实测可达两分钟以上才绑端口 | 测试先把二进制自己的 `version` 提交写进 `<root>/version`（正是解包完成后 `saveAssetVersion` 会写的值），跳过解包 |
| `sliver-server operator` 是**客户端**侧命令，会写 `~/.sliver-client` | 必须设 `SLIVER_CLIENT_ROOT_DIR`；另外它强制要求 `--permissions` |

### 这个测试抓到的两个真实缺陷

| # | 症状 | 根因 | 修复 |
|---|---|---|---|
| C-3 | 把 `SLIVER_ROOT_DIR` 指到别处后，`generate-cpp` 报 `create bin dir: mkdir ~/.sliver/slivers/... 拒绝访问`；即使目录可写，`ImplantBuildSave` 也会以 `invalid path ... is not a subdirectory` 拒绝 | `cppbuild.sliversDir()` 硬编码 `~/.sliver`，**无视 `SLIVER_ROOT_DIR`** | 优先读 `SLIVER_ROOT_DIR`，与服务器其余部分一致 |
| C-4 | `generate-cpp` 报 `load http c2 config "": record not found` | 新服务器库里没有 HTTP C2 profile，而 RPC 按名解析 | 测试在启动服务端前把 profile 写入库（控制台也这么建）；真实运维用 `--c2profile` 指向已有 profile |

C-3 是**部署级缺陷**：任何把 root 搬到别处（容器、非特权用户、只读 home）的部署，HTTP/DNS 植入体都生成不出来。
之前的端到端测试都用进程内的 `generate.GenerateCppImplant`，因此从未跨过这条路径。

### 用法

```bash
export SLIVER_FULL_SERVER_E2E=1
export SLIVER_SERVER_BIN=/path/to/sliver-server     # 可选：跳过编译
export SLIVER_E2E_ROOT=/writable/dir                # 可选：用外部 root（测试需能写库）
go test -tags "go_sqlite,server" ./server/c2e2e -run TestFullServerProcessHTTPImplant -v -timeout 40m
```
