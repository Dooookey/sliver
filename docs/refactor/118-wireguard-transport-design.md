# WireGuard C2 传输：协议事实与分阶段实现（v0.31）

> 2026-12-19。状态：**阶段 A 完成**（子模块 `f6182dc`）、**阶段 B 完成**（子模块 `190ad07`）。阶段 C–D 未开始。
> 目标：让 C 植入体支持 `wg://` 传输，从而让控制台 `wg-portfwd add/rm/list`、
> `wg-socks start/stop/list`（这些命令在 `session.Transport == "wg"` 时才可用）
> 和 `wg-config` 可以在真机验收。

## 1. 协议事实（对照 Go 源码）

### 1.1 构建期静态配置

| 项 | 位置 | 说明 |
|---|---|---|
| `WGImplantPrivKey` / `WGServerPubKey` / `WGPeerTunIP` | `secrets.wg_implant_priv_key` 等，C 侧 `SLIVER_SECRET_WG_*`（`SliverConfigGen.cmake` 已写） | build 时的初始 WireGuard 密钥对与 peer 隧道 IP；`generate` 时由 server 生成（`ImplantGenerateWGKeys`） |
| `WGKeyExchangePort`（默认 1337） | `client/command/generate` `--key-exchange` → `ImplantConfig.WGKeyExchangePort` | 隧道内 TCP key-exchange 端口 |
| `WGTcpCommsPort`（默认 8888） | `--tcp-comms` → `ImplantConfig.WGTcpCommsPort` | 隧道内 TCP C2 通信端口（yamux 会话） |
| 服务端隧道 IP | 常量 `100.64.0.1`（implant `serverTunIP`；server `certs.C2WireGuardServerIP`） | 隧道内服务端地址 |
| WG listener（UDP）端口 | `jobs` → `wg`（`DefaultWGLPort = 53`，可改） | 植入体 `--wg <被控端可达的 IP:UDP 端口>` |

阶段 A 已补：`server/cppbuild/config.go` 输出 `wg_key_exchange_port` / `wg_tcp_comms_port`；
`SliverConfigGen.cmake` 生成 `SLIVER_WG_KEY_EXCHANGE_PORT` / `SLIVER_WG_TCP_COMMS_PORT`（缺省或 0 → 1337/8888）；
`config.h` 的 `sliver_config_wg_key_exchange_port()` / `sliver_config_wg_tcp_comms_port()`。

### 1.2 连接流程（`implant/sliver/transports/wireguard/wireguard.go`）

```
implant
  ├─ bringUpWGInterface(地址, 端口, WGImplantPrivKey, WGServerPubKey, WGPeerTunIP)
  │    · 用户态 netstack（CreateNetTUN：自己的 tun IP=WGPeerTunIP，mtu 1420）
  │    · wireguard-go device：private_key=植入体私钥, public_key=服务端公钥,
  │      endpoint=<wg url host>:port, allowed_ip=0.0.0.0/0
  ├─ TCP dial 100.64.0.1:<WGKeyExchangePort>      ← 在隧道**内**（静态密钥建的隧道）
  │    · 服务端 writeWGKeyExchangeResponse: 生成新 peer 密钥+隧道 IP，
  │      dev.IpcSet("public_key=<植入体新公钥>\nallowed_ip=<新IP>/32\n")，
  │      回写 "<植入体新私钥 hex64>|<服务端公钥 hex64>|<隧道 IP>"
  │    · 植入体 doKeyExchange 校验：≤256 字节、`|` 恰分 3 段、前两段 64 hex、第三段 IPv4
  ├─ 用会话密钥重建设备（私钥=新私钥，服务端公钥, tun IP=新 IP, 同一 endpoint）
  └─ TCP dial 100.64.0.1:<WGTcpCommsPort>
       · "MUX/1" 预置 + yamux + 签名字帧 [74B minisign][4B LE len][envelope]
       · 与 mTLS/HTTP 场景同一套 WriteEnvelope；channel_mtls.c 的帧管道可复用
```

