# 71 · v0.30 规划与排期：构建流水线（sliver → implant-cpp）

> 分支：`feat/build-pipeline`（自 `v0.29.0` / `3ada6201` 起）
> 设计细节见 `72-build-pipeline-design.md`；本文只回答"做什么、什么时候做、怎么验收"。

---

## 0. 需求 → 工作项对照

| # | 需求（操作者原话归纳） | 对应阶段 |
|---|---|---|
| ① | sliver 二开版在 **Windows / Linux** 两种主机都能跑 | W1（主机能力探测） |
| ② | 构建时**按当前主机**选择编译环境 | W1 + W2 |
| ③ | 与 `generate-cpp` 的 `--os` / `--arch` **联动** | W2（目标目录表） |
| ④ | 构建目录放在**程序运行目录**下的 `out/` 或 `builds/` | W3（BUILD_ROOT） |
| ⑤ | 产物生成后**清理编译缓存** | W3（清理策略） |
| ⑥ | 交付**完整跨环境构建流程** | W0 + W4 + W6 |

---

## 1. 现状盘点（读代码确认）

### 1.1 `server/cppbuild` 目前支持的组合：4 种

| 主机 | 目标 | 方式 | 位置 |
|---|---|---|---|
| Windows | windows/amd64、386、arm64 | `-G "Visual Studio 17 2022" -A …` | `target.go:59` |
| Linux | windows/amd64、386、arm64 | Ninja + `windows-mingw*.cmake` | `target.go:69` |
| Linux | linux/<同架构> | Ninja | `target.go:92` |
| 其它 | — | 硬编码报错 | `target.go:74/79/98` |

### 1.2 缺失的组合（cmake-matrix 已验证可行）

| 组合 | 现成方案 |
|---|---|
| Windows 主机 → Linux ELF | `zig cc` |
| Linux 主机 → Linux arm64 | `aarch64-gcc` 或 zig |
| Linux 主机 → musl | `musl-gcc` |
| Linux 主机 → Windows（MSVC ABI） | `clang-cl` + xwin |
| Windows 主机 → clang-cl | 工具链文件已有，无人调用 |
| **任意 → PE arm64（交叉）** | **物理不可行**（微软不发 arm64 MSVC 库） |

### 1.3 implant-cpp 已有基建

`cmake/SliverConfigGen.cmake`、`SliverOptions.cmake`、`SliverWarnings.cmake`、
4 个 toolchain（clang-cl / mingw ×3）、`CMakePresets.json`（11 条）。
**缺**：目标探测、统一 `TGT_*` 变量、交叉预检、产物元数据——正是 cmake-matrix 已解决的四件。

### 1.4 已踩过的环境坑（本版内建应对）

| 坑 | 表现 | 已有/计划对策 |
|---|---|---|
| `%TEMP%` 拒绝子进程写入 | `MSB6003` | 已修：TEMP 指到源码盘（§4.116） |
| 用户目录拒绝子进程建目录 | `MSB3191` | 已修：构建树移出用户目录（§4.118） |
| 报错只进日志 | 只见 `cmake -S: exit status 1` | 已修：错误带 cmake 尾部 1200 字符 |
| 中文路径 / OneDrive | `version.rc.in does not exist`、文件锁 | 计划：启动即警告（W1） |

---

## 2. 可复用资产（从 cmake-matrix 移植）

| 文件 | 用途 |
|---|---|
| `cmake/DetectTarget.cmake` | 统一 `TGT_OS/ARCH/ABI/SLUG/TRIPLE/IS_CROSS` |
| `cmake/CompilerFlags.cmake` | 按编译器/ABI 分派标志 |
| `cmake/CompilerPreflight.cmake` | 工具存在性预检，缺失即报可读错误 |
| `cmake/ArtifactMetadata.cmake` | VERSIONINFO / manifest / 时间戳控制 |
| `cmake/toolchains/*.cmake`（8 个） | msvc-ninja / clang-cl / mingw / zig-linux / aarch64 / mingw-w64 / clang-cl-xwin / msvc-wine |
| `CMakePresets.json` | 39 条 preset 的目标相关子集 |

不移植：装机脚本、示例 `src/`、CI 定义。

---

## 3. 目标支持矩阵（v0.30 验收口径）

| # | 主机 | 目标 | 工具链 | 状态 |
|---|---|---|---|---|
| 1 | Windows | windows/x64 | MSVC | 已有 |
| 2 | Windows | windows/x86 | MSVC | 已有 |
| 3 | Windows | windows/arm64 | MSVC | 已有 |
| 4 | Windows | windows/x64 | clang-cl | 新增 |
| 5 | Windows | linux/x64 | zig | 新增 |
| 6 | Windows | linux/arm64 | zig | 新增 |
| 7 | Linux | windows/x64 | MinGW | 已有 |
| 8 | Linux | linux/x64 | gcc/clang | 已有 |
| 9 | Linux | linux/arm64 | aarch64 / zig | 新增 |
| 10 | Linux | windows/x64 | clang-cl+xwin | 新增（可选） |
| — | 任意 | windows/arm64（交叉） | — | **明确拒绝并说明原因** |

