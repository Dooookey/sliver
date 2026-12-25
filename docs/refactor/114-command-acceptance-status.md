# 114 - 命令验收状态总表（以 docs 为准）

> 2026-12-17 刷新。来源：`104-acceptance-sheets.md`（逐条验收单）、`97-field-issues-and-fixes.md`（收口记录）、
> `110-change-gate.md`（PASS 基线 CMD-1）、`inject-config-selftest.ps1`（本机 harness 断言）。
> 判据：**A = 文档有用户真机验收记录**；**B = 仅 harness 断言通过，文档无用户真机验收**；**C = 未实现/仅部分/受阻**。

## A. 已验收（有用户真机证据）

| 类别 | 命令 | 证据 |
|---|---|---|
| 文件/目录 | `pwd` `cd` `ls` `mkdir` `rm` `cp` `mv` `chmod` `chown` `chtimes` | `104` §1–14、§25、§27 |
| 文件读取 | `cat` `head` `tail`（`RestrictedToFile`、`Start/Stop/MaxBytes/MaxLines` 已修） | `104` §7（§⑦-2/⑨-2/⑨-3 PASS，Windows+Linux） |
| 传输 | `download`（含目录 tar.gz、单文件/通配） `upload`（含目录 tar.gz、`FileName`） | `104` §7–8、§29、§32–33（分片/续传） |
| 传输增强 | `download --resume` / `upload --resume` / `--background` + `transfers` | `97` #60、#64、#66；`111` P1-2/P1-3 |
| 取证 | `generate-cpp --debug-file`（Release 写日志） | `97` #61（遗留：`97` #84 Release 日志只写启动行，排期） |
| 系统 | `whoami` `ps` `netstat` `ifconfig` `getuid` `getgid` `getpid` | `104` §16、§21–23、§25、§27 |
| 权限 | `getprivs` `rev2self` `make-token` `impersonate` `getsystem` | `104` §17–19、§24（getsystem 按机制/权限/错误处理通过） |
| 权限提升 | `runas`（Windows） | `104` §45.8、`97` #77/#78 |
| 执行 | `execute` `shell`（PTY + resize） | `104` §28、§30–31、§35 |
| 注入/迁移 | `sideload`（Win EXE payload + Linux .so）、`spawndll`（Windows）、`execute-assembly`（out-of-process + `-i` in-process + `-r/-M/-E`）、`migrate`（**MinGW 构建**） | `104` §48.6、§49.3、§50.5/§51.6、§52.5 |
| 隧道/代理 | `socks5`（V0 中继 + **V1 流控**，session+mtls 与 session+https 双平台）、`portfwd`（**仅 dial**，双平台）、`rportfwd`（双平台，数据面 curl 验证）、`ssh`（双平台） | `104` §34、§54.8、§55.8、§47.9、§53.8、§46.10；`110` SOCKS-1 |
| 注册表 | `registry create/write/read/list-values/list-subkeys/delete/read hive`（7 条） | `104` §36、`97` #67（session+http 与 beacon+http 双通过） |
| 服务 | `services`（list / info / start / stop） | `104` §37（`97` #68） |
| 系统信息/管理 | `mount`（Win+Linux）、`memfiles`（Linux memfd + Windows 拒绝=对齐）、`terminate`（双平台）、`procdump`（Windows） | `104` §38.9、§39.8、§40.8、§44.8 |
| 任务/扩展 | `tasks`（beacon 双平台）、`extensions list`（双平台；`extensions` 只打印帮助） | `104` §41.8、§42.8 |
| 检索 | `grep`（**文件级**，双平台；残留见 C 区） | `104` §43.9 |
| 元信息 | `env` `env set` `env unset` | `104` §3–5 |

## B. 仅 harness 断言通过（`P2 … ok`），文档中**无用户真机验收记录**

`EXECUTE-CHILDREN`（`execute-children`）、`EXECUTE-WINDOWS`、`CONCURRENCY`、`RECONFIGURE`（`reconfigure`）、`TASK`（Task/shellcode 空请求）、
`REGEXT-OS`、`REGEXT-INIT`、`EXT-REJECT`（call-extension 拒绝路径）。

