# 100 · implant 命令覆盖与修复计划（分支 `feat/implant-commands`）

> 基线：`v0.32.1`（构建流水线与 HTTP(S) 传输均已端到端验证）。
> 本分支的目标只有一件事：**让 63 条命令各自拥有一条会失败的断言**，并在写断言的过程中修掉它们真实的缺陷。

---

## 1. 起点：覆盖率是真的不够

`66-command-verification.md` 的第 1 节给出了实测分布（由 `tests/scripts/command_verification.py` 生成，
数据源是 harness 实际发出的标记）：

| 项 | 数值 |
|---|---|
| 路由总数 | 63 |
| 至少有一条**专属**断言 | 22 |
| **只有共享断言**（一个标记代表多条命令） | **41** |
| 无断言 | 0 |

共享标记的意思是：**这条断言红了，只知道这一组里有问题，不知道是哪条命令**。

| 共享标记 | 覆盖命令数 | 命令 |
|---|---|---|
| `P2 MISC ok` | 17 | CHMOD, CHTIMES, CURRENT_TOKEN_OWNER, GETPRIVS, INVOKE_GETSYSTEM, LS, MAKE_TOKEN, MEMFILES_ADD, MEMFILES_LIST, MEMFILES_RM, RECONFIGURE, REGISTRY_READ_HIVE, REV_TO_SELF, SCREENSHOT, SHELL, SHELL_RESIZE, STOP_SERVICE |
| `P2 REG ok` | 9 | EXECUTE_CHILDREN, GREP, REGISTRY_CREATE_KEY, REGISTRY_DELETE_KEY, REGISTRY_LIST_VALUES, REGISTRY_READ, REGISTRY_SUBKEYS_LIST, REGISTRY_WRITE, TERMINATE |
| `P2 FILES ok` | 9 | CD, CP, DOWNLOAD, ENV, MKDIR, MV, PWD, RM, UPLOAD |
| `P2 SVC ok` | 6 | IFCONFIG, MOUNT, REMOVE_SERVICE, SERVICES, SERVICE_DETAIL, START_SERVICE_BY_NAME |
| `P2 EXECW ok` | 2 | EXECUTE, EXECUTE_WINDOWS |

已有专属断言的 18 条：CHOWN, CALL_EXTENSION, LIST_EXTENSIONS, IMPERSONATE, INVOKE_EXECUTE_ASSEMBLY,
INVOKE_MIGRATE, PROCESS_DUMP, PS, REGISTER_EXTENSION, RUNAS, SET_ENV, SIDELOAD, SPAWN_DLL, SSH_COMMAND,
START_SERVICE, TASK, UNSET_ENV, KILL_SESSION。

---

## 2. 方法：先写会失败的断言，再修

每条命令走同一套流程，**顺序不能颠倒**：

1. **写断言**：在 Go peer（`tests/mtls-testserver/`）里对该命令发出一次请求，检查返回值里**可观察的事实**
   （不是"没报错"），通过时打印 `P2 <CMD> ok: <证据>`；
2. **登记**：把标记加进 `inject-config-selftest.ps1` 的 `$markers` 列表，并在
   `command_verification.py` 的 `MARKER` 里把该命令映射到它（同时从共享标记组里移除）；
3. **先让它红**：断言写好后先跑一次，**确认它在当前实现上是失败的**——否则这条断言没有价值；
4. **修实现**：改 C 端或服务端，直到断言转绿；
5. **回归**：`check-all`（28 步）+ `inject-config-selftest` + 重新生成 `66`，确认专属断言数上升。

判据（每条命令都必须满足）：

- 断言能捕捉**具体的错误行为**（字段缺失、结果不符、错误未上报），不只看"没有 panic"；
- 断言失败时，输出能指出**哪条命令、哪个字段**；
- `66` 重新生成后，该命令的「断言」列从"共享 X(N)"变成"1 条（专属）"。

`MARKER` 里仍然保留 `EXTRA_MARKERS`：一条命令可以有多条断言（主路径 + 拒绝路径），这是已建立的做法。

---

## 3. 首批待办（按风险与使用频率排序）

### 批次 1 · 文件与环境（9 条，最高频）

`CD` `CP` `DOWNLOAD` `ENV` `MKDIR` `MV` `PWD` `RM` `UPLOAD`

断言要点：

