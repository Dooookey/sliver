# 108 - 模式矩阵验收：问题、解决方案与后续计划

> 2026-12-14 汇总。对应矩阵定义与逐格记录见 `107-mode-matrix.md`；缺陷编号见 `97-field-issues-and-fixes.md`。
> 全部验收在 **Release 构建**（无运行时日志、GUI 子系统、无窗口）下进行，Debug 仅用于取证。

## 1. 范围与方法

| 维度 | 取值 |
|---|---|
| 传输/模式 | session+mtls、session+http(s)、session+dns、beacon+mtls、**beacon+http(s)**（矩阵原缺，后补） |
| 负载类别 | A 小请求/小响应、B 小请求/大响应、C 大请求/小响应、D 长时/流式（大文件、shell） |
| 平台 | Windows VM（含金山毒霸/天融信/奇安信）、Kali（Linux） |
| 生成方式 | `generate-cpp` / `generate-cpp beacon`（不是官方 `generate`）；`--debug` 仅打开运行期日志 |
| 判据 | 命令结果正确 + 会话稳定 + Release 形态（无窗口/子进程无弹窗）+ 关键 `[info]` 日志 |

## 2. 结果总览

| 组 | 格 | 结果 |
|---|---|---|
| session+mtls | 1–4 | **PASS**（Win+Linux；上传 30.4/56.5 MiB/s，下载 400 MiB 成功） |
| session+http(s) | 5–8 | **PASS**（上传 86–180 MiB/s；下载 400 MiB @6 MiB/s，1 MiB 片） |
| beacon+mtls | 13–16 | **PASS**（下载 3 个 task @2.1–2.6 MiB/s；上传 10 个 task @1.4 MiB/s 真实速度） |
| beacon+http(s) | 17–19 | **PASS**（`whoami`/`ls`/`upload` 1.3 MiB/s） |
| beacon+http(s) | 20 | **受限**：1 MiB 片可用；4/16 MiB 片会卡死 beacon 队列（见 §3.9、§4.1） |
| session+dns | 9–12 | **N/A（环境阻断）**：服务端 UDP 监听器绑定成功但不应答，`nslookup` 与**官方 Go 植入体**同样失败 |

## 3. 问题与解决方案

每条格式：现象 → 证据 → 根因 → 修复（提交） → 状态。

### 3.1 http 响应通道上限 4 MiB（`97 #133/#135`）
- 现象：session+http 下载 190/95/47/23/16/8 MiB 片全部超时；同一会话上传正常。
- 证据：`channel_http.c` 读到 `SLIVER_HTTP_MAX_RESPONSE`（4 MiB）即 `break`，响应体未读完、信封解析失败。
- 根因：传输层响应上限远小于单响应需求，且超限时**静默截断**。
- 修复：上限提到 **64 MiB**，超限时 `LOG_WARN` 并关闭连接（子模块 `59c59c1`）；客户端按传输限片（`faf248c8`）。
- 状态：已修。

### 3.2 片大小被硬压到 1 MiB，吞掉显式 `-c`（`97 #142`）
- 现象：`download -c 8388608` 仍打印 `chunk capped at 1048576`。
- 根因：`capChunkForTransport()` 无条件下压，未区分"默认值"与"上限"。
- 修复：拆成 `defaultChunkForTransport()`（未传 `-c`：http 8 MiB / dns 32 KiB / 其它 190 MiB）与 `maxChunkForTransport()`（上限：http 16 MiB），仅上限打印提示（`b6140fb2`）。
- 状态：已修。

### 3.3 http 大响应失败后会话挂死（`97 #134`）
- 现象：一次超大下载后控制台只见 `implant timeout`，不再恢复。
- 根因：session 读循环把 `recv < 0` 当"继续重试"，在已污染的连接上死循环。
- 修复：改为**按静默时长**判定（连续 60 s 无信封才重连）——早期的"连续 3 次错误"会误伤 http 长轮询（`97 #134` 同名条目、提交 `8f43713`）。
- 状态：已修。