> 说明：`SERVICES`、`SERVICE-*`、`MOUNT`、`PROCDUMP`、`SPAWN-DLL`、`SIDELOAD*`、`EXECASSEMBLY*`、`MIGRATE*`、`EXTENSIONS`、`SSH`、`RUNAS`、
> `PORTFWD-DIAL`、`SHELL*`、`MEMFILES-*`、`REGISTRY-*`、`TERMINATE`、`TASKS`、`GREP` 等标记对应的命令**已移入 A 区**（有 `104` 验收记录）。
> B 区剩余条目目前只在 harness 里由 C 侧断言，若要收口需按 `104` 格式补真机验收单。
>
> 2026-12-25（W1）：B 区 8 项已按**协议级验收**认领 → `104 §65`（harness marker + 真机入口说明）；不再悬空。

## C. 未实现 / 仅部分 / 受阻 / 排期

| 项 | 状态 | 备注 |
|---|---|---|
| `extensions load / install / rm`、`wasm`（call-extension/WASI 完整路径） | **已 PASS（双平台，2026-12-17/19）** | Windows：`extensions` 四子命令、install→`hello` 输出 `hello`、rm 后命令消失、load 再出现；`wasm`（hello / ls / MemFS data.txt=`memfs-ok`）；Linux（zig，842 KiB）：`wasm hello`、`wasm ls`、extensions install/load/rm + `hello` 两次全过；`104 §56.6.2`、`97 #102/#103` | load/install/rm 为客户端编排（本地）；C 植入体新增 wasm RPC 族（120–126，WASI 运行时 + cppbuild 默认 `SLIVER_ENABLE_WASM_EXT=ON`）、CallExtension Args→argv；`104 §56`、`97` #102；gate-ON ctest 17/18（含 wasm_rpc），MinGW/MSVC 构建通过 |
| `execute-shellcode`、`msf`、`msf-inject` | **已 PASS（双平台，2026-12-19 12:22）** | `TaskReq.Pid==0` → LocalTask（Win CreateThread / POSIX fork+wait）、POSIX RemoteTask no-op（对齐 Go）；`104 §57`、`97 #104`；测试 `local_shellcode`；msf 需 server 主机有 msfvenom（或用 `output/msfshim` 替身） |
| `portfwd` | 仅 dial（= 上游 Go dial-only，非缺口） | `103` #43、`104` §47.9 |
| `wg-config` / `wg-portfwd add/rm/list` / `wg-socks start/stop/list` | **已 PASS（双平台，2026-12-25）** | `104 §62.8`、`§63.10`、`§64.6`；`97 #114/#122/#124`；D-3 `wg-config` 由 D-1/D-2 实际验证 |
| `grep` 残留（递归/`-i`/`-e`/上下文/无效正则/二进制） | **已 PASS（双平台，2026-12-19）** | `104 §58.5/58.6`；`97 #105`；WSL ctest `grep_rpc` 通过 |
| `mkdir` 父目录 | **已 PASS（双平台，2026-12-19）** | `104 §58.5/58.6`；子模块 `7d38aea` 修正首个失败组件错误传播 |
| `dns` 传输 | 环境阻断（N/A） | 服务端监听器不响应、官方植入体同样失败（`97` #141） |
| MSVC 构建下 `migrate` | 已知缺陷，排期 | MSVC 静态 CRT 的 CFG 插桩 → Donut 映射 fast-fail（`0xC0000409`）→ notepad 崩、无新 session；当前用 `--toolchain mingw` PASS；**全量去除 CRT（免杀阶段）后复测 MSVC 产物**（`97` #94、`111` §4、`104` §52.5 注） |
| `--debug-file` Release 日志 | 已修（2026-12-17） | `97` #84：`SLIVER_LOG_FILE_PRESENT` 生成头仅在少数 TU 可见 → 其它 TU 的 `LOG_*` 为 no-op；`log.h` 现按 `__has_include` include 生成头；已在 `EXCITED_FILL @ a84dd439` 实测写出 `socks:` INFO 行（`104 §55.11.1`） |
| harness `-Beacon` 夹具对齐、客户端 `--dry-run`、上传 Ctrl+C 即时中断、beacon 速度显示 | P3/优化 | `97` #64、#66，`111` |

## 结论