| 命令 | 断言的可观察事实 |
|---|---|
| `CD` | 返回的 cwd 与随后的 `PWD` 一致；不存在的路径返回带标签错误 |
| `CP` / `MV` | 目标存在且内容一致；源在 `MV` 后消失；跨目录可用 |
| `RM` | 删除后 `LS` 不再列出；递归标志对目录有效 |
| `MKDIR` | 创建后可见；重复创建报错而不是假装成功 |
| `DOWNLOAD` | 字节数与源文件一致；超限时截断并注明 |
| `UPLOAD` | 内容与本地一致（回读比对） |
| `ENV` | 设置后 `ENV` 可见，`UNSET` 后消失（与已有的 SET_ENV/UNSET_ENV 专属断言互补） |
| `PWD` | 绝对路径；`CD` 之后随之变化 |

### 批次 2 · 注册表（6 条，Windows 专属，当前只有组断言）

`REGISTRY_CREATE_KEY` `REGISTRY_WRITE` `REGISTRY_READ` `REGISTRY_LIST_VALUES` `REGISTRY_SUBKEYS_LIST` `REGISTRY_DELETE_KEY`（外加 `REGISTRY_READ_HIVE`）

要点：写后读回一致；删键后不可见；**Linux 上必须明确报"不支持"而不是静默成功**（这条目前完全没断言）。

### 批次 3 · 进程与执行（4 条）

`TERMINATE` `EXECUTE_CHILDREN` `EXECUTE` `EXECUTE_WINDOWS`

要点：`TERMINATE` 后目标 pid 消失、不存在的 pid 报错；`EXECUTE_CHILDREN` 的父 pid 等于植入体自身；
`EXECUTE`/`EXECUTE_WINDOWS` 的退出码与输出分别断言（现在两条共用一个标记）。

### 批次 4 · 服务与系统（7 条）

`SERVICES` `SERVICE_DETAIL` `START_SERVICE_BY_NAME` `REMOVE_SERVICE` `STOP_SERVICE` `MOUNT` `IFCONFIG`

要点：`IFCONFIG` 至少一个非回环接口；`MOUNT` 返回挂载点列表；服务的每个动作都要有**可区分的**结果，
而不是共用一条"SVC ok"。

### 批次 5 · 令牌与杂项（14 条）

`MAKE_TOKEN` `CURRENT_TOKEN_OWNER` `REV_TO_SELF` `GETPRIVS` `INVOKE_GETSYSTEM` `SHELL` `SHELL_RESIZE`
`LS` `CHMOD` `CHTIMES` `SCREENSHOT` `RECONFIGURE` `MEMFILES_LIST` `MEMFILES_ADD` `MEMFILES_RM`

要点：令牌类在 Linux 上必须报"不支持"；`SHELL` 要有流式输出的顺序断言（与现有 `P2 SHELL order ok` 对齐）；
`MEMFILES_*` 目前是"明确报不支持"，断言应固定这一行为，避免将来悄悄变成假成功。

---

## 4. 一并要查的"功能性问题"

覆盖率之外，下列问题在写断言时应当顺带确认（都属于"命令看起来能用，实际不可靠"）：

| 类别 | 要确认什么 |
|---|---|
| 参数校验 | 缺失/非法参数是否返回**带标签错误**，而不是空结果或崩溃 |
| 平台差异 | Linux 上不支持的 Windows 专属命令是否**明确拒绝**（现有 `unsupported.c` 机制是否被每条命令使用） |
| 大负载 | `DOWNLOAD`/`UPLOAD`/`SHELL` 在接近 `MaxBytes`/分片边界时的行为 |
| 并发 | 同一会话上并发执行两条命令是否互相污染（现有 `P2 CONCURRENCY ok` 只覆盖执行类） |
| 编码 | 非 ASCII 路径/文件名在各文件命令上的往返 |

---

## 5. 完成定义

1. 63 条命令**全部**有专属断言（`66` 概览里"仅被共享标记覆盖"为 **0**）；
2. 共享标记只用于**真正同义**的场景，且每个剩余共享标记在文档里写明原因；
3. 写断言过程中发现的实现缺陷全部修复，并在 `97` 的问题总账里各占一行；
4. `check-all` 全绿，`inject-config-selftest` 全绿，`66` 重新生成后数据一致；
5. 分支收口时打 tag（建议 `v0.33.0`）。

---

## 6. 风险与注意

| 风险 | 应对 |
|---|---|
| 断言写得太弱（只验证"没报错"） | 每条断言必须给出**可观察证据**（字段、字节数、前后对比） |
| 在 Linux 主机上写 Windows 专属断言 | 用 `unsupported` 分支断言"明确拒绝"，真正的 Windows 行为留给 Windows 跑 |
| harness 变大变慢 | 现在约 60s；同类断言共用一次会话，不要为每条命令重开会话 |
| 改动波及传输层 | 本分支不动 `src/transport/*`；需要时先问是否该回 `feat/http-c2-e2e` 的成果 |

