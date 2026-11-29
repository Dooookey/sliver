# 32 · 全量评审 2026-11（会话稳定性 + 扩展健壮性）

评审对象：`implant-cpp` v0.15.1（`93e77d8`）→ 本文件对应 `v0.15.2`。
方法：三路并行人工评审（传输/线缆、RPC/模式、内存/平台）+ 编译器告警 + 动态分析。

## 1. 自动化扫描结果

| 手段 | 结果 |
|---|---|
| MSVC `/W4`（全量重编） | **0 告警** |
| GCC 15 `-Wall -Wextra -Wshadow`（WSL） | 6 条：5 × `-Wmissing-prototypes`（service/registry 编解码缺头文件声明）、1 × `-Wformat-truncation` |
| ASan + UBSan（`IMPLANT_STATIC_LINK=OFF`，9 个单测） | **1 个真缺陷**：`sliver_dns_parse_resolvers` 在读入 `strlen+1` 时越过字符串字面量 1 字节（`test_platform` global-buffer-overflow）。已修（扫描遇 `\0` 停止），修复后 9/9 通过 |
| 四通道长稳 soak（§4.20） | http/https/mtls/dns 各 8–14 轮命令，0 断连 |

> 备注：`-static` 与 `-fsanitize=address` 冲突，sanitizer 构建需 `-DIMPLANT_STATIC_LINK=OFF -DIMPLANT_STATIC_CRT=OFF`。

## 2. 本轮已修复（v0.15.2）

| # | 位置 | 问题 | 影响 |
|---|---|---|---|
| 1 | `src/transport/dns_resolvers.c:31` | 解析器扫描不识别 `'\0'`，调用方传 `strlen+1` 时越界读 | ASan 实锤；DNS 解析器在任何"长度含终止符"的调用下越界 |
| 2 | `src/modes/session.c:175` | 超预算回复发的是**裸 `Response`**，没有 Envelope 包裹与 id | 服务端按 id 找不到等待者 → 操作员仍看到 60 s 超时，而不是"回复太大" |
| 3 | `src/rpc/dispatch.c` 表 | `SLIVER_MSG_PING` 行被关在 `#if defined(_WIN32)` 里（handler 本身可移植） | **POSIX 构建不应答存活探测**，服务端把健康植入体判死 |
| 4 | `src/rpc/dispatch.c` | kill-session / setenv / unsetenv / memfiles 仅有 Windows 定义与表行 | Linux 植入体无法被远程 kill、setenv 静默失效；已补 POSIX 对等实现 |
| 5 | `src/proto/proto.c:15` | `buf_reserve` 的 `len + extra` 可回绕、`cap *= 2` 可死循环 | 长度回绕后小容量 `realloc` + 大 `memcpy` = 堆溢出 |
| 6 | `src/proto/proto.c`（TerminateReq） | `pid` 未校验 `> 0` | POSIX 上 `kill(0)` 会发给整个进程组、`kill(-1)` 发给该用户所有进程 |
| 7 | `src/platform/posix/proc.c` | 同上，缺兜底 | 纵深防御 |
| 8 | `src/platform/win32/exec.c:192` | 环境块 `cap - used - 2` 在 `used == cap-1` 时下溢，`used` 冲出 32 KiB 块 | 堆越界写；环境长度可用 `SetEnv` 精确凑出 |
| 9 | `src/platform/win32/proc.c:283` | `GetTempPathA` 返回值被丢弃 | 失败时 `strlen()` 读未初始化栈，`MAX_PATH - strlen` 下溢后 `snprintf` 写出栈外 |
| 10 | `src/transport/http_session.c` | 批内 `Connection: close` 后仍继续用已释放的 `post_conn` 读响应 | 空指针解引用崩溃（长跑中的"随机掉线"） |
| 11 | `src/transport/http_session.c` | `flush_lock` 懒创建无原子保护 | 两线程首次并发 flush 各建一把锁 → 互斥失效，回到 §4.20 的半批问题 |
| 12 | `src/transport/http_session.c` | `conn_read_headers` 未判空 | 与 #10 叠加时的二次崩溃点 |

回归：Windows `ctest` 9/9、POSIX 构建 + `ctest` 9/9、ASan/UBSan 9/9、`inject-config-selftest`（P0/P2/KILL）、`http-stub -ShellBurst`、`dns-stub` 全绿。

## 3. 未修复的高危发现（按影响排序，进入 v0.16 计划）

### 3.1 HTTPS 读路径（最直接的"长跑掉线"元凶）
- `http_session.c:175-193`：HTTPS 分支从不设置 socket 超时；TLS 层固定 **100 ms**，`WANT_READ` 被当作 EOF。公网 RTT 或服务端处理 > 100 ms 时，每次 poll 都判定超时并 `conn_release` → 每轮重新 TCP+TLS 握手，`poll_timeout_ns`（5 s）完全失效。
- `http_session.c:218-226`：`conn_write_all` 把可重试的 `-2`（EAGAIN / `WANT_READ|WANT_WRITE`）当永久失败，整批请求丢弃且不重发。
- 修法：给 `sliver_tls_t` 增加 `set_recv_timeout()`；`conn_fill/conn_read_exact/conn_read_headers/conn_write_all` 统一"deadline + 可重试码"规则；`-2` 继续等，只有 EOF/硬错误才失败。

