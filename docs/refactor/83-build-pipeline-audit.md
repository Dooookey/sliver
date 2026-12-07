# 83 · 构建流程全量合理性扫描（v0.30.6 之后）

> 方法：把**同一个事实**的五个载体交叉核对——代码目录表、能力探测、校验脚本、门禁步骤、文档表格。
> 任何两处说法不一致，就是一个缺陷或一处文档漂移。本文只记录**可复核**的结论，每条附证据。

---

## 1. 核对结论总览

| 核对维度 | 结论 |
|---|---|
| 目录表 ↔ 探测（工具链名） | ✅ 一致：目录表 10 个工具链名，探测全部认识（有测试 `TestCatalogToolchainsAreProbed` 守着） |
| 目录表 ↔ 探测（目标集合） | ✅ 一致（`TestCatalogCoversProbeTargets`） |
| 探测 ↔ 构建（工具路径） | ✅ v0.30.6 打通（`TestDiscoveredToolMatchesProbe` 守着） |
| 产物形态 ↔ 校验规则 | ✅ 一致；且由此发现了 zig glibc 静态链接问题 |
| 校验脚本 ↔ 目录表 | ⚠ 部分：脚测的通道多于目录表（musl），也少于目录表（msvc-x86/arm64） |
| 文档 ↔ 实际产物 | ⚠ 已修 1 处（zig 体积） |
| 门禁 ↔ 校验脚本 | ✅ 门禁含 `build-channel matrix (quick)`，完整矩阵在手工/nightly |

---

## 2. 通道矩阵（11 行目录表 × 覆盖情况）

| # | 主机 | 目标 | 工具链 | 校验脚本 | 可复现验证 | 备注 |
|---|---|---|---|---|---|---|
| 1 | Windows | windows/amd64 | msvc（VS 生成器） | 门禁原生步骤 + 探针 | ✅ 728,064 | 主通路 |
| 2 | Windows | windows/386 | msvc-x86 | ❌ | ❌ | 探测检查 `lib/x86` |
| 3 | Windows | windows/arm64 | msvc-arm64 | ❌ | ❌ | 本机无 ARM64 库，已被正确拒绝 |
| 4 | Windows | windows/amd64 | clang-cl | ✅ | ❌ | 943,104 |
| 5 | Windows | linux/amd64 | zig（musl） | ✅ | ✅ 605,864 | 本轮打通 |
| 6 | Windows | linux/arm64 | zig（musl） | ❌ | ❌ | 同参数推导，未单独跑产物 |
| 7 | Linux | windows/amd64 | mingw | ✅ | ✅ 1,772,544 | |
| 8 | Linux | windows/amd64 | clang-cl-xwin | ✅ | ❌ | 927,232 |
| 9 | Linux | linux/amd64 | gcc | ✅ | ✅ 1,899,656 | |
| 10 | Linux | linux/amd64 | clang | ✅ | ❌ | 1,912,064 |
| 11 | Linux | linux/arm64 | aarch64-gcc | ✅ | ✅ 1,712,104 | |

**覆盖统计**：目录表 11 行；有形态校验 8 行（73%）；有字节级可复现验证 5 行（45%）。

---

## 3. 发现的偏差（按严重度）

### A1 · 中等 · musl 能构建但没有通道

- **证据**：`verify-linux-channels.sh` 用 `-DCMAKE_C_COMPILER=musl-gcc` 构建 musl 成功（853,440 字节），
  探测也报告 `musl-gcc PASS`；但 `target.go` 的目录表里 **0 处提到 musl**（`Select-String musl` 计数为 0）。
- **影响**：`generate-cpp --toolchain=musl` 会被拒绝（名字不在候选里），操作者拿不到这条最省体积的通道。
- **处置**：下一步补目录行（见 `84` 篇 N1）。

### A2 · 中等 · Linux 主机缺 windows/386 与 windows/arm64 行

- **证据**：`linux-mingw-w64.cmake` 明确支持 `x86`/`arm64` 前缀；目录表只有 `windows/amd64`。
- **影响**：能力被工具链支持、被目录表挡住；`--arch 386` 在 Linux 主机上会被判"无工具链"。
- **处置**：N1 一并补（arm64 交叉仍是物理不可行，需要给出与 Windows 主机一致的拒绝文案）。

### A3 · 中等 · `--debug` 不产生 Debug 构建

- **证据**：`cppbuild.go` 里 `BuildType` 只有 `if o.BuildType == "" { o.BuildType = "Release" }`，
  **没有任何地方赋值为 Debug**；RPC 也对 `BuildType` 无赋值。