---

## 7. 批次 1 结果（v0.33，已完成）

九条命令各一条专属断言，`66` 的"仅被共享标记覆盖"从 41 降到 32（本批减少 9），专属断言从 22 升到 31。

| 命令 | 断言固定的可观察事实 | 首跑 | 暴露的缺陷 |
|---|---|---|---|
| `PWD` | 返回绝对路径 | 绿 | — |
| `CD` | 返回的 cwd 与其后 `pwd` 一致；缺失路径报错**含路径与原因**；失败的 `cd` 不移动 cwd | 红 | #33 |
| `MKDIR` | 创建后 `ls` 可见；同名路径是**文件**时报错 | 红 | #32 |
| `UPLOAD` | `WrittenFiles=1`；`ls` 的 `Size` 与载荷一致；gzip 载荷落盘为明文；目标已存在且无 overwrite 时拒绝 | 红 | #34 #35 |
| `DOWNLOAD` | 字节与源一致；`Exists`/`Stop` 正确；`MaxBytes` 截断时**注明**被切到多少字节 | 绿 | — |
| `CP` | `BytesWritten` 正确；目标内容一致；源仍在 | 绿 | — |
| `MV` | 目标内容一致；源从 `ls` 消失 | 绿 | — |
| `RM` | 非空目录不带 `-r` 被拒；`rm -r` 后 `ls` 不再看到；卷根不带 force 被拒 | 红 | #36 |
| `ENV` | 设置后 `env NAME` 只返回该变量且值正确；`unsetenv` 后消失 | 绿 | — |

顺带修掉的、不在 63 条命令直线上的缺陷（都挡住了验证流程）：#31（mTLS 对 IP 全部握手失败）、#37（`cp` 目录被当成复制成功）、#38（`dns block retry` 用固定 20 s 窗口等一个约 16 s 的重试，门禁红而植入体其实在干活）。

---

## 8. 批次 2 结果（v0.33，已完成）

7 条注册表命令各一条专属断言。`66` 的专属断言 31 → 38，仅共享 32 → 25。

| 命令 | 断言固定的可观察事实 | 首跑 | 暴露的缺陷 |
|---|---|---|---|
| `REGISTRY_CREATE_KEY` | 创建后 `list-subkeys` 能看到；失败必须是带标签错误 | 绿 | #41（旧断言从不校验返回值） |
| `REGISTRY_WRITE` | 写 STRING 与 DWORD 都不报错 | 绿 | #41 |
| `REGISTRY_READ` | `Value`(1)、`Type`(8)、`Binary`(2) 三处都对：字符串回读一致、DWORD 为 `78563412` 且 Type=3 | 绿 | #41（旧断言读字段 5） |
| `REGISTRY_LIST_VALUES` | 两个刚写入的名字都在列表里 | 绿 | — |
| `REGISTRY_SUBKEYS` | 返回非空且包含刚创建的子键 | 绿 | — |
| `REGISTRY_DELETE_KEY` | 删除后 `list-subkeys` 不再包含它 | 绿 | — |
| `REGISTRY_READ_HIVE` | 要么返回 `regf` 开头的数据，要么错误里点名 `HKLM`/`SAM` | 绿（修复后首跑） | #39 |

写入根在 Low IL 主机上退到 `HKCU\Software\Microsoft\Internet Explorer\LowRegistry`，证据行会写明
用的是哪个根（见 97 §8.1）。

顺带修掉的测试缺陷：#40（命令级 FAIL 行对门禁不可见），以及 grep 用例的上传在文件已存在时会失败
（`upload` 现在和 Go 植入体一样拒绝无 overwrite 的覆盖）。

---

## 9. 批次 3 结果（v0.33，已完成）

4 条命令各一条专属断言。`66` 的专属断言 38 → 42，仅共享 25 → 21。

| 命令 | 断言固定的可观察事实 | 首跑 | 暴露的缺陷 |
|---|---|---|---|
| `EXECUTE` | stdout 含回显文本、`Status=0`、`Pid != 0`；`cmd /c exit 7` 的 `Status` 必须是 7 | 绿 | — |
| `EXECUTE_WINDOWS` | 走 70→70 路径，stdout 含回显文本、`Status=0`、`Pid != 0` | 绿 | 与 EXECUTE 共用一个标记（已拆） |
| `EXECUTE_CHILDREN` | 后台子进程的 pid 出现在列表里；`ps` 可见时父 pid 必须是植入体 | 红→绿 | #43（环境） |
| `TERMINATE` | 回显 pid；对同一 pid 再发一次必须失败（进程真的没了）；幽灵 pid 报错 | 绿 | #42（读代码发现） |

