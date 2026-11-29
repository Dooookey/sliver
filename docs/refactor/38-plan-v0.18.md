# 38 · v0.18 开发规划与排期

v0.17 收口了输入硬化、长跑资源与工程化门禁。本规划面向 **v0.18**：把剩下"知道有隐患但没有
测试兜底"的地方补上，并把测试覆盖与构建洁净度推到可作为长期基线的水平。

基线：`v0.17.0`（implant-cpp `9d146d5`）。门禁现状：三平台 `ctest` 13/13、`/W4` 0 告警、
四通道 soak 0 断连、`check-all.ps1 -WithSoak` 通过。

## 0. 本阶段的取舍

**做**：没有回归保护的内部改动（yamux）、测试覆盖缺口（HTTP 畸形响应、会话级分派）、
构建洁净度（GCC 告警）、运维文档与夜间任务、以及 DNS 块级确认的跨仓评估。

**不做**：新传输实现、并发模型重构、UI/构建器改动。理由同 v0.17：收益不确定、风险高。

## 1. 事实基线（本轮实测）

| 项目 | 现状 |
|---|---|
| `src/wire/yamux.c` | 738 行，11 处 `local_ids/go_away` 相关引用，**无任何单测** |
| POSIX 构建告警 | `dispatch.c` 9 条（`format-truncation` 5、`stringop-truncation` 2、`unused-function` 1 等）+ 静态链接 glibc 提示 6 条 |
| HTTP 畸形响应用例 | **缺**（v0.17 §4.39 已记为缺口） |
| stub 会话级分派 | 仅 `execwConcurrencyCheck` 内部有，其它用例仍是"独占 accept" |
| DNS 块级 ack | 未做，需服务端配合，跨仓 |

## 2. 波次 A：yamux 有兜底之后再改（W1）

计划里的硬性顺序：**先建夹具与单测，再动实现**。738 行、无测试的内部实现直接改是 v0.16 里
踩过坑的地方（bounded accept 一接就把 harness 的 KILL 流程弄挂）。

| # | 任务 | 估时 | 验收 |
|---|---|---|---|
| A1 | 内存假传输夹具：实现 `sliver_transport_t` 的 `read/write/close` 回调（环形缓冲 + 可注入"部分写""EAGAIN""对端关闭"），放 `tests/unit/fake_transport.c` | 1.0 d | 夹具能驱动一次完整的 open/data/ack/close 往返 |
| A2 | `test_yamux.c`：帧头编解码、`open_stream` 的 id 单调性、`accept` 的 SYN 处理、**迟到 SYN**（旧 id 的 SYN 不得被当成自己的流）、`go_away` 后拒绝新流 | 1.5 d | 无实现改动的**当前**行为被记录（先固化现状，再改） |
| A3 | 本地 id 判定改**单调判据**（去掉 1024 项环形缓存的别名问题） | 0.8 d | A2 的用例全绿；新增"id 回绕"用例 |
| A4 | `failed`/`go_away` 改平台原子（`sliver_atomic_*`），并明确"谁在什么线程改" | 0.5 d | TSan 可选跑一次无告警；注释写明所有权 |
| A5 | 流表上限行为：达到 1024 时**明确失败**并记 WARN，而不是回收可疑槽 | 0.5 d | 单测：填满表后再 open 返回错误；`inject-config-selftest` 不受影响 |

**W1 出口**：`ctest` ≥ 15 项全绿；`test_yamux` 覆盖迟到 SYN / id 回绕 / 表满；三个 harness 与
四通道 soak 不回退。

## 3. 波次 B：测试覆盖缺口与构建洁净度（W2）

| # | 任务 | 估时 | 验收 |
|---|---|---|---|
| B1 | http-stub 增加 `-Malformed` 模式：坏 chunk 长度（回绕值）、非数字状态行、超长头、截断 body 各一例 | 1.0 d | 每种畸形植入体都必须**报错而不是挂住**，stub 断言日志文本 |
| B2 | 把 `execwConcurrencyCheck` 的"按 id 路由"提取成 stub 的通用 `dispatcher`，`rpcCallRaw`/`rawExchange` 统一走它 | 1.0 d | 两个并发长命令 + 一个 ping 同时进行仍全部正确 |
| B3 | 并发回归用例：`execute --ppid` × 2 + `ping` × 5 同时发，断言 5 个 ping 的 nonce 全部匹配 | 0.5 d | 用例进 harness，marker 列表登记 |
| B4 | GCC 告警清零：`dispatch.c` 的 5 条 `format-truncation`（改成显式长度检查或按字段截断）、2 条 `stringop-truncation`、1 条 `unused-function` | 1.0 d | `-Wall -Wextra` 在 POSIX 构建下 **0 告警**（静态链接 glibc 提示保留并注明理由） |
| B5 | `-Werror` 开关（默认 OFF，门禁里 ON）：`IMPLANT_WERROR` | 0.3 d | `check-all.ps1` 增加一步"POSIX -Werror 构建" |
| B6 | 补 `check-all.ps1` 的 POSIX/ASan 步骤（现在只跑 Windows） | 0.5 d | 一条命令在 Windows 上跑全三平台（通过 WSL 调用） |

