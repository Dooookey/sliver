# 107 - 模式矩阵验收（Release / Debug 两种编译）

> 2026-12-14 建立。目的：到目前为止的真机验收全部在 **Debug 日志构建**（`[debug]` 行存在）下完成；
> 本矩阵要求覆盖 **Release 构建**（`LOG_DEBUG` 被编译掉），并横跨 4 种传输模式与 4 类负载。
> 每格只需一条代表命令，跑完把结果填进 4 节表格即可。

## 1. 两种构建变体

`LOG_DEBUG` 的开关在 `include/sliver/log.h`：

```c
#if defined(SLIVER_DEBUG_LOG) && SLIVER_DEBUG_LOG
#define LOG_DEBUG(...) sliver_log_write(...)
#else
#define LOG_DEBUG(...) ((void)0)     /* Release：调试行被编译掉 */
#endif
```

| 变体 | 生成方式 | 日志特征 | 用途 |
|---|---|---|---|
| **Debug**（此前所有验收） | 服务端 `generate --debug` / CMake `-DIMPLANT_DEBUG_LOG=ON` | 有 `[debug]` 行（yamux/frame/tunnel 细节） | 排障 |
| **Release**（本次必测） | 服务端 `generate`（不带 `--debug`）/ CMake 默认 | 只有 `[info] [warn] [error]` | 实际投放 |

**Release 下必须仍然可见的关键行**（否则等于丢失现场信息）：

- `session: registered as <NAME> (<os>/<arch>, pid N)`
- `shell: PTY <WxH> for <path> (pid=N)` / `shell: tunnel … opened (… pty=1)`
- `download: … exceeds the N byte limit of one response`
- `upload: <→` 失败原因（如 `exists, but the overwrite flag was not set`）
- `socks: tunnel N relay to host:port open`

## 2. 构建与下发（Release）

```cmd
:: 服务端已有；Release 植入体由控制台生成，注意不要带 --debug
[server] sliver > profiles new --mtls 192.168.109.1:8888 --format shellcode --os linux ...
[server] sliver > generate --mtls 192.168.109.1:8888 --os linux --arch amd64 --save /tmp/rel_linux
[server] sliver > generate --mtls 192.168.109.1:8888 --os windows --arch amd64 --save C:/rel_win.exe
```
> 校验：Release 植入体启动后**不应**出现 `[debug] yamux:` 行；若出现说明仍在 Debug 构建。

## 3. 矩阵（4 模式 × 4 类）

| 类 \ 模式 | session+mtls | session+http | session+dns | beacon+mtls |
|---|---|---|---|---|
| **A 小请求/小响应** | `whoami` | `whoami` | `whoami` | `whoami`（异步取回） |
| **B 小请求/大响应** | `ls /usr/lib` | `ls /usr/lib` | `ls /usr/lib`（关注是否报超限） | `ls /usr/lib`（结果在 task 里） |
| **C 大请求/小响应** | `upload <5 MiB 文件>` | 同 | 同（DNS 单信封 48 KiB，应明确报错而非截断） | 同 |
| **D 长时/流式** | `shell`（PTY）+ `download` 300 MiB 分片 | `download` 300 MiB | `download`（DNS 预期失败并给出明确错误） | `execute -t 300 -- sleep 60`（异步） |

## 4. 记录表（Release 首轮）

> 判定列写 `PASS` / `FAIL(<现象>)` / `N/A(不支持)`；每条附一行关键日志。

| # | 模式 | 类 | 命令 | 判定 | 关键日志 |
|---|---|---|---|---|---|
| 1 | session+mtls | A | `whoami` | | |
| 2 | session+mtls | B | `ls /usr/lib` | | |
| 3 | session+mtls | C | `upload` 5 MiB | | |
| 4 | session+mtls | D | `shell` / `download` 300 MiB | | |
| 5 | session+http | A | `whoami` | | |
| 6 | session+http | B | `ls /usr/lib` | | |
| 7 | session+http | C | `upload` 5 MiB | | |
| 8 | session+http | D | `download` 300 MiB | | |
| 9 | session+dns | A | `whoami` | | |
| 10 | session+dns | B | `ls /usr/lib`（>48 KiB 预期**明确报错**） | | |
| 11 | session+dns | C | `upload` 5 MiB（预期明确报错） | | |
| 12 | session+dns | D | `download` 300 MiB（预期明确报错） | | |
| 13 | beacon+mtls | A | `whoami` | | |
| 14 | beacon+mtls | B | `ls /usr/lib` | | |
| 15 | beacon+mtls | C | `upload` 5 MiB | | |
| 16 | beacon+mtls | D | `execute -t 300 -- sleep 60` | | |

## 5. Debug 抽检（4 格即可）

用 Debug 构建重跑 1、4、9、13 四格，确认：日志细节仍完整、行为与 Release 一致（不应出现"只在 Debug 下通过"的路径）。

## 6. 已知预期（不是缺陷）

| 现象 | 解释 |
|---|---|
| DNS 模式大响应/大请求失败 | 单信封上限 48 KiB（`channel_dns.c`），属传输特性；要求**明确报错**、会话不断 |
| beacon 上 `shell` / `socks5` 不可用 | 官方 `RestrictTargets(SessionCmdsFilter)`，我方 beacon 也不宣告 `CAP_TUNNEL` |
| Release 下缺 `[debug]` 行 | 设计如此，见第 1 节 |