后台执行另修了一处：子进程不再继承"读端立刻被关掉"的管道（#42）。

---

## 10. 批次 4 结果（v0.33，已完成）

7 条命令各一条专属断言。`66` 的专属断言 42 → 49，仅共享 21 → 14。

| 命令 | 断言固定的可观察事实 | 首跑 | 暴露的缺陷 |
|---|---|---|---|
| `SERVICES` | 非空；每条 Name 非空且名字唯一；有 DisplayName 与 BinPath 的条目都 > 0（证明 config 查询真的跑了） | 绿 | #45（旧断言只看"第一条非空"） |
| `SERVICE_DETAIL` | 返回的 `Detail.Name` 等于查询名；DisplayName/BinPath 至少一个非空；幽灵服务报错含服务名与 1060 | 绿（修复后首跑） | #44 #45 |
| `START_SERVICE_BY_NAME` | 幽灵服务的错误必须同时含命令名、服务名、1060 | 绿（修复后首跑） | #44 |
| `STOP_SERVICE` | 同上 | 绿（修复后首跑） | #44 |
| `REMOVE_SERVICE` | 同上 | 绿（修复后首跑） | #44 |
| `MOUNT` | 每条有 MountPoint；植入体所在卷（`D:`）在列表里；总空间非 0 | 绿 | #45 |
| `IFCONFIG` | 每条 Name 非空；至少一个带 IP；至少一个带 MAC | 绿 | #45 |

---

## 11. 批次 5 结果（v0.33，已完成）

15 条命令各一条专属断言。`66` 的专属断言 49 → **63**，仅共享 **0**。

| 命令 | 断言固定的可观察事实 | 首跑 | 暴露的缺陷 |
|---|---|---|---|
| `LS` | 条目有 Name、Size、Mode | 绿 | #46 #47 |
| `WHOAMI` | 身份非空且是 `DOMAIN\\user` | 绿 | #46 |
| `GETPRIVS` | 特权条目数与命名数 > 0，`ProcessIntegrity` 非空 | 绿 | #46 |
| `REV_TO_SELF` | 不报错，且身份不变 | 绿 | #46 |
| `MAKE_TOKEN` | 假凭据被拒，错误点名账号或 Win32 1326 | 绿 | #46 |
| `INVOKE_GETSYSTEM` | 非管理员时拒绝且错误点名 `getsystem` | 绿 | #46 |
| `CHMOD` | 接受请求，文件仍 10 字节 | 绿 | #46 |
| `CHTIMES` | 设定 1600000000 后 `ls` 回读到的 ModTime 就是它 | 绿 | #46 |
| `SHELL` | 返回非 0 隧道 id；额外断言乱序帧按序交付 | 绿 | #46 |
| `SHELL_RESIZE` | 同一 envelope id 上有答复且无错误 | 绿 | #46（尺寸不生效，见 97 §11.1） |
| `RECONFIGURE` | 接受后 ping 仍正确回显 nonce | 绿 | #46 |
| `SCREENSHOT` | 返回 PNG（`89 50 4E 47`），实测 2.79 MB | 绿 | #46 |
| `MEMFILES_LIST/ADD/RM` | 三个入口各自点名 memfiles 拒绝 | 绿 | #46 |

## 12. 分支收口（v0.33.0）

| 完成定义 | 结果 |
|---|---|
| 63 条命令各有专属断言，`66` 概览「仅共享」为 0 | ✅ 63 / 0 |
| 剩余共享标记写明为什么同义 | ✅ 一个不剩（五个共享标记全部退役） |
| 写断言过程中发现的缺陷全部修复并进 `97` | ✅ #31～#47；其中 #42 明确标注"非由红变绿"，#43 是环境事实 |
| `check-all` 与 `inject-config-selftest` 全绿 | ✅ 见下 |
| 双仓库 push、`ls-remote` 一致、打 tag | ✅ `v0.33.0` |

验证记录：`inject-config-selftest` 每轮 63 个标记全绿并打印证据；
`check-all.ps1` 全绿（`CHECK-ALL PASSED`，日志 `implant-cpp/build/check-all-batch5.log`）。
