# v0.17.0 发行说明

主题：**输入硬化与长跑工程化**。v0.16 解决"跑起来会掉线"，这一版解决"跑起来会静默出错"
以及"改错了能不能被门禁抓住"。

## 相对 v0.16.0 的改动（9 个提交，4 个波次）

### 波次 A：静默错误与数据完整性

| 改动 | 原来的行为 |
|---|---|
| Windows 命令行超长**显式失败**（`sliver_build_cmdline` + 6 条单测） | 参数被静默丢弃，实际执行的是另一条命令 |
| fire-and-forget 行失败不再回 `UnknownMessageType` | 等于跟服务端说"我不认识这条消息"，真实失败被藏起来 |
| protobuf 输入硬化：varint 10 字节上限、field 0 / `>2^29-1` 拒绝、wire 3/4/6/7 拒绝 | 超范围字段号被 `uint32` 截断**别名**成合法字段（解析器差异） |
| `buf_put_bytes` 拒绝 `NULL + len`；`buf_free` 复位 `failed` | `memcpy(NULL)` 崩溃；缓冲区失败后永久"中毒" |
| HTTP chunked 加法式上限、状态行三位数字校验、`Set-Cookie` 大小写不敏感且不受 1 KiB 副本限制 | chunk 长度回绕后 `memcpy` 写 NULL；坏状态行静默丢响应；晚到的 cookie 导致后续 403 |

新增测试：`proto_reject`（13 条断言）、`test_platform` 的命令行 6 条断言、`rpc_table` 的
fire-and-forget 白名单断言。

### 波次 B：长跑资源与半开状态

| 改动 | 原来的行为 |
|---|---|
| 重连**指数退避**（上限 16× 且 ≤15 分钟），健康会话（rc==0 或运行 ≥60 s）清零计数 | 固定 60 s、计数只增：累到 1000 次后**进程自行退出** |
| POSIX 捕获 60 s 超时 + SIGKILL、`waitpid` 改 WNOHANG + 5 s、terminate/free 收尸 | `sleep 100000` 能把 worker 线程永久钉住；每个 shell 留一个僵尸 |
| POSIX pipe/fork 失败路径逐级关 fd（新增"100 次 spawn/free 后 fd 计数不变"断言） | 每次失败漏 2–4 个描述符 |
| mtls 读完一帧立即 `forget` 流槽 | 1024 项表填满后回收**仍有未读数据**的槽（错帧来源） |
| `session_close` 的 flush 压到 1 s | 重连路径上一次 teardown 可卡几分钟 |
| DNS 下游载荷 30 s 总预算 | 4 MiB 载荷约 2.3 万次往返，会把会话钉住 |

新增测试：`reconnect_backoff`（9 条断言）。

### 波次 C：平台层与可移植性

| 改动 | 原来的行为 |
|---|---|
| `PROC_THREAD_ATTRIBUTE_LIST` 两条路径都 `HeapFree` | 每次 `execute --ppid` 漏一份堆块 |
| `chown` 的 `group_sid` 改局部 | 并发 chown 互相覆盖 SID，把文件设成别人的组 |
| `settimes` 时间戳范围校验 | 越界时有符号溢出（UB），写入随机日期 |
| `/proc/net/tcp6` 按 v6 解析并渲染 8 组 | IPv6 地址全是错的（按 v4 解析、只打印前两字） |
| `abspath` 绝对路径不再静默截断 | 返回被截断的路径 |
| 24 个平台源文件加 `#error` 守卫 | 两套源码同时进构建会在链接期炸出一堆重复符号 |
| `SLIVER_PLATFORM_DIR` 改 CACHE + 取值/目录校验 | 打错字会编出一个没有平台源码的植入体 |
| `test_wire`/`test_platform` 移出 `IMPLANT_CRYPTO` 门 | 关掉 crypto 就不跑这两套 |

### 波次 D：工程化

- **`tests/scripts/soak.ps1`**：`-Listener | -All -Minutes N`，判据改为**唯一标记文件**（旧判据
  "输出里出现 System32" 会假失败）。已做**负向验证**：把断言改成不可能匹配的名字后
  `iter 1/1 : NO OUTPUT`、`fail=1`、退出码 1。
- **`tests/scripts/check-all.ps1`**：一条命令跑 ctest + 三个 harness + 体积门禁，
  `-WithSoak` 追加四通道 soak；任一步失败则整体非零。
- **`docs/refactor/36-add-handler.md`**：新增 RPC handler 的 9 步清单（含 4 条真实反例）。
- 死代码：删掉未使用的 `handle_grep` 与 `rpc.h` 里不存在的 `sliver_rpc_handle_execute` 声明。
  `channel_http.c` 经核对**仍是活代码**（`channel.c` 在用 `sliver_channel_http_dial`），未删。

## 门禁与数据

| 项目 | 结果 |
|---|---|
| Windows / POSIX（WSL, gcc 15）/ ASan+UBSan `ctest` | **13/13 · 13/13 · 13/13** |
| MSVC `/W4` | 0 告警 |
| `inject-config-selftest` | P0/P2 + SHELL order + EXECW + KILL |
| `http-stub -ShellBurst` / `dns-stub` | 通过 |
| soak（新脚本，标记文件判据） | http/https/mtls/dns 各通过，0 断连 |
| 体积（`config/dev.json`） | session 693,760 B / beacon 695,808 B（门禁 700,000） |

## 升级提示

- 配置格式未变，旧 `generate-cpp` 参数继续可用。
- 超长命令行现在会**报错**而不是执行截断版本；需要传大量参数时改用脚本文件。
- `--ppid` 长跑不再累积堆块；`screenshot` 的 COM 登记仍是已知遗留项（见 `33-roadmap`）。
- 发版门禁：`tests/scripts/check-all.ps1 -WithSoak`。
