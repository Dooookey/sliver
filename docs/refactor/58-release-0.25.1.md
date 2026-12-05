# v0.25.1 发行说明

主题：**给扩展加上资源上限**——v0.25.0 里明确"没做"的那一项，这一版做完了，而且做法与计划里
的两条候选都不一样。

分支：`feat/implant-capabilities`（自 `v0.25.0` 起）。门禁：`check-all` **21 步 PASSED**。

## 1. 结果

```
spin: rc=-1 err=extension exceeded its instruction budget (40000000 ops) and was stopped
ok   spin: the run was stopped
ok   spin: the error names the budget
ok   spin: a normal module still runs afterwards
```

最后一条是关键：**中止后同一进程仍能正常执行下一个模块**。只证明"能拦住"是不够的，
必须证明运行时没有被留在坏状态。

## 2. 为什么不是计划里的两条候选

| 候选 | 结局 |
|---|---|
| 计量 API | 不存在（`wasm3.h` 无指令上限接口，源码无 metering） |
| 线程 + `TerminateThread` | 能拦一切，但泄漏运行时、wasm3 非线程安全 |

**实际做法**：`d_m3EnableOpTracing=1` + 在 wasm3 的**三个**分发点上挂钩子。

| 钩子点 | 为什么必须有 |
|---|---|
| `debugOp`（每个 op） | 普通指令分发 |
| `jumpOp`（分支） | `br` 走跳转，不经 `nextOp` |
| `Op(Loop)` 的 `do/while` | 循环体由 `nextOpImpl()` **直连**驱动，两个上层钩子都绕过 —— **这是 spin fixture 第一次挂住 10 分钟才查出来的** |

预算 40,000,000 ops，超限返回专用错误（与"模块自身失败"区分的文案）。

## 3. 三个调试教训（都发生过，不是推演）

1. **头文件改了不等于重编**：前两次"修好"后仍挂住，是 MSBuild 没重编 wasm3 的 .obj。
   最后靠"删 obj + 重建 lib"才验证到真实行为。
2. **钩子拿到的不是 userdata**：`m3MemRuntime(_mem)` 返回 **runtime 指针**，第一版直接当
   `ctx` 用，预算永远读不到 → 挂住。正确做法是 `runtime->userdata`。
3. **宏里不能放 `return`**：`(cond ? jumpOpDirect(PC) : return ...)` 直接编译错误，
   必须写成 `do { ... } while (0)` 语句宏。

还有一条配置层面的：**`SLIVER_ENABLE_WASM_EXT` 只定义在 `sliver_core` 上**，
wasm3 的编译单元里没有 → 三个钩子全部被 `#if` 编译掉了。必须同时给 `wasm3_vendor` 定义。

## 4. 代价

| 项 | 数值 |
|---|---|
| 体积（wasm 构建） | **866,816 / 869,376**（+48 KB，来自追踪分发本身） |
| 预算 | 880,000 —— 余量只剩 **~11 KB** |
| 执行速度 | 每 op 一次间接调用，纯计算类扩展会变慢（未做基准，量级估计 2–5×） |

**余量警告**：下一次给 wasm 加功能前，必须先把预算重新议定，否则会撞线。

## 5. 上游改动（`third_party/wasm3`）

全部记在 `VENDOR.md` 的 "Local patches"，且**只在 `SLIVER_ENABLE_WASM_EXT=1` 时生效**——
默认构建不编译 wasm3，行为与上游一致：

1. `m3_exec.h`：`debugOp` 改为预算钩子（原本是 `puts` 每个 op）；
2. `m3_exec.h`：`jumpOp` 变成语句宏，跳转也计数；
3. `m3_exec.h`：`Op(Loop)` 的循环体每轮计数；
4. `m3_info.c` / `m3_emit.c`：`numEmits` 只在 `DEBUG` 下存在，追踪开而无 `DEBUG` 时必须绕开。

## 6. 未完成

| 项 | 说明 |
|---|---|
| 时间预算（wall clock） | 目前只按指令数；一条极慢的 import 调用仍可能拖时间 |
| 预算可配 | 现在是编译期常量 40M |
| 扩展在 POSIX 上的等价验证 | POSIX 构建不开 wasm 门，未覆盖 |
