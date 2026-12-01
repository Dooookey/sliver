# v0.19.0 发行说明

主题：**DNS 块级重传**。v0.18 把"没有测试兜底的地方"补上，这一版兑现了评估报告
（`39-dns-block-ack.md`）的结论：**丢一块的代价从整条消息降到一块**，并且有端到端证明。

## 相对 v0.18.0 的改动（5 个提交）

### DNS 块级重传（`channel_dns.c`）

| 方向 | 改动 | 效果 |
|---|---|---|
| 下游 | 每块最多 3 次重试（50/100/150 ms 退避），受 30 s 总预算约束；全失败丢帧并**返回 idle**（不再拖死会话） | 一次丢块从"消息丢失"变成"多问几次" |
| 上游 | 最后一块最多问两次，仍失败才走原来的整条重发兜底 | 末块丢失从重发 300+ 查询变成重问 1 次 |

**顺带修掉一个静默损坏**：`sliver_dns_msg_decode` 对**空输入**返回成功（零值消息）。
NXDOMAIN 的应答没有 TXT 记录，于是"丢块"被当成 0 字节的块静默跳过。现在每次尝试都校验
`chunk_resp_len != 0`、`chunk.id/start/stop` 与请求一致、`chunk.data_len == stop - start`。

### 端到端证明（写进发版门禁）

`STUB_DROP_BLOCK=<k>` 让 DNS stub 对 `start=0` 这块的**前 k 次请求**都回 NXDOMAIN。
`k=3` 时（正好耗尽 `dns_ask` 的 3 次内部尝试）：

```
桩：      DROP BLOCK #1 / #2 / #3  →  第 4 次请求被正常服务
植入体：  asking block (attempt 1/3)
          block 0/136 failed (attempt 1/3), retrying
          asking block (attempt 2/3)  →  成功；消息仍完成、链路未断
```

`check-all.ps1` 新增第 10 步 `dns block retry (drop 3)`，默认运行——**发版门禁本身在验证块级重试**。

### 并发用例进门禁

`mtls-testserver` 改为**会话尾部唯一 router**（串行用例结束后创建，`execw` 与 `concurrency`
共用，永不 Close），`Await` 拆成 `Register → send → Wait`。三处 `newRouter` 的孤儿
accept goroutine 曾互相抢流，这个问题就此消失：

```
P2 EXECW ok: ping answered in 2ms while a ~8s execute-windows was running
P2 CONCURRENCY ok: 5/5 pings answered (slowest 12ms) while two execute-windows ran
```

`P2 CONCURRENCY ok` 已加入 harness 断言，`STUB_CONCURRENCY` 开关删除。

### 其余修正

- **`screenshot.c` COM 引用计数**：`CoInitializeEx` 返回 `RPC_E_CHANGED_MODE` 时不计引用，
  原来仍会 `CoUninitialize()`，把别的代码初始化的 COM 拆掉。现在只在**我们**初始化成功时反初始化。
- **`nightly.ps1 -WithSoak`**：嵌套 `powershell` 的 stdout 会丢，改为
  `Start-Process -Wait -RedirectStandardOutput` 到日志再解析；四个通道的结果行都能捕获。

## 门禁与数据

| 项目 | 结果 |
|---|---|
| Windows / POSIX / ASan `ctest` | **14/14 · 14/14 · 14/14** |
| POSIX `-Werror` 全量构建 | 通过 |
| `check-all.ps1` **12 步** | **PASSED（exit 0）** |
| `inject-config-selftest` | P0/P2 + SHELL order + EXECW + **CONCURRENCY** + KILL |
| `dns-stub-selftest`（默认 / `-DropBlock 3`） | 通过 |
| 体积 | session 693,760 B / beacon 695,808 B（门禁 700,000） |

## 已知问题（如实记录）

| 项 | 说明 |
|---|---|
| nightly 内 DNS soak | `nightly.ps1 -WithSoak` 时 dns 通道 0/5，而单独 `soak.ps1 -Listener dns` 通过；疑似端口/残留监听，待下轮定位（`build/nightly-soak.log` 有完整记录） |
| HTTP 畸形响应的自动化 | 已有 4 种（bad-chunked / bad-status / short-body / garbage）在门禁里，`huge-header` 未进默认路径 |
| DNS 上游块级重发 | 只做了"末块重问两次 + 整条兜底"，按块重传仍是规划项 |

## 升级提示

- 配置与 `generate-cpp` 参数未变。
- DNS 大输出仍然建议 `execute --output <file>` + `download`；单条消息预算 48 KiB，下游总预算 30 s。
- 发版门禁：`tests/scripts/check-all.ps1`；夜间：`tests/scripts/nightly.ps1`（`-WithSoak` 追加四通道 soak）。