- **有用户真机验收记录的命令** = 上表 A 区（含文件读取/传输增强、socks5 V0/V1、registry 7 条、services、mount、memfiles、terminate、tasks、extensions list、grep、procdump、runas、ssh、portfwd dial、rportfwd、sideload、spawndll、execute-assembly（含 `-i`）、migrate（MinGW））。
- **仅 harness 绿、未在 `104` 验收的** = B 区 8 项（`EXECUTE-CHILDREN`、`EXECUTE-WINDOWS`、`CONCURRENCY`、`RECONFIGURE`、`TASK`、`REGEXT-OS`、`REGEXT-INIT`、`EXT-REJECT`）。
- **未实现/部分/排期** = C 区（wg-*、grep 残留、mkdir 父目录、dns 阻断、MSVC migrate 去 CRT 后复测、P3 优化）；`extensions load/install/rm` + `wasm` 已验收 PASS（`104 §56.6.2`）；`execute-shellcode/msf/msf-inject` 已验收 PASS（`104 §57.6`）。

## 更新（2026-12-17 15:14）

- `session+https` 经 `socks5` 小请求后掉线（`97 #99/#100/#101`、`104 §55.9–55.11`）：**Windows 复测 PASS**（`EXCITED_FILL @ a84dd439`，会话 `c9428d7d`，`curl` 返回目录、`ping` Pong、无掉线；植入体日志有 `socks: … opened (flow=V1)` / `closed by the peer` / `relay finished`，`--debug-file` Release 现在能写 INFO/WARN 日志）。
- 待补：Linux `session+https` 同流程、`session+mtls` 回归、40 MiB 吞吐重测（`a84dd43` 取消 POST 合批）。
- 下一步命令对齐优先级（C 区不变）：`extensions load/install/rm` + `wasm`；`execute-shellcode`/`msf`/`msf-inject`；`wg-*`；`grep` 残留；`mkdir` 父目录；排期中的 MSVC no-CRT migrate 复测。

## 更新（2026-12-17 15:32）

- 用户确认回归补测通过：Linux `session+https` 同流程、`session+mtls` 目录页、40 MiB 大文件（`104 §55.11.2`）。
- `extensions load / install / rm` + `wasm`（call-extension/WASI）：已实现并待验收（`104 §56`、`97 #102`）。

## 更新（2026-12-17 16:22）

- Windows Release session+mtls：`wasm ls` / `wasm wasi-hello.wasm`（输出 `hello`）/ `wasm -f data.txt wasi-cat.wasm`（`memfs-ok`）/ `wasm ls` 缓存 → **PASS**。
- 发现并修复：会话菜单 `extensions` 只注册了 `list`（install/load/rm 缺失）→ `extensions install` 打印帮助；同时让 install 即时注册命令、rm 即时移除命令（`client/command/extensions`，`97 #103`、`104 §56.6`）。
- 需用 `sliver-server-wasm2.exe`（16:24 重编，含 client 修复）重启 server 后复测 `extensions install/load/rm` + `hello`。

## 更新（2026-12-19 11:28）

- Windows（12-17，session `NEGATIVE_TRASH`）与 Linux（12-19，session `COMPETITIVE_HARDWARE`，zig 842 KiB）`extensions load/install/rm` + `wasm` 验收 **PASS**（`104 §56.6.2`）。
- 备注：Linux 那次 `wasm -f D:/…/output/data.txt` 没打印 `memfs-ok` 是操作者本机 data.txt 被重建为 0 字节（日志 `Adding … (0 bytes)`）；`-f /home/kali/…` 报 0 files 是目标机路径不在本机；均非缺陷。
- 下一条：`execute-shellcode` / `msf` / `msf-inject`（`103` #48/#50/#51）。

## 更新（2026-12-19 11:40）

- `extensions load/install/rm` + `wasm`：Linux 补测 `memfs-ok` 通过（`104 §56.6.3`），整条双平台 PASS。
- 下一条 `execute-shellcode` / `msf` / `msf-inject`：已实现 `TaskReq.Pid==0 → LocalTask`、POSIX `RemoteTask` no-op、夹具与单测；验收单 `104 §57`（子模块 `8da913e`）。
- 备注：本机无 msfvenom，`msf`/`msf-inject` 验收用 `output/msfshim/msfvenom.exe` 替身（把 payload.bin 打到 stdout）；上游 client `PrintMsfRemote` 分支判反（成功打印 `Failed to inject payload: `）。

