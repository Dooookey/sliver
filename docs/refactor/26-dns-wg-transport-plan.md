# DNS / WireGuard 通道：现状、协议事实与实现计划

> **2026-11-28 更新**：**DNS 已实现并实测通过**（离线桩 + 真 listener × session/beacon）。
> 本文 §2 的协议事实已全部落地到 `src/transport/channel_dns.c`；§4 的步骤 1 完成，
> 下一步是「系统 resolver 发现」与「多 resolver 并发」，以及 WG（§3）。

本文替代"翻 Go 源码"，为 25-handoff §6 的 **E（3.6 DNS / WG 通道）** 提供落点。
当前状态：**接缝已就位、wire 未实现**（见 §1）。所有行号为本仓库实测。

---

## 1. 已经做了什么（本次会话）

| 位置 | 内容 |
|---|---|
| `src/transport/channel.c` | `dns://` → `sliver_channel_dns_dial()`，`wg://` → `sliver_channel_wg_dial()` 两个分支 |
| `src/transport/channel_dns.c` | POLL 通道接缝：**明确失败**并给出可读原因（不伪装成 mtls） |
| `src/transport/channel_wg.c` | STREAM 通道接缝：同上 |
| `include/sliver/channel.h` | 两个 dial 原型 + scheme 说明（https 现在是已实现，不再是 reserved） |
| `CMakeLists.txt` | 两个新文件进 `sliver_core`（**改源文件列表后必须删构建目录重建**） |

调度器（`modes/`）零改动 —— 这正是接缝存在的意义：DNS 是 POLL、WG 是 STREAM，
两者都已经有调度器认识的那套 vtable。

---

## 2. DNS C2 的协议事实（`implant/sliver/transports/dnsclient/dnsclient.go`）

### 2.1 编码与容量（`:25-40`）

```
查询名 = (subdata...).<ns>.<parent>
254 - len(parent) = subdata 预算；最坏 [63 NS].[63 TLD] → 128 字节/查询
每个查询里塞的元数据：Type 2B + ID 4B + Start 4B + Stop 4B + Size 4B
→ 每查询可用数据面约 60 字节
```

### 2.2 消息与编码器（`:301-320`, `:170`）

- payload 先 `proto.Marshal(&dnspb.DNSMessage{...})`，再 **base32 编码**后切成 subdomain；
  C 端的 `sliver_encoder_encode(SLIVER_ENCODER_BASE32, ...)` 已与 Go 逐字节对拍通过
  （`tests/unit/test_encoders.c`）。
- `dnspb.DNSMessage` 关键字段：`ID`、`Type`、`Size`，Type 取值见 `protobuf/dnspb`:
  `SESSION_INIT` / `SESSION` / `POLL` / `CLEAR` 等。

### 2.3 会话建立（`:268-345`）

1. `sKey = RandomSymmetricKey()` → `CipherContext(sKey)`；
2. `initData = AgeKeyExToServer(sKey)`；
3. `DNSMessage{ID, Type=INIT, Size=len(initData)}` → 分包 → TXT 查询（`NoTXT` 时查 AAAA）；
4. 汇总响应字节 → `cipherCtx.Decrypt(respData)`：
   - **注意**：这是 implant 侧的 `CipherContext.Decrypt`，即**强制校验 74B minisign 签名**
     （与 HTTP 下行完全一致，见 `23-http-c2-protocol.md` §2）；
5. 校验 `binary.LittleEndian.Uint32(data) & 0x00ffffff == dnsSessionID`；
6. `fingerprintResolvers()`：把不可用的 resolver 剔掉；
7. 起 `WorkersPerResolver × len(resolvers)` 个 worker，跑 send/recv 队列。

### 2.4 与 HTTP 的复用面

| 关注点 | 复用方式 |
|---|---|
| age 密钥交换 | `sliver_age_keyex_to_server_config()`（现成） |
| CipherContext（gzip+AEAD、74B 验签） | `sliver_cipher_*` + `sliver_minisign_raw_verify()`（现成） |
| 编码层 | `sliver_encoder_*` + Sliver 自定义 base32 字母表（现成） |
| 批量收发 | `channel.h` 的 `poll()`（POLL 通道专用，已预留） |
| 调度器 | 零改动 |

**所以 DNS 通道的真实工作量 = dnspb 编解码 + 查询构造/应答解析 + resolver 发现 + 分片。**

