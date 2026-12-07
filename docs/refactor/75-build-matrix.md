# 75 · 构建矩阵操作手册（v0.30）

> 面向使用 `generate-cpp` 的操作者与维护者。
> 规划背景见 `71-plan-build-pipeline.md`，设计细节见 `72-build-pipeline-design.md`，
> 环境检查评估见 `74-build-env-check-eval.md`，安装命令见 `73-build-env-guidance.md`。

---

## 1. 一句话说明

`generate-cpp --os X --arch Y` 会根据**当前服务器所在主机**自动挑选可用的工具链；
没有可用工具链时**立刻拒绝并告诉你缺什么、怎么装**，而不是让 cmake 跑五分钟再报 `exit status 1`。

---

## 2. 能产出哪些组合

| 主机 | 目标 | 工具链（按优先级） | 产物 |
|---|---|---|---|
| Windows | windows/amd64 | MSVC（VS 生成器）→ clang-cl | PE32+ |
| Windows | windows/386 | MSVC + x86 工具集 | PE32 |
| Windows | windows/arm64 | MSVC + ARM64 组件 | PE32+ |
| Windows | **linux/amd64** | zig | ELF x86-64 |
| Windows | **linux/arm64** | zig | ELF aarch64 |
| Linux | windows/amd64 | MinGW → clang-cl + xwin | PE32+（MinGW / MSVC ABI） |
| Linux | windows/386 | MinGW（i686） | PE32 |
| Linux | windows/arm64 | MinGW（aarch64） | PE32+（需 `aarch64-w64-mingw32-gcc`） |
| Linux | linux/amd64 | gcc → clang（可选 musl） | ELF x86-64 |
| Linux | linux/arm64 | aarch64-gcc → zig | ELF aarch64 |
| Linux | linux/amd64 | **musl-gcc** | ELF 静态（无 glibc 依赖，体积约一半） |
| 任意 | windows/arm64（**MSVC ABI** 交叉） | — | **不可行**：微软不发布 arm64 MSVC 库，xwin 也不分发 |
| Linux | windows/arm64（**MinGW**） | aarch64-w64-mingw32-gcc | **可行**——只要装了该交叉编译器（本机 WSL 未装，Windows 侧有） |

实测产物大小（供判断是否拿到预期二进制）：

| 通道 | 字节 |
|---|---|
| linux/gcc-x64 | 1,899,656 |
| linux/clang-x64 | 1,912,064 |
| linux/musl-x64 | 853,440 |
| linux/aarch64 | 1,712,104 |
| linux→windows/mingw | 1,772,544 |
| linux→windows/clang-cl+xwin | 927,232 |
| windows/msvc-ninja | 1,183,744 |
| windows/clang-cl | 943,104 |
| windows→linux/zig（musl 静态，当前默认） | 605,864 |

---

## 3. 环境检查（命令的第一步）

### 3.0 两个查询命令

```text
sliver > generate-cpp --list-targets     # 本机能编哪些目标
sliver > generate-cpp --doctor           # 完整环境报告（组件 + 目标两段）
sliver > generate-cpp --os linux --toolchain=zig ...   # 强制指定工具链
```

`--doctor` / `--list-targets` **不编译任何东西、不写产物、不落库**：服务端在构建流程之前就返回文本。
实机输出（`--list-targets`）：

```text
host: windows/amd64
target             buildable toolchain      detail
windows/amd64      yes       msvc           ...\VC\Tools\MSVC\14.44.35207\bin\Hostx64\x64\cl.exe
windows/386        yes       msvc-x86       ...\VC\Tools\MSVC\14.44.35207\lib\x86
windows/arm64      no                       msvc-arm64: no arm64 libraries (...)
linux/amd64        no                       zig: not found
linux/arm64        no                       zig: not found
force one with --toolchain=<name>; guidance: docs/refactor/73-build-env-guidance.md
```

`--toolchain=<name>` 是**硬要求**：名字不在该目标可用列表里时直接报错并列出候选，
**不会静默回退**到别的工具链（那会让人以为用了 A 实际用了 B）。


失败时返回的就是这张表的子集，只是附上你请求的目标：

```
cppbuild: cannot build linux/amd64 on this windows host.
  zig: not found
  see docs/refactor/73-build-env-guidance.md
```

**推荐做法：一条命令设置工具根目录**（只需一次，重启后仍有效）：

