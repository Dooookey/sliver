# 72 · 构建流水线设计规格（v0.30）

> 配套排期见 `71-plan-build-pipeline.md`。本文回答"具体怎么做"，排期那篇回答"什么时候做"。
> 需求基线（操作者原话归纳）：
> ① sliver 二开版要在 **Windows / Linux 两种主机**上都能跑；
> ② 构建时必须**按当前主机**选择编译环境；
> ③ 必须与 `generate-cpp` 的 `--os` / `--arch` **联动**；
> ④ 构建目录放在**程序运行目录**下的 `out/` 或 `builds/`；
> ⑤ 产物生成后**清理编译缓存**；
> ⑥ 本分支要交付**完整的、跨运行环境的构建流程**。

---

## 1. 术语与三个根目录

| 名称 | 含义 | 默认值 | 谁来写 |
|---|---|---|---|
| **EXE_ROOT** | sliver-server 可执行文件所在目录（= "程序运行目录"） | 进程自身路径推导 | 只读 |
| **BUILD_ROOT** | 临时构建根，每次生成都在这下面建树，成功后清理 | `<EXE_ROOT>/builds` | 构建子进程 |
| **ARTIFACT_ROOT** | 产物落盘位置（操作者取用） | `~/.sliver/slivers/<os>/<arch>/<name>/bin/` | 服务端 |

**决策**：用 `builds/`（而非 `out/`）作为临时构建根——`out/` 在 C/C++ 习惯里指最终产物，容易与产物混淆；
`builds/` 明确表示"可丢弃的中间态"。两者都支持，由 `SLIVER_CPP_BUILD_ROOT` 覆盖。

### 1.1 BUILD_ROOT 选择链（顺序 + 探测）

```
1. $SLIVER_CPP_BUILD_ROOT                     （显式覆盖，最高优先）
2. <EXE_ROOT>/builds                           （需求默认）
3. <cwd>/builds                                （EXE_ROOT 不可写时）
4. <os.TempDir()>/sliver-builds                （最后兜底）
```

判定方式：**实际创建目录 + 写入探针文件**，而不是 `Test-Path`。
原因见审计 §4.116–4.118：本机对"子进程写入用户目录"是拒绝的，
只有真正写一次才知道能不能用（`C:\Users\...` 能建目录但 MSBuild 子进程建不了）。

若第 4 步仍失败 → 明确报错，列出全部尝试过的路径与错误，不静默降级。

### 1.2 单次构建的目录布局

```
<BUILD_ROOT>/<goos>-<goarch>-<abi>-<name>/
    config.json          注入的构建配置（保留，便于复现与排错）
    src/                 生成的 sliver_config.h 等
    build/               cmake 二进制目录（成功后删除）
    tmp/                 子进程 TEMP/TMP（成功后删除）
    logs/
        configure.log    cmake -S 的完整输出
        build.log        cmake --build 的完整输出
    .lock                并发保护
```

**`abi`** 参与目录名（`msvc`/`clangcl`/`mingw`/`gnu`/`musl`/`zig`），否则同一 target 用不同工具链构建会互相污染。
这是从 cmake-matrix 的 `TGT_SLUG` 教训直接学来的（它把编译器放进 slug）。

---

## 2. 主机能力探测（Host Capability Probe）

在**服务端启动时**探测一次，结果缓存；`generate-cpp` 直接查表，不在每次构建里重复探测。

### 2.1 探测项

