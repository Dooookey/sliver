# 76 · 发行说明 v0.30.0（构建流水线）

> 分支 `feat/build-pipeline`，起点 `v0.29.0` / `3ada6201`。
> 操作手册见 `75-build-matrix.md`。

---

## 1. 这个版本解决什么

`generate-cpp` 之前只有 **4 条可用通道**，而且失败方式是"跑几分钟后给一句 `cmake -S: exit status 1`"。
本版把它变成：**命令第一步就说清能不能编、用什么编，不能编就告诉你怎么装**，并且把通道扩展到 **9 条**。

### 1.1 通道覆盖：4 → 9

| 主机 | 目标 | v0.29 | v0.30 |
|---|---|---|---|
| Windows | windows/amd64、386、arm64 | ✅ MSVC | ✅ MSVC（arm64/x86 增加库级判定） |
| Windows | windows/amd64 | ❌ | ✅ clang-cl |
| Windows | linux/amd64、arm64 | ❌ | ✅ **zig** |
| Linux | windows/amd64 | ✅ MinGW | ✅ MinGW + ✅ **clang-cl+xwin（MSVC ABI）** |
| Linux | linux/amd64 | ✅ gcc | ✅ gcc / clang / musl |
| Linux | linux/arm64 | ❌ | ✅ aarch64 |
| 任意 | windows/arm64（交叉） | 报错 | **明确拒绝并说明原因** |

### 1.2 三项行为变化

| 变化 | 之前 | 现在 |
|---|---|---|
| 环境检查 | 无，靠构建失败发现 | 命令第一步；PASS/WARN/FAIL 表；失败**不写任何磁盘** |
| 工具链选择 | 三层 `switch` 硬编码 | 数据驱动目录表；与探测表互相校验 |
| 构建位置与清理 | 源码盘 `build/cppbuild/`，从不清理 | `<程序目录>/builds/` 探测链；成功后删 `build/`+`tmp/`，失败保留现场 |

---

## 2. 交付物

### 2.1 服务端（sliver）

| 文件 | 作用 |
|---|---|
| `server/cppbuild/host.go` | 主机能力探测、目标支持表、`RequireTarget` 闸门 |
| `server/cppbuild/target.go` | 目标目录表（替代 switch） |
| `server/cppbuild/buildroot.go` | 构建根探测、目录布局、清理、磁盘与并发保护 |
| `server/cppbuild/freespace_{windows,other}.go` | 跨平台剩余空间 |
| `server/cppbuild/{host,target,buildroot}_test.go` | 19 项测试 |

### 2.2 植入体（implant-cpp）

| 文件 | 作用 |
|---|---|
| `cmake/SliverTargetDetect.cmake` | 统一 host/target/ABI/cross/slug |
| `cmake/SliverCompilerPreflight.cmake` | 工具预检与可读错误 |
| `cmake/SliverArtifactMetadata.cmake` | VERSIONINFO/manifest（默认关） |
| `cmake/toolchains/windows-zig-linux.cmake` | Windows → Linux ELF |
| `cmake/toolchains/linux-mingw-w64.cmake` | Linux → Windows PE（MinGW） |
| `cmake/toolchains/linux-clang-cl-xwin.cmake` | Linux → Windows PE（MSVC ABI） |
| `cmake/toolchains/linux-aarch64-cross.cmake` | Linux → Linux arm64 |
| `cmake/toolchains/windows-msvc-ninja.cmake` | cl.exe + Ninja |
| `res/{version.rc.in,app.manifest}` | 元数据资源 |
| `tests/scripts/verify-linux-channels.sh` | 6 条 Linux 主机通道（含 `--only`） |
| `tests/scripts/verify-windows-channels.cmd` | 2 条 Windows 主机通道（真实 vcvars） |
| `tests/scripts/verify-build-matrix.ps1` | quick/full 矩阵冒烟，已接入门禁 |
| `cmake/vendor/cmake-matrix/` | 参考副本（未接线，含来源与待改造点） |

### 2.3 文档

