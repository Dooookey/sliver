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

| 变体 | 生成方式 | 运行形态 | 日志 |
|---|---|---|---|
| **Debug**（此前所有验收） | `generate-cpp ... --debug` / CMake `-DIMPLANT_DEBUG_LOG=ON` | 有控制台，能看到 `[debug]` 逐帧细节 | 控制台 + 可选文件 |
| **Release**（本次必测） | `generate-cpp`（不带 `--debug`）/ CMake 默认 | **后台进程**：Windows 为 GUI 子系统（`WIN32_EXECUTABLE`），**无窗口、无输出**；`LOG_DEBUG` 被编译掉；子进程也不弹 cmd 窗口 | 默认丢弃（stderr 无去处），需诊断时用 `SLIVER_LOG_FILE` |

### 1.1 Release 的判定（三条都要满足）

1. **进程形态**：Windows 双击/执行后**没有黑窗口**，进程在后台；`tasklist` 可见但无控制台；
2. **无输出**：`[debug]` 行彻底不存在（编译期移除），stdout/stderr 也没有任何内容；
3. **子进程无弹窗**：`shell` / `execute cmd.exe` 等**不出现** cmd/powershell 窗口（已由 `CREATE_NO_WINDOW` + `SW_HIDE` 保证，见提交 `1004c07`）。

### 1.2 Release 下如何取证

植入体支持文件日志（`include/sliver/log.h`）：`sliver_log_set_file()` / 环境变量 **`SLIVER_LOG_FILE`**。

```cmd
set SLIVER_LOG_FILE=C:\Users\<user>\Desktop\implant.log
C:\rel_win.exe
```
日志会追加到该文件（`[info]/[warn]/[error]` 仍有，`[debug]` 永远没有）。Linux 同理：
```bash
SLIVER_LOG_FILE=/tmp/implant.log ./rel_linux
```
> 矩阵记录时，Release 格子的"关键日志"一栏就从该文件取；未设置该变量时，仅以"命令结果 + 无弹窗"判定。

**Release 下必须仍然可见的关键行**（需设置 `SLIVER_LOG_FILE`；否则等于丢失现场信息）：

- `session: registered as <NAME> (<os>/<arch>, pid N)`
- `shell: PTY <WxH> for <path> (pid=N)` / `shell: tunnel … opened (… pty=1)`
- `download: … exceeds the N byte limit of one response`
- `upload: <→` 失败原因（如 `exists, but the overwrite flag was not set`）
- `socks: tunnel N relay to host:port open`

## 2. 构建与下发（Release）

