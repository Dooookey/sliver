# 82 · 发行说明 v0.30.6（跨平台构建全链路打通）

> 反馈：`--tool-path` 设置成功、`--doctor` 显示 `zig PASS`、`linux/amd64 yes`，
> 但真正执行 `generate-cpp --os linux` 仍然失败：
>
> ```
> CMake Error at cmake/toolchains/windows-zig-linux.cmake:71 (message):
>   zig not found. ...
> CMake Error: CMake was unable to find a build program corresponding to "Ninja".
> ```
>
> 需求：**服务端不管运行在什么平台，都要能产出全平台的 implant**。

---

## 1. 根因：探测与构建不共享事实

`--doctor` 用自己的搜索规则找到 zig 与 ninja，而**构建调用**把它们当不存在：

| 环节 | 依据 |
|---|---|
| 探测 | PATH → 配置根 → 根的子目录（能找到 `D:\dev\CMake\zig\zig.exe`） |
| `windows-zig-linux.cmake` | 只看 `-DSLIVER_ZIG_BIN` 或 PATH → **找不到** |
| `-G Ninja` | 需要 `ninja` 在 PATH → **找不到** |

于是出现"报告说 PASS、构建说 not found"。修法是让**探测结果成为构建的输入**。

### 1.1 三个接线点

| 接线 | 作用 |
|---|---|
| `-DSLIVER_ZIG_BIN=<dir>` | 把探测到的 zig 目录交给工具链文件 |
| `-DCMAKE_MAKE_PROGRAM=<ninja>` | 不必让 ninja 出现在 PATH（**仅单配置生成器**） |
| 子进程 `PATH` 前置工具目录 | 编译器驱动、windres 等辅助程序也能被找到 |

---

## 2. 过程中暴露并修掉的三个缺陷

### 2.1 `CMAKE_MAKE_PROGRAM` 不能给 Visual Studio 生成器

第一版把 ninja 路径**无条件**加进参数，结果原生 Windows 构建反而坏了：

```
-- Check for working C compiler: .../cl.exe - broken
Run Build Command(s): .../ninja.exe cmTC_6c065.vcxproj ...
ninja: error: loading 'build.ninja'
```

CMake 用它去跑**编译器检查工程**，而那个工程不是 ninja 构建的。
修正：只有单配置生成器（Ninja/Makefiles）才传，`Visual Studio`/`Xcode` 不传。

### 2.2 zig 的 glibc 目标无法静态链接

用 `x86_64-linux-gnu` 时，即使加了 `-static`，zig 产出的 ELF 仍带 `PT_INTERP`
（需要目标机的动态加载器）。产物校验正确地拒绝了它：

```
dynamically linked (PT_INTERP present); link with -static/musl
```

修正：zig 通道默认走 **musl**（`x86_64-linux-musl` / `aarch64-linux-musl`），
天然静态，也正合 implant 的需求——不依赖目标机 libc。
可用 `-DSLIVER_ZIG_LIBC=gnu` 切回。

### 2.3 旧构建树的缓存让工具链默认值失效

修好 musl 后重跑仍失败：构建树是上次失败**保留下来的**，`CMakeCache.txt` 里还是旧的 gnu 三元组。
修正：configure 一律加 **`--fresh`**。构建是一次性的（约 1 分钟），清缓存的代价远小于"改了默认值却没生效"。

---

## 3. 验证

**决定性实验**：把 `PATH` 收窄到只剩 `cmake`（**没有 ninja、没有 zig**），跑真实的 cppbuild 交叉构建：

```
--- PASS: TestCompileExecutableLinuxCross (182.93s)
    linux/amd64 artifact: 605864 bytes, ELF x86-64
```

也就是说：服务端环境里 zig 与 ninja 都不在 PATH 时，`--os linux` 仍能产出**静态 ELF**。
（605,864 字节，musl 静态，比此前 gnu 动态版的 2.5MB 小很多。）

原生 Windows 通道回归：`TestCompileExecutable` 通过，45 秒产出产物。

---

## 4. 平台矩阵（服务端所在主机 × 可产出目标）

| 服务端主机 | 可产出 | 依赖 |
|---|---|---|
| Windows | windows/amd64、386 | MSVC（VS 生成器） |
| Windows | windows/arm64 | MSVC + ARM64 组件（会检查 `lib/arm64` 是否存在） |
| Windows | **linux/amd64、arm64** | zig（≥0.13），musl 静态 |
| Linux | linux/amd64 | gcc / clang / musl-gcc |
| Linux | linux/arm64 | aarch64-linux-gnu-gcc 或 zig |
| Linux | **windows/amd64** | mingw-w64 或 clang-cl + xwin |

"全平台"的边界仍是那条物理限制：**任意主机 → windows/arm64 交叉不可行**（微软不发布 arm64 MSVC 库），
该组合会给出可读拒绝。

---

## 5. 操作者视角：一条命令即可

```text
sliver > generate-cpp --tool-path D:\dev\CMake        # 一次性，持久化
sliver > generate-cpp --doctor                        # 确认 zig PASS / linux yes
sliver > generate-cpp --mtls 127.0.0.1:8889 --os linux --arch amd64
```

第三条现在真的会产出一个 605KB 的静态 ELF。

---

## 6. 仍未覆盖

- Linux 主机 → Windows 的两条通道（mingw / clang-cl+xwin）本轮未重跑，几何上未改动；
- `aarch64-linux-musl` 交叉只做了同参数推导，未单独跑一次产物验证；
- `--fresh` 意味着每次构建都全量编译，构建时间 ≈ 单次冷编译（接受）。
