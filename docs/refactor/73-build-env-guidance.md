# 73 · 构建环境检查与安装指引（operator 手册）

> 面向使用 `generate-cpp` 的操作者。回答两件事：**我的机器能编什么**、**缺的东西怎么装**。
> 安装命令取自 `D:\dev\CMake\cmake-matrix\docs`（TARGETS / HOST-WINDOWS / HOST-LINUX /
> TROUBLESHOOTING / Dockerfile.toolchain）中已验证的写法；本文只做整理，不发明新命令。

---

## 1. 先跑检查

```text
sliver > generate-cpp --doctor
```

输出一张表，每行三列：**组件 / 状态（PASS·WARN·FAIL）/ 说明与修复命令**。

| 状态 | 含义 |
|---|---|
| `PASS` | 可用，构建会用到 |
| `WARN` | 缺失，但只影响部分目标（表格里写明影响哪个组合） |
| `FAIL` | 缺失且是必需项（cmake/ninja 都没有时，任何目标都编不了） |

想直接看"我这台机器能出哪些产物"：

```text
sliver > generate-cpp --list-targets
```

```
目标                本机可用   将使用的工具链        缺失项
windows/amd64       是         MSVC (cl 19.4x)      -
windows/arm64       否         -                    未安装 ARM64 生成工具组件
linux/amd64         是         zig 0.13.0           -
linux/arm64         否         -                    zig 版本过低（需 ≥ 0.13）
```

---

## 2. 通用前置（Windows 与 Linux 都需要）

| 组件 | 要求 | 检测 | 安装 |
|---|---|---|---|
| CMake | ≥ 3.25（工具链文件用到 `CMAKE_CURRENT_FUNCTION_LIST_DIR`） | `cmake --version` | Windows：`winget install Kitware.CMake`；Ubuntu：`apt install cmake`（24.04 自带 3.28） |
| Ninja | 任意近期版本（VS 生成器通道可不需要） | `ninja --version` | `winget install Ninja-build.Ninja` / `apt install ninja-build` |

**路径要求**：源码、构建、安装目录**全部纯 ASCII**，不要放 OneDrive。
中文路径会导致 `version.rc.in does not exist` 这类"文件明明在却读不到"的错误。

---

## 3. Windows 主机

### 3.1 Windows 目标（x64 / x86 / arm64）

**MSVC（首选）**

```powershell
# 只用 Build Tools（不需要完整 VS）
vs_BuildTools.exe --add Microsoft.VisualStudio.Component.VC.Tools.x86.x64 `
                  --add Microsoft.VisualStudio.Component.Windows11SDK.26100
```

- 装完 **必须重开终端**（`cl.exe` 才不会"装完仍找不到"）；
- `INCLUDE` / `LIB` 由 `vcvars64.bat` 现算，**不要持久化**（里面含 SDK 版本号，写死会在 SDK 升级后报找不到 `stdio.h`）；
- 同一个 shell 不要混用 32/64 位 `vcvars`；
- arm64 目标需要额外勾选 ARM64 生成工具组件。

验证：`cl.exe` 能输出 19.4x 版本号，且 `INCLUDE` 里能看到 `ucrt` 路径。

**clang-cl（可选，MSVC ABI 的另一个前端）**

- 需要 LLVM（矩阵用 18.1.8）与已装好的 MSVC/SDK（`clang-cl` 仍要 `INCLUDE`/`LIB` 找 `vcruntime.h`）；
- 多份 LLVM 并存时 `where clang-cl` 只应有一条，否则可能命中旧版。

### 3.2 Linux 目标（x64 / arm64）——只能靠 zig

Windows 上没有别的通路能直接产出 ELF。

```powershell
winget install zig.zig      # 需 ≥ 0.13（0.11 之前 glibc 支持不全，会报 unable to find libc）
```

验证：`zig version` ≥ 0.13。矩阵里的通道名是 `win-zig-linux-x64` / `win-zig-linux-arm64`。

> ⚠ 已知坑：不要用 `set(ENV{CM_ZIG_TARGET})` 传递目标——环境变量不跨进程，
> `cmake --build` 是新进程，结果 configure 正常但产出的是 PE。必须走 `CMAKE_C_FLAGS_INIT` 与链接标志。

---

## 4. Linux 主机

### 4.1 Linux 目标（x64）

```bash
sudo apt install build-essential ninja-build     # gcc + g++
# 可选：clang 通道
sudo apt install clang
# 可选：musl 通道（静态、无 glibc 依赖）
sudo apt install musl-tools
```

> ⚠ musl 与 `_FORTIFY_SOURCE=2` 冲突，会报 `undefined reference to __chk_fail`：
> musl 通道需关掉 FORTIFY 或按 ABI 分支。

### 4.2 Linux 目标（arm64）

```bash
sudo apt install gcc-aarch64-linux-gnu
sudo apt install qemu-user-static        # 想在 x64 上冒烟运行 arm64 产物时才需要
```

矩阵通道：`lin-gcc-arm64`。运行验证：

```bash
echo "" | qemu-aarch64-static -L /usr/aarch64-linux-gnu ./out/linux-arm64-gnu/.../implant
```

### 4.3 Windows 目标（x64）——两条通路

**A. MinGW（推荐，依赖最少）**

```bash
sudo apt install mingw-w64
# 或使用 LLVM-MinGW
```

矩阵通道：`lin-mingw-x64`。ABI 是 MinGW，**不能**与 MSVC 的 `.obj` 混链。

**B. clang-cl + xwin（MSVC ABI）**

```bash
sudo apt install clang lld
# Ubuntu 的 clang 包不自带 clang-cl，需要自己做符号链接
ln -sf "$(command -v clang)" ~/bin/clang-cl

