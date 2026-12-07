# 66 · 命令验收文档（v0.29 W1）

> 用途：照着这份文档逐条验收，不需要看代码。
> 「示例测试命令」列可以直接粘进控制台；「通过标准」列是可观察的判据，全部满足才算通过。
> 「断言」列 = harness 里是否有一条**会失败**的检查；`无` 表示目前没人验证过。

## 0. 怎么用

```
1) 起服务端与植入体（或跑 tests/scripts/inject-config-selftest.ps1 的真实植入体）
2) 在 sliver 控制台执行下表「客户端命令」
3) 对照「预期」列；不符即缺陷，记录命令与返回
```

## 1. 覆盖概览

| 项 | 数值 |
|---|---|
| 路由总数 | 63 |
| 验收表已列 | 63 |
| **至少有一条专属断言** | **22** |
| 只有共享断言（定位不到单条命令） | 41 |
| 无断言 | 0 |

共享标记意味着**一个检查代表多条命令**：它红了只能说明这一组出了问题，定位不到是哪条。
这些命令在下一阶段需要各自的断言，见第 2 节。

## 文件与目录

| 客户端命令 | RPC (type) | 示例测试命令 | 通过标准 | 断言 |
|---|---|---|---|---|
| `ls [path]` | `LS` (5) | `ls /tmp` | 列出条目；每项 Name 非空，Mode 有值；同一路径再跑一次结果稳定 | 2 条（含 1 个共享） |
| `pwd` | `PWD` (12) | `pwd` | 输出绝对路径；`cd /tmp` 后 `pwd` 显示 /tmp | 1 条（含 1 个共享） |
| `cd <path>` | `CD` (11) | `cd /tmp` | 返回 chdir 后的 cwd，且随后 `pwd` 与之一致；不存在的路径返回带标签错误 | 1 条（含 1 个共享） |
| `rm [-r] <path>` | `RM` (14) | `mkdir /tmp/v66 && rm /tmp/v66` | 返回同一路径；删除后 `ls /tmp` 不再出现 | 1 条（含 1 个共享） |
| `mkdir <path>` | `MKDIR` (16) | `mkdir /tmp/v66dir` | 返回路径且 `ls /tmp` 能看到；重复创建同名目录报错而不是假成功 | 1 条（含 1 个共享） |
| `cp <src> <dst>` | `CP` (127) | `cp /tmp/a.txt /tmp/b.txt` | 返回任务结果；`ls` 能看到 b.txt 且内容与 a.txt 一致 | 1 条（含 1 个共享） |
| `mv <src> <dst>` | `MV` (98) | `mv /tmp/b.txt /tmp/c.txt` | 返回任务结果；b.txt 消失、c.txt 存在 | 1 条（含 1 个共享） |
| `chmod <mode> <path>` | `CHMOD` (109) | `chmod 600 /tmp/c.txt` | 返回结果；`ls -l` 权限位变为 600 | 1 条（含 1 个共享） |
| `chtimes <path>` | `CHTIMES` (113) | `chtimes /tmp/c.txt` | 返回结果；mtime 被更新 | 1 条（含 1 个共享） |
| `chown <path>` | `CHOWN` (111) | `chown root:root /tmp/c.txt` | 有权限时成功并返回；无权限时返回带标签错误（win32/errno），不静默成功 | 1 条（专属） |
| `download <path>` | `DOWNLOAD` (7) | `download /tmp/c.txt` | 返回文件字节，长度与源文件一致（受 MaxBytes 限制时截断并注明） | 1 条（含 1 个共享） |
| `upload <local> <remote>` | `UPLOAD` (9) | `upload ./local.txt /tmp/up.txt` | 返回目标路径；`download /tmp/up.txt` 内容与本地一致 | 1 条（含 1 个共享） |
| `grep <pattern> <path>` | `GREP` (129) | `grep root /etc/passwd` | 返回命中行与行号；不存在的模式返回空结果而非报错 | 1 条（含 1 个共享） |

## 进程