```text
sliver > generate-cpp --tool-path D:\dev\CMake
tool path added: D:\dev\CMake
stored in: C:\Users\<你>\.sliver\cpp-tool-paths.txt
<随后直接打印完整环境报告>
```

配置的是**根**，服务端会在其**子目录**里继续找（最多 3 层），所以 `D:\dev\CMake` 足以覆盖
`D:\dev\CMake\zig\zig.exe` 这种布局。查找顺序：`PATH` → 根（直接）→ 根（子目录）。

也可用环境变量临时覆盖：`SLIVER_TOOL_PATHS`（分号分隔）。

**工具找不到时**：服务端进程继承的是**启动它的环境**，而操作者验证工具时用的往往是另一个 shell。
用 `SLIVER_TOOL_PATHS` 把目录告诉服务端（分号分隔），例如：

```powershell
$env:SLIVER_TOOL_PATHS = "D:\dev\CMake\zig;D:\dev\CMake\llvm\bin"
```

探测顺序：`PATH` → `SLIVER_*` 变量 → **路径文件** → 常见安装位置；命中后仍要用工具自身的 `--version` 校验。

**服务端从 IDE 启动时**（GoLand/VS），运行配置有自己的环境变量，改起来很烦。更省事的做法是写路径文件，
一行一个目录（`#` 注释）：

```
<服务器 exe 同目录>\sliver-cpp-tools.txt
<cwd>\sliver-cpp-tools.txt
~/.sliver/cpp-tool-paths.txt
```

```
# D:\dev\CMake\zig
D:\dev\CMake\zig
```

**构建根同理**：IDE 启动时 `<exe目录>` 常落在 `AppData\Local\...`，那里**孙进程写不了**，
会自动回落到源码树；想固定就设 `SLIVER_CPP_BUILD_ROOT=D:\sliver-builds`。
可写性判定用的是 `cmake -E touch`——**由真正的子进程去写**，不是服务端自己写一下就算数。

完整报告包含两段：

```
host: windows/amd64
component              state detail
cmake                  PASS  cmake version 3.31.6 (...)
ninja                  PASS  1.12.1 (...)
msvc (cl.exe)          PASS  ...\VC\Tools\MSVC\14.44.35207\bin\Hostx64\x64\cl.exe
clang-cl               WARN  not found in PATH, LLVM install dir or VS Llvm dir
zig                    WARN  not found

target             buildable toolchain    detail
windows/amd64      yes       msvc         ...\Hostx64\x64\cl.exe
windows/arm64      no                     msvc-arm64: no arm64 libraries (install the ARM64 component)
linux/amd64        no                     zig: not found
```

判定规则：

| 状态 | 含义 | 后果 |
|---|---|---|
| `PASS` | 可用 | 会走这条通道 |
| `WARN` | 缺失但只影响部分目标 | 只拒绝相关目标 |
| `FAIL` | 必需项缺失（如 cmake） | 拒绝一切构建 |

**探测方式对齐构建方式**，这点很重要：

- MSVC 通过 **vswhere** 找，不是只看 PATH（`cl.exe` 要 vcvars 才进 PATH，只看 PATH 会把能编的机器判成不能编）；
- arm64/x86 目标检查 `lib/<arch>` **库是否安装**，不是看 `cl.exe` 是否存在（编译器是所有目标共用的同一个二进制）；
- zig 检版本 ≥ 0.13（更早版本 glibc 支持不全，会在构建中途报 `unable to find libc`）。

---

## 3.5 构建前先看计划；构建后看用了什么

**`--dry-run`**：只解析，不建目录、不编译。它和真实构建共用同一套解析代码，所以计划里写的就是会执行的东西。

```text
sliver > generate-cpp --os linux --arch amd64 --dry-run
plan for linux/amd64 (exe)
  toolchain : zig (D:\dev\CMake\zig\zig.exe)
  selected  : automatic (first usable in the catalog)
  generator : Ninja
  configure : cmake --fresh -S <src> -B <root>/linux-amd64-zig-<name>/build -G Ninja -DCMAKE_TOOLCHAIN_FILE=... -DSLIVER_ZIG_BIN=...
  build root: <program dir>/builds
  artifact  : <name> under <slivers dir>
  note      : nothing was written; run without --dry-run to build
```

**构建成功后**，控制台会说明用了什么、产出了什么：

