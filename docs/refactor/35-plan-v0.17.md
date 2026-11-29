# 35 · v0.17 开发规划与排期

上一版（v0.16.0）收口了"长时间稳定通信"主线：1.x 传输语义、2.x RPC 健壮性全部完成。
本规划面向 **v0.17**：把剩余的中等危害项、平台层隐患与工程化缺口排成 6 周可执行计划。

基线：`v0.16.0`（implant-cpp `276e525`）。门禁现状：Windows/POSIX `ctest` 11/11、
ASan 11/11、MSVC `/W4` 0 告警、live 8/8、四通道 soak 0 断连。

## 0. 本阶段的取舍

**做**：会造成静默错误、数据损坏、长跑退化或资源泄漏的问题；以及让上述问题能被门禁抓住的测试。

**不做（本阶段）**：新增 C2 传输（wireguard 实现）、并发模型重构、UI/构建器改动。
理由：前者风险高收益不确定，后者与本阶段目标无关。

## 1. 优先级方法

用 `危害 × 触发概率 ÷ 改动成本` 排序，并强制"每修一项必须能落到某个门禁或新测试上"。
由此得到三个波次 + 一个收尾波次：

| 波次 | 主题 | 判据 |
|---|---|---|
| **A（W1–W2）** | 静默错误与数据完整性 | 操作员会看到"成功"但结果是错的 |
| **B（W3–W4）** | 长跑资源与半开状态 | 跑几天才暴露的泄漏/僵尸/退避问题 |
| **C（W5）** | 平台层与可移植性 | 换个工具链/系统就编不过或行为错 |
| **D（W6）** | 工程化收口与发版 | 门禁覆盖、文档、tag |

## 2. 波次 A：静默错误与数据完整性（W1–W2）

| # | 任务 | 位置 | 估时 | 验收 |
|---|---|---|---|---|
| A1 | Windows 命令行 8 KiB 截断改为**显式失败**（现在参数被静默丢弃，操作员以为执行了 A 实际是 B）；`sliver_child_spawn` 同构路径一并处理 | `win32/exec.c:307,455` | 1.0 d | `execute` 用超长 argv → 回到 `Response.Err="command line too long"`；补一条单测覆盖 `append_quoted` 溢出 |
| A2 | `file_worker` 之外的**失败回包**复核：`dispatch.c` 里 `resp_type == 0` 的行（tunnel/shell-resize/kill）失败时不要退化成 `UnknownMessageType`，改为"静默 + LOG_ERROR"显式分支 | `rpc/dispatch.c:1663` | 0.5 d | 抓包/日志确认；`test_rpc_table` 增加"resp_type==0 ⇒ 只能是 fire-and-forget 白名单"断言 |
| A3 | `sliver_terminate_req_decode` 之外的**长度字段防护**：`proto.c` 中所有 `bytes`/`string` 解码统一走"剩余长度校验"，拒绝 `len > 剩余` 与 `len == 0 && wire==2` 的畸形组合 | `proto/proto.c` | 1.0 d | 新增 `tests/unit/test_proto_reject.c`（截断 varint / 超长 len / field 别名 / wire 3-4-7），全绿 |
| A4 | `sliver_buf_put_bytes` 补 `data==NULL && len!=0` 校验；`sliver_buf_free` 复位 `failed` | `proto/proto.c:44,101` | 0.3 d | `test_buf.c`：NULL+len、free 后复用、alloc 失败注入 |
| A5 | HTTP 响应解析硬化：chunked `len+chunk` 溢出、状态行三位数字校验、`Set-Cookie` 大小写不敏感且不受 1 KiB 副本限制 | `http_session.c:485,586,602` | 1.0 d | `http-stub` 增加"畸形 chunk/状态行"用例；正常路径 soak 不回退 |
| A6 | `ls` / `grep` / `download` 的 `static` 命中缓冲加"仅读循环线程"注释与断言，避免将来异步化后静默串台 | `dispatch.c:936,1366` | 0.3 d | 代码注释 + `test_rpc_table` 中登记这些行 |