**必须打通 9 条**，第 10 条为加分项，最后一行必须是可读拒绝。

---

## 4. 排期

| 阶段 | 内容 | 交付物 | 估时 | 依赖 |
|---|---|---|---|---|
| **W0** | 移植 CMake 基建与工具链矩阵，**不改 cppbuild 行为** | 4 个 cmake 模块 + 5 个新 toolchain + 合并后的 presets；`check-all` 保持全绿 | 1.5 d | — |
| **W1** | 主机能力探测（cmake/ninja/MSVC/clang-cl/MinGW/zig/aarch64/musl/xwin/wine），启动打印能力表，`--list-targets` 可查 | `host.go` + 启动日志 + 查询入口 | 1.5 d | W0 |
| **W2** | 目标目录表：`--os/--arch/--format` → 目标条目 + 工具链；不支持组合给可读拒绝 | `targets.go` 替代 `target.go` 的 switch | 1.5 d | W1 |
| **W3** | BUILD_ROOT（EXE_ROOT/builds）+ 目录布局 + 清理策略 + 磁盘/并发保护 | `buildroot.go`；成功后 `build/`、`tmp/` 消失 | 1.5 d | W2 |
| **W4** | 打通跨主机组合：zig→ELF、aarch64、clang-cl、xwin（可选） | 9 条组合可构建 | 2.5 d | W2 |
| **W5** | 产物一致性与元数据：`CM_EMBED_METADATA` 等价开关、`/Brepro`、seed 语义 | 同输入两次构建 SHA-256 一致 | 1.5 d | W4 |
| **W6** | `verify-build-matrix.ps1/.sh`：全通道 configure+build+形态校验；接入门禁子集与 nightly | 矩阵脚本 + `check-all` 增加步骤 | 2 d | W4/W5 |
| **W7** | 操作手册 `73-build-matrix.md` + 发行说明 + 双仓库 tag | 文档 + v0.30.0 | 1 d | 全部 |

**合计 13 人日**（约 8–10 个会话轮次）。

### 4.1 里程碑

| 里程碑 | 包含 | 可对外说明的能力 |
|---|---|---|
| M1 | W0–W2 | 任意主机都能**说清楚**自己能编什么、不能编什么 |
| M2 | W3 | 构建目录在程序目录下，成功后不留缓存 |
| M3 | W4 | Windows 主机可出 Linux 产物；Linux 主机可出 Windows 产物 |
| M4 | W5–W6 | 可复现、可验证、可回归 |
| M5 | W7 | 发布 |

---

## 5. 各阶段验收（摘要，细则见 72 篇 §6）

| 阶段 | 关键验收 |
|---|---|
| W0 | 现有 `check-all` 23 步不变红；每条 preset 可 configure |
| W1 | 拔掉 zig 后启动日志明确显示"linux 目标不可用：缺 zig"；`--list-targets` 与探测一致 |
| W2 | 每条组合的错误信息包含"缺什么 + 怎么装" |
| W3 | 构建成功后 `builds/<…>/build` 与 `tmp` 消失、`logs` 保留；失败时完整保留 |
| W4 | 9 条组合产出正确形态的产物（PE/ELF、架构正确） |
| W5 | 同 seed 两次构建 SHA-256 相同；换 seed 仅预期字节变化 |
| W6 | 矩阵脚本出汇总表；故意破坏一条工具链能被抓出 |
| W7 | 门禁全绿、tag 推送、远端核对 |

---

## 6. 风险

| 风险 | 对策 |
|---|---|
| 工具链装不全（zig/xwin/mingw/MSVC 组件） | W1 探测 + 可读指引；文档给最小集 |
| zig 版本敏感（≥0.13） | 预检判版本，低版本直接拒绝 |
| xwin CDN 不可达 | 该通道列为可选，失败降级 MinGW |
| EXE_ROOT 只读（Program Files） | BUILD_ROOT 探测链降级到 cwd / temp，并写日志 |
| 清理误删 | 只删匹配命名的直接子目录；`SLIVER_CPP_KEEP_BUILD=1` 可关闭 |
| 失败保留构建树导致涨盘 | 启动统计 `builds/` 体积，超阈值提示清理 |
| 交叉产物无法本机执行 | 只校验形态，执行放目标机 |

---

## 7. 范围之外

- 不改协议与命令实现；
- 不把 Docker 作为默认路径（文档给可选方案）；
- 不做 PE arm64 交叉（物理不可行，只给拒绝理由）；
- 不迁移 CI 平台。

---

## 8. 与既有约束的关系

- `check-all` 仍是唯一门禁：本版只增步骤，不删既有 23 步；
- `src/rpc` 零平台条件的分层规则不受影响；
- 构建过程产生的临时文件继续遵守隐蔽性规则（随机名、无标志前缀）。
