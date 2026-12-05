# 62 · v0.28 规划与排期：命令面全量对齐 + dispatch 拆分 + 隐蔽性

五条需求，逐条落到可执行的任务上。先给结论：**本版不改协议、不改 wire，只改 C 侧实现的结构、
覆盖面与副作用**——因为需求 5（长期稳定）要求所有改动都建立在既有稳定行为之上，而需求 4 说明
主战场是植入体的命令实现。

需求映射：

| # | 需求 | 落点 |
|---|---|---|
| 1 | 全量检索服务端 + C/C++ 项目，对齐全部命令功能点（含参数） | W0 盘点 → W2 对齐 |
| 2 | implant 命令实现保持良好隐蔽性 | W3 |
| 3 | `rpc/dispatch.c` 承载直接实现、行数过高 | W1 拆分 |
| 4 | 分支主要针对 implant 命令功能点 | 全部波次围绕 C 侧命令实现 |
| 5 | 所有更改建立在长期稳定运行之上 | W4（先建护栏再改行为） |

基线：`v0.27.0`（sliver `480b05bf` / implant-cpp `bbdb1d3`）。门禁 `check-all` **21 步**。

## 0. 现状（实测，不是估计）

| 事实 | 数值 |
|---|---|
| `src/rpc/dispatch.c` 行数 | **2784** |
| 其中 `handle_*` 函数 | **62** |
| 最大 handler | `ls_collect` **448** 行、`handle_ssh_command` **320** 行、`handle_ping_impl` 152 |
| 控制台命令定义（cobra `Use:`） | **约 71** 个，分布 20+ 个域目录 |
| 已知挂账集中记录 | `64-known-debts.md` |

**判断**：`dispatch.c` 同时承担了 ① protobuf 解析、② 业务实现（如 `ls_collect` 的目录遍历）、
③ 平台调用。这三件事混在一个文件里，既让它长，也让"对齐参数"这种改动无法局部化。

## 1. 波次 A（W0，P0）：命令矩阵盘点

**产出**：`63-command-matrix.md`，每行一个命令：

```
命令 | 服务端参数（含默认值） | RPC 类型号 | C 侧 handler | 参数覆盖状态 | 缺口
ls   | --path/--recursive/--depth/--details/--timeout/-o/--filter | 5 | ls_collect | 部分 | 缺 --recursive/--filter
```

做法：
- 服务端侧：脚本解析 `client/command/**/commands.go` 的 `Use:` 与 `Flags()`（cobra 的 flag 名 + 默认值）；
- C 侧：从 `src/rpc/dispatch.c` 抽取每个 handler 实际解析的字段号（有 `field == N` 的证据）；
- 两边用 **RPC 类型号**关联（`protobuf/sliverpb/constants.go` 是唯一真相）。

**验收**：矩阵里每一行都有"覆盖状态"三选一：`完整` / `部分（列缺口）` / `未实现`。
**没有"未知"**——查不清的必须写成一行"待确认 + 为什么查不清"。

估时：**1.5 d**（脚本 0.8 + 人工核对 0.7）。

## 2. 波次 B（W1，P0）：`dispatch.c` 拆分

**原则**：机械拆分，**零行为变化**。门禁 21 步是唯一验收标准，拆分前后必须都绿。

| 步骤 | 内容 |
|---|---|
| B1 | 建 `src/rpc/handlers/` 与 `src/rpc/proto/` 两个目录 |
| B2 | 把"解析 + 业务"拆开：`proto/parse_<domain>.c` 只做 protobuf ↔ 结构体，`handlers/<domain>.c` 只做业务 |
| B3 | 按域切分：`fs`（ls/cd/pwd/cat/rm/mv/cp/mkdir/download/upload）、`proc`（ps/kill/execute/…）、`session`（ping/close/reconfigure）、`token`（impersonate/make-token/runas）、`service`、`net`（ifconfig/netstat/ssh）、`ext`（register/list/call）、`recon`、`misc` |
| B4 | `dispatch.c` 只保留：读请求头 → 查表 → 调用 handler → 编码响应 |
| B5 | 大函数就地分解：`ls_collect`（448 行）拆成 collect/walk/format 三段 |

**验收**：
- `dispatch.c` ≤ **400 行**；单文件 ≤ 600 行；最大函数 ≤ 120 行；
- 门禁 21 步全绿；`size` 变化 ≤ ±2 KB（拆分不应改变代码生成）；
- 每个 handler 文件顶部写清"它对应哪个 RPC 类型号 + 服务端命令"。

估时：**3 d**（机械搬运 1.5 + 大函数分解 1 + 回归 0.5）。

**风险**：`static` 函数被多个 handler 共用（如 `ext_dir`）→ 抽到 `src/rpc/common/`。
**防回归**：每拆一个域就单独跑一次 `check-all`，而不是全部拆完再跑。

## 3. 波次 C（W4a，P0，先于行为改动）：长期稳定护栏