**W1–W2 出口标准**：A1–A6 全部合入；新增 3 个单测文件；双平台 ctest ≥ 14 项全绿；
`http-stub` 与 `dns-stub` 通过；soak 8/8 不回退。

## 3. 波次 B：长跑资源与半开状态（W3–W4）

| # | 任务 | 位置 | 估时 | 验收 |
|---|---|---|---|---|
| B1 | **重连退避**：固定 60 s → 指数退避 + 抖动；连续失败才计数、成功后**清零**（当前 `attempts` 只增，1000 次后进程自杀） | `modes/implant.c:149` | 1.0 d | 单测覆盖退避序列与清零；soak 中人为断链 5 次仍持续在线 |
| B2 | POSIX 子进程收尸：`sliver_child_free/terminate` 补 `waitpid`；捕获与 `wait` 加超时（现在可被用来耗光线程） | `posix/exec.c:35,77,218,236` | 1.0 d | 单测：1000 次 spawn/free 后 `/proc/self/status` 线程与僵尸数不增长 |
| B3 | POSIX fd 泄漏：pipe/fork 失败路径逐个 close | `posix/exec.c:35,39` | 0.3 d | 单测：注入 `pipe` 失败后 `lsof -p` 计数不变 |
| B4 | yamux 流表回收：一帧读完调用 `sliver_yamux_forget`；`alloc_stream` 的 fallback 只回收"已收到 FIN 且无未读数据"的槽 | `channel_mtls.c:124`, `yamux.c:219` | 1.0 d | 单测：连续 2000 次单向 RPC 后流表不增长；`inject-config-selftest` 通过 |
| B5 | yamux 本地 id 判定改单调判据（去掉 1024 项环形缓存的别名问题）；`failed/go_away` 用平台原子 | `yamux.c:164,300,439` | 0.8 d | 单测覆盖"迟到 SYN"用例 |
| B6 | `sliver_http_session_close` 的阻塞 flush 改"尽力而为 + 1 s 短 deadline"，重连不再被拖 2 分钟 | `http_session.c:1239` | 0.5 d | 重连耗时打点：< 2 s |
| B7 | DNS 拉块总预算（30 s）与块级 ack 评估：先加总预算，ack 窗口留待与服务端一起评估 | `channel_dns.c:657` | 1.0 d | 4 MiB 下载在 60 s 内完成或**明确失败**，不再钉住会话 |

**W3–W4 出口标准**：B1–B7 合入；新增 4 项单测；soak 连续 3 天 nightly 0 断连；
`size-report` 未超 700 KB。

## 4. 波次 C：平台层与可移植性（W5）

| # | 任务 | 位置 | 估时 | 验收 |
|---|---|---|---|---|
| C1 | Windows 句柄/内存：`PROC_THREAD_ATTRIBUTE_LIST` 补 `HeapFree`；`privs.c` 申请长度与传入长度统一；`screenshot.c` 记录 COM 是否由本线程初始化 | `win32/exec.c:355`, `privs.c:163`, `screenshot.c:152` | 0.8 d | 单测/自测：1000 次 `--ppid` execute 后句柄数稳定 |
| C2 | Windows 竞态与溢出：`group_sid` 改局部；`atime` 范围校验；`registry.c` 的 `RequestedHive` 真正生效 + 拼接截断检查 | `win32/fs.c:262,371`, `registry.c:162,264` | 1.0 d | 单测：并发 chown 不串 SID；超长注册表路径返回明确错误 |
| C3 | POSIX 侦察正确性：`/proc/net/tcp6` 按 v6 解析；`sliver_fs_abspath` 截断返回错误；`netmask_prefix` 支持 BSD/macOS | `posix/net.c:280,385,419`, `fs.c:113` | 1.0 d | 单测：tcp6 地址正确渲染；超长路径报错 |
| C4 | 平台守卫与构建参数：`src/platform/{win32,posix}/*.c` 顶部加 `#if`；`SLIVER_PLATFORM_DIR` 改 CACHE 并校验取值 | `cmake/SliverOptions.cmake:29` | 0.5 d | 故意把两套源码同时加入构建 → CMake 直接报错而不是重复符号 |
| C5 | 测试门调整：`test_wire`/`test_platform` 移出 `if(IMPLANT_CRYPTO)`；补 `-Werror` 可选开关（默认 OFF） | `tests/CMakeLists.txt:6` | 0.3 d | 无 crypto 构建也跑这些测试 |

