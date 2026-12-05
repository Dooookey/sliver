# 54 · v0.24 开发规划与排期

v0.23 把 wasm 扩展跑起来并钉进了门禁。但**跑通 ≠ 能用**：v0.23 的垫片只实现了
`fd_write`（输出），而参考实现给扩展的是一个**内存文件系统**（WASI preopen）。任何读文件的
扩展在我们这边都会失败。v0.24 先补这个 P0，再做剩下两项挂账。

基线：`v0.23.1`（sliver `9e70c395` / implant-cpp `7def556`，分支 `feat/implant-capabilities`）。
门禁：`check-all` **20 步全绿**；体积默认 **720,384 / 722,944**（预算 760,000）、
wasm 构建 **812,544 / 815,616**（重型预算 900,000）。

## 0. 本阶段三件事

| 优先级 | 事项 | 为什么 |
|---|---|---|
| **P0** | WASI 文件面（读 memfs） | v0.23 的扩展只能写 stdout；**读文件的扩展直接不可用**，这是"能用"与"能跑"的分界 |
| **P1** | 扩展的**实机路径**：经真实 RPC `RegisterExtension` + `CallExtension` 跑通 | 现在只到"模块能在 C 侧执行"，没验证过 RPC 全链路 + 门开构建 |
| **P1** | 进程内 CLR（`SLIVER_ENABLE_INPROC_CLR`） | 唯一还没实现的开关内能力 |
| P2 | DNS 竞态根因、计划任务 `/RU SYSTEM` | 挂账已久，成本低但不影响能力 |

## 1. 波次 A（W1，P0）：WASI 文件面（只读 memfs）

### 1.1 现状与缺口

| 参考实现 | 我们（v0.23） |
|---|---|
| `WithFS(makeWasmMemFS(memFS))` → WASI preopen 目录 | **没有** |
| `fd_write` | ✅ |
| `args_*` / `environ_*` / `proc_exit` | ✅ |
| `fd_prestat_get` / `fd_prestat_dir_name` / `path_open` / `fd_read` / `fd_close` / `fd_fdstat_get` / `fd_seek` | ❌ |

### 1.2 设计

- **内存文件系统**：`(path → bytes)` 的静态表，由 `CallExtensionReq` 的 memfs 字段（若服务端提供）
  或注册时的元数据填充；第一版先支持**只读**（写入返回 `ENOSYS` 并记 WARN）；
- **fd 表**：0/1/2 = stdin/out/err，3 = preopen 目录，4+ = 打开的文件（仅内存，句柄即索引）；
- preopen 名固定为 `.`（与参考实现的 memfs 根一致），`fd_prestat_dir_name` 返回它。

### 1.3 任务与验收

| # | 任务 | 估时 | 验收 |
|---|---|---|---|
| A1 | fd 表 + memfs 结构（`src/ext/memfs.c`） | 0.7 d | 单测：注册两个文件后按路径查得到 |
| A2 | `fd_prestat_get` / `fd_prestat_dir_name` / `fd_fdstat_get` | 0.5 d | wasm 里能枚举到 preopen 名 `"."` |
| A3 | `path_open` + `fd_read` + `fd_seek` + `fd_close` | 1.0 d | 打开的 fd 能读到文件内容，seek 后再读偏移正确 |
| A4 | 新 fixture：`wasi-cat.wasm`（打开 `data.txt`，读出并写到 stdout） | 0.5 d | C 侧输出等于文件内容 |
| A5 | 双端比对：wazero `WithFS` 跑同一 fixture | 0.5 d | 两侧输出逐字节相同 |
| A6 | 负路径：文件不存在 / 只读被写 | 0.3 d | 明确 `ENOENT` / `ENOSYS`，不崩进程 |

**出口**：`wasi-cat.wasm` 在 C 侧与 wazero 上输出一致，且两者都进门禁。

## 2. 波次 B（W2，P1）：扩展的实机路径

现在 `CALL_EXTENSION` 的端到端只覆盖"门关 → 返回 not enabled"这条路。W2 把它补成真的：

