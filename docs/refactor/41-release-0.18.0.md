# v0.18.0 发行说明

主题：**把"没有测试兜底的地方"补上**。v0.17 修的是已知缺陷，这一版修的是**测试与门禁本身**：
738 行零单测的多路复用器现在有夹具、有断言；门禁从"我记得跑哪几条"变成一条命令；GCC 告警清零。

## 相对 v0.17.0 的改动（8 个提交，3 个波次）

### 波次 A：yamux 有兜底之后再改

| 改动 | 说明 |
|---|---|
| **内存假传输夹具** `tests/unit/fake_transport.{h,c}` | 实现 yamux 期望的 read/write 回调，可注入"暂时无数据"(-2)、干净 EOF、部分写、写失败 |
| `ctest yamux_units`（**35 条断言**） | 出站 open(SYN)/write(DATA)/close_write(FIN)、流 id 步进、空闲 pump 语义、go-away、**入站 ack/data/fin→载荷→EOF**、超长帧快速失败、迟到 SYN、表满耗尽 |
| **本地 id 改单调判据** | 去掉 1024 项环形缓存：偶数为对端、奇数且 `< next_stream_id` 为本地；迟到帧不再被误判成对端新流；结构体缩小 4 KiB |
| `failed`/`go_away` 原子化 | 新增 `sliver_atomic_int_t`（Windows `Interlocked*` / POSIX `__atomic_*`） |
| 流表耗尽显式失败 | 只回收"双向完成且已排空"的槽，否则 WARN + `NULL`；对端发起的流回 RST |

**过程中抓到的真 bug**：`sliver_atomic_int_t` 最初用 `volatile long`，在 LP64 上是 8 字节而
CAS 的 `expected` 是 4 字节 `int` —— **每次 CAS 越界写 4 字节**（栈腐蚀）。`-Werror` 构建发现的。

### 波次 B：测试覆盖缺口与构建洁净度

| 改动 | 说明 |
|---|---|
| `http-stub -Malformed` | 五种畸形响应：坏 chunk 长度、非数字状态行、32 KiB 单头、截断 body、非 HTTP；断言"报错且不派发任务" |
| 提取通用按 id 分派 `tests/mtls-testserver/dispatch.go` | 独占 `AcceptStream`、按 envelope id 路由、无人等的帧进有界队列；`execwConcurrencyCheck` 改用它（净减约 40 行） |
| `dispatch.c` 告警 9 → 0 | `snprintf` 替代 `strncpy`、错误文本显式精度 `%.*s`、删除孤儿 `grep_file()` |
| `IMPLANT_WERROR` 按目标启用 | 仅 `sliver_core` 开启；POSIX 全量 `-Werror` 构建通过 |
| 顺带修复 | `proto.c` 5 个缺原型、`posix/net.c` 的 `v6` 未传递与 `%u` 截断、`posix/fs.c` 3 处路径截断 |

### 波次 C：门禁工程化

| 改动 | 说明 |
|---|---|
| `check-all.ps1` 扩到 **11 步** | ctest、三个 harness、体积门禁、**4 种畸形响应**、**POSIX ctest**、**ASan ctest**、**POSIX `-Werror` 构建** |
| 端口硬化 | 每步前清理遗留 stub；`Assert-PortFree` 预检；默认基端口 9990 → **15000**（10010 曾被占用，表现为 DNS 会话建立失败） |
| `soak.ps1` | `-Listener/-All/-Minutes`，判据改为**唯一标记文件**；已做负向验证（断言不可能匹配 → `NO OUTPUT` + exit 1） |
| `nightly.ps1` | `check-all` + 四通道 soak，每次**一行**写入 `build/nightly.log`，基端口按日期轮换 |
| `docs/refactor/40-runbook.md` | 症状 → 先看什么 → 哪条门禁复现（覆盖 §4.6–§4.52 的全部现场案例） |

## 门禁与数据

| 项目 | 结果 |
|---|---|
| Windows `ctest` | **14/14**（`yamux_units` 35 条断言） |
| POSIX `ctest`（WSL, gcc 15） | **14/14** |
| ASan + UBSan | **14/14** |
| POSIX `-Werror` 全量构建 | 通过 |
| `check-all.ps1`（11 步） | **PASSED（exit 0）** |
| MSVC `/W4` | 0 告警 |
| 体积 | session 693,760 B / beacon 695,808 B（门禁 700,000） |

## 已完成的评估

`docs/refactor/39-dns-block-ack.md`：DNS 块级确认**只改植入体侧**。服务端
`OutgoingRead(msgID,start,stop)` 支持任意区间、`PendingEnvelope.Insert` 幂等，因此
"需要服务端配合"的原判断作废。收益是"丢一块"的代价从整条降到一块（1% 丢包下上游 321 次
重发 → 期望 3.2 次，下游从"必丢"→ 多 3 次查询）。实现留到 v0.19。

## 已知遗留

| 项 | 说明 |
|---|---|
| 桩侧 accept 迁移 | 并发用例（2 长命令 + 5 ping）需先把 11 个读取点一次性迁到 router（§4.51 记录了三轮失败的原因） |
| DNS 块级重传 | 评估完成（§4.52），实现待做 |
| `screenshot` COM 登记 | 未修 |
| `channel_http.c` 内部旧辅助函数 | 未清理 |

## 升级提示

- 配置格式未变；`generate-cpp` 参数未变。
- 超长命令行在 Windows 上会**报错**而不是截断执行（v0.17 起）。
- 发版门禁：`tests/scripts/check-all.ps1`；夜间：`tests/scripts/nightly.ps1`。