cargo install xwin        # 或用 musl 预编译包
xwin --accept-license --sdk-version 10.0.26100.0 splat --output /opt/xwin
export XWIN_ROOT=/opt/xwin
```

> ⚠ 三个已知坑：
> ① xwin 的头文件在 `sdk/include/ucrt/`，不在 `crt/include/`；
> ② 没有 `splat` 时 configure 会报"xwin 数据缺失"；
> ③ `try_compile` 默认 Debug，而 xwin 只有 Release CRT（缺 `msvcrtd.lib`）→
> 需要 `CMAKE_TRY_COMPILE_CONFIGURATION=Release`。

**C. msvc-wine（可选，仅供验证 `/GL` `/LTCG` 之类）**

体积 1.5–2.5 GB、比原生慢 3–5 倍（每次 `cl` 起一个 Wine 进程），**不建议作为默认通道**。

---

## 5. 容器方案（可选，一条命令装齐）

```bash
docker build -f docs/Dockerfile.toolchain -t crossmatrix-toolchain .
docker run --rm -v "$PWD:/src" -w /src crossmatrix-toolchain \
  bash -c 'cmake --preset lin-clangcl-msvcabi-x64 && cmake --build --preset lin-clangcl-msvcabi-x64'
```

镜像内含：Linux ELF（glibc/musl）+ Windows PE（MinGW）+ Windows PE（MSVC ABI via xwin）。

---

## 6. 组合可行性速查

| 主机 | 目标 | 可行 | 缺什么时最常失败 |
|---|---|---|---|
| Windows | windows/x64、x86、arm64 | 是 | 未装对应 MSVC 组件 |
| Windows | linux/x64、arm64 | 是 | 未装 zig 或版本 < 0.13 |
| Linux | linux/x64 | 是 | 未装 build-essential |
| Linux | linux/x64（musl） | 是 | 未装 musl-tools / FORTIFY 冲突 |
| Linux | linux/arm64 | 是 | 未装 aarch64 交叉工具链 |
| Linux | windows/x64（MinGW） | 是 | 未装 mingw-w64 |
| Linux | windows/x64（MSVC ABI） | 可选 | 未装 xwin / 未 splat |
| **任意** | **windows/arm64（交叉）** | **否** | 微软不发布 arm64 MSVC 库，xwin 也不分发 → 请改用 Windows 主机 |

---

## 7. 失败时的通用排查顺序

1. `generate-cpp --doctor` —— 先排除"工具没装/版本低"；
2. 看错误信息里带的 **cmake 输出尾部**（现在会带回客户端），不要只看 `exit status 1`；
3. 看构建目录下的 `logs/configure.log`、`logs/build.log`（失败时保留）；
4. 检查路径：非 ASCII、OneDrive、空格；
5. 检查磁盘：`builds/` 单次构建可能占 5–10 GB。