`71` 排期、`72` 设计规格、`73` 安装指引、`74` 环境检查评估、`75` 操作手册、`76` 本文。

---

## 3. 验证证据

### 3.1 九条通道实测

| 通道 | 产物大小 | 形态（`file` 输出） |
|---|---|---|
| linux host → gcc-x64 | 1,899,656 | ELF 64-bit x86-64, statically linked |
| linux host → clang-x64 | 1,912,064 | ELF 64-bit x86-64, statically linked |
| linux host → musl-x64 | 853,440 | ELF 64-bit x86-64, statically linked |
| linux host → aarch64 | 1,712,104 | ELF 64-bit ARM aarch64, statically linked |
| linux host → mingw-x64 | 1,772,544 | PE32+ for MS Windows, x86-64 |
| linux host → clang-cl+xwin | 927,232 | PE32+ for MS Windows, x86-64 |
| windows host → msvc-ninja | 1,183,744 | PE32+ |
| windows host → clang-cl | 943,104 | PE32+ |
| windows host → zig-linux-x64 | 2,510,744 | ELF 64-bit x86-64, stripped |

### 3.2 门禁

`tests/scripts/check-all.ps1`：**24 步全绿**，其中新增

```
=== build-channel matrix (quick) ===
win->linux (zig)       PASS  ELF x86-64, 2,510,744 bytes
lin->win (mingw-x64)   PASS  PE32, 1,772,544 bytes
summary: 2 passed, 0 skipped, 0 failed
```

### 3.3 单元测试

| 组 | 内容 |
|---|---|
| `host_test.go` | cmake 必为 PASS；目标表结构；不可用目标的可读拒绝 |
| `target_test.go` | 目录表与探测表互相覆盖；拒绝时点名候选；扩展名规则 |
| `buildroot_test.go` | 根选择（覆盖/不可写）、布局、锁（持有/陈旧）、清理（成功/失败/keep）、磁盘检查 |
| `TestCompileExecutable` | 真实构建 724,480 字节产物，**51 秒**，构建根只剩 `logs/` |

---

## 4. 本版顺带修掉的两个真实缺陷

| 缺陷 | 影响 | 说明 |
|---|---|---|
| clang-cl 被当作真 MSVC | **每个 .obj 都失败** | clang-cl 也置 `MSVC=1`，收到了只有 MSVC 认的 `/pathmap:`；已按编译器分流 |
| 门禁 TEMP 重定向从未生效 | 11 个 stub 步骤在 MSBuild 里失败 | `Join-Path $root` 早于 `$repo` 赋值 → `$null` → 赋值整段跳过；已按顺序重排 |

第二条尤其值得记：它只在 `%TEMP%` 受限的主机上暴露，在普通主机上**完全无害**——所以能长期潜伏。

---

## 5. 已知限制

| 限制 | 说明 |
|---|---|
| `--doctor` / `--list-targets` 未提供命令入口 | **已由 v0.30.1 补齐**（见 `77` 篇）；v0.30.0 时报告只出现在拒绝信息与测试输出 |
| `msvc-wine` 通道未验证 | 本机与 WSL 都未安装 wine |
| Windows 主机 → PE arm64 交叉 | 物理不可行，只提供拒绝理由 |
| 交叉产物不在构建机执行 | 只校验形态；执行放目标机（WSL 内有 qemu 时可跑 arm64 测试） |
| 可复现构建（W5）未做 | 同 seed 两次构建尚未做字节级比对 |

---

## 6. 升级注意

- 构建树位置变化：旧的 `<SourceDir>/build/cppbuild/` 不再使用，可手工删除；
- 新增环境变量：`SLIVER_CPP_BUILD_ROOT`（构建根）、`SLIVER_CPP_KEEP_BUILD`（保留现场）、
  `SLIVER_ZIG_BIN`（zig 位置）、`SLIVER_XWIN_ROOT` / `XWIN_ROOT`（xwin 数据）；
- 失败信息现在包含 cmake 输出尾部与安装指引，脚本里匹配旧错误串的地方需要更新。
