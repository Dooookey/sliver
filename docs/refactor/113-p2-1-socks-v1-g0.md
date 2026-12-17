# 113 - P2-1 `socks5` 流控 V1：G0 与差异报告

> 2026-12-15。先给差异报告与 G0 声明，确认后实施。

## 1. G0 声明

| 项 | 内容 |
|---|---|
| 事项 | `socks5` 流控 V1（能力位 `SOCKS_FLOW_CONTROL_V1` + `SocksData.Sequence/Ack`） |
| 改动层 | `implant-cpp/src/modes/socks.c`（主）、`include/sliver/rpc.h`（能力位）、`src/modes/session.c`（上报能力） |
| 必测基线 | **SOCKS-1**（session+mtls socks5 V0 已 PASS）、**AUTO-1**（ctest + session harness）；若动 `src/rpc` 则全矩阵 |
| 回滚 | 单提交 `git revert`（子模块 + 主仓库指针） |

## 2. 差异（现状 → 目标）

| 维度 | 现状（V0） | 目标（V1） |
|---|---|---|
| 能力上报 | 只上报内部位：`SLIVER_CAP_TUNNEL=0x1`（`session.c:306`）、`SLIVER_CAP_SHELL_BUFFERED=0x2`（`beacon.c:796`）；**不含** `SOCKS_FLOW_CONTROL_V1` | 追加 `SOCKS_FLOW_CONTROL_V1` 位 |
| 能力位语义（**待确认点**） | 我方内部位是自定义掩码（0x1/0x2）；而服务端用 `sliverpb.CapabilitySocksFlowControlV1 = 4`、`CapabilityTunnelTerminalV1 = 2`、`CapabilityBOFV1 = 1`（`protobuf/sliverpb/capabilities.go`） | 需要核对服务端把 register 的 capabilities 原样存 `Session.Capabilities`；我方 0x1/0x2 的数值恰好与服务端 1/2 相同但含义不同 → **必须先确认映射**（否则上报 V1 位会与别人撞） |
| 发送序 | `SocksData` 只填 `Data`/`CloseConn`/`Username`/`Password`/`TunnelID`，**无 Sequence** | 每帧填 `Sequence`（从 1 递增，每隧道独立） |
| 接收确认 | 无 | 植入体消费完对端帧后回 `SocksData{Ack: 下一个期望序号}`（纯控制帧，不携带数据） |
| 服务端窗口 | 服务端已有 `maxSocksPendingFrames=128`、`maxSocksPendingBytes=128*MaxTunnelFrameBytes`、ACK 校验（`server/core/socks.go`） | 植入体需按"发送窗口内未确认帧数"控制发送节奏，避免堆到服务端超窗 |
| 纯 ACK 帧 | — | 只带 `Ack` 的帧**不得新建隧道**（`02-架构设计.md §5.4` 要求） |
| 服务端协商 | `CreateForSession(session, capabilities, …)` 传入 capabilities；当前 `server/core/socks.go:411` 调用处传 **0**（可能只对显式开启的路径生效） | 需确认官方客户端发起 socks 时是否把 `session.Capabilities` 传进来；若服务端永远不会协商，则 implant 侧实现 V1 也不会被用到（**先查清再写代码**） |

## 3. 待确认（实施前必须回答）

1. **服务端协商路径**：`CreateForSession` 的 `capabilities` 从哪里来？`socks.go:411` 传 0 是否意味着当前官方服务端对 C 植入体不会启用流控？若是，P2-1 的"V1 流控"就只能先做 implant 侧兼容（能收发 `Sequence/Ack` 但不依赖），需要你确认期望的验收口径。
2. **能力位映射**：我方 `SLIVER_CAP_TUNNEL/SHELL_BUFFERED`（0x1/0x2）是内部掩码，是否应该按 `sliverpb` 枚举改值（1/2/4）还是另加一位 4 并保持旧位不动？改值会影响 session/portfwd/shell 的能力判断。
3. **窗口参数**：植入体侧发送窗口按服务端 `128 帧 / 128*MaxTunnelFrameBytes` 镜像，还是更小（例如 32 帧）更稳？

## 4. 建议

先做第 1、2 点的代码核对（只读，不改），确认服务端协商路径与位映射后再实施；
若官方服务端确实不会对 C 植入体启用 V1，则 P2-1 改为"**兼容性实现**"（SocksData 带 Sequence/Ack，能力位可选上报），验收以"不破坏 SOCKS-1 + 帧带序列"为准。


## 5. 决策与实施（2026-12-17，方案 A：完整实现）

用户选 **方案 A**；开工前已打 tag `pre-socks5-v1`（主 `b3e02816`，子模块 `caf7e07`）。

