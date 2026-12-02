# v0.20.0 发行说明

主题：**把 v0.19 埋下的坑挖出来，并让门禁说真话**。v0.19 的 DNS 块级重传代码本身没问题，
但它引入的**过严校验**与**夹具比真实对端更慷慨**叠加，造成"stub 全绿、真实链路全红"。
这一版修掉了根因，并把可观测性补上。

## 相对 v0.19.0 的改动（4 个提交）

### 1. DNS 下游拉块的真正根因（v0.19 引入的真 bug）

`DATA_TO_IMPLANT` 的回复在真实服务端里是：

```go
respData, _ := proto.Marshal(&dnspb.DNSMessage{ Start: msg.Start, Data: data })
```

**只带 `Start` 和 `Data`**。而 v0.19 我加的校验要求 `chunk.id == manifest.id && chunk.stop == stop`
——把每一个块都判成非法：重试 3 次 → 丢弃消息 → 命令"无输出"。

| 侧 | 修复 |
|---|---|
| 植入体 | 校验回到协议事实：`data_len == stop-start` 必须成立；`start/stop/id` **仅在对端填了（非 0）时**才要求一致 |
| 夹具 | stub 的块回复改为**与真实服务端一致**（只填 `Start` + `Data`），这类偏差以后会被夹具测试抓住 |

### 2. nightly 自身的"绿色但空转"

修完植入体后 nightly 仍不写日志行、却以 0 退出。加上 `catch` 后立刻暴露：
`$Matches` 只由 `-match` 填充，而 `Select-String` 返回 `MatchInfo` 对象 → null → 抛异常 →
`finally` 执行 → 以 0 退出。

| 位置 | 改动 |
|---|---|
| 结果解析 | 改用 `$_.Matches[0].Groups[n].Value` |
| 脚本骨架 | 新增 `catch`：记录 `FAIL exception: ...` 并 `exit 1`——异常再也不能伪装成功 |

**证据**（连续三次）：

```
2026-12-02T20:42:30  PASS  gates=ok  soak=http:5/5,https:5/5,mtls:5/5,dns:5/5  port=16120
2026-12-02T21:08:00  PASS  gates=ok  soak=http:5/5,https:5/5,mtls:5/5,dns:5/5  port=16280
2026-12-02T21:30:47  PASS  gates=ok  soak=http:5/5,https:5/5,mtls:5/5,dns:5/5  port=16320
```

### 3. 门禁补齐

- **`huge-header` 进默认路径**（第五个畸形模式）；
- **header 上限显式化**：上限本就在（`HTTP_SESSION_CONN_BUF = 8192`，`conn_fill()` 满即失败），
  但对外表现为 "EOF"。现在命中上限打
  `[warn] http-c2: response headers exceed 8192 bytes (N buffered), refusing`，
  现场可区分"头过长"与"链路断了"；
- **上游块级重发**：非末块 `sendto` 失败时只重发该块一次（服务端按 `Start` 幂等），
  代价从整条 ~300 次查询降到 1 次。

### 4. 可观测性

| 通道 | 打点 |
|---|---|
| yamux | 每 512 次分配记 `N streams allocated, used/1024 slots, refused`；`alloc_total`/`alloc_refused` 进单测断言 |
| DNS | 每次载荷拉取记 `payload N bytes in M block(s), R retries, T ms` |

## 门禁与数据

| 项目 | 结果 |
|---|---|
| `check-all.ps1` **13 步** | **PASSED** |
| Windows / POSIX / ASan `ctest` | 14/14 · 14/14 · 14/14 |
| POSIX `-Werror` | 通过 |
| `yamux_units` 断言数 | **37 条**（新增两个计数器断言） |
| nightly 连续 3 次 | **PASS ×3**，四通道每次 5/5 |
| 体积 | session 693,760 B / beacon 695,808 B（门禁 700,000） |

## 明确不做（附理由）

**上游 in-transit 丢块的可观测性**：上游块是 fire-and-forget，块在传输中丢失时植入体**看不见**——
服务端只对末块回 ack，且 ack 不含"缺哪些区间"。要测/修它需要协议扩展（服务端报告缺失区间）。
本版的块级重发只覆盖**本地发送失败**（`sendto` 出错）。已列入 v0.21 协议提案。

## 已知问题

| 项 | 说明 |
|---|---|
| DNS 上游丢块 | 见上，需协议扩展 |
| `nightly.ps1` 单次运行约 12 分钟 | check-all 6 分钟 + 四通道 soak 5 分钟；作为夜间任务可接受 |

## 升级提示

- 配置与 `generate-cpp` 参数未变；
- DNS 下游单条消息 48 KiB、总预算 30 s 不变；
- 发版门禁：`tests/scripts/check-all.ps1`；夜间：`tests/scripts/nightly.ps1 -WithSoak`。