### 3.4 Release 形态：`shell`/`execute` 弹 cmd 窗口（`97 #130`）
- 现象：Release 植入体执行 `shell` 时桌面闪 cmd 窗口。
- 根因：GUI 子系统进程无控制台，`CreateProcess` 给子进程新建控制台。
- 修复：两处 spawn 加 `STARTF_USESHOWWINDOW`+`SW_HIDE` 与 `CREATE_NO_WINDOW`（`1004c07`）。
- 状态：已修（`107 §1.1` 已把"无窗口/无输出/子进程无弹窗"列为 Release 判定标准）。

### 3.5 Release 无日志，排障困难（`97 #132/#137`）
- 现象：Release 植入体没有任何输出；`generate-cpp --debug-file` 生成的 `imp.log` 为空。
- 根因：`LOG_DEBUG` 编译期移除；`[info]` 写 stderr 而 GUI 进程无 stderr；`SliverConfigGen.cmake` **未处理 `DEBUG_FILE`**。
- 现状：可用运行时 `set SLIVER_LOG_FILE=<path>` 取日志；`--debug-file` 接线仍**未实现**。
- 状态：部分修（取证有办法），接线待做（§4.2）。

### 3.6 相对路径下载无进度条（`97 #131`）
- 现象：Windows 上 `download big400.bin` 没有百分比行（绝对路径正常）。
- 根因：`remoteFileSize()` 取目录做 `Ls`，裸文件名无分隔符直接返回 0。
- 修复：无分隔符用 `.`、`C:file` 用盘根（`48b8689c`）。
- 状态：已修。

### 3.7 session 下载中断与自适应（`97 #123`）
- 现象（早期）：190 MiB 片在慢主机上超时；`Ctrl+C` 打不断。
- 修复：失败自动减半（下限 8 MiB）、`signal.NotifyContext` 可中断、spinner 文案缩短（`a1866aa3`）。
- 状态：已修（session 侧 PASS）。

### 3.8 beacon 传输语义（`97 #138/#139/#140`）
- 现象：beacon `download` 只回 190 MiB（截断）且不报错；`tasks fetch` 保存失败（0 KB）；beacon `upload` 显示 789–886 MiB/s（入队速度）。
- 根因：异步响应未被等待（`len(data)==0` 即 break）；保存无文件名；进度未等 task 完成。
- 修复：`waitBeaconTask`/`resolveAsyncDownload`（`03d5af92`）、等待提示与可中断（`36acb80d`）、`tasks fetch` 用 `Download.Path` 预填（`533b32a8`）、植入体拒绝对 `MaxBytes` 的静默截断（`ec92f0a`）。
- 状态：已修（beacon+mtls PASS）。

### 3.9 beacon+http 大结果把派发循环卡死（`97 #144`）
- 现象：4/16 MiB 片的 Download 任务永远 `sent`，**排在其后的 `Ls` 也不执行**；之后连 1 MiB 片也超时。
- 证据：`tasks` 里两条 `sent` 任务的 `Completed` 停留在 1970；`107 §4.8` 记录 1 MiB 可用。
- 根因：beacon 任务在派发循环中**串行执行**，超大结果无法随一次 check-in 送出 → 循环被占住 → 整条队列死锁。
- 临时修复：客户端对 beacon+http **强制 1 MiB**（`125448be`），避免再次搞死队列；超时后自动降半重试（`f52d1ca2`）。
- 状态：**临时缓解，根治待做**（§4.1）。

### 3.10 DNS 通道无法验收（`97 #141`、`107 §4.5`）
- 现象：植入体 `final chunk not acknowledged` → `session establish failed`。
- 证据：`netstat` 显示 `UDP 0.0.0.0:15353` 由 sliver-server 持有，但 `nslookup` 对 `127.0.0.1` 与 `192.168.109.1` 全部超时；**官方 Go 植入体同样连不上**；`sliver.log` 无任何查询记录。
- 排除项（我方）：URL 解析、`?resolvers=`、分片 `start/stop/size` 语义、TXT 记录类型、发送端口。
- 结论：环境阻断（该宿主装有三套安全产品），非代码缺陷。
- 状态：N/A，待干净环境复验。

## 4. 后续计划

