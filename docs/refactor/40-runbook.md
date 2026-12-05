# 40 · 运维 Runbook（症状 → 先看什么 → 怎么复现）

用途：现场出问题时，**先定位到已知类别**，再决定是"配置问题"还是"代码回归"。
每条都给出可复现的门禁；没有复现手段的问题，一律先补用例再改代码。

审计条目统一在 `docs/refactor/31-code-audit.md`，本文件只做索引与操作步骤。

---

## 0. 三十秒判断

| 你看到的 | 先去哪 |
|---|---|
| 植入体**根本不上线**（列表里没有） | §1 |
| 上线了但**命令没结果** | §2 |
| 一阵正常，跑久了**掉线/重连** | §3 |
| **shell 卡住**、按键没反应 | §4 |
| 输出**过大**、下载失败 | §5 |
| 中文/本地化路径相关的**古怪错误** | §6 |
| 只在**某个平台**出问题 | §7 |
| 只在**并发**时出问题 | §8 |

---

## 1. 植入体不上线

| 传输 | 先看 | 常见原因 |
|---|---|---|
| 全部 | 植入体 `stderr` 第一行：`starting from injected config: <host>:<port> (<url>)` | 配置注入错、端口不通 |
| mtls | `mtls: handshake failed` / `certificate unknown` | CA/证书不匹配；时间偏差 |
| http(s) | `http-c2: session init failed`（+ HTTP 状态码） | 监听器没起、域名/端口不符、前置代理拦 |
| dns | `dns: session init query failed` 或 `rcode 3` | **父域不是权威**，或没给 `?resolvers=`（见下） |

**DNS 专项**：URL 形如 `dns://<parent>?resolvers=<ip>:<port>`。

- `rcode 3`（NXDOMAIN）= 解析器不认这个父域 → 检查是否权威（§4.13）。
- 没写 `resolvers=` 会回退系统 DNS 并打 WARN（§4.13）；生产上必须显式给。
- **端口实测**：如果 stub/自建解析器没起，症状是 `session init query failed`；
  用 `Get-NetUDPEndpoint -LocalPort <port>` 确认端口没被别的进程占用（§4.50 的真实案例）。

复现：`tests/scripts/live-listener-smoke.ps1 -All`（8 组合矩阵）、
`tests/scripts/dns-stub-selftest.ps1`。

## 2. 上线了但命令没结果

顺序排查（每一步都能独立证实/排除）：

1. **该通道的结果队列是否被钉住**（beacon）：看日志有没有
   `beacon: check-in send failed ... evicted`、`dropping a result after N failed deliveries`（§4.32）。
2. **回复是否超预算**：`output too large for this transport (...)`（§4.14/§4.34）；
   DNS 上 `execute` 大输出请改 `execute --output <file>` + `download`。
3. **是否 fire-and-forget 行的失败被吞**：`rpc: handler for type N failed (fire-and-forget row, no reply sent)`（§4.38）。
4. **客户端是否忽略错误**：`execute` 的 `Response.Err` 现在会打印（§4.18）；若客户端仍旧静默，
   先升级客户端。
5. **DNS 下游丢块**：日志只有 `dns: reassembled X of Y bytes` 或干脆没有 → 属于 §5 的"消息丢失"，
   块级重传尚未实现（§4.52 已评估）。

复现：`tests/scripts/inject-config-selftest.ps1`（P0/P2 全套）、
`http-stub-selftest.ps1 -Beacon / -BeaconShell`。

## 3. 跑久了掉线 / 反复重连

| 症状 | 根因类别 | 条目 |
|---|---|---|
| HTTP 每隔几秒重连一次，`poll idle` 刷屏 | TLS 读把"超时"当失败，连接被反复重建 | §4.21 |
| 对端不读，链路假死几十分钟 | yamux 写无预算，持锁重试 | §4.22 |
| 重连一段时间后进程**自己退出** | 重连计数只增不减 | §4.40（已修） |
| 半开链路（NAT 静默丢包）无人发现 | 心跳失败未触发关闭 | §4.22 |

**先看**：`reconnect in <n> ms (consecutive failures k/1000)` —— `k` 应随健康会话归零；
不归零说明每次会话都很短（真正的网络问题或服务端拒绝）。
**复现**：`tests/scripts/soak.ps1 -Listener <x> -Minutes 5`（会话 id 必须恒定、0 断连）。

## 4. shell 卡住

| 现象 | 根因 | 条目 |
|---|---|---|
| 输入无反应、也没有 EOF | 入站乱序帧被丢，缺口永远补不上 | §4.33（已修） |
| 大量输出后停在中间 | 结果队列满 → 生产者背压 | §4.32 / beacon 队列 |
| 会话建立后 shell 起不来 | `shell <path>: cannot start (err N)` | 路径/权限 |

