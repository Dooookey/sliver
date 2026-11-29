# 33 · 后续开发规划（v0.16 → v0.17）

依据：`32-code-review-2026-11.md` 的高危清单 + 现场四个问题（beacon 任务、DNS 上线、exec 无输出、http(s) 长稳）。
排序原则：**先说清"会不会掉线/丢命令"，再补功能**。每项都带验收标准，可直接落成任务。

## 0. 现状基线（v0.15.2）

- 产物：session 684 KB / beacon 684 KB（`config/dev.json`，TLS 1.3-only）。
- 门禁：Windows `ctest` 9/9、POSIX `ctest` 9/9、ASan/UBSan 9/9、`inject-config-selftest`、`http-stub`（含 `-ShellBurst`）、`dns-stub`、四通道 soak、`size-report`。
- MSVC `/W4` 0 告警；GCC `-Wall -Wextra` 6 条（5 条缺原型 + 1 条 `-Wformat-truncation`）。

## 1. v0.16 — 传输稳定性（本轮评审的高危项）

### 1.1 HTTP/TLS 超时模型（最高优先）
改造 `src/transport/http_session.c` + `src/transport/tls_client.c`：
- 给 `sliver_tls_t` 加 `set_recv_timeout/set_send_timeout`，与明文 socket 对齐；
- 引入统一 `io_deadline`：`conn_fill / conn_read_exact / conn_read_headers / conn_write_all` 把 `-2` 当"继续等"，只有 `EOF/硬错误/超 deadline` 才失败；
- poll 空闲（`-2`）**不释放**连接（当前每轮重建 TCP+TLS）；
- 批量 flush 的单帧响应 deadline 5 s、整批预算 20 s，失败保留队列重试一次（不 `pending_clear`）。

**验收**：`https` soak 30 分钟 0 断连；注入 200 ms RTT（`clumsy`/`tc netem`）后仍 0 断连；日志中不再出现每 100 ms 一次的 `read -> -2` 循环。

### 1.2 yamux 写预算与锁粒度
- `io_write_full` 改时间预算（10 s）+ 退避，去掉 5000 次计数；
- `send_frame` 的 io 移出 `streams_lock`；
- accept/read 加 idle deadline（2× 心跳），半开链路可检出；
- 本地流判定改单调判据（不再依赖 1024 项 `local_ids` 环形缓存）。

**验收**：`mtls` soak 30 分钟 0 断连；对端停读 15 s 后会话仍能在超时后重连（不假死）；`inject-config-selftest` 全绿。

### 1.3 通道生命周期引用计数
`channel_mtls.c` / `channel_dns.c` / `channel_http.c`：channel 结构加原子 refcount，`send` 进入 +1、退出 -1，`yamux_free/transport_free` 在最后一个引用释放。teardown 与 detached worker 的 UAF 消除。

**验收**：`live -All` 8/8；重连 20 次（脚本强杀会话）无崩溃；ASan 下跑 soak 无 UAF 报告。

### 1.4 DNS 通道可靠性
- 分块发送引入窗口 ack（保留最近 k 块 qname 重传），`send()` 只在末块收到 ack 后返回 0；
- `dns_chan_t` 加会话锁（send/recv 串行），或每线程独立 socket + txid 空间；
- `dns_drain_acks` 只丢弃**过期** txid，不清在途应答；
- 拉块加总预算（30 s），超预算丢消息而不是钉住 session 线程。

**验收**：`dns` soak 20 分钟 0 断连；人为丢 5% 分片（stub 注入）时消息仍能送达；4 MiB 下载在 60 s 内完成或明确失败。

## 2. v0.16 — RPC / 模式健壮性