### 4.1 【P0】beacon 派发循环改造（方案 A+B，对应 `97 #144`）
- **A. 任务移出派发循环**：`beacon_dispatch_task` 不再内联调用 `sliver_rpc_dispatch`，改为投递到工作线程；派发循环只负责收发与 check-in。
- **B. 结果投递加容量与超时**：`pending_push` 增加字节上限，超限或队列满时**返回明确错误**（而非阻塞）；check-in 失败重试次数与超时可见。
- 注意：`beacon.c` 顶部已声明"shell reader 必须阻塞、RPC 结果不得阻塞"的取舍，改造时需保持该不变量并有并发单元测试。
- 验收：4 MiB / 16 MiB 片不再让队列死锁；大结果排队期间同轮 `Ls` 可执行；`tasks` 不出现永久 `sent`；beacon+http 可把默认片从 1 MiB 提到 4–8 MiB。

### 4.2 【P1】`generate-cpp --debug-file` 接线（`97 #137`）
- cmake 侧接收 `DEBUG_FILE` 生成默认路径；`log.c` 初始化时优先使用它；生成日志回显最终日志路径。
- 验收：`--debug-file C:/x.log` 后，Release 植入体运行时**自动**写该文件（无需环境变量）。

### 4.3 【P1】上传 `--resume`
- 先 `Ls` 取远端大小、对齐后从该偏移发 `Append` 片（对称于下载的 `--resume`）。
- 验收：中断上传后重跑可从断点继续，最终哈希一致。

### 4.4 【P2】`socks5` V1 流控
- 实现 `Sequence/Ack` 批确认并宣告 `SOCKS_FLOW_CONTROL_V1`；高吞吐/大响应场景才需要。
- 验收：`curl --socks5` 大文件、并发 3 条连接不串流、无长时间阻塞。

### 4.5 【P2】DNS 复验（干净环境）
- 在一台无三套安全产品的宿主上复跑 9–12；若监听器仍不应答，再查服务端 DNS 实现。
- 我方通道已排除的因素见 §3.10，复验时只需观察 `sliver.log` 是否出现 `is subdomain of`。

### 4.6 【队列】剩余命令
- `registry` 六条（`read/write/delete/list/subkeys/createkey`）及其余队列命令，沿用"差异报告 → 实现 → 验收单"的节奏。

## 5. 经验教训（传输层通用）

1. **"无数据"不等于"故障"**：http 长轮询会周期性返回空，用错误计数判故障必然误伤（§3.3）。
2. **上限必须成对定义**：客户端片大小 ↔ 植入体单响应上限 ↔ 传输通道缓冲，三者任一不匹配都会表现为"超时"或"静默截断"（§3.1、§3.2）。
3. **异步语义要等到底**：beacon 的响应是 task，不等就推进会把"入队"当成"完成"（§3.8）。
4. **串行派发是放大器**：单个卡死任务会堵住整条队列，设计上必须让"慢/大"不回压主循环（§3.9）。
5. **显式参数优先**：任何"安全默认"都不应吞掉用户显式传入的值（§3.2）。
6. **Release 形态要单列验收项**：无窗口、无输出、子进程无弹窗，三者缺一都会在真实投放时暴露（§3.4）。

## 6. 交付状态

| 项 | 状态 |
|---|---|
| 已验收命令 | 30 条 |
| session+mtls / session+http(s) | PASS（含大文件分片、续传、可中断、进度） |
| beacon+mtls | PASS（分片上传/下载，真实速度） |
| beacon+http(s) | 部分 PASS（4 MiB 以上片待 §4.1 根治） |
| session+dns | N/A（环境阻断） |
| Release 模式 | PASS（无窗口/无弹窗）；`--debug-file` 待接线 |

---

## 7. 修订：判定基准与一次真实回归（2026-12-14 晚）

### 7.1 判定基准（此前混淆过）

| 证据来源 | 权重 | 说明 |
|---|---|---|
| **VM 真机（Release）** | **权威** | 会话行为、命令结果、`tasks` 状态以真机为准 |
| harness（`tests/`） | 参考 | 夹具是简化实现（beacon 夹具每个连接只处理一次 check-in），与真实服务端行为可能不一致 |

据此修正两条结论：

1. **beacon+mtls = PASS**（真机：400 MiB 下载 3 个 task、300 MiB 上传 10 个 task 全部 completed）。此前因 harness `-Beacon` 红灯而怀疑"植入体取不到任务"，属于误判；红灯更可能是**夹具与真实服务端流程不一致**（`to_send=0 kind=0` 后 `recv rc=1 len=0`）。
2. **1a 降级**：`-Beacon` 夹具对齐列为低优先级；不能据此再改传输层。