- **影响**：`generate-cpp --debug` 只设置 `IMPLANT_DEBUG_LOG=1`（日志级别），构建配置仍是 Release。
  操作者以为拿到调试版，实际不是。
- **处置**：N2 —— 二选一：把 `--debug` 映射到 `BuildType=Debug`，或在文档/输出里明确
  "debug = 打开运行时日志，不是 Debug 构建"。倾向后者 + 可选新 flag，避免改动既有语义。

### A4 · 低 · 死代码（已修）

- **证据**：`describeCatalog`（定义 1、调用 0）、`treeReport`（定义 1、调用 0），
  以及为压住未使用导入而存在的 `var _ = os.Stat` / `var _ = runtime.GOOS`。
- **处置**：本轮已删除；`go build` 与 `go vet` 均通过。

### A5 · 低 · 文档数据过时（已修）

- **证据**：`75-build-matrix.md` 仍写 zig 产物 2,510,744 字节，那是 gnu 动态版的旧数据；
  musl 静态版实测 605,864。
- **处置**：已更正。

### A6 · 记录 · `--fresh` 放弃增量构建

- **事实**：configure 一律 `--fresh`，每次冷编译（约 1–2 分钟）。
- **取舍**：换来"改了工具链默认值一定生效"。记录在案，不再优化。

### A7 · 低 · 门禁只覆盖快速子集

- **事实**：门禁跑 `build-channel matrix (quick)`（zig + mingw 两条）；完整矩阵需手工或 nightly。
- **影响**：msvc-x86/arm64、clang、xwin、zig-arm64 的回归不会在每次改动时被发现。

### A8 · 记录 · xwin 通道依赖 `~/xwin`

- **事实**：`linux-clang-cl-xwin.cmake` 默认取 `$HOME/xwin` 或 `XWIN_ROOT`；缺数据时报可读错误。
- **影响**：CI/新机器需要额外铺数据，属环境依赖而非缺陷。

---

## 4. "合理"的部分（值得保持）

| 机制 | 为什么重要 |
|---|---|
| `TestCatalogCoversProbeTargets` | 目录表与探测表互相覆盖，谁多一行都会红 |
| `TestCatalogToolchainsAreProbed` | 目录行引用了探测不认识的名字，该行会永久死掉而无人知晓 |
| `TestDiscoveredToolMatchesProbe` | 防止"doctor 说 PASS、构建说 not found"再次发生 |
| `TestChildWriteProbeAgreesWithReality` | 可写性判定必须由**真实子进程**验证，不能靠服务端自己写一下 |
| 失败保留构建树 | 现场是唯一证据；三次线上排查都靠它 |
| 形态校验（ELF/PE/静态） | 退出码 0 不代表产物对 |

---

## 5. 建议的处置顺序

1. **A3**（`--debug` 语义）——直接影响操作者判断，先澄清；
2. **A1 + A2**（musl 与 386/arm64 通道）——补目录行，扩大可达矩阵；
3. **A7**（覆盖）——把完整矩阵挪进 nightly，门禁保持快速；
4. 其余记录项（A6/A8）不改。

---

## 6. 更正记录

### 2026-12-07（v0.30.9）：arm64 交叉"物理不可行"说过头了

扫描里写的是「任意主机 → windows/arm64 交叉不可行（微软不发布 arm64 MSVC 库）」。这个结论**只对 MSVC ABI 成立**。
MinGW-w64 提供 `aarch64-w64-mingw32-gcc`，因此 **Linux 主机用 MinGW 出 arm64 PE 是可行的**，缺的只是那套交叉编译器。

随之修正的内容：

| 位置 | 改动 |
|---|---|
| 目录表 | 新增 `windows/arm64 + mingw`（Linux 主机）与 `windows/386 + mingw`、`linux/amd64 + musl-gcc`，11 → 14 行 |
| 探测 | 按 arch 分别探测 `x86_64-/i686-/aarch64-w64-mingw32-gcc`；报告里三者各占一行 |
| 校验脚本 | 新增 `mingw-x86` 通道；实测 `PE32 Intel i386`，musl 实测 `ELF 静态 853,440` |
| 文档 75 | 目标矩阵补三行，并把"不可行"限定为 MSVC ABI |

**教训**：结论里的限定词（"MSVC ABI"）比结论本身更容易丢。写"不可行"时要把**在什么前提下**写进同一句话，
否则它会被当成通用事实沿用。