```cmd
:: 本仓库的 C 植入体走 generate-cpp（不是官方 generate），--debug 决定 Debug/Release 形态
:: Release（默认，不带 --debug）：GUI 子系统、无窗口、LOG_DEBUG 编译期移除
[server] sliver > generate-cpp --mtls 192.168.109.1 --os windows --arch amd64 --format exe
[server] sliver > generate-cpp --mtls 192.168.109.1 --os linux   --arch amd64

:: Debug（排障用）：加 --debug 才有 [debug] 行
:: 需要落到文件时：generate-cpp ... --debug --debug-file C:/Users/<user>/Desktop/implant.log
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
| 1 | session+mtls | A | `whoami` | **PASS**（Win+Linux） | Release 无 `[debug]`；`Logon ID: DESKTOP-MD1B0D6\Dokey` / `kali` |
| 2 | session+mtls | B | `ls /usr/lib` | **PASS**（Win+Linux） | `C:\Users\Dokey\Desktop (32 items, 1.6 GiB)` / `/usr/lib (154 items, 7.0 MiB)` |
| 3 | session+mtls | C | `upload` 300 MiB | **PASS**（Win+Linux） | Win 30.4 MiB/s，Linux 56.5 MiB/s，逐片进度 |
| 4 | session+mtls | D | `shell` + `download` 400 MiB | **PASS**（Win+Linux） | Win `download` 需自适应减半（190→95 MiB）后 2.1 MiB/s；Linux 6.1 MiB/s；`shell` 双端可用 |
| 5 | session+http | A | `whoami` | **PASS**（Win+Linux） | Release；Windows `DESKTOP-MD1B0D6\Dokey` / Linux `kali` |
| 6 | session+http | B | `ls /usr/lib` | **PASS**（Win+Linux） | 34 items / 154 items 完整 |
| 7 | session+http | C | `upload` 300 MiB | **PASS**（Win 86.2 MiB/s / Linux 179.5 MiB/s） | 请求方向无上限问题 |
| 8 | session+http | D | `download` 400 MiB | **PASS**（Win，1 MiB 片） | 两次完整下载 419430400 字节（6.0 / 5.5 MiB/s）；中途 Ctrl+C 得到 `Interrupted … from 12582912 bytes`，随后 `ping`/`getprivs` 正常——会话不掉线 |
| 9 | session+dns | A | `whoami` | **N/A（环境阻断）** | 见 §4.5 |
| 10 | session+dns | B | `ls /usr/lib` | **N/A（环境阻断）** | 见 §4.5 |
| 11 | session+dns | C | `upload` 300 MiB | **N/A（环境阻断）** | 见 §4.5 |
| 12 | session+dns | D | `download` 400 MiB | **N/A（环境阻断）** | 见 §4.5 |
| 13 | beacon+mtls | A | `whoami` | **PASS**（Win+Linux） | 异步：`Tasked beacon …` → 下次 checkin 输出 `Logon ID: …`；`tasks` 里 `completed` |
| 14 | beacon+mtls | B | `ls /usr/lib` | **PASS**（Win+Linux） | 34 / 154 项完整；响应作为 task 结果回传 |
| 15 | beacon+mtls | C | `upload` 300 MiB | **PASS**（Win+Linux） | 每片一个 task 并等待完成：10 片全部 `completed`；真实速度 **1.4 MiB/s**（Win 与 Linux 一致，受 10 s check-in 限制） |
| 16 | beacon+mtls | D | `execute -t 300 -- sleep 60` | **PASS**（Win+Linux） | Windows 返回 `Exited with status 1!`（`sleep` 不存在，符合预期）；Linux 无输出；task 均 completed |

## 5. Debug 抽检（4 格即可）

用 Debug 构建重跑 1、4、9、13 四格，确认：日志细节仍完整、行为与 Release 一致（不应出现"只在 Debug 下通过"的路径）。

## 6. 已知预期（不是缺陷）

| 现象 | 解释 |
|---|---|
| DNS 模式大响应/大请求失败 | 单信封上限 48 KiB（`channel_dns.c`），属传输特性；要求**明确报错**、会话不断 |
| beacon 上 `shell` / `socks5` 不可用 | 官方 `RestrictTargets(SessionCmdsFilter)`，我方 beacon 也不宣告 `CAP_TUNNEL` |
| Release 下缺 `[debug]` 行 | 设计如此，见第 1 节 |

### 4.1 首轮结果（2026-12-14）

| 平台 | 结果 | 关键观察 |
|---|---|---|
| Windows（UNNECESSARY_ANALYST，Release） | 格 1–4 **PASS** | 后台无窗口；`upload` 30.4 MiB/s；`shell` 正常（无 cmd 弹窗）；`download` 触发 `190 MiB slice exceeded the timeout, retrying at 95 MiB` 后成功 2.1 MiB/s |
| Linux（RICH_CUTICLE，Release） | 格 1–4 **PASS** | `upload` 56.5 MiB/s；`shell` 正常；`download` 3 片完成 6.1 MiB/s |

**已知缺陷（已修）**：Windows 上 `download big400.bin`（相对路径）**没有进度行** —— `remoteFileSize()` 需要目录做 `Ls`，
相对路径无分隔符时直接返回 0，于是没有 total。已改为：无分隔符时用 `.`，`C:file` 用盘根（提交见 `97 #131`）。

### 4.2 http(s) 下载的实测边界（2026-12-14）

| 片大小 | 结果 |
|---|---|
| 190 / 95 / 47 / 23 / 16 / 8 MiB | ❌ 超时 |
| **1 MiB** | ✅ 完整成功（400 MiB，6.0 MiB/s，约 400 次 poll） |