| 项 | 探测方式 | 影响的目标 |
|---|---|---|
| cmake | `cmake --version` ≥ 3.25 | 全部 |
| ninja | `ninja --version` | 除 VS 生成器外全部 |
| MSVC (cl.exe) | 注册表/`vswhere`/`PATH` | windows/*（x64/x86/arm64） |
| clang-cl | `clang-cl --version` + `INCLUDE`/`LIB` 是否可解析 | windows/*（MSVC ABI 变体） |
| MinGW | `x86_64-w64-mingw32-gcc` 或 LLVM-MinGW | linux 主机 → windows/* |
| zig | `zig version` ≥ 0.13 | windows 主机 → linux/* |
| aarch64-gcc | `aarch64-linux-gnu-gcc` | linux 主机 → linux/arm64 |
| musl-gcc | `musl-gcc` | linux 主机 → linux/amd64（musl） |
| xwin | `$XWIN_ROOT` 存在且已 splat | linux 主机 → windows/x64（MSVC ABI） |
| wine | `wine --version` | 仅 msvc-wine（可选通道） |

### 2.2 探测结果的两个用途

1. **启动日志**打印一张能力表（哪些组合可用、缺什么）；
2. **拒绝时给指引**：请求 `--os linux` 但主机无 zig → 错误信息写明
   "需要 zig ≥ 0.13；当前未找到。安装后置于 PATH，或设置 `SLIVER_CPP_ZIG` 指向 zig 可执行文件"。

### 2.3 可查询

`generate-cpp --list-targets`（或等价的服务端日志命令）输出：
`目标 | 本机是否可用 | 将使用的工具链 | 缺失项`。
**验收要求**：操作者不查文档就能知道"我这台机器能编什么"。

---

## 3. 与 `generate-cpp` 的选项联动

### 3.1 映射表（选项 → 目标条目）

| 选项 | 作用 |
|---|---|
| `--os windows\|linux` + `--arch amd64\|386\|arm64` | 选中**目标条目**（决定 ext、工具链族、产物名） |
| `--format exe\|shared` | `IMPLANT_FORMAT=exe\|shared`（不影响工具链选择） |
| `beacon` 子命令 / `--seconds` / `--jitter` | 只影响 `config.json` 与 `SLIVER_IS_BEACON`，**不影响工具链** |
| `--debug` | `IMPLANT_DEBUG_LOG=1` + `CMAKE_BUILD_TYPE=Debug`（保持现状） |
| `--mtls/--http/--dns` | 只影响 features 与源码裁剪，不影响工具链 |

### 3.2 主机 × 目标 → 工具链决策表

| 主机 | 目标 | 工具链（按优先级） | 不可用时的拒绝文案要点 |
|---|---|---|---|
| Windows | windows/amd64 | MSVC(cl) → clang-cl | 两者皆无 → 提示装 VS Build Tools |
| Windows | windows/386 | MSVC(cl) | 无 32 位工具集 → 提示装 x86 组件 |
| Windows | windows/arm64 | MSVC(cl) | 无 ARM64 组件 → 提示装 ARM64 组件 |
| Windows | linux/amd64 | zig cc | 无 zig → 提示版本与 PATH |
| Windows | linux/arm64 | zig cc | 同上 |
| Linux | windows/amd64 | MinGW → clang-cl+xwin | 都无 → 给出两种安装路径 |
| Linux | windows/386 | MinGW（i686） | 无 → 提示 |
| Linux | windows/arm64 | **拒绝**（无通路） | 说明：微软不发布 arm64 MSVC 库，xwin 也不分发；请改用 Windows 主机 |
| Linux | linux/amd64 | gcc → clang → musl | 全无 → 提示装 build-essential |
| Linux | linux/arm64 | aarch64-gcc → zig | 都无 → 两条安装路径 |

**优先级原则**：原生工具链 > 交叉工具链 > 第三方（zig/xwin）。原生失败才降级，且降级要写日志。

---

## 4. 生命周期（一次 `generate-cpp` 的全过程）

```
1. 解析选项 → 查目标目录表 → 查主机能力表
2. 选中目标条目；不可用 → 返回可读拒绝（含缺失项与安装指引）【不做任何构建】
3. 选 BUILD_ROOT（§1.1 探测链），创建工作目录 + .lock（同名并发直接拒绝）
4. 写 config.json；创建 tmp/
5. cmake -S <SourceDir> -B <work>/build  (TEMP/TMP=<work>/tmp)
     └ 失败 → 保留整个工作目录，返回 cmake 尾部 + 完整日志路径
6. cmake --build <work>/build --config <Cfg> [--parallel N]
     └ 失败 → 同上
7. 定位产物 → 复制到 ARTIFACT_ROOT → 校验（存在、大小 > 0、PE/ELF 头正确）
8. **清理**：删除 build/、tmp/；保留 logs/ 与 config.json
     └ 清理失败不算构建失败，但要记日志（避免留下 GB 级垃圾而无人知晓）
9. 返回产物路径 + 大小 + 使用的工具链 + 耗时
```

### 4.1 清理策略（需求 ⑤）

| 场景 | build/ 与 tmp/ | logs/ 与 config.json | 理由 |
|---|---|---|---|
| 成功 | **删除** | 保留 | 缓存已无用；日志与配置便于复现 |
| 失败 | **保留** | 保留 | 失败现场是唯一证据，删掉等于让操作者重跑 |
| `SLIVER_CPP_KEEP_BUILD=1` | 保留 | 保留 | 调试用 |

**清理安全**：只删 `BUILD_ROOT` 下、且目录名匹配 `<goos>-<goarch>-<abi>-<name>` 的路径；
删除前校验 `filepath.Clean` 后的前缀，拒绝符号链接与通配。

### 4.2 磁盘与并发

- 构建前检查 BUILD_ROOT 所在卷剩余空间 ≥ 2 GB，不足则拒绝并提示；
- 同名并发：`.lock` 存在且未过期 → 拒绝并提示"该构建正在进行"；
- 不同名并发：允许，但 `--jobs` 默认限制为 `max(1, CPU/2)`，避免多个 MSBuild 抢满 CPU。

---

## 5. 与产物目录的关系

- 产物仍落在 `ARTIFACT_ROOT`（`~/.sliver/slivers/<os>/<arch>/<name>/bin/`）——这是服务端其它代码与操作者习惯的位置，不改；
- `config.json` 写在 `ARTIFACT_ROOT` 的同级（便于事后复现），构建树里也留一份；
- 构建成功后**返回给客户端**的信息包含：产物路径、字节大小、使用的工具链、构建耗时、BUILD_ROOT 路径（便于清理确认）。

---

## 6. 验收标准（可测）

| # | 验收项 | 判定方式 |
|---|---|---|
| A1 | 构建目录默认位于 `<EXE_ROOT>/builds/` | 启动后生成一次，检查路径 |
| A2 | 成功后 `build/`、`tmp/` 消失，`logs/` 保留 | `ls` 检查 |
| A3 | 失败后构建树完整保留 | 故意让编译失败（如注入语法错误）后检查 |
| A4 | 同配置连续两次构建，产物 SHA-256 一致（seed 固定时） | 两次构建比对 |
| A5 | Windows 主机 `--os linux` 可用（zig）或给出缺 zig 的可读拒绝 | 实测 + 拔掉 zig 复测 |
| A6 | Linux 主机 `--os windows --arch arm64` 明确拒绝且说明原因 | 实测 |
| A7 | `--list-targets` 输出与本机能力一致 | 与探测结果对照 |
| A8 | 中文/OneDrive 路径启动即警告 | 在中文路径下启动 |
| A9 | 断网/缺工具时不出现 `exit status 1` 这类裸错误 | 逐一拔工具复测 |
| A10 | 门禁步骤增加但 23 步既有断言全绿 | `check-all` |

---

## 7. 目录与文件改动清单（本分支预期）

**新增**
```
implant-cpp/cmake/SliverTargetDetect.cmake        目标探测（TGT_* 变量）
implant-cpp/cmake/SliverCompilerFlags.cmake       编译器/ABI 标志分派
implant-cpp/cmake/SliverCompilerPreflight.cmake   工具存在性预检
implant-cpp/cmake/SliverArtifactMetadata.cmake    VERSIONINFO/manifest/时间戳
implant-cpp/cmake/toolchains/sliver-zig-linux.cmake
implant-cpp/cmake/toolchains/sliver-aarch64-linux.cmake
implant-cpp/cmake/toolchains/sliver-mingw-w64.cmake       （Linux 主机）
implant-cpp/cmake/toolchains/sliver-clang-cl-xwin.cmake   （Linux 主机）
implant-cpp/cmake/toolchains/sliver-msvc-ninja.cmake
server/cppbuild/targets.go      目标目录表（替代 target.go 的 switch）
server/cppbuild/host.go         主机能力探测与缓存
server/cppbuild/buildroot.go    BUILD_ROOT 选择、清理、磁盘与锁
implant-cpp/tests/scripts/verify-build-matrix.ps1
implant-cpp/tests/scripts/verify-build-matrix.sh
```

**修改**
```
server/cppbuild/cppbuild.go     生命周期按 §4 重排；清理接入
server/cppbuild/target.go       改为查表；删除硬编码
implant-cpp/CMakeLists.txt      引入四个 cmake 模块；IMPLANT_FORMAT 与 TGT_* 对齐
implant-cpp/CMakePresets.json   与工具链矩阵合并
implant-cpp/tests/scripts/check-all.ps1   增加"本机可用组合"子集验证
```

---

## 8. 风险与对策（在 71 篇基础上补充本设计特有的）

| 风险 | 对策 |
|---|---|
| BUILD_ROOT 在 EXE_ROOT，而 EXE_ROOT 可能在只读目录（如 Program Files） | §1.1 探测链自动降级到 cwd / temp；启动日志写明最终选择 |
| 清理逻辑误删用户文件 | 只删匹配命名模式的直接子目录；`SLIVER_CPP_KEEP_BUILD` 可全局关闭清理 |
| 失败时保留构建树导致磁盘涨 | 启动时统计 `builds/` 体积，超过阈值（如 5 GB）提示清理命令 |
| 交叉工具链探测耗时长 | 探测在启动时一次完成并缓存；单次构建内不重复 |
| 产物校验只做形态，不做执行 | 明确写进文档：交叉产物不在构建机执行 |