| 客户端命令 | RPC (type) | 示例测试命令 | 通过标准 | 断言 |
|---|---|---|---|---|
| `ps` | `PS` (18) | `ps` | PID/PPID/Owner/CmdLine/Arch 均非空；Arch 为 x86_64/arm64 之一 | 1 条（专属） |
| `terminate <pid>` | `TERMINATE` (45) | `terminate <ps 里的 pid>` | 目标进程消失；返回 pid；不存在的 pid 报错 | 1 条（含 1 个共享） |
| `execute-children` | `EXECUTE_CHILDREN` (136) | `execute-children` | 返回子进程列表；父 pid 与当前植入体一致 | 1 条（含 1 个共享） |
| `procdump <pid>` | `PROCESS_DUMP` (24) | `procdump <pid>` | 返回 minidump，前 4 字节为 MDMP（P2 PROCDUMP）；无权限时报错 | 1 条（专属） |

## 执行

| 客户端命令 | RPC (type) | 示例测试命令 | 通过标准 | 断言 |
|---|---|---|---|---|
| `execute <path> [args]` | `EXECUTE` (44) | `execute -o /bin/echo hi` | 异步返回 stdout='hi'、status=0、pid>0 | 1 条（含 1 个共享） |
| `execute -o <cmd>` | `EXECUTE_WINDOWS` (70) | `execute -o cmd.exe /c echo hi` | stdout 含 hi；ping 在长命令期间仍有应答（P2 EXECW 断言） | 2 条（含 1 个共享） |
| `shell` | `SHELL` (20) | `shell` | 进入交互 shell；`whoami` 在同一条通道返回；`exit` 后回到控制台 | 1 条（含 1 个共享） |
| `（shell 内部）` | `SHELL_RESIZE` (135) | `（shell 内）窗口缩放` | 无输出、通道不中断；随后的 shell 命令仍可用 | 1 条（含 1 个共享） |
| `execute -t / task` | `TASK` (2) | `execute -t <b64>` | 空请求被拒（把 Pid 与 Data 都要求的错误原文打出来，P2 TASK） | 1 条（专属） |
| `ssh <host> <cmd>` | `SSH_COMMAND` (86) | `ssh user@host whoami` | 返回命令输出；连接失败给出错误（P2 SSH） | 1 条（专属） |
| `execute-assembly <file>` | `INVOKE_EXECUTE_ASSEMBLY` (34) | `execute-assembly ./asm.exe` | 空请求被拒；`--process` 报『not implemented』（P2 EXECASSEMBLY） | 2 条（专属） |
| `sideload <dll> <entry>` | `SIDELOAD` (38) | `sideload ./x.dll Entry` | 空请求被拒；`--process-name` 报未实现；正常时返回 loader 结果（P2 SIDELOAD） | 2 条（专属） |
| `spawn-dll <dll>` | `SPAWN_DLL` (40) | `spawn-dll ./x.dll` | 空 Data 被拒；远程注入被拒；本机加载失败时给出 loader 错误码（P2 SPAWN-DLL） | 1 条（专属） |

## 令牌与提权

| 客户端命令 | RPC (type) | 示例测试命令 | 通过标准 | 断言 |
|---|---|---|---|---|
| `whoami` | `CURRENT_TOKEN_OWNER` (100) | `whoami` | Windows：返回 user/domain；Linux：返回 username/uid/gid | 1 条（含 1 个共享） |
| `getprivs` | `GETPRIVS` (87) | `getprivs` | Windows：令牌特权列表非空；Linux：返回 euid/capabilities | 1 条（含 1 个共享） |
| `make-token -u -d -p` | `MAKE_TOKEN` (64) | `make-token -u user -d DOMAIN -p pass` | Windows：返回令牌；密码错报错。Linux：明确报不支持 | 1 条（含 1 个共享） |
| `impersonate <token>` | `IMPERSONATE` (26) | `impersonate <make-token 返回的 token>` | `whoami` 变为目标用户；未知用户报错（P2 IMPERSONATE） | 1 条（专属） |
| `rev2self` | `REV_TO_SELF` (31) | `rev2self` | `whoami` 恢复为原用户；Linux 明确报不支持 | 1 条（含 1 个共享） |
| `getsystem` | `INVOKE_GETSYSTEM` (32) | `getsystem` | Windows：`whoami` 变为 SYSTEM；权限不足时报错而非静默。Linux 不支持 | 1 条（含 1 个共享） |
| `runas <user> <pass>` | `RUNAS` (28) | `runas user DOMAIN pass` | 空参数被拒并给出『Username and ProcessName are required』（P2 RUNAS） | 1 条（专属） |

## 环境

