# v0.26.0 发行说明

主题：**把"能用"变成"可依赖"**——预算可配、宿主侧有上限、未支持字段不再静默忽略、扩展能列目录；
同时**退役一个永远为 OFF 的开关**。

分支：`feat/implant-capabilities`（自 `v0.25.2` 起）。门禁：`check-all` **21 步 PASSED**。

## 1. 预算可配 + 宿主侧上限（W1）

`SLIVER_EXT_OP_BUDGET` 覆盖编译期默认（40M 指令），错误信息报告**实际使用值**：

```
budget override: extension exceeded its instruction budget (1000 ops) and was stopped
ok   budget override: the message reports 1000 ops
```

**宿主侧三条上限**（op 预算数不到宿主函数里的工作量）：

| 上限 | 值 | 超限行为 |
|---|---|---|
| 单次 `fd_read` 复制 | 1 MiB | 部分读（WASI 正常语义），模块可再请求 |
| 单个 memfs 条目 | 4 MiB | `ENOSPC` |
| `Args`（field 3） | 64 KiB | 明确错误 |

`Args` 的检查加在**跳过该字段的那一刻**——第一次放在"执行模块"处，编译直接报 `args_len`
未声明，因为该字段**根本没被保存**。

## 2. 目录树与 `fd_readdir`（W2）

`path_create_directory` 记住目录名；`fd_readdir` 按 wasi-libc 布局输出 dirent：
`u64 d_next, u64 d_ino, u32 d_namlen, u8 d_type` + 5 字节填充 = **24 字节**，名字紧随、无终止符。

**C 侧（逐字段解析）**

```
ls: 56 byte(s) of dirents, exit 0
record 0: next=1 namlen=3 type=3 name=sub      ← 模块创建的目录
record 1: next=2 namlen=5 type=4 name=a.txt    ← 调用方预置的文件
ok   ls: the records consume the whole buffer
```

**Go 侧（wazero 同模块）**

```
record: namlen=1 type=3 name="."
record: namlen=2 type=3 name=".."
record: namlen=5 type=4 name="a.txt"
```

**两处真实差异，故意不断言**：wazero 会列 `.`/`..` 且 `d_ino` 恒为 0，我们把 `d_ino` 设为序号。
ABI 只固定**布局**，不固定取值——断言取值等于测试运行时约定（与 §4.84 的 preopen 名同类）。

## 3. 未支持字段显式拒绝（W3）

`Export`(4)、`BOFData`(5)、`IsBOF`(6)、`WantBOFOutputs`(7) 现在**拒绝而非忽略**：

```
P2 EXT-REJECT ok: IsBOF refused with "call-extension: WASI modules have no export/BOF concept"
```

这条断言在**默认构建**也跑，所以 21 步门禁本身就覆盖它。

## 4. 退役进程内 CLR 开关（W4）

`SLIVER_ENABLE_INPROC_CLR` 自 v0.22 起就是一个**永远 OFF 的开关**：没有 `mscoree.h`、
手写 COM vtable 易崩、输出捕获要重定向进程级 std 句柄。本版把它**移除**：

```
-- capability gates: INPROC_CLR=0 (not implemented, retired in v0.26) WASM_EXT=1
```

`SLIVER_ENABLE_INPROC_CLR` 宏仍然是常量 `0`（`#if` 用法保持有效），但**不再是可以翻的开关**。

## 5. 体积：按你的要求先保功能

| 构建 | 数值 | 预算 |
|---|---|---|
| 默认 | 720,384 / 722,944 | 760,000 |
| wasm | **869,888 / 872,960** | **950,000**（880,000 → 950,000） |

上调理由已写进 `size-budget.json` 台账：**功能优先，尺寸后期再排**。之前"余量仅 11 KB"的警告
被这条**明确决定**取代，而不是被忽略。

## 6. 门禁与数据

| 项目 | 结果 |
|---|---|
| `check-all.ps1` | **21 步 PASSED** |
| Windows / POSIX / ASan `ctest` | 14/14 · 14/14 · 14/14 |
| 扩展用例（C 侧） | 6 个：hello / cat / cat-no-files / write / spin / **ls** |
| 跨运行时用例（Go 侧） | 4 个：hello / cat / cat-no-files / **ls** |

## 7. 未完成

| 项 | 说明 |
|---|---|
| 扩展时间预算（wall clock） | 仍只有指令计数；一条极慢的宿主调用仍可能拖时间 |
| memfs 目录树的嵌套语义 | 名字里有 `/` 能工作，但 `path_create_directory` 只是记住名字，没有真正的层级 |
| 计划任务 `/RU SYSTEM` | 需管理员 |