### 2.5 离线回归方案

写 `tests/gzipfix` 的第二个模式（`stub dns`）：用 `net` 起一个 UDP/TCP 53 端口
（或直接监听高位端口，C2 URL 里写 `dns://parent.example?resolvers=127.0.0.1:5353`），
解析标准 DNS 查询 → 认 base32 标签 → 拼回 `[74B sig][nonce||AEAD]` → 用
`signer.go` 的同一把 key 签名 → 以 TXT 应答。断言与 HTTP 桩一致：
`STUB DNS INIT ok` / `STUB DNS SESSION ok` / `STUB DNS RESULT ok`。
外加一个负例（不签名 → implant 必须拒收），复用 `http-signature-selftest.ps1` 的思路。

---

## 3. WireGuard C2 的协议事实（`implant/sliver/transports/wireguard/`）

### 3.1 隧道内部 = 可复用（`wireguard.go:57`, `:121-230`）

```
"MUX/1" 预置字节
→ yamux
→ WriteEnvelope/ReadEnvelope：74B minisign 签名 + 4B 小端长度 + envelope
```

**这条管道 `channel_mtls.c` 已经实现了**（`sliver_frame_write/read` + `sliver_yamux_*`）。
实现 WG 时建议把 `channel_mtls.c` 的"帧管道"部分抽成内部助手（例如
`channel_stream_pipe.c`），mTLS 与 WG 共用，避免第二份签名帧实现。

### 3.2 缺的是设备层（`wireguard.go:272-300`）

1. **密钥交换 bootstrap**：implant 先 `Dial("tcp", <serverTunIP>:<wgKeyExchangePort>)`，
   完成 WG key exchange，拿到「会话私钥 / 服务端公钥 / 隧道 IP」。
   构建期已经注入了第 0 步要用的东西：`SLIVER_SECRET_WG_IMPLANT_PRIV_KEY`、
   `WG_SERVER_PUB_KEY`、`WG_PEER_TUN_IP`（`include/sliver/config.h`）。
2. **Noise_IK 握手 + 传输密钥**：Curve25519 + ChaCha20Poly1305 + BLAKE2s。
   mbedTLS 现成（X25519 / ChaCha20 / BLAKE2s 都已在 `sliver_mbedtls_config.h` 里启用），
   不需要新依赖。
3. **L3 载体**：WG 是 UDP + IP 报文，隧道里跑的是 TCP 流（yamux 所需）。
   要么实现最小 IP 栈，要么在 Windows 上用 TUN（`wintun`）——后者会让产物多一个
   DLL 依赖，前者的成本是 ICMP/分片/重传边界。

### 3.3 离线回归方案

WG 的离线验证比 DNS 贵得多：需要一个 WG 服务端（Go 侧 `wireguard-go` 可以，
但要在测试里跑完整 noise 握手）。建议顺序：
先做 §3.2 的第 1 步（TCP key exchange）——这部分**可以**用 Go 桩离线验证；
noise + IP 栈留到第二步，配 `wireguard-go` 的测试服务端。

---

## 4. 建议的实施顺序

1. **DNS**（ROI 高、离线可全链验证、复用面最大）
   - `dnspb` 编解码（`src/proto/dns_proto.c`）
   - 查询构造/应答解析（`src/transport/channel_dns.c` 内，~400 行）
   - resolver 发现（Windows: `GetNetworkParams`/`DnsQueryConfig`；POSIX: `/etc/resolv.conf`）
   - 离线桩 + 门禁脚本
2. **WG 第 1 步**：key exchange bootstrap + 复用 mTLS 帧管道（先 STREAM 通，哪怕 L3 用
   最小 IP 栈的 hack 版）
3. **WG 第 2 步**：noise + IP 栈 + `wireguard-go` 测试服务端

---

## 5. 踩坑提醒

- 改 `CMakeLists.txt` 的源文件列表后**必须删构建目录**再配置，否则增量链接会拿旧
  `sliver_core.lib`（症状：产物 385KB、无 `MUX/1`、不上线）。
- `dns://` 与 `wg://` 现在会**明确报错**。看到 "not implemented" 不要以为是回归：
  这是设计好的失败路径。
- DNS 下行的签名校验与 HTTP 完全一致（74B minisign + `nonce||AEAD`）；
  **上行**同理是裸体（服务端 `Decrypt` 不剥签名）。
