# 66 · 命令验收文档（v0.29 W1）

> 用途：照着这份文档逐条验收，不需要看代码。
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
| 有 harness 断言 | 23 |
| **无断言（验收时需人工看）** | **40** |

## 文件与目录

| 客户端命令 | RPC (type) | Windows 预期 | Linux 预期 | 断言 |
|---|---|---|---|---|
| `ls [path]` | `LS` (5) | 目录项：Name/Size/Mode/ModTime 非空 | 同左 | **无** |
| `pwd` | `PWD` (12) | 返回当前工作目录绝对路径 | 同左 | **无** |
| `cd <path>` | `CD` (11) | 返回 chdir 后的 cwd | 同左 | 有 |
| `rm [-r] <path>` | `RM` (14) | 删除成功返回同一路径 | 同左 | **无** |
| `mkdir <path>` | `MKDIR` (16) | 创建成功返回路径 | 同左 | **无** |
| `cp <src> <dst>` | `CP` (127) | 异步：返回文件任务结果 | 同左 | **无** |
| `mv <src> <dst>` | `MV` (98) | 异步：返回文件任务结果 | 同左 | **无** |
| `chmod <mode> <path>` | `CHMOD` (109) | 异步：返回权限修改结果 | 同左 | **无** |
| `chtimes <path>` | `CHTIMES` (113) | 异步：返回时间戳修改结果 | 同左 | **无** |
| `chown <path>` | `CHOWN` (111) | 需特权；无权限时明确报错 | 需 root；否则明确报错 | 有 |
| `download <path>` | `DOWNLOAD` (7) | 返回文件内容（按 MaxBytes/范围截断） | 同左 | **无** |
| `upload <local> <remote>` | `UPLOAD` (9) | 写入目标路径并返回路径 | 同左 | **无** |
| `grep <pattern> <path>` | `GREP` (129) | 命中行 + 行号 + 上下文 | 同左 | **无** |

## 进程

| 客户端命令 | RPC (type) | Windows 预期 | Linux 预期 | 断言 |
|---|---|---|---|---|
| `ps` | `PS` (18) | PID/PPID/Owner/CmdLine/Arch 均非空 | 同左（Owner 为用户名） | 有 |
| `terminate <pid>` | `TERMINATE` (45) | 结束进程并返回 pid | 同左 | **无** |
| `execute-children` | `EXECUTE_CHILDREN` (136) | 返回子进程列表 | 同左 | **无** |
| `procdump <pid>` | `PROCESS_DUMP` (24) | 返回 minidump（magic MDMP） | **拒绝** | 有 |

## 执行

| 客户端命令 | RPC (type) | Windows 预期 | Linux 预期 | 断言 |
|---|---|---|---|---|
| `execute <path> [args]` | `EXECUTE` (44) | 异步：返回 stdout/stderr/pid/status | 同左 | 有 |
| `execute -o <cmd>` | `EXECUTE_WINDOWS` (70) | Windows 专用执行路径 | 同左（同一实现） | 有 |
| `shell` | `SHELL` (20) | 建立交互 shell 通道 | 同左 | **无** |
| `（shell 内部）` | `SHELL_RESIZE` (135) | 调整窗口尺寸，无输出 | 同左 | **无** |
| `execute -t / task` | `TASK` (2) | 按编码执行任务 | 同左 | 有 |
| `ssh <host> <cmd>` | `SSH_COMMAND` (86) | 执行并返回输出 | 同左 | 有 |
| `execute-assembly <file>` | `INVOKE_EXECUTE_ASSEMBLY` (34) | 子 PowerShell 加载；`--process` 拒绝 | 同上 | 有 |
| `sideload <dll> <entry>` | `SIDELOAD` (38) | rundll32 加载；`--process-name` 拒绝 | **拒绝**：无加载器 | 有 |
| `spawn-dll <dll>` | `SPAWN_DLL` (40) | 自加载；`--process` 拒绝 | **拒绝** | 有 |

## 令牌与提权

| 客户端命令 | RPC (type) | Windows 预期 | Linux 预期 | 断言 |
|---|---|---|---|---|
| `whoami` | `CURRENT_TOKEN_OWNER` (100) | 返回当前用户名/域名 | 返回 username/uid/gid | **无** |
| `getprivs` | `GETPRIVS` (87) | 返回当前令牌特权列表 | 返回 euid/capabilities | **无** |
| `make-token -u -d -p` | `MAKE_TOKEN` (64) | 创建令牌并返回 | **拒绝**：无令牌模型 | **无** |
| `impersonate <token>` | `IMPERSONATE` (26) | 切换线程令牌 | **拒绝** | 有 |
| `rev2self` | `REV_TO_SELF` (31) | 恢复自身令牌 | **拒绝** | **无** |
| `getsystem` | `INVOKE_GETSYSTEM` (32) | 提权到 SYSTEM | **拒绝** | **无** |
| `runas <user> <pass>` | `RUNAS` (28) | 以另一用户身份启动 | **拒绝** | 有 |