```text
[*] Generating new linux/amd64 C/C++ implant (EXECUTABLE)
    toolchain : zig (D:\dev\CMake\zig\zig.exe) — automatic
    artifact  : 591 KiB, sha256 1e416466f8d254e3…, 118432ms
```

`— automatic` 表示服务端按优先级选的；`— forced` 表示由 `--toolchain` 指定。
这两个词就是"这次到底用了哪个工具链、是不是我要求的"的答案。

**环境不完整时**的拒绝信息末尾会附分组指引（只列**本机可执行**的命令）：

```text
environment: windows/amd64
  1 component(s) unavailable; each line is copy-pasteable

[Windows]
  zig                  winget install zig.zig (>= 0.13), or point SLIVER_ZIG_BIN / SLIVER_TOOL_PATHS at the directory that holds zig.exe

  not used on this host (no action needed):
  musl-gcc             linux component

already installed somewhere else? point the server at the directory that contains it:
  generate-cpp --tool-path <directory>      (persists; subdirectories are searched)
verify with:
  generate-cpp --doctor
```

## 3.6 构建阶段与失败现场

**成功**时控制台给出三段耗时，失败时说清哪一段坏了、去哪儿看：

```text
toolchain : msvc (D:\dev\CMake\buildtools\...\cl.exe) — automatic
artifact  : 707 KiB, sha256 9121b5db21fe183c…, 49417ms
stages    : configure 13.517s · build 34.95s · collect 10ms
```

**失败**时的输出（真实样例，故意让 configure 失败）：

```text
cppbuild: configure stage failed after 3.148s
cppbuild: cmake --fresh: exit status 1
CMake Error at CMakeLists.txt:3 (message):
  intentional configure failure

where to look:
  build tree: <root>\windows-amd64-msvc-<name>
  log       : <root>\windows-amd64-msvc-<name>\logs\configure.log
  next      : read the log tail above; the tree is kept for inspection
```

两个日志文件**确实会被写入**（`logs/configure.log`、`logs/build.log`），内容含完整命令行与输出——
不是"告诉你去读一个不存在的文件"。

## 3.7 `--debug` 与 `--build-type`

`--debug` **只打开运行时日志**，产物仍是 Release。以前这层语义没写清楚，看起来像"构建调试版"。
现在控制台会明说：

```text
  build     : Release (runtime log ON)
  note      : --debug enables log output only; add --build-type=debug for a Debug build
```

要真正的 Debug 构建：

```text
sliver > generate-cpp --build-type=debug --mtls 127.0.0.1:8888
```

Debug 产物保留调试信息（`/DEBUG:NONE` 不再施加于 Debug 配置），因此体积明显更大。

## 3.8 默认工具链、JSON 输出

**记住一个默认工具链**（不用每次带 `--toolchain`）：

```powershell
$env:SLIVER_CPP_DEFAULT_TOOLCHAIN = "zig"
```

控制台会区分三种来源：

```
toolchain : zig (D:\dev\CMake\zig\zig.exe) — automatic
toolchain : zig (D:\dev\CMake\zig\zig.exe) — default from SLIVER_CPP_DEFAULT_TOOLCHAIN
toolchain : zig (D:\dev\CMake\zig\zig.exe) — forced by --toolchain
```

**`--json`**：`--doctor` / `--list-targets` 的结构化输出，键名稳定（`version`/`host`/`arch`/`checks`/`targets`）：

```powershell
sliver > generate-cpp --doctor --json
{
  "version": "1",
  "host": "windows",
  "arch": "amd64",
  "checks": [{"name":"cmake","state":"PASS","detail":"..."}],
  "targets": [{"target":"linux/amd64","buildable":true,"toolchain":"zig"}]
}
```

## 3.9 产物溯源：environment.json

每次成功构建都会在产物旁写一份 `environment.json`（与 `config.json` 并排）：

```
~/.sliver/slivers/<os>/<arch>/<name>/
    config.json          注入的构建配置
    environment.json     这次构建用了什么
    bin/<name>[.ext]     产物
```

内容（示例节选）：

