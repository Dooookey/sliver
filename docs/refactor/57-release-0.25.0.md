# v0.25.0 发行说明

主题：**扩展能产出文件了**，以及一个**明确没做**的决定。

分支：`feat/implant-capabilities`（自 `v0.24.1` 起）。基线门禁：`check-all` **21 步**。

## 1. 可写 memfs + 产物取回（W2，已完成）

| 能力 | 说明 |
|---|---|
| `fd_write`（fd ≥ 4） | 写入 memfs 条目，按 fd 偏移追加，按需扩容 |
| `path_open` + `oflags & 1`（CREAT） | 条目不存在则新建 |
| `path_unlink_file` | 截断并标记 dirty |
| **产物落盘** | 调用后所有 `dirty` 文件写入 `<SLIVER_EXT_DIR>/<name>.out/`，用普通 `download` 取回 |

新 fixture `wasi-write.wasm`（362 字节）：读 `in.txt` → 写 `out.txt`。

**三层验证**

| 层 | 断言 |
|---|---|
| C 单测 | 调用后 2 个条目；`out.txt` 与 `in.txt` 逐字节相同、`dirty=1`、磁盘副本一致 |
| ctest 门禁 | 同上（落盘目录用**一层**相对路径——ctest 有自己的工作目录，`build/xxx` 这种嵌套会红） |
| RPC harness | `P2 EXT-WRITE ok: out.txt persisted with 7 byte(s)` |

## 2. 扩展的资源上限（W1）：**查证后不做**

spike 结论（详见 `31-code-audit.md` §4.88）：

| 路径 | 结果 |
|---|---|
| 计量 API | 不存在（`wasm3.h` 无 `InstructionLimit`/`SetBreakpoint`，源码无 metering） |
| `d_m3EnableOpTracing` + 自写 `debugOp` | 机制存在，但 `debugOp` 必须定义在 wasm3 的 dispatcher TU 里；`m3_exec.c` 仅 69 行、不含 op 定义 |
| 线程 + `TerminateThread` | 能拦一切，但泄漏运行时且 wasm3 非线程安全 |

**已知限制（必须写明）**：一个死循环的扩展会**挂住**执行它的那条路径。缓解：

1. 只在可控会话里调用扩展（beacon 会话被挂住时 `kill` 掉即可恢复）；
2. 注册前审查模块来源与大小；
3. 真要修，应作为独立工作（先验证 op 转发函数，再加预算）。

## 3. 门禁与数据

| 项目 | 结果 |
|---|---|
| `check-all.ps1` | **21 步 PASSED** |
| Windows / POSIX / ASan `ctest` | 14/14 · 14/14 · 14/14 |
| 扩展测试（C 侧） | 4 个用例：hello / cat / cat-no-files / **write** |
| 体积：默认 | 720,384 / 722,944（预算 760,000） |
| 体积：`-EnableWasm` | **818,688 / 820,736**（预算 880,000） |

## 4. 三个接口级坑（都记在 §4.89）

1. **`path_len` 不含 NUL**：按 `strlen` 比较，传含 NUL 的长度会查不到文件，而模块"成功退出、读到 0 字节"——静默失败最难查；
2. **运行期会增长的集合，计数必须回传**：`file_count` 按值传时，模块新建的文件对调用方不可见，落盘静默为空；
3. **测试数组的条目后来会被 `free`**：塞进去字符串字面量会 `free` 静态内存，直接堆损坏（`0xC0000374`）。

## 5. 未完成

| 项 | 说明 |
|---|---|
| 扩展资源上限 | 见 §2，独立工作 |
| memfs 目录树 | 目前是扁平命名空间；`path_create_directory` 未实现 |
| 进程内 CLR | 仍缺 `mscoree.h` |
| `/RU SYSTEM` | 需管理员 |