| 任务 | 位置 | 验收 |
|---|---|---|
| `execute -o` 改异步 worker | `dispatch.c:1070` | 长命令执行期间并发 `ls`/`pwd` 不超时 |
| `file_worker` 失败必须回包 | `dispatch.c:658` | cp 到不存在目录 → 操作员看到 `Response.Err`，不是超时 |
| beacon 队列：RPC 结果保底配额 + 超限帧淘汰 + 运行期 `pending_stop` | `beacon.c:253/297/164` | 一次 check-in 内 100 个结果不丢；超限帧 3 轮后淘汰并记 WARN |
| shell 乱序帧缓存（128 帧窗口）+ 丢帧阈值 | `shell.c:472` | 人为丢 1 帧后 shell 自动续传，不再永久静默 |
| 回复预算覆盖 stderr + `start_err` | `dispatch.c:410` | DNS 下大 stderr 命令回明确错误 |
| `ls` 条目数按预算反推 | `dispatch.c:82` | DNS 下大目录回"结果被截断"而非超时 |
| 新增 `tests/unit/test_rpc_table.c` | `tests/` | 断言 `req_type` 唯一、每行 `fn != NULL`、`SLIVER_MSG_*_REQ` 全覆盖 |

## 3. v0.17 — 平台层与扩展性

- **Windows**：命令行静默截断改显式失败（`exec.c:307`）；`PROC_THREAD_ATTRIBUTE_LIST` 补 `HeapFree`（`355`）；`group_sid` 改局部（`fs.c:371`）；时间戳范围校验（`fs.c:262`）；`registry.c:264/162` 的 `RequestedHive` 与截断检查。
- **POSIX**：`/proc/net/tcp6` 解码（`net.c:419`）；`sliver_fs_abspath` 截断报错（`fs.c:113`）；pipe/fork 失败回收 fd（`exec.c:35/39`）；捕获与 `wait` 加超时（`77/218`）；子进程收尸（`236`）。
- **并发原语**：`thread.c` 的 destroy/join 契约（`92/162`）加 `joined` 标志与引用计数说明。
- **构建**：`src/platform/{win32,posix}/*.c` 顶部加平台守卫；`SLIVER_PLATFORM_DIR` 改 `CACHE` 并校验取值；`test_wire`/`test_platform` 移出 `if(IMPLANT_CRYPTO)`。
- **死代码**：删除 `channel_http.c` 旧 roundtrip 实现与 `dispatch.c` 旧 `handle_grep`，避免被照抄。
- **协议健壮性测试**：`test_proto_reject.c`（截断 varint / 长度越界 / field 别名 / wire type 3-4-7 / 33 个参数 / pid=0 与 0xFFFFFFFF）；`test_buf.c`（`NULL+len`、free 后复用、alloc 失败注入）。
- **扩展新 handler 的清单**固化进 `docs/refactor/34-add-handler.md`（msg 号、proto 编解码、表行、能力位、预算、平台桩、测试）。

## 4. 长跑工程化（贯穿）

1. **soak 进 CI**：`build/probe-soak.ps1` 收敛成 `tests/scripts/soak.ps1 -Listener <x> -Minutes 15`，四通道 nightly；判定"0 断连 + 会话 id 不变 + 每轮命令有回显"。
2. **半开链路检测**：应用层 keepalive（心跳已有）+ 连续 N 次 poll 无应答即重建会话；重连退避改指数 + 抖动，**成功后计数清零**（`implant.c:149` 目前 60 s 固定、1000 次后退出进程）。
3. **体积门禁**：`size-report.ps1 -MaxBytes 700000` 进 CI。
4. **告警门禁**：MSVC `/W4` + GCC `-Wall -Wextra` 作为提交前检查；`-Werror` 视情况开启。

## 5. 建议的开发节奏

| 周 | 内容 | 出口标准 |
|---|---|---|
| W1 | 1.1 HTTP/TLS 超时模型 + 1.3 引用计数 | https/mtls soak 30 min 0 断连；ASan soak 无报告 |
| W2 | 1.2 yamux 预算 + 1.4 DNS 可靠性 | `live -All` 8/8 + DNS 丢包注入通过 |
| W3 | 第 2 节 RPC 项 + `test_rpc_table` | 并发命令不超时；表测试进 ctest |
| W4 | 第 3 节平台层 + 畸形输入测试 | 双平台 ctest 全绿 + ASan 全绿；无新增告警 |
| W5 | 长跑工程化 + 文档 + v0.17 tag | nightly soak 上线，`-MaxBytes` 门禁生效 |
