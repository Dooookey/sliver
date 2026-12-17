# 116 - `rportfwd` 差异报告（对照官方三处实现）

> 2026-12-17。依据：`client/command/rportfwd/*`、`server/rpc/rpc-rportfwd.go`、`server/handlers/sessions.go` +
> `server/handlers/reverse_precreate.go`、`implant/sliver/handlers/tun-rportfwd.go`、`implant/sliver/rportfwd/*`、
> `protobuf/sliverpb/sliver.pb.go`（字段号）、`protobuf/sliverpb/constants.go`（msg id）。
> 本次只做差异报告 + 验收单，**用户确认验收单后再实现**（按 `103 §2` 串行流程）。

## 1. 官方实现摘要

### 1.1 客户端命令（`client/command/rportfwd/`，均 `RestrictTargets(SessionCmdsFilter)`，仅 session）

| 命令 | 行为 |
|---|---|
| `rportfwd` | `GetRportFwdListeners`（msg 107 → 106）；打印表 `ID / Remote Address(Forward) / Bind Address`；空时 `No reverse port forwards` |
| `rportfwd add -b <bind> -r <remote> [-k keepalive]` | `-b` 只写端口（如 `8080`）→ `:8080`（监听所有接口）；`-r` 只写端口 → `127.0.0.1:<port>`；发 `RportFwdStartListenerReq{Request, BindAddress, ForwardAddress, KeepAlive}`；成功打印 `Reverse port forwarding <ForwardAddress> <- <BindAddress>`；失败打印 `Response.Err` |
| `rportfwd rm -i <id>` | `StopRportFwdListener`（msg 103 → 105） |

`-k` 语义：>0 秒；<0 禁用 keepalive；0 → 默认 30 s。dns 传输会提示"very slow tunnel"（不禁止）。

### 1.2 服务端 RPC（本 fork 有 **rportfwd 授权注册表**，`server/rpc/rpc-rportfwd.go:363/417`）

- `StartRportFwdListener`：`registry.BeginSpec(sessionID, bind, forward, keepalive)` 生成 `AuthorizationID` → 把
  `AuthorizationID`、规范化后的 `ForwardAddress` 写回 `req` → `invokeGenericHandler`（发 msg **104**）→ 要求
  `resp.ID != 0` → `registry.ActivateProtocol(sessionID, authorizationID, resp.ID, requiresAuthorizationID)`；
  植入体返回的 `resp.AuthorizationID` 要与服务端下发的一致（`requiresAuthorizationID`）。
- `StopRportFwdListener`：先 `RevokeListener` 再发 msg 103；没有授权也允许清理（不信任植入体回填的字段）。
- `GetRportFwdListeners`：发 msg **107**（`RportFwdListenersReq`），回 msg **106**（`RportFwdListeners`）。
- 反向隧道建立：植入体在第一条 `TunnelData` 帧带 `CreateReverse=true`；服务端
  `canonicalReverseTunnelCreate` 严格检查：`CreateReverse && !Closed && !Resend && Sequence==0 && Ack==0 &&
  len(Data)<=MaxTunnelFrameBytes && SessionID=="" && Rportfwd!=nil`；通过后按 `Rportfwd.AuthorizationID` 校验，
  由**服务端**向 `ForwardAddress` 发起 dial，成功后与植入体隧道配对转发。

### 1.3 植入体（Go：`implant/sliver/handlers/tun-rportfwd.go` + `implant/sliver/rportfwd/`）

- 注册三条 handler：**107/104/103**，响应类型分别 **106/105/105**。
- `StartListener`：解码 `RportFwdStartListenerReq`；检查同 `BindAddress` 已监听 → `Already listening on <bind>\n`；
  在**目标机**起 TCP 监听（bind）；`Portfwds.Add`（自增 ID）；回 `RportFwdListener{ID, BindAddress, ForwardAddress,
  BindPort, ForwardPort, AuthorizationID, Response}`（Go 代码里 `BindPort`/`ForwardPort` 都赋 `req.ForwardPort`）。