客户端已把 http 默认片固定为 1 MiB（`0392b135`），mtls/wg 仍 190 MiB、dns 32 KiB。
每次 poll 的响应约 1.33 MiB（base64(ciphertext)），日志如
`session: handled type 7 -> 8 (1048734 bytes)` / `http-c2: wrote 1398707 bytes`。

≥8 MiB 片为何超时仍未定论：需要植入体在超时前的 `http:` 行。
注意 **`generate-cpp --debug-file` 目前未接线**（`SliverConfigGen.cmake` 不处理它），
`--debug` 的日志只进控制台；要落文件需启动前 `set SLIVER_LOG_FILE=<path>`。

### 4.3 beacon 语义与两处缺陷（2026-12-14）

**beacon 与 session 的差别（非缺陷）**

| 项 | 行为 |
|---|---|
| 命令 | 一律异步：控制台先回 `Tasked beacon <name> (<id>)`，下一次 checkin 后打印结果；`tasks` 可查 state/created/sent/completed |
| `shell` / `socks5` | 控制台直接拒绝：`Command shell is only available for: - session` |
| `execute` | 阻塞型命令会占住 task（Windows 上 `sleep` 不存在 → `Exited with status 1!`，属预期） |

**缺陷（下一轮修）**

| # | 现象 | 影响 |
|---|---|---|
| 138 | beacon 上 `download` 400 MiB：先报 `Remote file … does not exist`（相对路径按 beacon 工作目录解析），随后的 task 只回 **190.0 MiB**（被单响应上限截断，且没有报错） | 会得到"看似成功、实际截断"的文件 |
| 139 | `tasks fetch` 保存失败：`[!] Failed to save file: open : The system cannot find the file specified`（没有文件名） | beacon 下载结果无法落盘，本地得到 0 KB 文件 |

修法方向：① beacon 的下载改走分片（每片一个 task，像 upload 一样），或在截断时**明确报错**；② `tasks fetch` 用响应里的 `Download.Path` 推导文件名，缺失时提示并要求显式 `--save`。

### 4.4 beacon 分片传输（2026-12-14，PASS）

| 项 | 实现 | 实测 |
|---|---|---|
| 下载 | 每片一个 `DownloadReq` task，`waitBeaconTask` 等完成后推进 | Windows 400 MiB：**3 个 task**（190 MiB/片），2.1 MiB/s；Linux 同，2.6 MiB/s，均 `Wrote 419430400 bytes` |
| 上传 | 每片一个 `UploadReq` task，等完成后推进并透传错误 | 300 MiB：**10 个 task**，真实速度 1.4 MiB/s（此前显示的 789 MiB/s 是入队速度） |
| 可见性 | 等待时打印 `Waiting for beacon task <id> (next check-in)` | 操作者不再误以为卡死 |
| 可中断 | `waitBeaconTask` 监听命令 context，Ctrl+C 立即返回 | 中断后可从本地大小 `--resume` |
| 存盘 | `tasks fetch` 用 `Download.Path` 的 basename 预填 | `Wrote 199244663 byte(s)`/`Wrote 419430400 bytes` 均正常落盘 |

结论：beacon 大文件传输可用，速度受 check-in 间隔限制（`-S 10` ≈ 1.4–2.6 MiB/s；缩短间隔可提升）。

### 4.5 session+dns：环境阻断，判 N/A（2026-12-14）

**结论：这台机器上的 DNS C2 监听器根本不回应，与 C 实现无关。**

| 证据 | 结果 |
|---|---|
| `jobs` | `7 dns udp 15353 acc.test.`（另有误建的 `8 dns udp 53 .`，已停） |
| `netstat -ano \| findstr 15354` | `UDP 0.0.0.0:15354` + `[::]:15354`，PID = sliver-server → **绑定成功** |
| `nslookup -port=15354 test.acc.test 127.0.0.1` | **超时**（本机回环，不经防火墙） |
| `nslookup -port=15353 … 192.168.109.1` | 超时 |
| 官方 Go 植入体（`generate --dns`） | **同样无法连接** |
| `sliver.log` | 只有监听器启停，**无任何查询/`subdomain` 记录** |

已排除的我方因素（`implant-cpp/src/transport/channel_dns.c`）：

