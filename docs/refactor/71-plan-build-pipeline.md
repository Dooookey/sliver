# 71 · v0.30 规划：构建流水线（sliver → implant-cpp）

> 分支：`feat/build-pipeline`（自 `v0.29.0` / `3ada6201` 起）
> 起因：`generate-cpp` 目前只覆盖少数"主机×目标"组合，且工具链选择硬编码在 `server/cppbuild`；
> `D:\dev\CMake\cmake-matrix` 已经验证出一套覆盖更广的 CMake 工具链矩阵，本版的目标是把它接进来。

---

## 0. 结论先行

| 维度 | 现在 | v0.30 目标 |
|---|---|---|
| 支持的组合 | 4 种（见 §1.1） | **9 种**（见 §3） |
| 工具链选择 | 硬编码在 `target.go` | 数据表 + 探测，缺失时给出安装指引 |
| 预设 | 11 条（多为 WSL 手工用） | 与工具链矩阵对齐，`cmake --preset` 可直接复现 |
| 产物元数据 | 无版本信息/manifest 控制 | `CM_EMBED_METADATA` 可开关 |
| 确定性 | 每次 seed 不同 | 同 input → 除 seed 外字节一致 |
| 验证 | 仅本机 Windows 通道 | host×target 全通道脚本 + 门禁子集 |

---

## 1. 现状盘点（读代码确认，不是估计）

### 1.1 `server/cppbuild` 实际支持的组合

| 主机 | 目标 | 方式 | 代码位置 |
|---|---|---|---|
| Windows | windows/amd64、386、arm64 | `-G "Visual Studio 17 2022" -A x64\|Win32\|ARM64` | `target.go:59` |
| Linux | windows/amd64、386、arm64 | Ninja + `cmake/toolchains/windows-mingw*.cmake` | `target.go:69` + `mingwToolchain()` |
| Linux | linux/<同架构> | Ninja，同架构 | `target.go:92` |
| 其它 | — | 明确报错（darwin 不支持、交叉 linux 不支持） | `target.go:74/79/98` |

### 1.2 明确缺失的组合

| 组合 | 现状 | cmake-matrix 的结论 |
|---|---|---|
| **Windows 主机 → Linux ELF** | 不支持 | 可用 `zig cc`（`win-zig-linux-x64/arm64`） |
| Linux 主机 → Linux arm64 | 不支持（缺工具链文件） | `lin-gcc-arm64` + `qemu-aarch64-static` |
| Linux 主机 → musl ELF | 不支持 | `lin-musl-x64` |
| Linux 主机 → Windows（MSVC ABI） | 仅 MinGW ABI | `lin-clangcl-msvcabi-x64`（xwin）、`lin-msvc-wine-x64` |
| Windows 主机 → Windows（clang-cl） | 工具链文件存在但无人调用 | `win-clangcl-x64` |
| **任何主机 → PE arm64（交叉）** | 无 | **物理上不可行**：微软不发布 arm64 MSVC 库，xwin 也不分发（文档已写明） |

### 1.3 implant-cpp 已有的基建

```
cmake/SliverConfigGen.cmake     注入配置 → 生成 sliver_config.h
cmake/SliverOptions.cmake       选项
cmake/SliverWarnings.cmake      警告策略
cmake/sliver_mbedtls_config.h   mbedTLS 裁剪配置
cmake/toolchains/windows-clang-cl.cmake
cmake/toolchains/windows-mingw.cmake / -386 / -arm64
CMakePresets.json               11 条（msvc/mingw/clang-cl/wsl-*）
```

**结论**：已有骨架，但缺「目标探测 + 统一变量（TGT_*）+ 交叉预检 + 元数据」四件，正是 cmake-matrix 已经解决的部分。

### 1.4 已踩过的环境坑（本版必须内建应对）

| 坑 | 表现 | 已有对策 |
|---|---|---|
| `%TEMP%` 拒绝子进程写入 | `cmake -S` 失败、`MSB6003` | `cppbuild` 已把 TEMP 指到源码盘（§4.116–4.118） |
| 用户目录（`C:\Users\...`）拒绝子进程建目录 | `MSB3191` | 构建树已移到源码盘（§4.118） |
| 报错只进日志 | 客户端只见 `cmake -S: exit status 1` | 已把 cmake 尾部 1200 字符带回 RPC 错误 |
| 中文路径 / OneDrive | `version.rc.in does not exist`、文件锁 | cmake-matrix 文档要求**纯 ASCII 路径**，需写进本工程约束 |

