# v0.24.0 发行说明

主题：**让 wasm 扩展从"能跑"变成"能用"**。v0.23 让扩展在我们的垫片上执行成功，但它只能写
stdout——参考实现给扩展的是一个**内存文件系统**，所以任何读文件的扩展在 v0.23 上都会失败。
这一版补上文件面，并把扩展的**真实 RPC 链路**钉进门禁。

分支：`feat/implant-capabilities`（自 `v0.23.1` 起）。

## 1. WASI 文件面（只读 memfs）

| WASI 函数 | 说明 |
|---|---|
| `fd_prestat_get` / `fd_prestat_dir_name` | 枚举 preopen（fd 3） |
| `fd_fdstat_get` | 报告 `filetype`（目录/普通文件） |
| `path_open` | 在 memfs 里按名查文件，分配 fd（4..15） |
| `fd_read` / `fd_seek` / `fd_close` | 只读；越界 seek 返回 `ESPIPE`，写入返回 `ENOSYS` |

`sliver_ext_run()` 新增 `files/file_count` 参数。新增 fixture `wasi-cat.wasm`（446 字节，
`tests/fixtures/gen_wasi_cat.py` 可复现）：枚举 preopen → 打开 `data.txt` → 读 → 写 stdout。

**验证（两侧都在门禁里）**

| 侧 | 断言 |
|---|---|
| C（wasm3 + 自写垫片） | 输出 == `"preopened!\n"`、退出 0；无文件时不泄漏内容、退出 0 |
| Go（wazero + `WithFS`） | 同一模块同一输出、退出 0 |

**一个真实发现**：两个运行时对 preopen 的**名字**定义不同（wazero 报空名，我们报 `"."`）。
因此 fixture 只枚举、不打印它——比对的是文件面，不是命名约定。已写进代码注释，避免以后
有人把它"修正"成新的不一致。

## 2. 扩展的真实 RPC 链路（新增门禁步骤）

```
P2 EXT-CALL ok: registered 177 bytes
P2 EXT-CALL ok: list contains the registered name
P2 EXT-CALL ok: call returned the module output
```

harness 新增 `-WasmExt`：用 `-DSLIVER_ENABLE_WASM_EXT=ON` 构建植入体，经
`RegisterExtension(90)` → `ListExtensions(92)` → `CallExtension(91)` 三件套断言内容。
这同时验证了注册表的**磁盘持久化**（写 `<TEMP>/sliver-ext/*.wasm` + `index.txt`）。

**顺手修的健壮性问题**：`register-extension: cannot write the module` —— harness 把 `TEMP`
指向一个尚不存在的目录，而 `mkdir` 不递归。`ext_dir()` 改为**候选链 + 可写探测**
（`TEMP`/`TMP` → 当前目录 → 平台默认）。

## 3. 进程内 CLR：**查证后延期**（不是做不动，是不划算）

| 事实 | 出处 |
|---|---|
| 参考实现确实用进程内 CLR | `implant/sliver/taskrunner/dotnet_windows.go` |
| 它靠**重定向进程 std 句柄**抓输出 | `implant/vendor/github.com/Ne0nd0g/go-clr/io.go` |
| 本机 Windows SDK **没有** `mscoree.h` | `Windows Kits/10/Include` 下 0 个 |

三条理由：① 没有头文件 → vtable 必须手写，方法顺序错一位是**崩溃**而非编译错误；
② 输出捕获要重定向**进程级** std 句柄，会与植入体自身日志线程互相干扰；
③ 能力已由进程外路径覆盖（也是生产 C2 的主流做法）。
`SLIVER_ENABLE_INPROC_CLR` 开关保留，真要做应作为独立工作（约 2 天）。

## 4. 门禁与数据

| 项目 | 结果 |
|---|---|
| `check-all.ps1` **21 步** | **PASSED**（新增 `wasm extension path (register/list/call)`） |
| Windows / POSIX / ASan `ctest` | 14/14 · 14/14 · 14/14 |
| wasm 门开构建：`ext_runner` / `wasmabi` | 通过（3 个用例 + 2 个跨运行时用例） |
| DNS `dns-stub-selftest` | **连续 30 次全绿**（v0.23 的 flake 仍未复现，有失败转储兜底） |
| 体积：默认 | **720,384 / 722,944**（预算 760,000） |
| 体积：`-EnableWasm` | **815,616 / 817,664**（预算已从 900,000 **收紧到 880,000**） |

## 5. 明确未完成

| 项 | 说明 |
|---|---|
| 进程内 CLR | 见 §3，需要独立工作窗口 |
| memfs **写入** | 目前只读；写返回 `ENOSYS`（参考实现的 memfs 也主要用于读） |
| `CallExtension` 的 `Export` / BOF 字段 | WASI 模型下不适用（v0.23 已记录） |
| 计划任务 `/RU SYSTEM` | 需要管理员；命令已写进 runbook §12，**本环境无法验证** |

## 6. 升级提示

- 默认构建不变（720,384 / 722,944），不含 wasm 运行时；
- 需要扩展能力时用 `-DSLIVER_ENABLE_WASM_EXT=ON`（815,616 / 817,664，落在 880,000 内）；
- 扩展的 memfs 目前由调用方提供（`sliver_ext_run` 的 `files` 参数）；RPC 侧接注册表在下一版。