```json
{
  "schema": 1,
  "implant": "AESTHETIC_SALOON",
  "goos": "windows", "goarch": "amd64", "format": "exe",
  "build_type": "Release", "beacon": false,
  "host": "windows", "host_arch": "amd64",
  "seed": "e89c149038cc481a",
  "cmake": "cmake version 3.31.6-msvc6",
  "toolchain": "msvc",
  "toolchain_path": "...\\VC\\Tools\\MSVC\\14.44.35207\\bin\\Hostx64\\x64\\cl.exe",
  "toolchain_version": "MSVC 14.44.35207",
  "toolchain_selection": "auto",
  "config_sha256": "...",
  "artifact_name": "AESTHETIC_SALOON.exe",
  "artifact_sha256": "...",
  "artifact_bytes": 724480,
  "duration_ms": 49417,
  "stages": "configure 13.5s · build 34.9s · collect 10ms",
  "built_at": "2026-12-07T03:14:02Z"
}
```

**为什么值得单独一个文件**：半年后问"这个二进制是谁编的"，发布说明答不了；
要复现同样的字节，光有命令行也不够——需要工具链版本、配置摘要和 seed。

`seed` 现在由**服务端从配置摘要推导**（前 16 位十六进制），并传给 cmake；
之前它是在 configure 里随机生成的，只存在于那次配置过程中。

## 4. 构建发生在哪、什么时候清理


### 4.1 构建根目录选择链

```
$SLIVER_CPP_BUILD_ROOT  →  <程序目录>/builds  →  <当前目录>/builds  →  系统临时目录/sliver-builds
```

判定方式是**真的创建一个文件再删掉**。原因：在某类主机上用户目录接受服务端写入、却拒绝 MSBuild 子进程，
只在 configure 中途暴露成 `MSB6003`/`MSB3191`。选中路径会写日志，全部失败时会列出尝试过的每个路径。

### 4.2 每次构建的目录

```
<root>/<goos>-<goarch>-<toolchain>-<name>/
    build/        cmake 二进制目录      ← 成功后删除
    tmp/          子进程的 TEMP/TMP     ← 成功后删除
    logs/         configure/build 日志  ← 保留
    config.json                          ← 保留
    .lock                                ← 退出时释放
```

目录名带**工具链**：`msvc` 与 `clang-cl` 的 os/arch 相同，不带就会互相污染缓存。

### 4.3 清理策略

| 场景 | `build/` `tmp/` | `logs/` `config.json` |
|---|---|---|
| 成功 | 删除 | 保留 |
| 失败 | **保留**（唯一现场证据） | 保留 |
| `SLIVER_CPP_KEEP_BUILD=1` | 保留 | 保留 |

清理失败**不算构建失败**，但会写警告——否则 GB 级垃圾会在无人知晓的情况下增长。

### 4.4 保护

- **磁盘**：configure 前要求 ≥ 2 GiB 空闲；文件系统不报空闲空间时**跳过检查**而不是拒绝构建；
- **并发**：同名目标加锁拒绝并发构建；**超过 3 小时的锁视为陈旧**并接管（崩溃的构建不该永久挡住目标）。

---

## 5. 验证

### 5.1 门禁（每次改动的必过项）

```powershell
pwsh -File tests/scripts/check-all.ps1
```

其中与构建流水线相关的步骤：

```
=== build-channel matrix (quick) ===
win->linux (zig)       PASS  ELF x86-64, 2,510,744 bytes
lin->win (mingw-x64)   PASS  PE32, 1,772,544 bytes
```

判定看**产物形态**（ELF/PE 魔数），不是退出码——悄悄产出宿主格式的工具链同样退出 0。
**工具缺失是 SKIP 不是 FAIL**：缺 zig 的机器不该让门禁变红。

### 5.2 本机全通道

```powershell
# Windows 主机
pwsh -File tests/scripts/verify-windows-channels.cmd   # 需要 vcvars 环境
pwsh -File tests/scripts/verify-build-matrix.ps1 -Profile full

# Linux 主机 / WSL
bash tests/scripts/verify-linux-channels.sh              # 全部
bash tests/scripts/verify-linux-channels.sh --only=mingw-x64,aarch64
```

---

## 5.5 可复现构建

同配置两次构建应当产出**字节相同**的产物。已验证的五条通道见 `78` 篇；自行验证：

```powershell
pwsh -File tests/scripts/verify-reproducible.ps1                       # Windows 主机
pwsh -File tests/scripts/verify-reproducible.ps1 -Toolchain cmake/toolchains/windows-zig-linux.cmake ``
     -Extra "-DSLIVER_TARGET_ARCH=amd64;-DSLIVER_ZIG_BIN=D:/dev/CMake/zig"
```

