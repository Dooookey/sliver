# 43 · v0.20 开发规划与排期

v0.19 兑现了 DNS 块级重传并有端到端证明。本规划面向 **v0.20**：先把 v0.19 暴露的
**间歇性失败**查清（这类问题优先级最高，因为它会以现场随机故障的形式出现），
再把两处已知缺口补齐，最后发版。

基线：`v0.19.0`（sliver `d77eb850` / implant-cpp `d30c5a2`）。
门禁现状：`check-all` **12 步全绿**、三平台 `ctest` 14/14、POSIX `-Werror` 通过。

## 0. 本阶段三件必做

| # | 事项 | 为什么现在做 |
|---|---|---|
| **P0** | nightly 内 DNS soak `0/5` 定位 | 单独跑通过、串在 http/https/mtls 之后失败 = 测试间状态污染，最容易变成现场"偶发掉线" |
| **P1** | HTTP `huge-header` 进默认门禁 | 4 种畸形已进门禁，唯独它没有；而 32 KiB 单头是最容易被真实中间件/攻击面触发的 |
| **P1** | 上游块级重发 | v0.19 只做了"末块重问两次 + 整条兜底"；按块重发才与下游对称 |

**不做**：新传输实现、并发模型重构、UI/构建器改动（理由同前几版）。

## 1. 波次 A（W1）：nightly DNS soak 定位

现象（v0.19 收尾时捕获，`build/nightly-soak.log` 有记录）：

```
SOAK RESULT (http):  ok=5 fail=0
SOAK RESULT (https): ok=5 fail=0
SOAK RESULT (mtls):  ok=5 fail=0
SOAK RESULT (dns):   ok=0 fail=5      ← 单独 soak.ps1 -Listener dns 通过
```

排查顺序（每步都要能被证伪）：

| # | 假设 | 验证方式 | 若成立的处理 |
|---|---|---|---|
| A1 | 端口冲突：dns 用 `base+6`，前三个通道的僵尸监听仍占着 | 每次 Run-Soak 前打印端口占用（`Get-NetUDPEndpoint`）；失败时附上占用者 | soak.ps1 每次运行前杀掉本脚本起的残留进程并换端口 |
| A2 | stub 状态污染：同一个 `sliver-server` 进程里连续起 4 个 listener，前三个残留影响第四个 | 单独跑 `soak.ps1 -Listener dns`（通过）vs `-All`（失败）→ 已确认差异存在 | 每个通道用**独立** server 进程与独立 root（当前已独立，需核实） |
| A3 | DNS resolver 回退：`?resolvers=127.0.0.1:9,...` 首解析器死端口，UDP 收到 ICMP 后 socket 被污染 | 让 soak 的 dns URL 只用**一个**活解析器再跑 | 若成立即为**产品问题**（应在 `dns_ask` 内对单个解析器的 `recvfrom` 失败做隔离重建） |
| A4 | 会话 id 复用/端口 TTL | 记录每轮 session id 与 stub 侧 INIT 次数 | 属于夹具问题则修夹具 |

**出口标准**：`nightly.ps1 -WithSoak -Minutes 1` **连续 3 次全绿**，且日志里四个通道都是
`ok=5/5`；若结论是产品问题（A3），必须补一条能在 `dns-stub-selftest` 里复现的用例。

**估时**：1.5 d（其中 A3 若成立，另加 0.5 d 修 `dns_ask`）。

## 2. 波次 B（W2）：门禁补齐与上游块级重发