需求 5 要求"改动建立在长期稳定之上"，所以护栏**必须在 W2 之前**建好，否则改坏了也发现不了。

| 项 | 内容 | 估时 |
|---|---|---|
| C1 | `tests/scripts/soak-long.ps1`：单会话长跑 2 h（可配），每 30 s 一次 `ping`+`ls`，记录 RSS/句柄数曲线 | 0.8 d |
| C2 | 泄漏判定：RSS 增长 > 20% 或句柄增长 > 100 判 FAIL，输出曲线到 `build/soak-<ts>.log` | 0.4 d |
| C3 | 重连路径：断链 → 重连 → 继续执行 3 次，断言无泄漏、无重复 tick | 0.5 d |
| C4 | 把 C1 挂进 nightly（每夜一次 30 min 版） | 0.3 d |

**验收**：护栏在 W2 开始前跑过一次并留基线数据；W2 每个波次结束再跑一次，与基线对比。

估时：**2 d**。

## 4. 波次 D（W2，P1）：命令参数对齐

按 W0 矩阵的"部分/未实现"逐项补齐。已知的重点（W0 会给出完整清单）：

| 命令 | 已知缺口（待 W0 确认） | 说明 |
|---|---|---|
| `ls` | `--recursive` / `--depth` / `--filter` / `--details` | `ls_collect` 已有遍历骨架，缺参数到行为的映射 |
| `ps` | `--overflow` / `--own` | 参考实现支持"命令行溢出读取"，C 侧未做 |
| `download` | 目录递归、断点续传 | 目前单文件 |
| `execute-assembly` | `--amsi-bypass` 等参数 | 参考实现的旁路选项 |
| `shell` | 参数与管道行为 | 与 `ssh` 共用一套实现 |

**每项的做法固定为四步**：① 对着服务端参数写测试（先红）；② 实现；③ 门禁断言；④ 矩阵状态更新。

**验收**：矩阵里 `部分` 的行数降到 0（或每行都写明"有意不做 + 理由"）。
估时：**4 d**（按 6-8 个命令计）。

## 5. 波次 E（W3，P1）：隐蔽性

**先立法，再改造**。产出 `65-stealth-guidelines.md`，然后把现有实现按条对照。

| 类别 | 具体项 | 现状 |
|---|---|---|
| 进程创建 | 是否带 `CREATE_NO_WINDOW`、父进程、命令行可见性 | **未审计** |
| 命令行 | `powershell -Command "..."` 会把载荷写进 4688 日志 | **已知缺口**（.NET 路径） |
| 落地文件 | 扩展 `.wasm`、`.out/` 产物、.NET 临时文件的名字与位置 | 现在用 `%TEMP%/sliver-ext/`，名字直白 |
| 写注册表 | `StartService` 的服务名/路径 | 未审计 |
| 网络特征 | DNS 分块固定、HTTP 头顺序 | 未审计 |
| 日志 | release 构建是否残留 `LOG_DEBUG` 文本 | 已有 `IMPLANT_DEBUG_LOG` 开关，需确认 release 无残留 |

**验收**：每一条都有"当前行为 + 判定（可接受/需改）+ 改法"，需改的进 W2 之后的补丁。
估时：**2 d**（审计 1 + 改造 1）。

## 6. 波次 F（W4b，P2）：收尾

| 项 | 估时 |
|---|---|
| 全量回归：门禁 + 长跑 + nightly soak | 0.5 d |
| 发版 v0.28.0，逐项标注"契约验证 / 效果验证 / 未验证" | 0.5 d |

## 7. 顺序与理由

```
W0 盘点  →  W1 拆分  →  W4a 护栏  →  W2 对齐  →  W3 隐蔽性  →  W4b 回归发版
  1.5d       3d          2d          4d          2d           1d          ≈ 13.5 d
```

- **W1 在 W2 之前**：先把文件拆开，参数对齐才能局部化——否则每加一个参数都在 2784 行里改；
- **W4a 在 W2 之前**：需求 5 的硬要求，没有基线就无法证明"改完仍然稳定"；
- **W3 在 W2 之后**：隐蔽性改造会动到命令实现，等参数对齐稳定后再改，避免两件事混在一起排查。

## 8. 不做什么（写清楚，避免范围蔓延）

| 不做 | 理由 |
|---|---|
| 新增 RPC / 改 wire 格式 | 需求 4 说主战场是命令实现；协议变更风险最高、收益最低 |
| 恢复进程内 CLR | v0.26.0 已退役，缺 `mscoree.h` |
| 尺寸复盘 | 按操作者要求延后（见 `64-known-debts.md` §5） |
| 重写 `ls_collect` 的算法 | 只做分解，不改行为；算法优化留给后续版本 |

## 9. 完成定义