**复现**：`inject-config-selftest.ps1`（`P2 SHELL order ok` 专门验证乱序帧）、
`http-stub-selftest.ps1 -ShellBurst`。

## 5. 输出过大 / 下载失败

- 单条消息有硬预算：DNS 48 KiB，其它通道同值（`sliver_rpc_reply_limit()`）。
- 超限的正确行为是**明确报错**（`output too large for this transport ...`），不是超时（§4.34）。
- DNS 下游有 **30 s 总预算**（§4.41）：超时丢帧、会话存活，但操作员会看不到这条结果。
- 大输出请用 `execute --output <file>` + `download`（分片）。

**复现**：`dns-stub-selftest.ps1`（含上传/下载路径）、`http-stub-selftest.ps1 -ShellBurst`。

## 6. 中文 / 本地化相关的古怪错误

- 早期 `FormatMessageA` 产生 GBK，服务端按 UTF-8 解析失败 →
  `Internal desc = string field contains invalid UTF-8`（§4.23）。现已改 `FormatMessageW` + UTF-8。
- 若仍出现，说明某处仍在用 `...A` API 返回本地化文本：看日志里该 RPC 的原始 `Err` 字段。

**复现**：`inject-config-selftest.ps1` 的 `P2 CHOWN ok`（中文环境下的拒绝信息）。

## 7. 平台相关

| 平台 | 已知坑 | 条目 |
|---|---|---|
| Windows | 命令行 >8 KiB 会**报错**（不再静默截断） | §4.37 |
| Windows | `--ppid` 每次调用曾漏一个属性表堆块 | §4.42 |
| Windows | `screenshot` 的 COM 初始化登记仍缺（未修） | 33-roadmap |
| POSIX | 捕获 60 s 超时后被 SIGKILL；僵尸已收 | §4.40 |
| POSIX | `/proc/net/tcp6` 之前按 v4 解析（已修） | §4.42 |
| POSIX | `-Werror` 全量构建可过（`-DIMPLANT_WERROR=ON`） | §4.48 |

**复现**：`check-all.ps1`（含 POSIX/ASan/`-Werror` 三步，经 WSL）。

## 8. 并发相关

- 两个长命令并发时，**RPC 仍应即时响应**（`P2 EXECW ok: ping answered in Nms`，§4.28/4.31）。
- 已知限制：**测试桩**的并发断言（2 长命令 + 5 ping）尚未进默认门禁（§4.49/4.51），
  需 `STUB_CONCURRENCY=1` 手动开启。这属于测试覆盖缺口，不是产品结论。

---

## 9. 门禁速查

| 目的 | 命令 |
|---|---|
| 发版门禁（11 步，三平台 + 畸形响应 + 体积） | `tests/scripts/check-all.ps1` |
| 追加四通道 soak | `check-all.ps1 -WithSoak -SoakMinutes 3` |
| 只跑会话稳定性 | `tests/scripts/soak.ps1 -All -Minutes 5` |
| 协议级回归（P0/P2/EXECW/KILL） | `tests/scripts/inject-config-selftest.ps1` |
| HTTP 畸形响应（4 种） | `check-all.ps1`（默认）或 `http-stub-selftest.ps1 -Malformed <mode>` |
| DNS 离线回归 | `tests/scripts/dns-stub-selftest.ps1` |
| 夜间 | `tests/scripts/nightly.ps1` |

**规则**：任何现场问题，**先补一条能复现的门禁**，再改代码。改动 transport/RPC 后必须同时跑
stub harness——主构建与被测配置的源文件集合可能不同（§4.41 的真实教训）。

## 10. 本地跑 Go 单测（Windows 主机上的实际可行路径）

`go-tests.sh` 是官方入口，但它在本仓库的 Windows 检出里是 **CRLF**，在 WSL 里会
`bad interpreter: /bin/bash^M`；而 WSL 侧的 `go` 又要按 `go.mod` 的 toolchain 指令下载
go1.27.3（沙箱里无网络）。本机实测可行的组合是：

```powershell
cd D:\GOPATH\src\C2\sliver
$env:GOFLAGS='-mod=mod'; $env:GOPROXY='off'
go test -tags "server go_sqlite" ./server/c2/
```

两个标签各自解决一类未定义符号：

| 标签 | 缺失时的报错 | 提供者 |
|---|---|---|
| `server` | `undefined: assetsFs` | `server/assets/assets_windows_amd64.go`（`//go:build server && !sliver_lint`） |
| `go_sqlite` | `undefined: sqliteClient` | `server/db/sql-go.go`（`//go:build go_sqlite`） |