```bash
bash tests/scripts/verify-reproducible.sh                              # Linux 主机三条通道
```

不一致时会打印**首个差异偏移**：落在文件头部通常是时间戳，落在中段通常是嵌入的绝对路径或 build-id。
注意 `-Extra` 用**分号**分隔——`[string[]]` 参数不会通过 `powershell -File` 传进来，会被逗号拼成一个串。

## 6. 排错

| 现象 | 真正的原因 | 处理 |
|---|---|---|
| `cmake -S: exit status 1` | 老版本才有；现在错误会带 cmake 输出尾部 | 若仍出现，设 `SLIVER_CPP_VERBOSE=1` 看完整输出 |
| `Failed to run MSBuild command to get the value of VCTargetsPath` | `TEMP` 指向子进程不可写的位置，**或** MSBuild 复用了带旧 TEMP 的常驻节点 | 把 TEMP 指向可写目录；`MSBUILDDISABLENODEREUSE=1` |
| `MSB3191` / `MSB6003` | 构建树位于用户目录，子进程无写权限 | 构建根会被自动探测降级；确认日志里的 `build root:` 行 |
| `zig: error: unable to create compilation: AccessDenied` | zig 缓存在 `%LOCALAPPDATA%`，被同样的限制挡住 | 工具链已自动把缓存指到构建树 |
| `zig: error: unable to make temporary file: Permission denied` | 链接阶段要用系统临时目录 | 工具链已在包装器内强制 TEMP 到构建树 |
| `'zig' is not recognized` | 包装器通过环境变量找 zig，而环境不跨进程 | 工具链在构建目录生成包装器并写死绝对路径 |
| `ar: error: expected [relpos] for a/b/i modifier` | CMake 归档收尾调用 `ar <lib>`，zig ar 不接受无命令字 | 已置空 `CMAKE_C_ARCHIVE_FINISH` |
| `clang-cl: error: no such file or directory: '/pathmap:...'` | clang-cl 也置 `MSVC=1`，吃到了只有真 MSVC 认的参数 | 已按 `CMAKE_C_COMPILER_ID` 分流 |
| 中文路径 / OneDrive 下 `version.rc.in does not exist` | 路径非 ASCII | 源码、构建、安装目录都用 ASCII |
| 构建报磁盘不足 | 失败现场被保留 | 清理 `builds/` 下旧树；`SLIVER_CPP_KEEP_BUILD` 默认未开 |

**看日志的顺序**：错误信息里的 cmake 尾部 → `<build root>/<tree>/logs/configure.log` → `logs/build.log` → 服务端日志。

---

## 7. 维护者须知

### 7.1 新增一条通道要改哪里

| 位置 | 改什么 |
|---|---|
| `server/cppbuild/target.go` | `catalog()` 加一行：host/goos/goarch/toolchain/cmake 参数/扩展名 |
| `server/cppbuild/host.go` | `toolchainsFor()` 加探测；`ProbeHost()` 加报告行 |
| `implant-cpp/cmake/toolchains/` | 需要时新增工具链文件（带前置预检与可读错误） |
| `tests/scripts/verify-*.{ps1,sh,cmd}` | 加验证步骤 |

**两条测试会拦住漏改**：`TestCatalogCoversProbeTargets`（目录表与探测表必须互相覆盖）、
`TestCatalogToolchainsAreProbed`（目录里的工具链名必须是探测认识的）。

### 7.2 三条铁律（都来自真实事故）

1. **目标三元组不能用 `set(ENV{...})` 传**——只在 configure 进程内有效，`cmake --build` 是新进程，
   结果是 configure 正常、build 出来的是宿主格式；
2. **包装器要生成在构建目录里并把绝对路径写死**——靠环境变量找工具会报 "not recognized"；
3. **判定成功要看产物形态**，退出码 0 不代表产物对。

### 7.3 单测与门禁

- Go 单测按仓库约定走 `./go-tests.sh`；`server/cppbuild` 包单独跑需要 `-tags "go_sqlite,server"`；
- 测试二进制不能在受限 `%TEMP%` 下执行，`GOTMPDIR` 要指到可写目录；
- `TestCompileExecutable` 用 `../../implant-cpp` 解析源码树，**必须从 `server/cppbuild` 目录运行**。
