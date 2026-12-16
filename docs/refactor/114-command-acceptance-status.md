# 114 - 命令验收状态总表（以 docs 为准）

> 2026-12-15。来源：`104-acceptance-sheets.md`（逐条验收单）、`97-field-issues-and-fixes.md`（收口记录）、
> `110-change-gate.md`（PASS 基线 CMD-1）、`inject-config-selftest.ps1`（本机 harness 断言）。
> 判据：**A = 文档有用户真机验收记录**；**B = 仅 harness 断言通过，文档无用户真机验收**；**C = 未实现/仅部分**。

## A. 已验收（有用户真机证据）

| 类别 | 命令 | 证据 |
|---|---|---|
| 文件/目录 | `pwd` `cd` `ls` `mkdir` `rm` `cp` `mv` `chmod` `chown` `chtimes` | `104` §1–14、§25、§27 |
| 传输 | `download`（含 `cat`/`head`/`tail` 入口）`upload` | `104` §7–8、§29、§32–33（分片/续传） |
| 传输增强 | `download --resume` / `upload --resume` / `--background` + `transfers` | `97` #60、#64、#66；`111` P1-2/P1-3 |
| 取证 | `generate-cpp --debug-file`（Release 写日志） | `97` #61 |
| 系统 | `whoami` `ps` `netstat` `ifconfig` `getuid` `getgid` `getpid` | `104` §16、§21–23、§25、§27 |
| 权限 | `getprivs` `rev2self` `make-token` `impersonate` `getsystem` | `104` §17–19、§24（getsystem 按机制/权限/错误处理通过） |
| 执行 | `execute` `shell`（PTY + resize） | `104` §28、§30–31、§35 |
| 隧道 | `socks5`（**V0 中继**） | `104` §34、`110` SOCKS-1 |
| 注册表 | `registry create/write/read/list-values/list-subkeys/delete/read hive`（7 条） | `104` §36、`97` #67（session+http 与 beacon+http 双通过） |
| 元信息 | `env` `env set` `env unset` | `104` §3–5 |

## B. 仅 harness 断言通过（`P2 … ok`），文档中**无用户真机验收记录**

来自 `inject-config-selftest.ps1` 的标记列表（每次跑都要求出现）：

`SERVICES`、`SERVICE-DETAIL`、`START-SERVICE-BY-NAME`、`START-SERVICE`（STARTSERVICE）、`STOP-SERVICE`、`REMOVE-SERVICE`、
`MOUNT`、`IFCONFIG`、`PROCDUMP`、`SPAWN-DLL`、`SIDELOAD`、`SIDELOAD-REMOTE`、`EXECASSEMBLY`、`EXECASSEMBLY-PROC`、
`MIGRATE`、`MIGRATE-NAME`、`RECONFIGURE`、`TERMINATE`、`EXECUTE-CHILDREN`、`EXECUTE`、`EXECUTE-WINDOWS`、`CONCURRENCY`、
`TASK`、`EXTENSIONS`、`EXT-REJECT`、`REGEXT-OS`、`SSH`、`RUNAS`、`PORTFWD-DIAL`、`SHELL`/`SHELL-PTY`/`SHELL-RESIZE`（已验收）、
`MEMFILES-LIST/ADD/RM`、`REG`、`REGISTRY-*`（已验收）。

> **更新（2026-12-15）**：`services` 已按 `104 §37` 在 Windows Release session+http 验收通过（见 `97 #68`）；
> 其余仍在 B 区、待逐条验收：`mount`（Windows+Linux PASS，`104 §38.9`）、`memfiles`（Linux PASS + Windows 拒绝=对齐，`104 §39.8`）、`terminate`（双平台 PASS，`104 §40.8`）、`tasks`（beacon 双平台 PASS，`104 §41.8`）、`extensions list`（双平台 PASS，`104 §42.8`）、`grep`（文件级，双平台 PASS，`104 §43.9`）、`procdump`（Windows PASS，`104 §44.8`）、`runas`（Windows PASS，`104 §45.8`）、`ssh`（双平台 PASS，`104 §46.10`）、`portfwd`（dial，双平台 PASS，`104 §47.9`）、`sideload`（双平台 PASS，`104 §48.6`）、`spawndll`（Windows PASS，`104 §49.3`）、`migrate`（Windows PASS，MinGW 构建，`104 §52.5`）、`execute-assembly`（Windows PASS，out-of-process + in-process，`104 §50.5/§51.6`）、`procdump`、`spawndll`、
> `execute-assembly`、`migrate`、`terminate`、`children`、`tasks`、`extensions`、`ssh`、`runas`、`portfwd`、`grep`。
>
> 其中部分（如 SERVICES 6 条、MOUNT、IFCONFIG、PROCDUMP、SIDELOAD、EXECASSEMBLY、MIGRATE、EXTENSIONS、SSH、RUNAS…）
> 只在 harness 里由 C 侧断言，**`104` 中没有对应章节** → 不算"用户验收 PASS"，需要的话要补验收单。

## C. 未实现 / 仅部分 / 受阻

| 项 | 状态 | 备注 |
|---|---|---|
| `socks5` 流控 V1 | 未实现 | 服务端 `Create` 传 capabilities=0，见 `113`（需 A/B/C 方案） |
| `rportfwd` | 未实现 | 队列 P2-3 之后 |
| `cat`（`RestrictedToFile`）`mkdir` 父目录 `ls` timezone 字段 `download` 目录/MaxLines `upload` 目录/FileName | 部分 | 见 `97`/`103` |
| `grep` 递归/上下文 `memfiles` Linux memfd | 部分 | `103` |
| `portfwd` | 仅 dial | `103` |
| `dns` 传输 | 环境阻断（N/A） | 服务端监听器不响应、官方植入体同样失败（`97` #141） |
| `migrate`、`execute-shellcode`、`msf` 等 | 队列/部分 | 见 `103`、`111` |
| harness `-Beacon` 夹具对齐、客户端 `--dry-run`、上传 Ctrl+C 即时中断、beacon 速度显示 | P3/优化 | `97` #64、#66，`111` |

## 结论

- **有用户真机验收记录的命令** = 上表 A 区（30 条命令 + shell PTY/resize + socks5 V0 + registry 7 条 + 传输增强/取证项）。
- **仅 harness 绿、未在 `104` 验收的** = B 区清单（services 等）；若要收口，需要按 `104` 格式补验收单。
- **未实现/部分** = C 区。