若必须走 `go-tests.sh`：

```bash
tr -d '\r' < go-tests.sh > /tmp/go-tests.sh && bash /tmp/go-tests.sh --unit-only
```

（需要 WSL 侧能取到 `go.mod` 指定的工具链。）

## 11. 动手前检查清单（三条教训的落地）

这三条都是**踩过两次以上**的坑，写在这里是因为它们的代价高、而检查成本几乎为零。

| # | 规则 | 为什么 | 具体做法 |
|---|---|---|---|
| 1 | **"日志里没有" ≠ "事件没发生"** | 本仓库上发生过两次：一次是 grep 的词根本不在日志里，一次是打点代码**没落地**就去看日志 | 判断某条路径是否执行前，先确认**打点存在且条件可达**：`grep` 打点代码本身，或先加一行无条件日志跑一次 |
| 2 | **夹具必须镜像真实对端的最小契约** | v0.19 的 stub 比真实服务端多回了 `ID/Stop`，于是过严的实现检查在夹具上全绿、对真实链路全红 | 夹具的每个应答都要能指出"真实对端在哪里这么写"（附文件:行号）；夹具**不要**比真实对端更宽容 |
| 3 | **结构化代码禁用盲目批量替换** | 三次批量 `Replace` 静默失败/切坏文件，其中一次把 `if` 块的 `}` 当成函数结尾 | 改代码用精确编辑（逐处校验）；批量替换只用于纯文本资源；替换后必须 `grep` 确认 |

配套的两条操作习惯：

- **改动后用真门禁验证**：`check-all`（16 步）是唯一权威；`ctest` 全绿 ≠ 功能可用。
- **报告前先自问"我验证到哪一步"**：区分"编译通过 / 单测通过 / 门禁通过 / 真实链路通过"，
  没验证的部分直接说没验证。

## 12. 计划任务：真正做到无人值守（`/RU SYSTEM`）

`nightly.ps1` 现在的 `SliverNightly` 任务**只在用户登录会话里触发**。要它在无人登录时也跑：

```cmd
schtasks /Change /TN "SliverNightly" /RU "SYSTEM"
```

- 需要**管理员**权限（本仓库的开发环境通常没有，所以这条没有自动化）；
- `SYSTEM` 会话没有用户环境变量，`nightly.ps1` 里对 `TEMP`/`SLIVER_ROOT_DIR` 的依赖会退回到
  系统默认——这也是它现在**显式设置**这些变量的原因；
- 撤销：`schtasks /Change /TN "SliverNightly" /RU "%USERNAME%"`。

验证方式：改完之后立刻 `schtasks /Run /TN "SliverNightly"`，然后在**不登录**的情况下检查
`build\nightly.log` 是否新增一行（登录时的验证不算数）。

### 12.1 没有管理员权限时怎么验证（替代方案）

`/RU SYSTEM` 本身需要管理员，但没有管理员也能验证**除它以外的全部环节**：

| 想验证的 | 无管理员的做法 | 它证明了什么 / 不证明什么 |
|---|---|---|
| 脚本在非交互上下文能跑 | 用当前用户注册任务（`/IT` 关闭），锁定屏幕后等待触发 | 证明"没有交互终端也能跑"；**不证明**"无人登录也能跑" |
| 单实例锁有效 | 同时启动两个 `nightly.ps1`，第二个应当直接退出且**不写 FAIL** | 证明并发保护成立（这是第一次失败的真实原因） |
| 任务确实注册成了 SYSTEM | `schtasks /Query /TN "SliverNightly" /V /FO LIST` 看 `Run As User` | **只读验证**：不需要管理员即可确认既有任务的账户 |
| 日志轮转 | 连续跑 31 次以上，确认 `nightly.log` 保持 30 行 | 证明轮转生效 |

**结论**：只有"无人登录时触发"这一条**必须**要管理员或服务身份。其余都能在普通权限下验证，
所以不要因为缺管理员就把整条链路标成"未验证"——那样会掩盖真正没验证的那一件事。

### 12.2 DNS soak 已移入 nightly

```powershell
# 夜里跑门禁 + 2 次 DNS soak
pwsh -File tests/scripts/nightly.ps1 -SoakRepeat 2
```

日志行形如：

```
2026-12-05T20:40:00+08:00  PASS  gates=ok  soak=skipped (use -WithSoak)  dns=dns soak 2/2 ok  port=17800
```

**为什么放 nightly 而不是门禁**：v0.23 那次 flake 至今 30 次连续未复现；重复是便宜的，
但把 20 次重复塞进门禁会让每次提交都慢一大截。夜里跑足够发现回归。