| 客户端命令 | RPC (type) | 示例测试命令 | 通过标准 | 断言 |
|---|---|---|---|---|
| `env [name]` | `ENV` (66) | `env PATH` | 只返回 PATH 一行；`env` 返回全部且有 PATH | 1 条（含 1 个共享） |
| `setenv <k> <v>` | `SET_ENV` (68) | `setenv SLIVER_V66 1` | 随后 `execute -o env` 的子进程能看到 SLIVER_V66=1 | 1 条（专属） |
| `unsetenv <k>` | `UNSET_ENV` (85) | `unsetenv SLIVER_V66` | 子进程看不到该变量 | 1 条（专属） |

## 网络

| 客户端命令 | RPC (type) | 示例测试命令 | 通过标准 | 断言 |
|---|---|---|---|---|
| `ifconfig` | `IFCONFIG` (42) | `ifconfig` | 至少一块网卡，名称/地址/掩码/MTU 非空 | 1 条（含 1 个共享） |
| `netstat` | `NETSTAT` (49) | `netstat` | 至少出现本机监听连接；字段含本地/远端/状态/pid | 1 条（专属） |
| `portfwd add -r host:port` | `PORTFWD` (80) | `portfwd add -r 127.0.0.1:8080` | 本地端口可连；隧道 ID 非空；`portfwd rm` 后端口关闭 | 1 条（专属） |

## 服务

| 客户端命令 | RPC (type) | 示例测试命令 | 通过标准 | 断言 |
|---|---|---|---|---|
| `services` | `SERVICES` (130) | `services` | Windows：服务列表（Name/DisplayName/Status）；Linux：systemd 单元列表 | 1 条（含 1 个共享） |
| `service-detail <name>` | `SERVICE_DETAIL` (131) | `service-detail <name>` | 返回该服务详情；不存在的服务报错 | 1 条（含 1 个共享） |
| `start-service` | `START_SERVICE` (60) | `start-service -n V66 -b <path>` | 空参数被拒（P2 STARTSERVICE）；正常时服务状态为 running | 1 条（专属） |
| `start-service-by-name <name>` | `START_SERVICE_BY_NAME` (132) | `start-service-by-name <name>` | 服务状态变为 running；不存在的名字报错 | 1 条（含 1 个共享） |
| `stop-service <name>` | `STOP_SERVICE` (62) | `stop-service <name>` | Windows：状态变为 stopped；Linux 当前实现明确拒绝 | 1 条（含 1 个共享） |
| `remove-service <name>` | `REMOVE_SERVICE` (63) | `remove-service <name>` | 服务从 `services` 列表消失 | 1 条（含 1 个共享） |

## 注册表

| 客户端命令 | RPC (type) | 示例测试命令 | 通过标准 | 断言 |
|---|---|---|---|---|
| `registry read` | `REGISTRY_READ` (71) | `registry read -k HKLM\Software\X -v Y` | Windows：返回值内容；键值不存在时报错。Linux：明确不支持 | 1 条（含 1 个共享） |
| `registry write` | `REGISTRY_WRITE` (72) | `registry write -k ... -v ... -d ...` | 写入后 read 能读回同样的值 | 1 条（含 1 个共享） |
| `registry create` | `REGISTRY_CREATE_KEY` (73) | `registry create -k HKLM\Software\V66` | 创建的键出现在 list-subkeys | 1 条（含 1 个共享） |
| `registry list-subkeys` | `REGISTRY_SUBKEYS_LIST` (88) | `registry list-subkeys -k HKLM\Software` | 返回子键名列表，含刚创建的 V66 | 1 条（含 1 个共享） |
| `registry list-values` | `REGISTRY_LIST_VALUES` (89) | `registry list-values -k HKLM\Software\V66` | 返回值名列表，含刚写入的值 | 1 条（含 1 个共享） |
| `registry delete` | `REGISTRY_DELETE_KEY` (97) | `registry delete -k HKLM\Software\V66` | 随后 list-subkeys 不再包含 V66 | 1 条（含 1 个共享） |
| `registry read-hive` | `REGISTRY_READ_HIVE` (133) | `registry read-hive -k HKLM\SAM` | 返回 hive 字节（非空）；无权限时报错 | 1 条（含 1 个共享） |

## 扩展