1. `63-command-matrix.md` 覆盖全部命令，无"未知"状态；
2. `dispatch.c` ≤ 400 行，门禁 21 步绿，体积变化 ≤ ±2 KB；
3. 长跑护栏有基线，且 W2 之后曲线不劣化；
4. 矩阵里"部分"归零或逐条写明理由；
5. `65-stealth-guidelines.md` 落地，需改项有对应提交；
6. v0.28.0 发布。

## 10. 补充（据 2026-12-06 的实测与新增要求）

### 10.1 行数更正与工具陷阱

`src/rpc/dispatch.c` 的实际行数是 **2985**（非空 2784）。此前报成 2784 是因为用了
`Measure-Object -Line`——**它只数非空行**。统计行数一律用 `wc -l` 或按 `\n` 切分。

### 10.2 W0 首轮实测结果（`63-command-matrix.md` 已生成）

| 项 | 数值 |
|---|---|
| `dispatch.c` 总行数 | **2985** |
| `g_handlers[]` 路由条目 | **83** |
| 被路由到的 handler | 68 |
| 文件内定义的 handler | 69 |
| **有命令名标签的请求类型** | **20 / 83** |
| 客户端 cobra 命令/子命令 | 39 |

**两个新发现，直接进后续波次**：

1. **标签表只覆盖 24%**：`g_commands[]` 只给 20 个类型起了名字。这既是运维可见性问题
   （报错时不告诉用户是哪个命令），也让矩阵无法自解释 → 列为 **W1 的附带任务**（补全标签，
   每个类型都要有名字）。
2. **39 个客户端命令 vs 83 条路由**：说明"命令名 → RPC"不是一对一（一个命令可能发多种请求，
   如 `download` 有异步/同步两条路）。矩阵下一步要把这一列补上，需要解析客户端里的
   `RpcCall(... <Xxx>Req ...)`，属 W2 的前置。

### 10.3 新增交付物：逐命令验收手册

操作者要求"能根据文档逐条验收每条命令"，因此 W2 增加一个**硬性产出**：

`docs/refactor/66-command-verification.md`，每条命令一节，格式固定：

```
### ls
服务端参数：--path、--recursive、--depth、--details、--timeout、-o、--filter
implant 支持：--path、--details（其余未实现，见缺口）

测试命令：
  ls -p C:\Windows
预期输出（要点）：
  - 返回若干 FileInfo，Name/Size/Mode 非空
  - Path 等于 C:\Windows
验收判定：通过 / 部分（缺 --recursive）/ 失败
```

**验收方式**：在一个真实会话里按文档逐条执行，输出与"预期输出"比对；
每条命令的"验收判定"三选一，**不允许空白**。

这条同时是 W3（隐蔽性）的基线——同一份手册里加一列"该命令是否产生可见副作用"。

### 10.4 W0 收尾：命令↔RPC 归属（域级）与候选缺口初判

**粒度选择**：命令在 `<domain>/commands.go` **声明**、在别的文件**实现**、且多命令共用 helper。
用正则做命令级归属会产出"看起来确定、实际错误"的边，所以矩阵按**域**归属；命令级细化留给
W2（逐条实现并验收时自然确定）。

**归一化吸收的命名差异**（否则缺口全是假阳性）：
`InvokeExecuteAssemblyReq` ↔ `SLIVER_MSG_INVOKE_EXECUTE_ASSEMBLY_REQ`、
`InvokeSpawnDllReq` ↔ `SLIVER_MSG_SPAWN_DLL_REQ`、`GetPrivsReq` ↔ `GETPRIVS_REQ`、
`RunAsReq` ↔ `RUNAS_REQ`；驼峰转换必须识别连续大写（`SSHCommand`→`SSH_COMMAND`，
否则变成 `S_S_H_COMMAND`）。

**候选缺口初判**（11 条，W2 逐条确认）

| 候选 | 初判 | 依据 |
|---|---|---|
| `PIVOT_LISTENERS_REQ` / `PIVOT_START_*` / `PIVOT_STOP_*` | **不适用** | 反向端口转发监听器由**服务端**管理，不经植入体 |
| `RPORT_FWD_*`（三条） | **不适用** | 同上，服务端侧监听器管理 |
| `BOF_OUTPUT_REQ` | **不适用** | 服务端↔客户端的流式输出，与植入体无关 |
| `CLOSE_SESSION_REQ` | **待确认** | 我方用 `KILL_SESSION_REQ` 实现同类语义；需确认是否要独立区分"优雅关闭"与"强杀" |
| `SERVICE_INFO_REQ` | **待确认** | 我方有 `SERVICE_DETAIL_REQ`；需确认 proto 里是否真有 `ServiceInfoReq`，还是正则误匹配 |
| `REGISTRY_SUB_KEY_LIST_REQ` | **命名差异** | 我方 `REGISTRY_SUBKEYS_LIST_REQ`，语义相同 → W2 统一命名 |

**W0 结论**：矩阵可用；真正的"植入体侧未实现"候选只剩 **3 条待确认** + 1 条命名统一，
其余 7 条可判定为不适用。
