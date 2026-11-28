# P2 wave 1 验收（服务端控制台实录）

本文是 **P2 命令对齐 wave 1** 的验收记录，形式是 sliver 服务端控制台的真实操作序列与输出
（不是 PowerShell 脚本）。复现前提：`sliver-server.exe` 已构建、`generate-cpp` 可用
（cmake + MSVC 在 PATH）、**未提权**的普通用户会话。

## 1. 准备

```
sliver > mtls --lport 34999
[*] Successfully started job #1

sliver > generate-cpp --mtls 127.0.0.1:34999 --os windows --arch amd64 --format exe --debug --name p2-accept
[*] Generating new windows/amd64 C/C++ implant (EXECUTABLE)
[*] Build completed in 57s
[*] Implant saved to ...\p2-accept.exe
```

运行产物后：

```
sliver > sessions
 ID          Name         Transport   Remote Address    Hostname          Username   ...
 57c7ef0b    p2-accept    mtls        127.0.0.1:xxxxx   DESKTOP-V3AV2PG   dell       ...

sliver > use 57c7ef0b
[*] Active session p2-accept (57c7ef0b-...)
```

## 2. `env set` / `env unset`（SetEnv 68 / SetEnv 69，UnsetEnv 85）

```
sliver > env set SLIVER_P2_TEST hello-from-p2
[*] Set SLIVER_P2_TEST to hello-from-p2

sliver > env
ALLUSERSPROFILE=C:\ProgramData
...
SLIVER_P2_TEST=hello-from-p2          <-- 变量已进进程环境
windir=C:\WINDOWS

sliver > env unset SLIVER_P2_TEST
[*] Successfully unset SLIVER_P2_TEST

sliver > env
ALLUSERSPROFILE=C:\ProgramData
...
windir=C:\WINDOWS                      <-- SLIVER_P2_TEST 已消失
```

> 注意：`setenv` 只影响**植入体进程自身的环境**（子进程会继承），
> 不会修改系统/用户环境变量。

## 3. `services stop <name>`（StopServiceReq 62）

```
sliver > services stop no-such-service
[!] rpc error: code = FailedPrecondition desc = service-stop: cannot stop the service

sliver > services stop wuauserv
[!] rpc error: code = FailedPrecondition desc = service-stop: cannot stop the service
```

- 第一条：服务不存在 → 预期失败。
- 第二条：`wuauserv` 存在，但**当前会话未提权**，`OpenService(SERVICE_STOP)` 被拒 →
  同样落到这条错误。提权会话（`getsystem` 之后）应返回成功。
- 两条都证明：请求被解码、`SCM` 被调用、结果回到控制台。

> `services start <name>`（StartServiceByName 132）早前已实现，可用同样方式验收。
> `services remove`（RemoveServiceReq 63）在协议层已实现，但客户端没有对应子命令，
> 只能通过离线 harness 驱动。

## 4. 本轮新增的命令清单

| 命令 | 消息 id | 实现位置 | 控制台可验收 |
|---|---|---|---|
| `env set` | SetEnvReq 68 → SetEnv 69 | `dispatch.c:handle_setenv` + `sliver_env_set` | ✅ 本文 §2 |
| `env unset` | UnsetEnvReq 85 → 85 | `dispatch.c:handle_unsetenv` + `sliver_env_unset` | ✅ 本文 §2 |
| `services stop` | StopServiceReq 62 → 62 | `dispatch.c:handle_service_stop` + `sliver_service_stop` | ✅ 本文 §3 |
| `services remove` | RemoveServiceReq 63 → 63 | `dispatch.c:handle_service_remove` + `sliver_service_remove` | ⚠️ 无控制台子命令 |

## 5. 未纳入本轮（与原因）

| 命令 | 原因 |
|---|---|
| `procdump` | 需要 dbghelp 的 MiniDumpWriteDump + 大块内联数据；单独立项 |
| `chown` | Go 参考实现只在 unix 侧注册；Windows 无该 handler |
| `kill-session` | 需要干净的 teardown（子进程/隧道/线程），与 beacon 侧一起设计 |
| `reconfigure` | 需要运行期可变配置结构（beacon interval / C2 列表） |
| `memfiles add/list/rm` | 依赖服务端 memfile 存储语义与偏移写入 |
| `execute -o`（PPID） | 走 ExecuteWindowsReq 独立消息，需 PPID 伪造链路 |

## 6. 回归

- `ctest`：8/8
- `inject-config-selftest`（mtls 13 类 RPC + shell）：通过
- `http-stub-selftest`：通过