| 客户端命令 | RPC (type) | 示例测试命令 | 通过标准 | 断言 |
|---|---|---|---|---|
| `extensions register` | `REGISTER_EXTENSION` (90) | `extensions register ./mod.so` | OS 不匹配报『module declares OS ... but this implant runs on ...』（P2 REGEXT-OS） | 2 条（专属） |
| `extensions list` | `LIST_EXTENSIONS` (92) | `extensions list` | 返回已注册模块名列表（P2 EXTENSIONS） | 2 条（专属） |
| `extensions call` | `CALL_EXTENSION` (91) | `extensions call <name> <symbol>` | 返回模块输出；未知符号报错（P2 EXT-CALL） | 2 条（专属） |

## 其它

| 客户端命令 | RPC (type) | 示例测试命令 | 通过标准 | 断言 |
|---|---|---|---|---|
| `mount` | `MOUNT` (134) | `mount` | 返回挂载点列表，至少含根分区 | 1 条（含 1 个共享） |
| `screenshot` | `SCREENSHOT` (47) | `screenshot` | Windows：返回 PNG 字节（头部 89 50 4E 47）；Linux：明确报不支持 | 1 条（含 1 个共享） |
| `reconfigure` | `RECONFIGURE` (83) | `reconfigure --reconnect 5s` | 返回新配置；植入体按新间隔重连 | 1 条（含 1 个共享） |
| `migrate -p <pid|name>` | `INVOKE_MIGRATE` (37) | `migrate -p explorer.exe` | 名字解析成功；不存在的名字返回『no process named』（P2 MIGRATE-NAME） | 2 条（专属） |
| `（服务端内部）` | `KILL_SESSION` (4) | `kill` | 应答后植入体退出，会话从列表消失（peer 日志 KILL ok） | 1 条（专属） |
| `memfiles list` | `MEMFILES_LIST` (115) | `memfiles list` | 明确报不支持（当前实现），不返回空列表冒充成功 | 1 条（含 1 个共享） |
| `memfiles add` | `MEMFILES_ADD` (116) | `memfiles add name data` | 明确报不支持 | 1 条（含 1 个共享） |
| `memfiles rm` | `MEMFILES_RM` (118) | `memfiles rm name` | 明确报不支持 | 1 条（含 1 个共享） |

## 2. 弱覆盖：只被共享标记代表的命令

| 共享标记 | 覆盖命令数 | 命令 |
|---|---|---|
| `P2 MISC ok` | 17 | `MEMFILES_LIST`, `SHELL_RESIZE`, `CURRENT_TOKEN_OWNER`, `REGISTRY_READ_HIVE`, `SCREENSHOT`, `MEMFILES_ADD`, `RECONFIGURE`, `GETPRIVS`, `SHELL`, `LS`, `CHMOD`, `INVOKE_GETSYSTEM`, `MEMFILES_RM`, `STOP_SERVICE`, `CHTIMES`, `MAKE_TOKEN`, `REV_TO_SELF` |
| `P2 REG ok` | 9 | `GREP`, `REGISTRY_SUBKEYS_LIST`, `REGISTRY_CREATE_KEY`, `TERMINATE`, `EXECUTE_CHILDREN`, `REGISTRY_DELETE_KEY`, `REGISTRY_WRITE`, `REGISTRY_READ`, `REGISTRY_LIST_VALUES` |
| `P2 FILES ok` | 9 | `DOWNLOAD`, `CD`, `ENV`, `CP`, `UPLOAD`, `MKDIR`, `PWD`, `MV`, `RM` |
| `P2 SVC ok` | 6 | `SERVICE_DETAIL`, `IFCONFIG`, `SERVICES`, `REMOVE_SERVICE`, `MOUNT`, `START_SERVICE_BY_NAME` |
| `P2 EXECW ok` | 2 | `EXECUTE_WINDOWS`, `EXECUTE` |

这些命令当前靠组标记兜底。给它们各自一条会失败的检查之前，回归只能定位到组。

## 未列入上表的请求

- 无

## 已知限制（验收时会看到）

| 现象 | 解释 |
|---|---|
| `screenshot` 在 Linux 报不支持 | 无显示设备，平台专属 |
| `make-token`/`impersonate`/`rev2self`/`getsystem`/`runas` 在 Linux 报不支持 | 无令牌模型 |
| 注册表命令在 Linux 报不支持 | 无注册表 |
| `--process*` 参数报不支持 | 无远程注入，显式拒绝而非静默忽略 |
| `ps` 个别进程 Owner/CmdLine 为空 | 受保护进程读不到令牌/PEB，属预期 |
| `memfiles` 全部报不支持 | 未实现 |