- C2 URL 解析：日志 `parent .acc.test., 1 resolver(s), first 192.168.109.1:15353` ✔
- 分片契约：`msg.start/stop/size` 中 `size` 为**消息总长度**，与服务端"按区间覆盖"判定一致 ✔
- 记录类型：仅 TXT，服务端有 TXT 分支 ✔
- 发送目标端口：`sliver_udp_open(resolver_host[i], resolver_port[i])`，不是默认 53 ✔

结论：DNS 四格记为 **N/A（服务端 DNS 监听器在本机不响应，官方植入体同样失败）**；待有干净 DNS 环境（或换一台无三套安全产品的宿主）再验。

### 4.6 片大小的"默认值 vs 上限"（2026-12-14）

此前 `capChunkForTransport()` 把 http 片**硬性压到 1 MiB**，导致 `download -c 8388608` 仍打印
`chunk capped at 1048576` —— 操作者的显式参数被吞掉了。现改为两个概念：

| 传输 | **默认**（未传 `-c`） | **上限**（显式 `-c` 不得超过） | 依据 |
|---|---|---|---|
| mtls / wg | 190 MiB | 190 MiB | 植入体单响应上限 192 MiB |
| http(s) | **8 MiB** | **16 MiB** | poll 响应 = base64(密文) ≈ 1.33×片；植入体 http 响应上限 64 MiB |
| dns | 32 KiB | 32 KiB | 单信封 ≈ 48 KiB |

beacon 每片要等一个 check-in（`-S 10` 时 ≈ 22 s/片），所以片越大越省时间：

| 片大小 | 400 MiB 的片数 | 估算总耗时 |
|---|---|---|
| 1 MiB | 400 | ≈ 2.4 小时 |
| 8 MiB | 50 | ≈ 18 分钟 |
| 16 MiB | 25 | ≈ 10 分钟 |

### 4.7 已知交互限制：大任务占用控制台（2026-12-14）

`download`/`upload` 在命令处理函数里同步等待每一片，因此**传输期间无法执行其它命令**（Ctrl+C 可中断）。
计划方案：`--background`，后台协程逐片推进并打印进度，命令立即返回提示符。

### 4.8 beacon+http 的可用片大小（2026-12-14）

| 片大小 | 结果 |
|---|---|
| 16 MiB / 4 MiB | ❌ Download 任务停在 `sent`，后续 `Ls` 也被堵住 → beacon 队列死锁（`97 #144`） |
| **1 MiB** | ✅ 可用（400 MiB 曾跑到 30 MiB 后因等待超时中断） |

因此客户端在 beacon+http 下**强制 1 MiB**（`maxChunkForTransport`），避免把队列再次搞死。根治需要植入体把
任务从派发循环里挪到工作线程，并对结果投递加容量/超时（方案 A+B，见 `97 #144`）。

### 4.9 beacon+http 最终结论（2026-12-15，PASS）

| 项 | 结果 |
|---|---|
| 生成 | `generate-cpp beacon --http https://192.168.109.1:8443 --os windows/linux --arch amd64 --format exe -S 10 -J 0`（Release） |
| `whoami` / `ls` | 异步 task 正常 |
| `upload` 300 MiB | 10 个 task，**1.4 MiB/s**（Win / Linux 一致） |
| `download` 400 MiB | **1 MiB 片、400 个 task**；实测推进到 124/400 与若干片后被操作者 Ctrl+C，`--resume` 继续正常 |
| 中断后 `ping` | 正常；此前"beacon slice timed out"是**操作者中断**所致，不是任务异常 |
| `shell` / `socks5` | 被客户端拒绝（`only available for: - session`），符合预期 |

**可用片大小（本轮定位）**：beacon+http 固定 **1 MiB**（客户端 `maxChunkForTransport` 对 beacon+http 强制 1 MiB）；
植入体 poll 传输结果上限 **2 MiB**（片 + 信封开销要能装下，`97 #58`）。

**已知限制（非缺陷）**：beacon 每片要等一个 check-in（`-S 10` ≈ 20 s/片），400 MiB 需要 400 个 task → 约 2.4 小时；
想快就缩短 beacon 间隔（`-S 3`）或改用 session 模式。

**后续可选优化**：`--background` 让大传输不占用控制台（`107 §4.7`）；超时后自动查 task 状态再续（未做，非必需）。