---

## 2. 可复用资产（从 cmake-matrix 移植）

| 文件 | 作用 | 移植方式 |
|---|---|---|
| `cmake/DetectTarget.cmake` | 统一 `TGT_OS/ARCH/ABI/SLUG/TRIPLE/IS_CROSS` | 直接移植，改 `CM_`→`SLIVER_` 前缀 |
| `cmake/CompilerFlags.cmake` | 按编译器/ABI 分派标志 | 移植并与 `SliverWarnings.cmake` 合并 |
| `cmake/CompilerPreflight.cmake` | 工具存在性预检，缺失即报可读错误 | 直接移植（这是"少踩坑"的关键） |
| `cmake/ArtifactMetadata.cmake` | VERSIONINFO + manifest + 时间戳控制 | 直接移植 |
| `cmake/toolchains/*.cmake`（8 个） | msvc-ninja / clang-cl / mingw / zig-linux / aarch64 / mingw-w64 / clang-cl-xwin / msvc-wine | 全量移植，与现有 4 个合并去重 |
| `CMakePresets.json` | 39 条 configure preset | 取其目标相关子集，与现有 11 条合并 |

**不移植**：`scripts/bootstrap-*`（装机脚本，与 operator 环境强绑定）、`src/`（示例实现）、`ci/github-actions.yml`（可参考，不照搬）。

---

## 3. 目标支持矩阵（v0.30 验收口径）

| # | 主机 | 目标 | 工具链 | 状态 |
|---|---|---|---|---|
| 1 | Windows | windows/x64 | MSVC (VS gen) | 已有 |
| 2 | Windows | windows/x86 | MSVC | 已有 |
| 3 | Windows | windows/arm64 | MSVC | 已有 |
| 4 | Windows | windows/x64 | clang-cl | **新增** |
| 5 | Windows | linux/x64 | zig cc | **新增** |
| 6 | Windows | linux/arm64 | zig cc | **新增** |
| 7 | Linux | windows/x64 | MinGW | 已有 |
| 8 | Linux | linux/x64 | gcc / clang（同架构） | 已有 |
| 9 | Linux | linux/arm64 | aarch64 cross 或 zig | **新增** |
| 10 | Linux | windows/x64 | clang-cl + xwin | **新增（可选）** |
| — | 任意 | windows/arm64（交叉） | — | **明确拒绝**并说明原因 |

**共 9 条必须打通，第 10 条为加分项，末行必须给出可读拒绝理由。**

---

## 4. 工作项与排期

### W0 · 移植 CMake 基建（1.5 d）

- 移植 §2 的五类文件，命名统一为 `SliverTarget*.cmake` / `sliver-toolchains/*`；
- `CMakePresets.json` 合并到 20 条以内，覆盖 §3 的 9 条组合；
- **不改 `cppbuild` 行为**，只保证现有 `check-all` 与手工 preset 构建仍然全绿。

**验收**：`cmake --preset <each>` 全部 configure 通过；`check-all` 23 步不变绿→红即失败。

### W1 · cppbuild 数据驱动化（2 d）

- 用**目标目录表**（`targetCatalog`）替代 `switch` 硬编码：每行 = {goos, goarch, hostOS, toolchainFile|generator, artifactExt, notes}；
- 不支持组合时返回**可读拒绝**（含"为什么"与"需要装什么"），不再只报 `not supported`；
- 保留现有行为作为回归基准。

**验收**：§3 的 9 条组合在 `generate-cpp` 下均能走到 configure；不支持的组合错误信息包含原因。

### W2 · 打通跨主机组合（2.5 d）