## 更新（2026-12-19 12:10）

- `execute-shellcode` / `msf`：Windows + Linux 实测 PASS（`104 §57.1`）；`msf` 成功时控制台显示 `[!] Failed to inject payload:`（空）是上游 `PrintMsfRemote` 判反，属成功。
- 待补 3 条（`104 §57.2`）：S1 Windows `msf-inject --pid <pid> --payload … --lhost … --lport …`（上次缺 `--lhost`）；S2 Linux `execute-shellcode --pid 1 ret.bin`（no-op 成功）；S3 Linux `msf-inject --pid 1 …`（no-op 成功）。验收单已重写为速览 + 3 条补测 + 判读规则。

## 更新（2026-12-19 12:22）

- `execute-shellcode` / `msf` / `msf-inject` 双平台验收 **PASS**（`104 §57.6`）：Windows `msf-inject --pid 5048` 两次、第二次 VM 弹新 notepad（可见效果）；Linux `--pid 1` 与 `msf-inject --pid 1` 均成功（no-op 对齐 Go）；`msf` 控制台 `Failed to inject payload:`（空）为上游打印反转 = 成功。
- 下一条按 `114` C 区顺序：`wg-config / wg-portfwd add|rm / wg-socks start|stop`（WireGuard 控制面）。

## 更新（2026-12-19 13:05）

- 按用户选择做 C 区两个小收口：`mkdir` 父目录（代码已具备，补 `test_platform` mkdirs 5 条断言）+ `grep` 残留（新增自包含 Go-regexp 子集引擎、递归/非递归目录遍历、多文件 `Grep.Results`、每行多 `Positions`、`-i`/`-e`、上下文 ≤3、无效正则文案、二进制标记）。验收单 `104 §58`；子模块 `8552d14`。
- WSL gate-ON ctest 20 项 19 通过（只有旧的 `config_self_check` 失败）；MinGW/MSVC gate-ON/OFF 构建通过。

## 更新（2026-12-19 13:40）

- `mkdir` 父目录 + `grep`（`104 §58.5`）验收：**双平台大部分 PASS**（mkdir 链、grep 文件/上下文/`-i`/`-e`/`-r`/非递归/无命中）；剩余 Windows `mkdir C:/Users/Dokey/Desktop/grepdemo/a.txt`（上次笔误 `gredemo`）待补跑。
- `grep "("`：console 的 client 在发 RPC 前即 `regexp.Compile` 报错（official 行为），植入体侧无效正则文案由 `grep_rpc` 单测覆盖。
- `sliver_fs_mkdirs` 失败文案修正（子模块 `7d38aea`）：保留第一个失败组件的错误（`/tem` 现在报 `Permission denied`）；POSIX 仅按 `/` 分层；Windows 跳过 `C:`/UNC server 前缀。

## 更新（2026-12-19 13:50）

- `mkdir` 父目录 + `grep`（递归/`-i`/`-e`/上下文/无效正则/二进制）**双平台验收 PASS**（`104 §58.6`）。
- C 区剩余：`wg-*`（依赖 WireGuard 传输，下一件大活）、`dns`（环境阻断）、MSVC migrate 去 CRT 后复测、P3 优化。

## 更新（2026-12-19 14:05）

- 按用户指示从 **WireGuard 传输阶段 A** 开始：设计文档 `118-wireguard-transport-design.md`；配置管线（cppbuild 发 `wg_key_exchange_port`/`wg_tcp_comms_port`，C 生成 `SLIVER_WG_KEY_EXCHANGE_PORT`/`SLIVER_WG_TCP_COMMS_PORT`，accessor）；`sliver_wg_parse_key_exchange()` + `wg_bootstrap` 单测（12 条）。子模块 `f6182dc`；验收单 `104 §59`。
- 关键结论：key exchange 在隧道内（静态 keys 建隧道），阶段 A 只做纯函数/配置；B 才做 Noise_IK+UDP，C 做用户态 IPv4/TCP + 帧管道上线，D 才到 `wg-*` 命令验收。

## 更新（2026-12-19 14:35）