**W5 出口标准**：C1–C5 合入；双平台 + ASan 全绿；`/W4` 与 `-Wall -Wextra` 无新增告警。

## 5. 波次 D：工程化收口与发版（W6）

| # | 任务 | 估时 | 验收 |
|---|---|---|---|
| D1 | soak 收敛为 `tests/scripts/soak.ps1 -Listener <x> -Minutes N`，四通道 nightly | 1.0 d | 连续 3 天 nightly 记录：0 断连、0 淘汰、会话 id 恒定 |
| D2 | 门禁固化：`size-report -MaxBytes 700000`、`ctest`、三个 harness 组成一条 `check-all.ps1` | 0.5 d | 一条命令出结论，CI/本地一致 |
| D3 | 清理死代码：`channel_http.c` 旧 roundtrip 实现、`dispatch.c` 旧 `handle_grep`、`rpc.h` 里不存在的 `sliver_rpc_handle_execute` 声明、`proto.h` guard 外的声明 | 0.5 d | 编解码无回归；头文件重复包含测试通过 |
| D4 | 文档：`docs/refactor/36-add-handler.md`（新增 handler 的 9 步清单：msg 号、编解码、表行、能力位、预算、平台桩、测试、CMake、文档） | 0.5 d | 按清单走一遍最小示例能编译并进 ctest |
| D5 | 发版 v0.17.0：release notes + 双仓 tag | 0.5 d | 门禁全绿、tag 就位 |

**W6 出口标准**：v0.17.0 tag 就位；nightly 有 3 天数据；`check-all.ps1` 可一键复现发版门禁。

## 6. 每周节奏与缓冲

| 周 | 内容 | 出口判据 |
|---|---|---|
| W1 | A1–A4 | 新增 3 个单测；ctest ≥ 13 项全绿 |
| W2 | A5–A6 + 缓冲 | `http-stub` 畸形用例通过；soak 不回退 |
| W3 | B1–B3 | 退避/僵尸/fd 单测通过 |
| W4 | B4–B7 + 缓冲 | 流表不增长；DNS 下载有明确结局 |
| W5 | C1–C5 | 双平台 + ASan 全绿，无新增告警 |
| W6 | D1–D5 | v0.17.0 发布 |

**缓冲**：每周预留 0.5–1 d。若某周任务超期，优先保波次出口标准，把该周最后一项
顺延到下一周的缓冲里，不挤压下一波次。

## 7. 风险与应对

| 风险 | 影响 | 应对 |
|---|---|---|
| A1/A5 触及命令构造与 HTTP 解析，回归面宽 | 高 | 每项改动后立即跑 `http-stub` + live 8 组合；不可只跑单测 |
| B4/B5 改 yamux 流表与 id 判定 | 高（可能引入新的半开） | 先加单测（迟到 SYN、2000 次单向 RPC）再改实现；`inject-config-selftest` 作为兜底 |
| B7 的块级 ack 需要服务端配合 | 中 | 本阶段只做"总预算"，ack 窗口单独立项，避免跨仓阻塞 |
| POSIX 侧（B2/B3/C3）只能在 WSL 验证 | 中 | 单测用 `/proc/self` 计数；不接受"只编过没跑过" |
| 现场再次出现新问题 | 中 | 保留 v0.16.1 热修窗口：任何 P0 现场问题优先插入当周，其余顺延 |

## 8. 本阶段完成后的样子

- 双平台 ctest ≥ 16 项、ASan 全绿、`/W4` 与 `-Wall -Wextra` 无新增告警；
- nightly 连续 3 天：四通道 0 断连、0 淘汰、DNS 大下载有明确结局；
- 平台层无已知的静默截断/竞态/泄漏；
- 新增 handler 有 9 步清单，照做即可进 ctest；
- 发版门禁一条命令可复现。