服务端（`server/c2/wireguard.go StartWGListener(port, netstackPort, keyExchangeListenPort)`）：
wireguard-go device（服务端私钥、listen_port=port、每个 peer `public_key=…` + `allowed_ip=…/32`）
+ 用户态 netstack（服务端 tun IP=100.64.0.1）+ key-exchange TCP listener（`tNet.ListenTCP(100.64.0.1:keyExchangePort)`）
+ comms TCP listener（`tNet.ListenTCP(100.64.0.1:netstackPort)` → `handleWGSliverConnection`）。

### 1.3 关键点（影响阶段划分）

- **key exchange 在隧道内**，其隧道是用**编译期静态密钥**建起来的。所以"只做 TCP key exchange"不是独立可测的最小件：
  必须先把 WireGuard 设备（Noise_IK 握手 + UDP + 传输加密）和用户态 TCP/IP 跑起来，才能发第一个字节。
- 隧道内没有 TLS 握手：WG 本身加密，`"MUX/1"` + yamux + 签名字帧 直接跑在 TCP 上。
- 加密原语：WireGuard = Noise_IK：Curve25519(X25519)、ChaCha20-Poly1305、BLAKE2s；mbedTLS 已有对应原语（`SLIVER_ENABLE_CRYPTO` 已开）。
- 服务端是 `wireguard-go`（vendored，`golang.zx2c4.com/wireguard`）+ 用户态 netstack；其对握手校验严格（MAC1、TAI64N、重放窗口），实现需按 WireGuard 核心规范（消息类型 1/2/3 握手、4 传输、keepalive）。

## 2. 分阶段

| 阶段 | 交付 | 验收 |
|---|---|---|
| **A**（完成，`f6182dc`） | 协议/设计文档；WG 端口/密钥配置管线（cppbuild json → C defines → accessor）；`sliver_wg_parse_key_exchange()` 对齐 Go `doKeyExchange` 校验；单测 `wg_bootstrap` 12 条 | WSL ctest 21 项 20 通过（`wg_bootstrap` 通过；旧 `config_self_check` 不计）；MinGW/MSVC gate ON/OFF 构建通过 |
| **B** | Noise_IK 发起方（msg1/msg2/msg3 + transport 加密/解密 + keepalive + 重放窗口）与 UDP 收发；X25519/ChaCha20Poly1305/BLAKE2s 使用 mbedTLS | 与 `wireguard-go` 测试端（WSL Go 程序，用仓库 vendored 包）对拍：握手成功、能加解密传输包（打印收到的 IPv4 包） |
| **C** | 极简 IPv4 + TCP **客户端**栈（ARP 不需要；SYN/SYN-ACK/ACK、seq/ack、重传、MSS/窗口、RST/FIN），在其上跑 `"MUX/1"`+yamux+签名字帧；实现 key exchange bootstrap 与 comms 连接（`wg://` 上线 → `sessions` 里 `Transport=wg`） | VM：wg 会话出现在 `sessions`，`ping`/`whoami` 正常 |
| **D** | WG RPC handlers（`MsgWGStartPortFwdReq` 等 7 个消息号）：在隧道 netstack 上监听/转发（portfwd add/rm/list、socks start/stop/list）；`wg-config` 验证（纯服务端） | 控制台双平台 VM：`wg-portfwd add/rm/list`、`wg-socks start/stop/list`，数据经 tunnel 转发成功 |

## 3. 风险 / 限制

- 用户态 TCP 是最大工作量：先只做**客户端**（握手、单/多段数据、ACK、超时重传、FIN），服务端方向（`wg-portfwd` 的监听端口、socks 的监听端口）在阶段 D 再扩展 netstack 的 listen/accept。
- 首包分片：MTU 1420 + yamux 帧一般 <1400；超过需 IP 分片或 TCP MSS 协商（先按 MSS=1420-40 设计）。
- 体积：噪声 + TCP 栈 + WG 传输预计 1500–3000 行 C；全程由 `SLIVER_FEATURE_WG`/`SLIVER_ENABLE_WG_TRANSPORT` 编译开关控制（默认关，不碰默认 760000 预算；启用时按 gate-ON 预算处理）。
- 阶段 B 的 Go 对拍测试仅用于开发验证，不入交付二进制。