- WireGuard 传输**阶段 A 验收 PASS**（`104 §59.4`）：单测 `wg_bootstrap`、server 重建后 `generate-cpp` 输出 `wg_key_exchange_port`/`wg_tcp_comms_port`、常规 mtls 镜像回归上线（ping→Pong）。
- 备注：纯 mtls 生成时 `wg_*` secrets 为空是预期（未带 WG）；下一步进入阶段 B（Noise_IK + UDP + wireguard-go 桩对拍）。

## 更新（2026-12-19 14:50）

- WireGuard 传输**阶段 B** 实现完成（子模块 `190ad07`）：Noise_IK 发起方（BLAKE2s-256 自带实现 + KDF/HMAC + 148B initiation + 92B response 消费 + type4 传输包 seal/open + keepalive）；`wg_noise` 单测 17 条通过（与 Go 参考向量对拍）；WSL ctest 22 项 21 通过（旧 `config_self_check` 除外）；MinGW/MSVC gate ON/OFF 构建通过；Windows `test_wg_noise.exe` 通过。验收单 `104 §60`。
- 下一步阶段 C：UDP socket 收发 + 极简 IPv4/TCP 客户端 + `MUX/1`/yamux/签名字帧上线（wg 会话能出现在 sessions）。

## 更新（2026-12-19 15:00）

- WireGuard 传输**阶段 B 验收 PASS**（`104 §60.4`）：Windows `test_wg_noise.exe` 17 条 ok + `wg noise checks passed`；WSL `ctest -R wg_noise -V` `1/1 Test #9: wg_noise … Passed`。
- 下一步：阶段 C —— UDP socket 收发 + 极简 IPv4/TCP 客户端栈 + `MUX/1` + yamux + 签名字帧，目标 `wg://` 会话上线（`sessions` 中 `Transport=wg`）。

## 更新（2026-12-19 15:10）

- WireGuard 阶段 C-1 完成（子模块 `c68807f`）：`wg_device.c`（UDP 握手/传输/keepalive）+ Go 应答桩 `tests/wgstub` + `test_wg_device`；WSL 实时 UDP 5/5、Windows 回环 5/5；WSL ctest 23 项 22 通过（旧 `config_self_check`）；MinGW/MSVC gate ON/OFF 构建。验收单 `104 §61`。
- 下一步 C-2：极简 IPv4/TCP 客户端栈 + key-exchange bootstrap + `MUX/1`+yamux+签名字帧 + `wg://` 上线。

## 更新（2026-12-19 15:20）

- WireGuard **阶段 C-1 验收 PASS**（`104 §61.4`）：Windows 回环 5/5、WSL 实时 UDP 5/5、ctest 23 项 22 通过（旧 `config_self_check` 除外；wg_bootstrap/wg_noise/wg_device 全 Passed）。
- 下一步 C-2：极简 IPv4/TCP 客户端栈 + key-exchange bootstrap + `MUX/1`+yamux+签名字帧 + `wg://` 上线（sessions 出现 Transport=wg）。

## 更新（2026-12-19 15:40）

- WireGuard **阶段 C-2** 实现完成（子模块 `b331d64`）：极简 IPv4/TCP 客户端（wg_tcp.c）、共享 STREAM 通道 helper、`sliver_channel_wg_dial` 全流程（静态密钥隧道→key exchange→会话密钥重建→comms→MUX/1+yamux+签名字帧）；密钥/端口来自构建配置。
- 验证：WSL ctest 23 项 22 通过（旧 `config_self_check`）；MinGW/MSVC gate ON/OFF 构建通过；端到端待用户按 `104 §62` 验收（`wg` listener + `generate-cpp --wg 192.168.109.1:53` + VM 上线 Transport=wg）。
- 验收通过后进入阶段 D（wg-* RPC handlers：wg-portfwd/wg-socks；`wg-config` 验证）。

## 收尾（2026-12-25 16:00）

### WireGuard `wg://` 传输（阶段 A/B/C/D）全部验收 PASS

