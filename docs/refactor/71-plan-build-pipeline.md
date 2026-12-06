# 71 · v0.30 规划与排期：构建流水线（sliver → implant-cpp）

> 分支：`feat/build-pipeline`（自 `v0.29.0` / `3ada6201` 起）
> 配套文档：
> - `72-build-pipeline-design.md` —— 目录布局、生命周期、清理策略
> - `73-build-env-guidance.md` —— 操作者安装指引（产品自带）
> - `74-build-env-check-eval.md` —— 环境检查与"交互式选择"的技术评估
> 本文只回答"做什么、什么时候做、怎么验收"。

---

## 0. 需求 → 阶段对照

| # | 需求 | 阶段 |
|---|---|---|
| ① | sliver 二开版在 **Windows / Linux** 两种主机都能跑 | W1 |
| ② | 构建时**按当前主机**选择编译环境 | W1 |
| ③ | 与 `generate-cpp` 的 `--os` / `--arch` **联动** | W2 |
| ④ | 构建目录在**程序运行目录**下的 `out/` 或 `builds/` | W3 |
| ⑤ | 产物生成后**清理编译缓存** | W3 |
| ⑥ | 交付**完整跨环境构建流程** | W0 + W4 + W6 |
| ⑦ | **命令最开始检查编译环境**，可交互选择或给安装指引 | **W1（必做）** + W2b（可选） |

---

## 1. 现状盘点（读代码确认）

### 1.1 `server/cppbuild` 目前支持 4 种组合

| 主机 | 目标 | 方式 | 位置 |
|---|---|---|---|
| Windows | windows/amd64、386、arm64 | `-G "Visual Studio 17 2022" -A …` | `target.go:59` |
| Linux | windows/amd64、386、arm64 | Ninja + `windows-mingw*.cmake` | `target.go:69` |
| Linux | linux/<同架构> | Ninja | `target.go:92` |
| 其它 | — | 硬编码报错 | `target.go:74/79/98` |

### 1.2 缺失组合（cmake-matrix 已验证）

| 组合 | 现成方案 |
|---|---|
| Windows 主机 → Linux ELF | `zig cc` |
| Linux 主机 → Linux arm64 | `aarch64-gcc` / zig |
| Linux 主机 → musl | `musl-gcc` |
| Linux 主机 → Windows（MSVC ABI） | `clang-cl` + xwin |
| Windows 主机 → clang-cl | 工具链文件已有，无人调用 |
| **任意 → PE arm64（交叉）** | **物理不可行**（微软不发 arm64 MSVC 库） |

### 1.3 implant-cpp 已有基建

`cmake/SliverConfigGen.cmake`、`SliverOptions.cmake`、`SliverWarnings.cmake`、
4 个 toolchain（clang-cl / mingw ×3）、`CMakePresets.json`（11 条）。
缺：目标探测、统一 `TGT_*`、交叉预检、产物元数据——正是 cmake-matrix 已解决的四件。

### 1.4 已踩过的环境坑

| 坑 | 表现 | 对策 |
|---|---|---|
| `%TEMP%` 拒绝子进程写入 | `MSB6003` | 已修：TEMP 指向源码盘（§4.116） |
| 用户目录拒绝子进程建目录 | `MSB3191` | 已修：构建树移出用户目录（§4.118） |
| 报错只进日志 | 只见 `exit status 1` | 已修：错误带 cmake 尾部 |
| 中文路径 / OneDrive | `version.rc.in does not exist` | W1 检查项（WARN） |

---

## 2. 目标支持矩阵（验收口径）

| # | 主机 | 目标 | 工具链优先级 | 状态 |
|---|---|---|---|---|
| 1 | Windows | windows/x64 | MSVC → clang-cl | 已有/MSVC |
| 2 | Windows | windows/x86 | MSVC | 已有 |
| 3 | Windows | windows/arm64 | MSVC | 已有 |
| 4 | Windows | windows/x64 | clang-cl | 新增 |
| 5 | Windows | linux/x64 | zig | 新增 |
| 6 | Windows | linux/arm64 | zig | 新增 |
| 7 | Linux | windows/x64 | MinGW → clang-cl+xwin | 已有/MinGW |
| 8 | Linux | linux/x64 | gcc → clang → musl | 已有 |
| 9 | Linux | linux/arm64 | aarch64 → zig | 新增 |
| 10 | Linux | windows/x64 | clang-cl+xwin | 新增（可选） |
| — | 任意 | windows/arm64（交叉） | — | **拒绝并说明原因** |

---

## 2.5 进度（v0.30.0 收口时）

| 阶段 | 状态 | 说明 |
|---|---|---|
| W0 CMake 基建 + 9 条通道 | ✅ 完成 | 3 个模块接线；5 个新工具链；9 条通道实测 |
| W1a 环境检查（第一步） | ✅ 完成 | `host.go`：PASS/WARN/FAIL、目标支持表、`RequireTarget` 闸门 |
| W1b `--doctor`/`--list-targets` | ✅ 完成 | `GenerateReq` 增 `Doctor`/`ListTargets`/`Toolchain` 三个附加字段；报告以文本返回 |
| W2 目标目录表 | ✅ 完成 | `target.go` 数据驱动；与探测表互相校验 |
| W3 BUILD_ROOT + 清理 | ✅ 完成 | `<程序目录>/builds` 探测链；成功删 `build/`+`tmp/`，失败保留 |
| W4 跨主机组合 | ✅ 完成 | 随 W0 一并完成并逐条实测 |
| W2b 交互式选择 | ⬜ 未做 | 可选，需改协议 |
| W5 一致性与元数据 | ✅ 完成 | 元数据默认关；5 条通道实测同输入同字节（见 `78` 篇） |
| W6 验证矩阵接门禁 | ✅ 完成 | 门禁 24 步全绿，含 `build-channel matrix (quick)` |
| W7 手册与发行 | ✅ 完成 | `75` 操作手册、`76` 发行说明、v0.30.0 |

