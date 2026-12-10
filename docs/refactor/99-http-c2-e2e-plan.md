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
