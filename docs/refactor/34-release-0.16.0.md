# v0.16.0 发行说明

主题：**长时间稳定通信**。这一版把"跑一会儿就掉线 / 命令没结果 / shell 卡死"这类现场问题
从协议语义层面修掉，并把每一处修复都挂上了可复现的门禁。

## 相对 v0.15.2 的改动（12 个提交）

### 传输层超时语义

| 问题 | 修复 |
|---|---|
| HTTPS 的 TLS 读用 100 ms 超时并返回 `-2`，连接层把 `-2` 当失败 → 每次空闲轮询都重连 + 重新 TLS 握手，`poll_timeout_ns` 完全失效 | 引入连接级 deadline：`-2` 视为"暂时无数据"循环等待，超时才返回 idle；**空闲轮询保留 keep-alive 连接** |
| 写路径把可重试的 `-2` 当永久失败，整批请求丢弃 | `conn_write_all` 变为"重试到 deadline" |
| yamux 写对 `-2` 重试 5000 次 × `sleep(1)` 且持写锁 → 对端不读时链路假死数十分钟 | 改为 **10 s 时间预算** + 退避；写失败即标记会话失败（半帧无法重同步） |
| 半开链路（NAT 静默丢包）无人检出 | 心跳发送失败 → 关闭通道，阻塞的 accept 立即返回并重连 |

**实测**：14 条命令的 https soak，`poll idle` 从"每 100 ms 一次"降为 **0**，`poll status 200`
与命令数 **1:1**。

### 通道生命周期（teardown 与在途发送）

- 新增可单测的引用计数原语（`sliver/refcount.h` + `refcount.c`，ctest `refcount_units`）；
- **三种通道全部接入**（mtls / http / dns）：`sliver_channel_free` 标记 closing → 等待在途
  发送结束（上限 12 s）→ 再销毁；`send` 在 closing 后直接丢帧；
- 修复"重连时释放仍在使用的 yamux/TLS 状态"的 UAF；POLL 通道同时获得该保护。

### DNS 可靠性

- 会话级 IO 互斥：`send` 与 `recv` 不再争用 `txid`/socket（原来会互相吞掉应答）；
- 分块发送失败时**整条消息重发一次**（服务端按 `start/stop/size` 重组，重复块覆盖）。

### RPC / 模式层

- `execute --ppid`（ExecuteWindows, msg 70）改到 **worker 线程**：长命令不再阻塞读循环
  （此前并发命令全部 60 s 超时）；
- 异步文件操作失败时**回错误包**（原来静默 → 超时）；
- 控制台 `execute` 现在会显示 `Response.Err`（`PrintExecute` 从不看它，中文 Windows 上
  真实原因还会因 GBK 文本导致整条回复不可解析）；
- **非 UTF-8 错误文本**修复：`FormatMessageW` + `UTF-8` 转换（此前中文环境下所有本地化
  错误都变成 `invalid UTF-8`）；
- beacon 结果队列：投递尝试计数（3 次失败淘汰）、超限帧替换为同类型小错误帧、
  两个退出点调用 `pending_stop()`、RPC 结果可淘汰最老的 shell 帧；
- shell 隧道：**乱序帧缓存**（64 帧窗口），一次丢帧不再让 shell 永久静默；
- beacon `next_checkin` 每轮按运行时设置重算（`Reconfigure` 立即生效）；
- 回复预算：`execute` 覆盖 `out+err`，`ls` 条目数按预算反推。

### 平台与构建

- PING 行移出 `#if _WIN32`（POSIX 构建此前不应答存活探测）；补 kill-session / setenv /
  unsetenv / memfiles 的 POSIX 实现；
- `buf_reserve` 溢出保护、`TerminateReq` 拒绝 `pid <= 0`（POSIX 上 `kill(0)` 会波及
  整个进程组）、Windows 环境块下溢修复、`GetTempPathA` 返回值校验；
- DNS 解析器越界读（ASan 实锤）修复；`fs.c` 在严格 ANSI 下 `realpath` 不可用的问题。

## 门禁与数据

| 项目 | 结果 |
|---|---|
| Windows `ctest` | **11/11** |
| POSIX（WSL, gcc 15）`ctest` | **11/11** |
| ASan + UBSan | **11/11**（含新增 `refcount_units`） |
| MSVC `/W4` | **0 告警** |
| `inject-config-selftest` | P0 PING/RPCERR、P2 SETENV/UNSETENV/CHOWN/PROCDUMP、**SHELL order**、**EXECW**、KILL 全通过 |
| `http-stub -ShellBurst` / `dns-stub` | 通过 |
| live 组合矩阵 | **8/8**（mtls/http/https/dns × session/beacon） |
| soak（命令周期性执行，断言会话 id 不变） | https 14/14、http 14/14、mtls 12/12、dns 8/8，**0 次断连** |
| 产物体积（`config/dev.json`） | session **688,128 B** / beacon **690,688 B**（TLS 1.3-only） |

## 升级提示

- 旧配置可继续使用；`generate-cpp` 参数未变。
- DNS C2 请始终带解析器：`--dns "dns://<domain>?resolvers=<ip>:<port>"`，
  否则植入体回退到系统 DNS 并在日志里给出明确 WARN（§4.13）。
- 大输出命令在 DNS / 慢链路上仍建议 `execute --output <file>` + `download`；
  超过通道预算时会收到明确错误而不是超时。