## 3. 排期

| 阶段 | 内容 | 交付物 | 估时 | 依赖 |
|---|---|---|---|---|
| **W0** | 移植 CMake 基建与工具链矩阵，**不改 cppbuild 行为** | 4 个 cmake 模块 + 5 个新 toolchain + 合并 presets；`check-all` 保持全绿 | 1.5 d | — |
| **W1a** | **环境检查**（第一步，永远先跑）：PASS/WARN/FAIL 表、ASCII 路径与磁盘检查、失败时不落盘 | `host.go` + 检查表 + 启动摘要 | 1.5 d | W0 |
| **W1b** | `--doctor`、`--list-targets`、`SLIVER_CPP_TOOLCHAIN` 覆盖；指引文案产品化（`73` 篇） | 检查入口 + 覆盖变量 | 0.5 d | W1a |
| **W2** | 目标目录表：`--os/--arch/--format` → 目标条目 + 工具链；不可用给可读拒绝 | `targets.go` | 1.5 d | W1b |
| **W3** | BUILD_ROOT（EXE_ROOT/builds）+ 目录布局 + 清理 + 磁盘/并发 | `buildroot.go` | 1.5 d | W2 |
| **W4** | 打通跨主机组合：zig→ELF、aarch64、clang-cl、xwin（可选） | 9 条组合可构建 | 2.5 d | W2 |
| **W2b** | *（可选）* 客户端交互式选择：**需改 protobuf** | 客户端提示 + 协议字段 | 1.5 d | W4 |
| **W5** | 一致性：元数据开关、`/Brepro`、seed 语义 | 同输入两次 SHA-256 一致 | 1.5 d | W4 |
| **W6** | `verify-build-matrix.ps1/.sh`：全通道校验；接门禁子集与 nightly | 矩阵脚本 | 2 d | W4/W5 |
| **W7** | 手册 `75-build-matrix.md` + 发行说明 + 双仓库 tag | v0.30.0 | 1 d | 全部 |

**必做合计 13.5 人日**；含可选 W2b 为 **15 人日**。

### 3.1 里程碑

| 里程碑 | 包含 | 对外可说明的能力 |
|---|---|---|
| **M1** | W0–W2 | **命令一开始就说清楚**：能编什么、缺什么、怎么装；`--os/--arch` 已联动 |
| **M2** | W3 | 构建目录在程序目录下，成功后不留缓存 |
| **M3** | W4 | Windows 主机出 Linux 产物；Linux 主机出 Windows 产物 |
| **M4** | W5–W6 | 可复现、可验证、可回归 |
| **M5** | W7 | 发布 |

---

## 4. 各阶段验收

| 阶段 | 关键验收 |
|---|---|
| W0 | 现有 `check-all` 23 步不变红；每条 preset 可 configure |
| W1a | 检查失败时**不产生**任何构建目录；缺 zig 时错误含安装命令与文档路径（`74` 篇 E1/E2） |
| W1b | `--doctor` 四列表格与真实环境一致；覆盖变量生效且不静默回退（E3/E5/E6） |
| W2 | 每条组合的错误信息含"缺什么 + 怎么装" |
| W3 | 成功后 `builds/<…>/build` 与 `tmp` 消失、`logs` 保留；失败时完整保留 |
| W4 | 9 条组合产出形态正确的产物（PE/ELF、架构） |
| W5 | 同 seed 两次构建 SHA-256 相同 |
| W6 | 矩阵脚本出汇总表；故意破坏一条工具链能被抓出 |
| W7 | 门禁全绿、tag 推送、远端核对 |

---

## 5. 风险

| 风险 | 对策 |
|---|---|
| 工具链装不全 | W1 检查 + 指引；文档给最小集 |
| zig 版本敏感（≥0.13） | 预检判版本，低版本直接拒绝 |
| xwin CDN 不可达 | 该通道可选，失败降级 MinGW，**但日志写明降级原因** |
| 交互式选择需改协议 | 排在 W2b 可选；先以 `SLIVER_CPP_TOOLCHAIN` 过渡（见 `74` 篇 §2） |
| 自动安装工具链 | **明确不做**：GB 级下载、改系统状态、失败不可回滚 |
| EXE_ROOT 只读（Program Files） | BUILD_ROOT 探测链降级 cwd/temp 并写日志 |
| 清理误删 | 只删匹配命名的直接子目录；`SLIVER_CPP_KEEP_BUILD=1` 关闭 |
| 交叉产物无法本机执行 | 只校验形态，执行放目标机 |

---

## 6. 范围之外

- 不改协议与命令实现（W2b 若做，是唯一例外，且单独立项）；
- 不做自动安装工具链（D 方案）；
- 不把 Docker 作为默认路径（文档给可选方案）；
- 不做 PE arm64 交叉（物理不可行，只给拒绝理由）；
- 不迁移 CI 平台。

---

## 7. 与既有约束的关系

- `check-all` 仍是唯一门禁：只增步骤，不删既有 23 步；
- `src/rpc` 零平台条件的分层规则不受影响；
- 构建临时文件继续遵守隐蔽性规则（随机名、无标志前缀）。