## 环境

| 客户端命令 | RPC (type) | Windows 预期 | Linux 预期 | 断言 |
|---|---|---|---|---|
| `env [name]` | `ENV` (66) | 带 name 只返回该变量；不带返回全部 | 同左 | 有 |
| `setenv <k> <v>` | `SET_ENV` (68) | 设置后子进程可见 | 同左 | 有 |
| `unsetenv <k>` | `UNSET_ENV` (85) | 取消后子进程不可见 | 同左 | 有 |

## 网络

| 客户端命令 | RPC (type) | Windows 预期 | Linux 预期 | 断言 |
|---|---|---|---|---|
| `ifconfig` | `IFCONFIG` (42) | 网卡：名称/地址/掩码/MTU | 同左 | **无** |
| `netstat` | `NETSTAT` (49) | TCP 连接表：本地/远端/状态/pid | 同左（/proc/net/tcp） | **无** |
| `portfwd add -r host:port` | `PORTFWD` (80) | 按 Host/Port/TunnelID 拨号并 relay | 同左 | **无** |

## 服务

| 客户端命令 | RPC (type) | Windows 预期 | Linux 预期 | 断言 |
|---|---|---|---|---|
| `services` | `SERVICES` (130) | 服务列表 | systemd 服务列表 | **无** |
| `service-detail <name>` | `SERVICE_DETAIL` (131) | 服务详情 | 同左 | 有 |
| `start-service` | `START_SERVICE` (60) | 创建并启动服务 | 同左 | 有 |
| `start-service-by-name <name>` | `START_SERVICE_BY_NAME` (132) | 启动已有服务 | 同左 | 有 |
| `stop-service <name>` | `STOP_SERVICE` (62) | 停止服务 | **拒绝**（当前实现） | **无** |
| `remove-service <name>` | `REMOVE_SERVICE` (63) | 删除服务 | 同左 | **无** |

## 注册表

| 客户端命令 | RPC (type) | Windows 预期 | Linux 预期 | 断言 |
|---|---|---|---|---|
| `registry read` | `REGISTRY_READ` (71) | 返回键值 | **拒绝**：无注册表 | **无** |
| `registry write` | `REGISTRY_WRITE` (72) | 写入键值 | **拒绝** | **无** |
| `registry create` | `REGISTRY_CREATE_KEY` (73) | 创建键 | **拒绝** | **无** |
| `registry list-subkeys` | `REGISTRY_SUBKEYS_LIST` (88) | 子键列表 | **拒绝** | **无** |
| `registry list-values` | `REGISTRY_LIST_VALUES` (89) | 值列表 | **拒绝** | **无** |
| `registry delete` | `REGISTRY_DELETE_KEY` (97) | 删除键 | **拒绝** | **无** |
| `registry read-hive` | `REGISTRY_READ_HIVE` (133) | 返回 hive 文件字节 | **拒绝** | **无** |

## 扩展

| 客户端命令 | RPC (type) | Windows 预期 | Linux 预期 | 断言 |
|---|---|---|---|---|
| `extensions register` | `REGISTER_EXTENSION` (90) | OS 不匹配或 Init 非空则拒绝 | 同左 | 有 |
| `extensions list` | `LIST_EXTENSIONS` (92) | 已注册模块名列表 | 同左 | 有 |
| `extensions call` | `CALL_EXTENSION` (91) | 执行模块并返回输出 | 同左 | 有 |

## 其它

| 客户端命令 | RPC (type) | Windows 预期 | Linux 预期 | 断言 |
|---|---|---|---|---|
| `mount` | `MOUNT` (134) | 挂载点列表 | 同左 | **无** |
| `screenshot` | `SCREENSHOT` (47) | 返回 PNG 截图字节 | **拒绝**：无显示设备 | **无** |
| `reconfigure` | `RECONFIGURE` (83) | 更新重连/beacon 间隔等 | 同左 | **无** |
| `migrate -p <pid|name>` | `INVOKE_MIGRATE` (37) | 注入载荷；名字可解析 | **拒绝** | 有 |
| `（服务端内部）` | `KILL_SESSION` (4) | 应答后植入体退出 | 同左 | **无** |
| `memfiles list` | `MEMFILES_LIST` (115) | **拒绝**：未实现 | **拒绝** | **无** |
| `memfiles add` | `MEMFILES_ADD` (116) | **拒绝**：未实现 | **拒绝** | **无** |
| `memfiles rm` | `MEMFILES_RM` (118) | **拒绝**：未实现 | **拒绝** | **无** |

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