| # | 任务 | 估时 | 验收 |
|---|---|---|---|
| B1 | `huge-header` 进 `check-all` 默认路径 | 0.2 d | 五个畸形模式全部默认运行；植入体必须报错且不派发任务 |
| B2 | 植入体侧 **header 上限**：`conn_read_headers` 对单头/总头块设上限（如单头 8 KiB、总 64 KiB），超限立即失败 | 0.5 d | 单测/harness：32 KiB 头被拒且**不是**靠内存耗尽；`huge-header` 用例从"能过"变成"明确报错" |
| B3 | **上游块级重发**：`dns_one_message` 记录每块的 qname；某块失败（`dns_send_chunk` 返回错误）时只重发该块一次，仍失败才整条兜底 | 1.0 d | Go stub 新增 `STUB_DROP_UPSTREAM_BLOCK=<k>`；用例：丢第 1 块/丢最后一块都能完成，且 stub 侧看到的重发次数符合预期 |
| B4 | 上游丢块用例进 harness | 0.5 d | `dns-stub-selftest -DropUpstreamBlock k` 通过；默认路径不受影响 |

**出口标准**：`check-all` **13 步**全绿（新增 upstream drop 步骤）；两平台 ctest 14/14。

## 3. 波次 C（W3）：可观测性与收尾

| # | 任务 | 估时 | 验收 |
|---|---|---|---|
| C1 | yamux 流表打点：每 N 秒（或每次 pump 统计）记录 used 槽数、拒绝次数，`LOG_DEBUG` | 0.3 d | 压测后能从日志看出"表是否在涨"；不再需要靠猜 |
| C2 | DNS 通道打点：每轮 poll 的块数、重试次数、总耗时 | 0.3 d | `nightly-soak.log` 里能直接看出哪一轮慢/重试多 |
| C3 | nightly 连续 3 天记录（`build/nightly.log` 至少 3 行 PASS） | — | 3 行 PASS，无 FAIL |
| C4 | 发版 v0.20.0：发行说明 + 双仓 tag | 0.5 d | 门禁全绿、tag 就位、**且 `origin/feat/beacon` 跟踪正常**（见下） |

## 4. 工程注意（v0.19 踩到的坑）

| 坑 | 现状 |
|---|---|
| `remote.origin.fetch` 只有 `master`，导致 `git fetch` 从不创建 `origin/feat/beacon`，`git push` 误报 "Everything up-to-date" | **已修**：refspec 改为 `+refs/heads/*:refs/remotes/origin/*`，并写入 `branch.feat/beacon.{remote,merge}` |
| 批量字符串替换在结构化代码上静默失败（三次） | 规则：改代码用精确编辑并逐处校验；批量替换只用于纯文本资源 |
| "日志缺失"被当成"事件未发生"（两次） | 规则：判断路径是否执行前，先确认打点存在且条件可达 |

## 5. 周节奏

| 周 | 内容 | 出口判据 |
|---|---|---|
| W1 | A1–A4 | nightly `-WithSoak` 连续 3 次全绿 |
| W2 | B1–B4 | check-all 13 步全绿 |
| W3 | C1–C4 | 打点可见 + 3 行 night log + v0.20.0 |

每周留 0.5 d 缓冲。

## 6. 风险

| 风险 | 影响 | 应对 |
|---|---|---|
| A3 若成立（ICMP 污染共享 UDP socket） | 高：真实环境里首解析器宕机就会掉线 | 先写复现用例（单死解析器 + 双解析器），再改 `dns_ask` 的 per-resolver socket 处理 |
| B3 改上游发送路径 | 中：块索引/去重写错会重复计费 | 服务端 `PendingEnvelope.Insert` 按 `Start` 幂等，重复块安全；用例覆盖"丢首块/丢末块" |
| 网络不稳定（本轮已遇到） | 中：推送/拉取失败 | 所有推送用 `-c http.proxy= -c https.proxy=` 直连 + 重试；失败则本地提交并在下一轮补推 |

## 7. 完成后的样子

- nightly 连续 3 次四通道全绿，且能一口气说清"哪一轮慢、重试多少次"；
- `check-all` 13 步，五个 HTTP 畸形模式 + 两个 DNS 丢块模式全在默认路径；
- 上游丢块只重发那一块，与下游对称；
- yamux 流表与 DNS 通道有打点，不再靠猜；
- v0.20.0 发布，`origin/feat/beacon` 跟踪正常。