- accept 到连接后：分配 tunnel id（`NewTunnelID()`），在该隧道首帧 `TunnelData{CreateReverse=true, Sequence=0,
  Rportfwd{RPortfwd{Host,Port(仅 AuthorizationID=="" 的 legacy 兼容时设置), Protocol=TCP, TunnelID, AuthorizationID}}}`，
  之后的帧是普通 TunnelData 数据；TCP keepalive 按 `KeepAlive`（<0 关，0→30 s，>0 秒）；
  连接关闭/会话结束 → 清理 listener/隧道（`RemoveIf` 防误删新代次）。
- `StopListener`：按 `ID` 移除；找不到 → `Invalid ID\n`，找到回填 BindAddress/ForwardAddress/AuthorizationID。
- `Listeners`：列出当前 `Portfwds.List()` 的元数据。

### 1.4 消息号与字段（`constants.go` 计数 + `sliver.pb.go`）

| 常量 | 值 | 请求/响应 |
|---|---|---|
| `MsgRportFwdStopListenerReq` | **103** | 请求；响应 `MsgRportFwdListener` (105) |
| `MsgRportFwdStartListenerReq` | **104** | 请求；响应 `MsgRportFwdListener` (105) |
| `MsgRportFwdListener` | **105** | 响应 |
| `MsgRportFwdListeners` | **106** | 响应（`RportFwdListeners`） |
| `MsgRportFwdListenersReq` | **107** | 请求 |
| `MsgTunnelData` | 22 | `TunnelData`（`CreateReverse`(6)、`Rportfwd`(7)、`Resend`(5)） |

`RportFwdStartListenerReq`：`BindAddress=1, BindPort=2, ForwardPort=3, ForwardAddress=4, KeepAlive=5, AuthorizationID=6, Request=9`。
`RportFwdStopListenerReq`：`ID=1, Request=9`。
`RportFwdListener`：`ID=1, BindAddress=2, BindPort=3, ForwardAddress=4, ForwardPort=5, AuthorizationID=6, Response=9`。
`RportFwdListeners`：`Listeners=1(repeated RportFwdListener), Response=9`。
`RPortfwd`：`Port=1, Protocol=2, Host=3, AuthorizationID=4, TunnelID=8, Response=9`。
`TunnelData`：`Data=1, Closed=2, Sequence=3, Ack=4, Resend=5, CreateReverse=6, Rportfwd=7, TunnelID=8, SessionID=9`。

## 2. 我方现状（`implant-cpp`）

| 项 | 现状 |
|---|---|
| 消息常量 | `include/sliver/proto.h` **无** 103–107（仅有 `SLIVER_MSG_TUNNEL_DATA 22`、`SLIVER_MSG_PORTFWD_REQ 80` 等） |
| 结构/编解码 | 无 `RportFwdStartListenerReq/RportFwdListener/RportFwdListeners/RPortfwd` 的解码/编码函数 |
| `TunnelData` | `sliver_tunnel_data_t`/`sliver_tunnel_data_decode/encode` 只有 `Data(1)/Closed(2)/Sequence(3)/Ack(4)/TunnelID(8)`；**缺** `Resend(5)/CreateReverse(6)/Rportfwd(7)`，无法发 CreateReverse 首帧 |
| handler | `src/rpc/dispatch.c` 无 103/104/105/106/107 的 handler 行 |
| 隧道分发 | `sliver_rpc_handle_tunnel_data`（`src/modes/shell.c:643`）入站按 tunnel_id：先 `sliver_portfwd_tunnel_data`（dial 用）再 shell 表；**无反向隧道注册/查找/写入路径** |
| 平台层 | `include/sliver/platform.h` 只有 `sliver_tcp_connect`/`sliver_udp_open`/send/recv/close，**无 listen/accept**（win32 与 posix 都要新增） |
| 服务端/客户端 | 已是官方代码（含授权注册表）→ 植入体必须回显 `AuthorizationID` 并在 CreateReverse 首帧带它 |

## 3. 逐条差异与改动需求

