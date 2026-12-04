# 51 · Sliver 扩展的 wasm ABI（v0.23 A1）

本文件是 v0.23 W1 的**第一步**：在写任何运行时代码之前，把"扩展到底是什么形状"钉死。
依据是参考实现 `implant/sliver/extension/wasm.go`（Go 植入体，wazero）。

## 1. 一句话结论

**Sliver 扩展 = WASI 模块，没有自定义宿主函数。**

C 植入体不需要去猜一组 `sliver_*` 导入；它需要的是**一个能跑 WASI 的 wasm 运行时**，
外加把 stdio 接到管线上、把内存文件系统接成 preopen。

## 2. 参考实现的执行模型（逐条对应源码）

| 事实 | 出处 |
|---|---|
| 只实例化 `wasi_snapshot_preview1` | `wasm.go:125` `wasi.Instantiate(...)` |
| 执行 = `InstantiateModule`，即跑 `_start` | `wasm.go:76` |
| 参数为 `["wasi"] + args` | `wasm.go:74` |
| stdin/stdout/stderr 接到 `io.Pipe` | `wasm.go:118-122` |
| 内存文件系统通过 `WithFS(makeWasmMemFS(memFS))` 提供（WASI preopen） | `wasm.go:122` |
| 非零退出码 = 正常结果（写 `exit_code: N` 到 stderr 后返回该码） | `wasm.go:79-84` |
| 没有导出函数调用，没有 `sliver_*` 导入 | 全文 |

因此 `CallExtensionReq.Export`（导出名）在 WASI 模型下**没有对应物**——扩展的"入口"
就是 `_start`；`Args` 变成 argv。这一点必须在实现里写明，否则会做出一个与参考实现不兼容的东西。

## 3. C 侧必须具备的 WASI 面

按"扩展实际会用到"排序（先做前 6 个，其余按出现再补）：

| WASI 函数 | 用途 | 必需性 |
|---|---|---|
| `args_sizes_get` / `args_get` | 把 `CallExtensionReq.Args` 变成 argv | **必须** |
| `fd_write` | stdout / stderr / 内存文件写入 | **必须**（输出全靠它） |
| `proc_exit` | 扩展主动退出 | **必须** |
| `environ_sizes_get` / `environ_get` | 多数 SDK 在启动时会问 | **必须**（可返回 0 项） |
| `fd_read` | 读 stdin 或内存文件 | 高 |
| `fd_close` / `fd_seek` / `fd_fdstat_get` | 常规文件操作 | 中 |
| `path_open` + preopens | 内存文件系统（`memfs.go` 的等价物） | 中 |
| `random_get` / `clock_time_get` | 随机数/时间 | 低（可返回固定值并记录 WARN） |

## 4. 运行时选型（结论不变，理由更清楚）

选 **wasm3**：纯 C99、无依赖、≈60 KB 源码。它提供解释器与内存 API，**但 WASI 要我们自己实现**
（这在上面的清单里已经列出）。

替代方案与取舍：

| 方案 | 优点 | 缺点 |
|---|---|---|
| wasm3 + 自写 WASI 垫片 | 体积可控、完全掌握行为 | 需要约 300 行 WASI 实现，且要按需补齐 |
| 用带 WASI 的运行时（wasmtime/ wasmer C API） | 自带 WASI | 体积数 MB，与"无重依赖"原则冲突 |

**决策：wasm3 + 自写 WASI 垫片**，并把它限制在 `SLIVER_ENABLE_WASM_EXT=ON` 的构建里。

## 5. 与计划（50-plan-v0.23.md）的偏差

原计划 A3 估时 1.5 d，假设"绑定宿主函数"。实际是"实现 WASI 子集"，因此：

| 任务 | 原估 | 现估 | 说明 |
|---|---|---|---|
| A3 wasm 运行 + 调用 | 1.5 d | **2.5 d** | 多出的是 WASI 垫片（`fd_write`/`args_*`/`proc_exit` 必做） |
| A4 接 `CALL_EXTENSION` | 0.5 d | 0.5 d | 不变 |
| 新增 A3b | — | **0.5 d** | `Export` 字段在 WASI 模型下无意义 → 明确忽略并记 WARN，写进发行说明 |

## 6. 验收：双端比对（这是唯一可信的方式）

用**同一个 `.wasm` 模块**（一个只做 `fd_write` 输出固定字符串并 `proc_exit(0)` 的最小模块，
用 wat 文本写在测试里，构建期用 wat2wasm 或预编译的字节数组）分别跑：

1. 参考实现（Go 植入体 / 或服务端 `extension_test.go` 的等价路径）；
2. C 植入体（`-EnableWasm` 构建）。

**判据**：stdout 逐字节相同、退出码相同。不一致就是 ABI 文档或垫片实现有问题。

## 7. 已知边界（写进发行说明）

- `CallExtensionReq.Export` / `IsBOF` / `WantBOFOutputs` 在 WASI 模型下**不适用**：
  扩展没有导出函数概念，BOF 也不走 wasm；
- 内存文件系统（`memfs`）先只读，写入返回 `ENOSYS` 并记 WARN；
- `random_get` 用 `sliver_random_bytes`，若不可用返回全 0 并记 WARN（不静默）。