## 4. 参考

- `implant/sliver/transports/wireguard/wireguard.go`（键交换、设备配置、帧）
- `server/c2/wireguard.go`（listener、key exchange 服务端、comms）
- `implant/sliver/netstack` / `server/netstack`（用户态 TCP/IP）
- `docs/refactor/26-dns-wg-transport-plan.md`（早期计划）

## 5. 阶段 B 交付记录（子模块 `190ad07`）

- 新增 `src/crypto/blake2s.c`（BLAKE2s-256 RFC 7693，单次 + 可选 key；mbedTLS 无 BLAKE2s）。
- 新增 `src/transport/wg_noise.c` + `include/sliver/wg_noise.h`：WireGuard Noise_IK 发起方
  （session init / 148 字节 initiation 含 MAC1 / 92 字节 response 消费与空包认证 /
  KDF2 派生 `send_key`·`recv_key` / type 4 传输包 seal·open，16 字节对齐填充，keepalive）。
  与 `vendor/golang.zx2c4.com/wireguard/device/noise-protocol.go` 的字段与算法逐步对应。
- `tests/unit/test_wg_noise.c`（ctest `wg_noise`，17 条）：向量由 Go 参考程序按 wireguard-go 同步骤、
  用 Go x/crypto（blake2s / chacha20poly1305 / curve25519）生成（含固定密钥/临钥/时间戳/索引），
  C 侧逐字节对拍：initiation、KDF 派生密钥、counter 0 传输包、counter 1 keepalive、
  responder→initiator 解密、篡改响应拒绝、未发起消费拒绝。
- 未做（阶段 C）：UDP socket 收发、IPv4/TCP 客户端、`"MUX/1"`+yamux+签名字帧上线、
  cookie reply（type 3）/MAC2、replay window/rekey 计时器（先按可工作的最小实现）。
- 验证：WSL gate-ON ctest 22 项 21 通过（旧 `config_self_check` 除外）；MinGW/MSVC gate ON/OFF 构建；
  Windows `test_wg_noise.exe` 通过。

## 6. 阶段 C 进度

- **C-1（完成，`c68807f`）**：`src/transport/wg_device.c`（UDP 设备：握手重试、传输包收发、keepalive）+
  `tests/wgstub` Go 应答桩 + `test_wg_device` 实时 UDP 测试（WSL 5/5、Windows 回环 5/5）。
- **C-2（下一件）**：`src/transport/wg_tcp.c` 极简 IPv4 + TCP 客户端栈（SYN/SYN-ACK/ACK、seq/ack、重传、
  MSS、RST/FIN），在其上做 key-exchange bootstrap（TCP `100.64.0.1:1337` → `sliver_wg_parse_key_exchange`）
  后重建会话，再连 `100.64.0.1:8888`，跑 `"MUX/1"` + yamux + 签名字帧（与 channel_mtls 共用管道），
  最后 `sliver_channel_wg_dial` 返回 STREAM 通道 → `sessions` 出现 `Transport=wg`。

## 7. 阶段 C-2 交付（子模块 `b331d64`）

- `src/transport/wg_tcp.c`：极简 IPv4+TCP 客户端（SYN+MSS → SYN-ACK → ACK、双向按序数据、累积 ACK、
  校验和、64 KiB 接收缓冲、256 KiB 发送缓冲 + go-back-N 重传 300 ms、乱序丢弃 + dup ACK、FIN/RST）。
- `channel_mtls.c`/`channel.h`：共享 `sliver_channel_stream_from_transport()`（"MUX/1" + yamux + 签名字帧）。
- `channel_wg.c`：`sliver_channel_wg_dial` 全流程（静态密钥隧道 → TCP key exchange → 会话密钥重建 →
  TCP comms → 共享 STREAM 通道）；密钥/端口来自构建期配置。
- 端到端验收（真机 + server `wg` listener）见 `104 §62`；自动化侧本轮只有 WSL ctest 23/22 与
  MinGW/MSVC gate ON/OFF 构建。