| 阶段 | 交付 | 验收 |
|---|---|---|
| A | `wg_key_exchange_port`/`wg_tcp_comms_port` 配置链路 + key-exchange 解析 | `104 §59` |
| B | Noise_IK（BLAKE2s、148B initiation、92B response、transport seal/open、keepalive） | `104 §60` |
| C-1 | UDP 设备（握手/传输/keepalive） | `104 §61` |
| C-2 | 极小 IPv4/TCP 客户端、key-exchange、会话隧道、`MUX/1`+yamux+签名字帧上线 | `104 §62`（Windows `FAT_CD` / Linux `MISLEADING_PINECONE`、`Transport=wg`、`info`/`ping`/`whoami`） |
| C 稳定性 | yamux 读语义 `-2`（`feba58f`）、WireGuard rekey（`35cab28`）、握手确认 keepalive（`b6d229d`）、kill-session FIN（`974dcfa`） | 空闲 ≥5 分钟无断连/重连（`104 §62.9–62.11`） |
| D-1 | `wg-portfwd add/rm/list`（`wg_fwd`、共享隧道分发、消息 74/75/78） | `104 §63.10` 双端 PASS（curl 200） |
| D-2 | `wg-socks start/stop/list`（SOCKS5 服务端、消息 76/77/79） | `104 §64.6` 双端 PASS（`SOCKS5 request granted` + HTTP 200） |
| D-3 | `wg-config` | `wg-config --save wg-op.conf` → 改 Endpoint → `wg-quick up` → handshake → 用于 D-1/D-2（`104 §64.6`） |

服务端修复（主仓库）：Windows WG bind → `conn.NewStdNetBind()`（`41c504b9`）；WG listener netstack 开启 gVisor NIC forwarding
（`93ca59d7`：operator↔implant 的隧道路由，否则 `wg-portfwd`/`wg-socks` 的 SYN 在 server 被丢）。

### 最终门禁（2026-12-25 收尾时）

- WSL 门禁 ctest：**21/21 通过**（`run_wsl_test.sh`）。
- MinGW（`build/mingw`）构建：**OK**（`$LASTEXITCODE=0`）。
- MSVC 门禁（`build/wasm-msvc`，VS2022）：**OK**（1 条无害警告 C4267 `wg_fwd.c:273`）。
- server Go 构建（`go build -tags "go_sqlite,server" ./server`）：**OK**（`sliver-server-wgfwd.exe`）。

### 关键提交与标签

- 子模块 `implant-cpp`：`49a7829`（阶段 D-2 最新）；主仓库：本收尾文档提交。
- 标签：`cpp-wg-transport-pass`（主仓库与子模块同一标注标签，指向上述提交）。
- 备注：主仓库工作区里未跟踪的测试产物（`output/`、`Testing/`、`big*.bin`、`*.exe` 等）不纳入提交。

### 仍开放（114 C 区剩余）

- `dns` 传输：环境阻断。
- MSVC migrate 去 CRT 后复测。
- P3 优化项。

## 补记（2026-12-25）

- 12-25 期间 114 的逐条“更新”记录未落盘（脚本守卫写反）；对应内容以 `104 §62.8–§64.6`、`97 #114–#124`（补记）与本文「收尾（2026-12-25 16:00）」为准。
- 待实现/待优化项汇总与排期见 `119-pending-backlog-and-schedule.md`（2026-12-25）。

## 更新（2026-12-26）

- W1 文档收口：B 区 8 项以协议级验收认领（`104 §65`）；`64-known-debts.md` 乱码已重写为 UTF-8 并复核现状（指向 `119`）。无代码改动。

## 更新（2026-12-26 W2）

- W2 实现完成（客户端 + 夹具；C 植入体未改）：`upload`/`download --dry-run`（分片计划不发包）、上传 Ctrl+C 即时中断（单发/目录路径 + beacon 等待）、`transfers` 滚动速度（beacon 不再 0.0）、`-Beacon` 夹具对齐（本机 harness PASS）。
- 门禁：WSL ctest 21/21；`go vet ./client/...` 0；client / server / mtls-testserver 构建 0。
- 验收单 `104 §67`（待用户真机）；`97 #125`、`119 §4` 已回写。

## 更新（2026-12-26 W2 验收）

- W2 部分 PASS：**P-B1（上传 Ctrl+C + `--resume`）PASS**、**P-B3（beacon 速度）PASS**、**P-B4（`-Beacon` 夹具）PASS**（用户真机/harness）。
- **P-B2 `--dry-run` 待复测**：用户当时运行的是 15:07 启动的旧 `sliver-server-wgfwd` 进程（新 exe 16:13 才写入）→ `unknown flag`。重启新 exe（`D:\GOPATH\src\C2\sliver\sliver-server-wgfwd.exe`）后按 `104 §67.3` 第 1 步复测即可。

