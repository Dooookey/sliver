# 121 · 命令参数覆盖度盘点（P-F2，2026-12-25，第一轮）

> 目的：逐命令对照「客户端参数 / protobuf 字段」与「C 植入体解码器实际读取的字段」，把差异登记出来（P-F2）。
> 方法：脚本辅助（`protobuf/sliverpb/sliver.proto` 消息字段 vs `implant-cpp/src/proto/proto.c` 各 `*_decode*` 里
> `field == N` 的实际读取集合），再对重点命令人工抽查客户端 flags；`Request` 字段（field 9）为各消息公共元数据。
> 局限：本轮覆盖 `proto.c` 有独立 decode 函数的消息；空请求命令（`ps`/`netstat`/`ifconfig`/`getuid`/`getgid`/`getpid`…）
> 与在 `dispatch.c` 里内联解字段的少数命令未逐项展开（已登记为剩余工作）。

## 1. 覆盖表（自动抽取，message → 解码字段 → 未解码字段）

| 消息（decode 函数） | C 已解码字段 | 未解码字段（除 `Request`=9） | 判定 |
|---|---|---|---|
| `BeaconTasks`（sliver_beacon_tasks_decode） | 1,2,3 | 无 | 全覆盖 |
| `ChmodReq` | 1,2,3 | 无（Request 除外） | 全覆盖 |
| `ChownReq` | 1,2,3,4 | 无 | 全覆盖 |
| `ChtimesReq` | 1,2,3 | 无 | 全覆盖 |
| `DownloadReq` | 1..7 | 无 | 全覆盖 |
| `ExecuteReq` | 1..8,10 | 无（PPid=10 已解） | 全覆盖 |
| `ExecuteWindowsReq` | 1,2,3,10 | **Stdout(4)、Stderr(5)、UseToken(6)、HideWindow(7)、Background(8)** | **差异 D2** |
| `GrepReq` | 1..5 | 无 | 全覆盖 |
| `LsReq` | 1 | 无 | 全覆盖 |
| `Ping` | 1（Nonce） | `Response`(8) | 预期（请求不带 Response） |
| `ReconfigureReq` | 1..4 | 无 | 全覆盖 |
| `ServiceInfoReq` | 1（ServiceName） | **Hostname(2)** | **差异 D3** |
| `ShellReq` | 1..5,8 | 无 | 全覆盖（8=Rows/Cols 区段解码） |
| `ShellResizeReq` | 1,2,8 | 无 | 全覆盖 |
| `SocksData` | 1..8 | 无 | 全覆盖 |
| `TerminateReq` | 1,2 | 无 | 全覆盖 |
| `TunnelData` | 1..8 | `SessionID`(9) | 预期（C 端按隧道上下文处理） |
| `UploadReq` | 1,2,3,5,6,7,8 | **IsIOC(4)** | **差异 D1** |
| `Envelope` / `Register` | —（固定布局/encode 侧 helper） | — | 抽取器不适用（非缺口） |

命名不同的 decode 函数（`WGStartSocksReq` 等我们自己的命名、`RPortFwd*`、`SetEnvReq`、`PathReq` 等）消息名不在
`sliver.proto` 的同名集合里（或 C 端自定义），由 `104 §62–§64` 的验收覆盖，本轮未纳入自动表。

## 2. 登记的差异（按影响排序）

| # | 位置 | 差异 | 影响 | 处置（建议） |
|---|---|---|---|---|
| D1 | `UploadReq.IsIOC`（4）未被 C 解码 | 客户端 `upload -i/--ioc` 的 IOC 标记不会进入 C 植入体（上传本身正常、文件落盘/内容不受影响） | 低：仅 IOC 元数据丢失 | 记入 119；若需对齐则 C 加读 field 4 并在响应里保留/记录（需对照 Go 行为），后续小改 |
| D2 | `ExecuteWindowsReq` 的 `Stdout/Stderr/UseToken/HideWindow/Background`（4–8）未读 | 走 `execute -T`（token）/`-H`（隐藏窗口）时 `ExecuteWindows` 路径不生效 token/隐藏窗口语义；`Stdout/Stderr` 回传字段不按请求裁剪；`Background` 不读（该 RPC 路径非后台） | 中：涉及 `execute` 的 Windows 专属开关；已验收的 `execute`（PATH/Args/Output/PPid）不受影响 | **需要对齐检查**：对照 Go `executeWindowsHandler` 决定补读 6/7/8（token/hidden/background）；列入 Backlog P-F2 修复子项 |
| D3 | `ServiceInfoReq.Hostname`（2）未读 | `services info` 指定远程 hostname 时 C 端忽略（只查本机） | 低（本地服务查询为主） | 登记；按 Go 行为决定是否拒绝/忽略或支持 |
| D4 | 各消息 `Request`（9，commonpb.Request：Async/SessionID/Timeout/Pacing）未解码 | C 端不使用该元数据；会话直接同步执行，beacon 异步由 beacon 通道的任务队列处理 | 预期（不是缺口） | 记录为设计说明；如出现 `Async` 语义相关差异另立条目 |
| D5 | `Ping.Response`(8)、`TunnelData.SessionID`(9) 未解 | 请求中不携带 / C 端按本地隧道上下文 | 预期 | 记录 |

## 3. 抽查结论（重点命令客户端 flags）

- `ls`/`grep`/`chmod`/`chown`/`chtimes`/`terminate`/`shell`/`shell --pty`+resize/`download`（含目录、`MaxBytes`/`MaxLines`/`Start/Stop`/`Restrict`）/
  `upload`（Path/Data/FileName/IsDirectory/Overwrite/Append）/`socks5`/`rportfwd`/`ssh`/`execute`（含 `-c` 环境变量、后台）/`reconfigure`：
  decode 字段与已验收单一致（`104` 相关章节 PASS），未见新缺口。
- `execute -T/-H`（token/hidden）在 `ExecuteWindows` 路径仅 PPid 被读 → 见 D2。
- `upload -i` → 见 D1。

## 4. 剩余工作 / 登记

- [ ] D2 对齐修复（`ExecuteWindowsReq` 6/7/8 的语义，对照 Go）→ 待评估后进 Backlog 修复队列。
- [ ] D1/D3 低优先（可一并修）。
- [ ] 空请求与 `dispatch.c` 内联解码命令的逐项人工复核（`ps`/`netstat`/`ifconfig`/`getuid`/`getgid`/`getpid`/`env set/unset` 等）：
      本轮未发现可疑点，列为剩余工作（低优先）。
- 本盘点为**文档/质量类**，不改代码；D1/D2/D3 的修复如要做，按 `110` 流程单独立项 + 回归。