| # | 项 | 官方 | 我方 | 改协议字段？ |
|---|---|---|---|---|
| 1 | 消息号 103–107 | 见 1.4 | 未定义 | 否（只在 `proto.h` 加常量与 handler 行） |
| 2 | 四个 rportfwd 结构 + 三个响应结构编解码 | proto 见 1.4 | 无 | 否（按已发布字段实现） |
| 3 | `TunnelData` 的 Resend/CreateReverse/Rportfwd | 解码+编码 | 缺字段 | 否（扩展我方结构体与编码器即可，**不改 wire**） |
| 4 | 三个 handler（start/stop/list） | 107/104/103 → 106/105 | 无 | 否 |
| 5 | TCP listen/accept 平台 API | Go `net.Listen` + tcpproxy | 平台层只有 connect | 否（新增 `sliver_tcp_listen/accept` 等，两平台） |
| 6 | 首帧 CreateReverse + Rportfwd 语义 | CreateReverse=true, Sequence=0, Ack=0, Data<=MaxTunnelFrameBytes, SessionID==""，Rportfwd{TunnelID, Protocol=1, AuthorizationID}（legacy Host/Port 仅 AuthorizationID=="" 时） | 无 | 否 |
| 7 | 授权校验 | 服务端 `ActivateProtocol` 要求 `resp.AuthorizationID == 下发值`；`RportFwdListener.ID!=0` | — | 否（实现时回显） |
| 8 | 重复 bind 检查 | `Already listening on <bind>\n` | 无 | 否 |
| 9 | 停止未知 ID | `Invalid ID\n` | 无 | 否 |
| 10 | 错误回包 | `RportFwdListener.Response.Err`（始终带 Response） | 无 | 否 |
| 11 | keepalive | >0 秒 / <0 关 / 0→30 s（accept 后设置 TCP keepalive） | 无 | 否 |
| 12 | 隧道分发 | 反向隧道表 + 转发到已 accept 的 socket | 只有 shell/dial 两类 | 否（实现层新增反向隧道类型） |
| 13 | 仅 session | 客户端 `SessionCmdsFilter`（beacon 不可用） | 与客户端一致（自动受限） | 否 |

**结论：无需改 protobuf/wire；需要新增消息常量、结构编解码、平台 listen/accept API、三个 handler 与反向隧道 relay。**

## 4. 实现范围与门禁（确认后执行）

| 项 | 改动层 | 说明 |
|---|---|---|
| `proto.h` / `proto.c` | 共享层 | 消息常量 103–107；rportfwd 结构编解码；`TunnelData` 增加 `resend/create_reverse/rportfwd` 编解码 |
| `platform.h` + `platform/{win32,posix}/net.c` | 平台层（两个平台） | `sliver_tcp_listen` / `sliver_tcp_accept` / `sliver_socket_*` 复用；关闭监听（`cancel`） |
| `rportfwd.c`（新，`src/modes/` 或 `src/rpc/`） | 模式/路由层 | listener 表（ID 分配、按 ID 查找/移除、重复 bind 检测）、accept 线程、反向隧道首帧与数据 relay |
| `dispatch.c` | 共享层 | 三条 handler + 响应；`TunnelData` 入站分发加反向隧道分支 |
| 门禁 | `110` | 平台/共享层改动 → WSL `-Werror` + `ctest 16/16` + session harness + 双平台（Windows/Linux）migrate 不回归（基线不碰 migrate 逻辑） |

**风险**：① `TunnelData` 编码改动影响 shell/portfwd/socks 的既有帧（必须逐字节兼容——新增字段只在 rportfwd 首帧写，其余仍不写）；② accept 线程生命周期与进程退出；③ 服务端授权 registry 会对首帧做严格校验（`canonicalReverseTunnelCreate`），首帧字段不齐全会被拒并可能关闭隧道；④ `BindPort`/`ForwardPort` 的 Go 赋值怪癖（两处都用 `ForwardPort`）是否照抄——按"对齐官方"照抄。

## 5. 验收命令（详见 `104 §53`）

目标机监听、服务端 dial：`rportfwd add -b 0.0.0.0:8080 -r 127.0.0.1:9000`（先在服务端主机 `127.0.0.1:9000` 起一个 HTTP 服务），
再从目标机所在网段访问 `http://<目标机IP>:8080` → 到达服务端的 9000 服务。