### 3.2 yamux 写预算与锁粒度
- `yamux.c:84-107`：`io_write_full` 对 `-2` 重试 **5000 次 × 每次 sleep(1)**，期间持有 `write_lock`（open/write 路径还持 `streams_lock`）。对端一慢，pump/accept/open/close/心跳全部阻塞，会话假死。
- 修法：改时间预算（10 s deadline）+ 指数退避；`send_frame` 的 io 移出 `streams_lock`。
- `yamux.c:660-691/693-736`：accept/read 无 idle deadline，半开链路（NAT 静默丢包）要等 OS 重传上限才被发现。

### 3.3 通道 teardown 与在途发送的 UAF
- `channel_mtls.c:231-246`：`sliver_channel_free` 先释放 yamux/transport，再 `free(m)`，而 detached 的 shell/portfwd worker 可能仍在 `mtls_send` 里。重连必踩。
- 修法：channel 引用计数（send +1/-1），`yamux_free/transport_free` 只在最后一个引用释放。

### 3.4 DNS 大消息与并发
- `channel_dns.c:496-507`：非末块发完即走、无重传，任一分片丢失整条 envelope 静默丢失而 `send()` 仍返回 0。
- `channel_dns.c:324/240/364`：`txid`/`msg_count`/`socks[]`/`established` 无锁，worker 的 send 与 session 的 recv 会互相吞答；`dns_drain_acks` 会丢光在途应答。
- `channel_dns.c:657-709`：按 182 字节串行拉块、无总 deadline，4 MiB 答复 ≈ 2.3 万次往返。

### 3.5 RPC / 模式层
- `dispatch.c:1070`：`execute -o`（`ExecuteWindowsReq`，msg 70）走**同步** `sliver_proc_exec`，子进程活多久 `recv` 就停多久，期间所有并发 RPC 超时。应改为异步 worker（返回 -2，worker 用 `req->id` 回复）。
- `dispatch.c:658`：`file_worker` 只在 `rc == 0` 时回复，cp/mv/chmod/chtimes 的失败**完全静默**（既不回错误也不回 UnknownMessageType）。
- `beacon.c:253/297`：结果队列满即丢 RPC 结果（shell 走阻塞 push，RPC 走非阻塞 push）；发送失败/超限的帧永不淘汰，形成永久队头阻塞——`download` 类大结果在 DNS 下能把 beacon 钉死。
- `beacon.c:164`：`pending_stop()` 只在 selftest 里调用，运行路径从不释放被背压挂起的生产者。
- `shell.c:472`：乱序隧道帧直接丢弃且不缓存，一次丢帧后 tunnel 永久静默；`shell.c:414/421` 线程/内存分配失败时子进程与槽位泄漏。
- `dispatch.c:410`：回复预算只校验 stdout，stderr 与 `start_err` 不受限。
- `dispatch.c:1438`：handler 表纯手工维护，无唯一性/覆盖率约束；`tests/unit` 里**没有任何 rpc/dispatch 测试**。

### 3.6 平台层（其余）
- `win32/exec.c:307`：8 KiB 命令行满后参数被**静默丢弃**（比崩溃更危险：操作员以为执行了 A，实际执行了 B）。
- `win32/exec.c:355`：`PROC_THREAD_ATTRIBUTE_LIST` 成功路径漏 `HeapFree`（每次 `--ppid` 泄漏）。
- `win32/fs.c:371`：`static unsigned char group_sid[256]` 使并发 chown 互相覆盖 SID。
- `win32/fs.c:262`：`(atime + 11644473600) * 10000000` 有符号溢出（UB，时间戳来自服务端）。
- `win32/registry.c:264`：`RequestedHive` 从未参与 `RegSaveKeyExA`，永远导出根 hive；`162` 的 `full[1024]` 拼接不查截断（静默写错键）。
- `posix/net.c:419`：`/proc/net/tcp6` 按 IPv4 解析，IPv6 连接全显示成 `255.255.255.255`。
- `posix/fs.c:113`：`sliver_fs_abspath` 截断不报错（`rm -r` 可能作用到截断后的父路径）。
- `posix/exec.c:35/39`：pipe/fork 失败路径泄漏 fd；`77/218` 捕获模式与 `wait` 无超时（可被用来耗光线程）。
- `posix/exec.c:236`：子进程不收尸，长会话累积僵尸。
- 并发原语：`thread.c:92` destroy 与 wait/signal 无同步（UAF）；`162` join 后指针悬空无 `joined` 标志。

### 3.7 可移植性 / 构建 / 测试
- `cmake/SliverOptions.cmake:29`：平台实现只靠变量选择，两套源文件都没有 `#if defined(_WIN32)` 守卫；`-DSLIVER_PLATFORM_DIR` 会被静默覆盖。
- `tests/CMakeLists.txt:6`：`test_wire`/`test_platform` 被关在 `if(IMPLANT_CRYPTO)` 里，无 crypto 构建零回归。
- `test_wire.c:250`：全部是 happy path，畸形输入零覆盖（长度字段、wire type、field 别名）。
- `proto.h:442`：setenv/unsetenv/execute-windows/chown/procdump/reconfigure 的声明落在 include guard 与 `extern "C"` 之外。
- 死代码：`channel_http.c:381-600` 的旧 `http_roundtrip/http_send/...` 已无调用者但仍带缺陷；`dispatch.c:929` 的旧 `handle_grep` 同样。