| 子项 | 内容 |
|---|---|
| W2.1 | Windows → linux/x64、linux/arm64（zig）：`CMAKE_C_FLAGS_INIT`/链接标志传 `-target`（**不能用 `set(ENV{...})`，跨进程不生效**） |
| W2.2 | Linux → linux/arm64（aarch64 cross）或 zig 二选一，优先 zig（少一个工具链依赖） |
| W2.3 | Windows → windows/x64 clang-cl（工具链文件已有，接入目录表） |
| W2.4 | Linux → windows/x64 clang-cl+xwin（可选，工具缺失时明确拒绝） |
| W2.5 | 交叉 PE arm64 请求 → 明确拒绝并给出原因 |

**验收**：每条组合产出可执行文件，`file` 判定 ABI/架构正确（Windows ELF 用 `wsl file`）。

### W3 · 产物一致性与可复现（1.5 d）

- `CM_EMBED_METADATA` 等价开关：VERSIONINFO/manifest 可控；
- 时间戳：MSVC `/Brepro`、链接器 `-Wl,--no-insert-timestamp`、`SOURCE_DATE_EPOCH`；
- 配置 seed 与 `SLIVER_BUILD_SEED` 的关系写清：同 seed → 字节一致；不同 seed → 仅该字段变化。

**验收**：同一 commit + 同一 config + 同一 seed，连续两次构建产物 **SHA-256 相同**；换 seed 后仅预期字节变化。

### W4 · 可用性与错误质量（1.5 d）

- `doctor` 式探测：cmake/ninja/MSVC/zig/mingw/clang-cl/xwin 是否存在，缺失时列出**安装指引**；
- 失败信息带上 cmake 输出尾部（已具备）+ 建议动作；
- 构建缓存：复用同一 `workDir` 时不清空（增量），提供 `-clean` 选项。

**验收**：拔掉 zig 后请求 `--os linux` → 错误信息明确指出缺 zig 与版本要求。

### W5 · 验证矩阵（2 d）

- `implant-cpp/tests/scripts/verify-build-matrix.ps1`（Windows 主机）与 `.sh`（Linux 主机）；
- 对 §3 每条组合：configure → build → 产物存在且大小在合理区间 → 可执行目标做冒烟（本机可执行才跑）；
- 接入：`check-all` 跑**本机可用**子集（约 3–4 条，控制在 +3 min 内）；`nightly` 跑全量。

**验收**：矩阵脚本输出一张表（组合/耗时/产物大小/结论）；故意破坏一条工具链能被抓出。

### W6 · 文档与发版 v0.30.0（1 d）

- `docs/refactor/72-build-matrix.md`：操作手册（如何装工具链、每条组合怎么跑、常见失败）；
- 发行说明 `73-release-0.30.0.md`；
- 双仓库 tag。

**合计 12 人日**（约 7–9 个会话轮次）。

---

## 5. 风险

| 风险 | 影响 | 应对 |
|---|---|---|
| 工具链体积/下载（zig、xwin、mingw、MSVC） | 操作者装不全，误以为"功能缺失" | W4 的探测与指引；文档给出最小集 |
| zig 版本敏感（文档：需 0.13+） | 报 `unable to find libc` | 预检里判版本，低于要求直接拒绝 |
| xwin CDN 不可达 | Linux→Windows MSVC ABI 不可用 | 该组合列为可选，失败时降级到 MinGW |
| 中文路径 / OneDrive | 构建随机失败 | 预检里检测非 ASCII 路径与 OneDrive，启动即警告 |
| 构建时间与磁盘（build/ 5–10 GB） | 开发机吃紧 | 增量构建 + `-clean` 显式清理；文档写明磁盘需求 |
| 交叉产物无法本机执行 | 误判为"构建失败" | 断言只校验产物形态（`file`/PE 头），执行放目标机 |

---

## 6. 范围之外（本版不做）

- 不改协议、不改命令实现（构建链路之外的一律不动）；
- 不引入 Docker 作为默认路径（仅文档提供可选方案）；
- 不解决 PE arm64 交叉（物理不可行，只给拒绝理由）；
- 不做 CI 平台迁移（现有 GitHub Actions 仅作参考）。

---

## 7. 与既有约束的关系

- `check-all` 仍是唯一门禁；本版只**增加**步骤，不删既有 23 步；
- `src/rpc` 零平台条件的分层规则不受影响；
- 构建产物的隐蔽性规则（随机临时文件名、无标志前缀）继续适用于构建过程产生的文件。