## 更新（2026-12-26 W2 收口）

- **W2 全部 PASS**（`104 §67.6`）：P-B1 上传 Ctrl+C + `--resume`（用户验收）；P-B2 `--dry-run`（新 exe 重启后：upload 3 种 + download，计划输出且无 RPC）；P-B3 beacon 速度（用户判定）；P-B4 `-Beacon` 夹具（用户复跑 harness PASS）。
- 下一步：**W3 WG 硬化**（P-C1 cookie/MAC2、P-C2 重放窗口、P-C3 `wg_tcp` 乱序/选项评估、P-C4 `wg-socks` 失败应答）。

## 更新（2026-12-26 W3）

- W3 实现完成（子模块 `5a917fc`）：P-C1 cookie reply/MAC2；P-C2 2048 包重放窗口；P-C3 wg_tcp 乱序缓存（window scale/SACK/时间戳评估不做，`104 §68.5`）；P-C4 wg-socks 失败应答 flush 0x05 后 FIN。
- 本机门禁：WSL ctest 21/21；`run_wg_device_test.sh` PASS；`run_wg_device_cookie_test.sh` PASS（cookie reply → MAC2 → handshake response）；MinGW/MSVC 构建 OK。
- 验收单 `104 §68`（待用户真机 wg 基线回归：上线、空闲 5 分钟、wg-portfwd、wg-socks）。

## 更新（2026-12-26 W3 收口）

- **W3 全部 PASS**（`104 §68.7`）：P-C1 cookie/MAC2、P-C2 重放窗口、P-C3 wg_tcp 乱序缓存（WS/SACK/时间戳评估不做）、P-C4 wg-socks 失败应答。真机双端（Windows `100.64.0.81` / Linux `100.64.0.82`）wg 基线回归全过。
- 下一步：**W4 免杀阶段**（P-A1 全量去 CRT + MSVC `migrate` 复测，3–5 人日，需操作者启动免杀阶段）；W5（DNS 复验，环境可用时）；Backlog 评估项。

## 更新（2026-12-26 免杀范围）

- 免杀阶段范围清单（操作者已列 8 项 + 补充 A–H）落 `120-anti-forensics-plan.md`；`119 §5` 指到 120。
- 次序：**先 Backlog（C 侧条目收口/明确不做）→ W5 DNS 复验（环境可用时）→ 免杀阶段（分 7 步，每步门禁+回归）**。

## 更新（2026-12-26 Backlog P-D1）

- Backlog 先行：**P-D1 wasm memfs 真正层级目录**已实现（子模块 `2c0d292`）；**P-D3**（wasm POSIX 覆盖）经核对关闭。
- 门禁：WASM_EXT=ON ctest 23/23（ext_runner all checks passed）；默认 ctest 21/21；MinGW/MSVC 构建 OK。
- 验收单 `104 §69`（待用户真机 wasm/extensions 回归）。

## 更新（2026-12-26 P-D1 收口）

- **P-D1 wasm memfs 层级目录双端 PASS**（`104 §69.7`）：Windows `BIZARRE_WHALE` / Linux `SHORT_GEOGRAPHY` 跑完 A（wasm ls / hello / cat / extensions install·rm·load / ping·whoami·ls）与 B（`wasi-memfs.wasm` → Executed successfully）；P-D3 已关闭。
- Backlog 下一步：P-D2、P-F1、P-F2、P-E1、P-E3。

## 更新（2026-12-26 P-F2）

- P-F2 首轮盘点完成：`121-command-param-coverage.md`（proto 字段 vs C decode 的自动抽取 + 重点命令抽查）。
- 登记差异：D1 `upload -i`（IOC）不生效；D2 `execute -T/-H`（Windows `ExecuteWindowsReq` 的 4–8 字段未读）不生效；D3 `services info <hostname>` 被忽略。D4 `Request`/D5 预期。
- 待办（Backlog 余量）：D2 对齐修复（对照 Go）、D1/D3 低优先、空请求与 `dispatch.c` 内联 decode 命令人工复核。