| # | 任务 | 估时 | 验收 |
|---|---|---|---|
| B1 | harness 支持"门开构建"：`inject-config-selftest` 增加 `-WasmExt` 开关，生成植入体时传 `-DSLIVER_ENABLE_WASM_EXT=ON` | 0.7 d | 该模式下植入体日志出现 `capabilities : wasm-ext=1` |
| B2 | harness 用例：`RegisterExtension(wasi-hello.wasm)` → `ListExtensions` 含该名 → `CallExtension` 输出 `hello\n` | 0.7 d | 三条断言，且 `P2 EXTENSIONS ok` 升级为内容断言 |
| B3 | 进 `check-all`（作为门开步骤的一部分） | 0.3 d | 门禁 21 步 |

**出口**：扩展在**真实 RPC 链路**上 register → list → call 全通过；默认构建不受影响。

## 3. 波次 C（W3，P1）：进程内 CLR

| # | 任务 | 估时 | 验收 |
|---|---|---|---|
| C1 | `ICorRuntimeHost` 的 COM vtable 手写声明（`src/win32/clr_host.c`） | 1.0 d | 能拿到 `_AppDomain` 指针 |
| C2 | `Load_3` + `Invoke_3` 调用入口，异常必须被捕获（不能让 CLR 异常崩进程） | 1.0 d | 一个返回 42 的测试程序集调用成功 |
| C3 | `INVOKE_EXECUTE_ASSEMBLY` 在门开时优先走进程内，失败回落进程外 | 0.3 d | 两条路径都能出结果 |
| C4 | 体积测量（CLR 与 wasm 同时开时的预算） | 0.3 d | 见 §5 |

**出口**：`SLIVER_ENABLE_INPROC_CLR=ON` 时进程内加载成功；默认构建不变。

## 4. 波次 D（W4，P2）：收尾

| # | 任务 | 估时 |
|---|---|---|
| D1 | DNS 竞态：在**整套门禁**上下文里连跑 20 次（v0.23 只在单跑上下文跑过 20 次） | 1.0 d |
| D2 | 计划任务 `/RU SYSTEM` 的两条命令写进 runbook（需管理员，本环境无法验证） | 0.2 d |
| D3 | 发版 v0.24.0：发行说明 + 双仓 tag | 0.5 d |

## 5. 体积预算规则（先写死，别到发版才吵）

| 构建 | 当前 | 预算 | 本版预计 |
|---|---|---|---|
| 默认 | 720,384 / 722,944 | **760,000** | 不变（W2 只改 harness） |
| `-EnableWasm` | 812,544 / 815,616 | **880,000** | +8～15 KB（WASI 文件面） |
| `-EnableInprocClr` | — | **860,000** | 新建预算（CLR hosting 约 +10～20 KB） |
| 两者全开 | — | **960,000** | 新增；若超则文档化并重议 |

**规则不变**：任何上调都要在 `size-budget.json` 的台账里写明来源。

## 6. 风险

| 风险 | 影响 | 应对 |
|---|---|---|
| WASI 文件面语义与 wazero 有差异 | 高：扩展行为分叉 | A5 双端比对是硬门禁；fixture 覆盖 open/read/seek/close |
| harness 门开构建拖慢门禁 | 中：+2～3 min | 只在门开步骤里生成一次植入体，复用其产物 |
| COM vtable 手写易错 | 中：崩溃/内存错 | C2 的测试程序集必须含异常路径；失败回落进程外 |
| 体积继续上涨 | 中 | §5 的四档预算，超了先文档化再改 |

## 7. 完成定义

1. `wasi-cat.wasm` 在 C 侧与 wazero 输出一致（进 `check-all`）；
2. 扩展经真实 RPC register → list → call 通过（门开步骤）；
3. `SLIVER_ENABLE_INPROC_CLR=ON` 能进程内加载程序集并回结果；
4. `check-all` **21 步**全绿；
5. v0.24.0 发布，发行说明标注每项"契约验证 / 效果验证"。