### 7.2 本轮发现的真实回归（已修）

| 项 | 内容 |
|---|---|
| 现象 | 回归跑 session harness 出现 `P2 DOWNLOAD FAIL: MaxBytes=5 returned 0 bytes` |
| 引入点 | 为修 `97 #138`（beacon 190 MiB 静默截断）在 `dispatch.c` 的 `MaxBytes` 分支加了"超限即报错" |
| 影响 | 把**合法的前缀读取**（`head` / `hexedit` / `--bytes`，harness 的 `MaxBytes=5`）也判成截断 |
| 修复 | 撤销该拒绝逻辑，`MaxBytes` 恢复"按上限截断"语义；beacon 大文件改由控制台的 `Start/Stop` 分片覆盖 |
| 验收 | `ctest 16/16`；session harness **全绿**（`P2 DOWNLOAD ok: … MaxBytes=5 cut with ""`、`selftest passed`） |
| 记录 | `97 #145` |

### 7.3 回归检查清单（每次改 `implant-cpp` 必跑）

| 步 | 命令 | 期望 |
|---|---|---|
| 1 | Windows `cmake --build build\injected --config Release` | 无 error/warning |
| 2 | WSL `cmake --build /tmp/werr-c && ctest` | **16/16** |
| 3 | `tests\scripts\inject-config-selftest.ps1`（session） | `selftest passed`，含 `P2 DOWNLOAD / UPLOAD / SHELL*` |
| 4 | 受影响的真机路径 | 由操作者在 VM 上验收（本次为 beacon 路径） |

### 7.4 为什么会出现偏差（流程问题）

1. **把夹具当成权威**：harness 红灯被当作产品缺陷，忽略了 VM 上 beacon+mtls 已经 PASS 的反证；
2. **结论没有即时落文件**：`109 §6/§7` 是事后补的，期间"夹具怀疑 vs 真机事实"的分歧只存在于对话里，导致后续几轮围绕夹具打转；
3. **改动缺少回归门禁**：`#138` 的修复没有跑 harness，才把 `MaxBytes` 语义改坏（本轮才被抓到）。

**规则（此后执行）**：
- 任何结论先落文件，并标注**证据等级**（真机 / harness / 代码推断）；
- 改动 `implant-cpp` 必跑 §7.3 的 1–3 步，再交真机；
- 临时诊断日志统一加 `-diag:` 前缀，任务完成时降级为 `LOG_DEBUG` 或删除；
- 冲突时以真机为准，夹具问题单列，不阻塞功能结论。

## 8. 修订后的后续计划

| 优先级 | 事项 | 依据 |
|---|---|---|
| **P0** | beacon+http(s) ≥4 MiB 片：先测 2 MiB / 3 MiB 找边界；同时核对 `server/c2/http.go` 的请求体上限（结果随 check-in 以请求体上送，5.3 MiB 可能超限） | `107 §4.8`、`97 #144` |
| **P1** | `generate-cpp --debug-file` 接线 | `97 #137` |
| **P1** | 上传 `--resume` | 与下载对称 |
| **P2** | `socks5` V1 流控 | 高吞吐场景 |
| **P2** | DNS 干净环境复验 | `97 #141` |
| **P3** | harness `-Beacon` 夹具对齐（按真实服务端流程改） | 本轮降级项 |
| 队列 | `registry` 六条等命令 | 原队列 |

## 9. 当前回归状态（2026-12-14 晚）

| 项 | 状态 |
|---|---|
| POSIX 构建 + `ctest` | **16/16 通过** |
| session harness | **通过**（含 `P2 DOWNLOAD/UPLOAD/SHELL*`、`MAKE-TOKEN`、`TERMINATE`） |
| Windows Release 植入体 | 构建通过 |
| 已 PASS 的功能 | session mtls/http 大文件、beacon mtls 大文件、`shell`、`socks5` —— 本轮改动**未触碰**这些路径（仅撤销了 `MaxBytes` 拒绝逻辑，属恢复原语义） |
| 临时诊断 | `beacon-diag:` 若干行（`LOG_INFO`），无行为影响；后续降级为 `LOG_DEBUG` |