### 5.1 `113 §3` 三个待确认的核对结论（读码，未改服务端/客户端）

1. **协商路径是活的**：`server/rpc/rpc-socks.go` 的 `CreateSocks`：
   `capabilities := req.GetCapabilities() & session.Capabilities & sliverpb.CapabilitySocksFlowControlV1`
   → `core.SocksTunnels.CreateForSession(session, capabilities, ...)`。`session.Capabilities` 来自
   `Register.Capabilities`（`server/handlers/sessions.go:90`）；客户端每次 `CreateSocks` 都发
   `Capabilities: CapabilitySocksFlowControlV1`（`client/core/socks.go:742`）。`server/core/socks.go:411`
   的 `Create(...0)` 只是旧 helper，RPC 路径不走它。**缺口只在 C 植入体**：`implant.c` 的
   `sliver_session_config_build()` 里 `memset(&reg,0,…)` 后从未给 `reg.capabilities` 赋值 → Register 报 0。
2. **能力位映射**：服务端枚举 `BOF_V1=1`、`TUNNEL_TERMINAL_V1=2`、`SOCKS_FLOW_CONTROL_V1=4`；我方
   `SLIVER_CAP_TUNNEL=1` / `SLIVER_CAP_SHELL_BUFFERED=2` 只是**进程内**路由门（`sliver_rpc_has_capability`），
   不参与 Register，不存在“撞位”。实现里新增 `SLIVER_REG_CAP_SOCKS_FLOW_CONTROL_V1 = 4` 单独给 Register 用，
   内部两位不动。
3. **窗口**：官方 `SocksFlowControlWindowV1=64` 帧、`SocksFlowControlAckBatchV1=16` 帧（Go 植入体
   `socks_handler.go` 亦用此二值）；服务端 128 帧是接收准入上限，不是发送窗口。→ C 侧镜像 64 / 16。

另核对：客户端绑定帧用 `Sequence = ^uint64(0)`（ownership bind，服务端消费，不下发植入体）；植入体收到的第一帧
（Sequence 0）带 `Capabilities` 与 `Username/Password`，之后为序号 0,1,2,… 的数据帧，终止 `CloseConn` 帧的
`Sequence = ToImplantSequence`（不占序号）。ACK 为纯控制帧 `SocksData{TunnelID, Ack}`（Ack 为累计“已消费帧数”）。

### 5.2 实施（子模块）

- `include/sliver/proto.h`：`SLIVER_REG_CAP_SOCKS_FLOW_CONTROL_V1 4`、`SLIVER_SOCKS_FLOW_WINDOW_V1 64`、
  `SLIVER_SOCKS_FLOW_ACK_BATCH_V1 16`、`sliver_socks_data_encode_ack()` 声明；
- `src/proto/proto.c`：`sliver_socks_data_encode_ack(out, tunnel_id, ack)` → `SocksData{TunnelID=8, Ack=6}`；
- `src/modes/implant.c`（及 `src/entry/main.c` 的 --mtls 调试入口）：session Register 的
  `reg.capabilities = SLIVER_REG_CAP_SOCKS_FLOW_CONTROL_V1`（beacon 不置位，socks5 是 session-only）；
- `src/modes/socks.c`：
  - 隧道加 `flow_enabled / outbound_ack / inbound_consumed / inbound_ack_sent`；第一帧（Sequence 0）带
    `Capabilities & 4` 时启用 V1；日志 `socks: tunnel N opened (auth=…, flow=V1|V0)`；
  - 发送：窗口 `sequence - outbound_ack < 64` 才发（满则 5ms 轮询等待 ACK；CloseConn 终止帧不计窗口）；
  - 接收：数据帧要求 `sequence == inbound_consumed`（乱序即关隧道）；每消费 16 帧回纯 ACK 帧
    `Ack=inbound_consumed`；终止帧前 flush 未发 ACK；
  - 入站纯 ACK 帧：只允许 `Ack!=0 && 无 data/close/sequence/username/password/caps`，**不得新建或复活隧道**；
    `Ack > 已发送序号` 视为违规关闭；否则推进 `outbound_ack`；
  - 终止：`CloseConn` 帧带 `Sequence = 下一序号`（现有 send 已按此捕获）；读线程 EOF 前 flush ACK。

### 5.3 自测与验收
- 编译：MinGW（Windows 目标）✓、MSVC ✓、WSL Linux ✓（`config_self_check` 仍因注入 harness 配置缺
  http headers/extensions 失败，与本次无关，其余 15/16 通过）；
- 真机验收见 `104 §54`（`--debug` 日志确认 `flow=V1` + 大文件经 socks5 传输 + SOCKS-1 回归）。