**W2 出口**：`check-all.ps1` 覆盖三平台 + 畸形响应 + 并发用例；POSIX 告警 0。

## 4. 波次 C：DNS 块级确认（跨仓，W3）

1.4b 遗留项。**先做评估再动手**，因为它要求 Go 服务端配合，跨仓改动的调试成本高。

| # | 任务 | 估时 | 验收 |
|---|---|---|---|
| C1 | 评估报告：现状（整条消息重发 + 30 s 总预算）在什么网络条件下不够；块级 ack 需要服务端哪些改动（`dns.go` 的 pending 表、ack 语义） | 0.5 d | 文档一节，含"做/不做"的结论 |
| C2 | 若结论为做：implant 侧加"块重传"（单块超时 → 只重问该块，最多 3 次） | 1.0 d | dns-stub 增加"丢一块"模式：丢首块/丢中间块/连续丢 3 次 |
| C3 | 服务端侧改动（Go）：按 `(id, start)` 记录已发送块，允许重复请求命中缓存 | 1.0 d | `dns-stub` 的丢块用例在服务端配合下恢复；Go 测试通过 |
| C4 | 大载荷用例：4 MiB 下载在 60 s 内完成或**明确失败**（不得钉住会话） | 0.5 d | 用例进 dns-stub |

**W3 出口**：要么有 ack+重传且丢块用例通过，要么有明确"不做"的评估与风险登记——不接受半成品。

## 5. 波次 D：运维文档、夜间任务与发版（W4）

| # | 任务 | 估时 | 验收 |
|---|---|---|---|
| D1 | `docs/refactor/39-runbook.md`：现场问题 → 先看哪个日志/字段 → 跑哪条门禁复现（把 §4.5–§4.43 的现场案例整理成索引） | 1.0 d | 至少 10 个已发生案例可查 |
| D2 | 夜间任务定义：`nightly.ps1`（`check-all -WithSoak` + 每次换端口），输出一条结果行；文档写清失败时看什么 | 0.5 d | 连续 3 天有记录 |
| D3 | `-Werror` 与体积门禁进入 `check-all` 默认路径 | 0.3 d | 故意引入一个告警能整体变红 |
| D4 | 发版 v0.18.0：发行说明 + 双仓 tag | 0.5 d | 门禁全绿、tag 就位 |

## 6. 周节奏

| 周 | 内容 | 出口判据 |
|---|---|---|
| W1 | A1–A5 | `test_yamux` 覆盖迟到 SYN / id 回绕 / 表满 |
| W2 | B1–B6 | `check-all` 覆盖三平台；POSIX 告警 0 |
| W3 | C1–C4 | DNS 丢块用例有明确结论（做或不做） |
| W4 | D1–D4 | v0.18.0 发布 |

每周留 0.5 d 缓冲。超期时保出口判据，把该周最后一项顺延。

## 7. 风险

| 风险 | 影响 | 应对 |
|---|---|---|
| 改 yamux 内部（A3/A4/A5） | 高（半开/错帧） | 严格按 A1→A2→A3 顺序；A2 先固化**当前**行为；每步都跑三 harness |
| B2 提取通用分派器 | 中（harness 自身不稳） | 保留旧路径直到新用例全绿；失败可单点回退 |
| C 波次跨仓 | 中（Go 侧改动调试慢） | 先出评估；若结论为"不做"，只登记风险不写代码 |
| 告警清零（B4）动 `dispatch.c` 的 snprintf | 中（可能改坏字符串） | 每处都补断言：截断时**记 WARN**而不是静默；跑 `ls`/`ps`/`grep` 的实机用例 |

## 8. 完成后的样子

- `ctest` ≥ 15 项，含 `test_yamux`（迟到 SYN / id 回绕 / 表满）；
- `check-all.ps1` 在 Windows 上跑完三平台 + 畸形响应 + 并发用例，`-Werror` 默认开启；
- POSIX 构建 `-Wall -Wextra` 0 告警；
- DNS 丢块有明确结论并有用例覆盖；
- 现场问题有 runbook 可查，夜间任务连续 3 天有记录。
