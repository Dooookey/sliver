# v0.28.0 发行说明

主题：**把命令实现从"能跑"变成"结构上正确、参数上对齐、长期可验证"**。
四条需求对应四项工作：全量命令对齐（W1）、保持隐蔽（W3）、`rpc/dispatch.c` 消肿（W1 的分层结果）、
以及"在长期稳定运行的基础之上"（W4a 长跑护栏）。

分支：`feat/implant-capabilities`（自 `v0.27.0` 起）。门禁：`check-all` **23 步 PASSED**。

---

## 0. 一句话结果

| 指标 | v0.27.0 | **v0.28.0** |
|---|---|---|
| `src/rpc/dispatch.c` | 2985 行 | **约 1900 行** |
| `src/rpc` 平台条件 | 31 处 | **0 处（门禁强制）** |
| 参数对齐 | 未度量 | **57/57 RPC 字段全部读取，缺口 0** |
| 长跑验证 | 无 | **soak + 重连，实测稳态无增长** |
| 临时文件指纹 | `sl-*` 前缀 | **无标识随机名** |

---

## 1. W1：命令对齐 + 分层改造

### 1.1 分层规则（本次确立并机械化）

> `src/rpc/**` 不得出现 `#if *_WIN32`；平台层回答"怎么做"，RPC 层只管"收到什么、回什么"。

`check-layering.py` 已进入 `check-all` 门禁（第 23 步），**新增一个平台条件即让门禁变红**。

### 1.2 迁移结果

`dispatch.c` 从 2985 行降到约 1900 行，命令实现按职责落到：

| 新文件 | 内容 |
|---|---|
| `src/rpc/registry_rpc.c` | 注册表读写/创建/删除 |
| `src/rpc/services_rpc.c` | 服务枚举/详情/停止/移除/启动 |
| `src/rpc/exec_rpc.c` | 子进程执行族 |
| `src/rpc/misc_rpc.c` | procdump、reconfigure |
| `src/platform/<os>/tempfile.c` | 临时文件策略（含回退与随机名） |
| `src/platform/<os>/ssh.c` | SSH 执行 |
| `src/platform/<os>/sideload.c` | 加载器（rundll32 / 无） |
| `src/platform/<os>/shellhost.c` | PowerShell 宿主选择 |
| `src/platform/<os>/migrate.c` | 注入（三态返回：完成/不支持/失败） |
| `src/platform/<os>/unsupported.c` | "该平台不支持哪些消息" |
| `src/platform/<os>/osname.c` | 平台名（`windows`/`linux`/`darwin`） |

### 1.3 过程中发现的**真实缺陷**（不是搬代码，是修 bug）

| 缺陷 | 影响 |
|---|---|
| POSIX 上 `SET_ENV`/`UNSET_ENV`/`SERVICES` 未路由 | 服务端收到"unknown message type" |
| POSIX 上 `EXECUTE_WINDOWS`/`CHOWN`/`KILL_SESSION`/`MEMFILES` 未路由 | 同上 |
| POSIX `start-service` 桩声称"W2 才支持"，实际平台层早已实现 | 谎报能力 |
| `spawn-dll`/`sideload`/`execute-assembly` 写临时文件**正路径从未被执行**（`%TEMP%` 被拒 errno 13） | 三个命令的载荷处理实际不可用 |

最后一项尤其说明问题：**测试只覆盖了"参数缺失"分支**，正路径是空的。修复方式是给
`sliver_temp_write` 加候选目录回退，而不是在测试里绕过。

---

## 2. W2：参数对齐（57/57）

命令行的 flag **不是契约**：`ls --recursive` 之类由客户端处理，不落 wire。
对齐的最小单位是 **RPC 字段**，由 `param_matrix.py` 生成 `67-param-matrix.md`。

| 请求 | 处理 |
|---|---|
| `SpawnDllReq` | `Data` 必填并真正加载；`ProcessName` 非空**显式拒绝**（不静默自加载） |
| `SideloadReq` | `Args` 透传给加载器；`ProcessName`/`ProcessArgs` 显式拒绝 |
| `InvokeExecuteAssemblyReq` | `ProcessArgs` 作为单个字符串传给入口点；`Process` 显式拒绝 |
| `RegisterExtensionReq` | `OS` **校验**（不匹配则拒绝）；`Init` 显式拒绝 |
| `EnvReq.Name` | 按名过滤（此前无视请求、永远返回全部） |
| `InvokeMigrateReq.ProcName` | 通过进程列表解析（此前静默无效），找不到即报错 |

**报告工具本身也修了三次**：把响应结构体当请求、参数跨行的解码函数不可见、字段 9（信封）误报。
现在报告分 `gap` / `delegated`（交给 worker 解析）/ `n/a`（已确认无需读），只有 `gap` 计缺口。

---

## 3. W3：隐蔽性

| 改动 | 前 | 后 |
|---|---|---|
| 临时文件名 | `sl-<tick/pid>-<长度>` | `<16 位随机 hex>`（CSPRNG，8 次重试） |
| POSIX 权限 | `fopen` → 通常 0644（**同机用户可读**） | `open(..., O_CREAT\|O_EXCL, 0600)` |

规则与**仍未消除的暴露面**（命令行可见性、扩展注册表目录名、内存载荷不擦除等）见
`65-stealth-guidelines.md`，并为后续新代码列出 7 条检查单。

---

## 4. W4a：长跑护栏

| 能力 | 说明 |
|---|---|
| soak | 对端每 N 秒 ping+ls，harness 采样植入体 RSS/句柄，超阈值判 FAIL，曲线落盘 |
| 预热窗口 | 第一版把冷启动到工作集的变化报成 **297% 泄漏**；加 `-SoakWarmupSeconds` 后同一 run 为 **+1.9%** |
| 重连 | `-drop-rounds` 断链 N 次，**事件驱动**等待（对端 `ACCEPT n`），实测 3 次断开后同进程回归、无泄漏 |

重连的根因值得记：植入体只在**会话活过 60 s** 或干净结束时重置失败计数，否则退避翻倍
（60→120→240）。这是**正确行为**，错的是测试用墙钟窗口去赌。

---

## 5. 验证

| 项 | 结果 |
|---|---|
| `check-all` | **23 步 PASSED** |
| Windows ctest | 15/15 |
| POSIX `-Werror` + ctest | 14/14 |
| 真实植入体 harness | `exit=0`，全部命令标记通过 |
| soak（4 分钟 / 18 采样） | rss +1.9%，handles −1 |
| 重连（3 次断开） | 同进程存活，rss +3.3%，handles +11 |
| 临时目录残留 | 无 |

**只有 POSIX `-Werror` 能抓到的两个真 bug**（Windows 构建均通过）：
`format-truncation`（缓冲不足）与 `-Waddress`（对字符数组判空恒假）。
这是该构建留在门禁里的直接理由。

---

## 6. 已知限制（详见 `64-known-debts.md`）

- 进程内 CLR 已退役（无 `mscoree.h`），故 `execute-assembly` 起子 PowerShell，命令行可见。
- 远程注入类参数（`Process`/`ProcessName`）**明确拒绝**而非静默忽略。
- 扩展 memfs 无真实层级；`CallExtensionReq.Args` 未传给模块；POSIX 未覆盖 wasm 扩展。
- 内存载荷不擦除、无 `mlock`。
- 体积预算暂不盯（功能优先）。
