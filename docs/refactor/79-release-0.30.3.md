# 79 · 发行说明 v0.30.3（实测反馈修复）

> 来自真实服务端操作的三条反馈：`--doctor` 看不到已安装的 zig、`generate-cpp` 构建失败、报错是乱码。

---

## 1. `--doctor` 看不到 zig

**现象**：zig 装在 `D:\dev\CMake\zig`，`--doctor` 仍显示 `WARN not found`。

**原因**：探测只看 `SVLIVER_ZIG_BIN` 与 `PATH`。服务端进程继承的是**启动它的那个环境**，
而操作者验证工具时用的是另一个 shell——两边不是一回事。

**修复**：

- 新增 **`SLIVER_TOOL_PATHS`**（分号分隔的目录列表），探测在 `PATH` 之后会查这里；
- 同时认 `SLIVER_ZIG_BIN` / `SLIVER_LLVM_BIN` / `SLIVER_CLANG_CL_BIN` / `SLIVER_MINGW_BIN`；
- 再加上常见安装位置（`%ProgramFiles%\zig`、`%ProgramFiles%\LLVM\bin`、`msys64\...`、`/usr/local/bin`、`/opt/zig` 等）；
- **不硬编码任何一台机器的布局**：搜索结果仍要通过工具自身的 `--version` 校验。

**验证**：`SLIVER_TOOL_PATHS=D:\dev\CMake\zig` 后

```
linux/amd64        yes       zig          0.13.0 (D:\dev\CMake\zig\zig.exe)
linux/arm64        yes       zig          0.13.0 (D:\dev\CMake\zig\zig.exe)
```

`--doctor` 的修复建议也改了措辞，明确指出这个变量，而不是只说"去装"。

---

## 2. `generate-cpp` 构建失败

### 2.1 真实修掉的缺陷：debug 构建必然失败

`--debug` 只设置 `IMPLANT_DEBUG_LOG=1`，**并没有关掉 `IMPLANT_STRIP`**，于是 `/pathmap`
被应用到仍要产出 PDB 的构建上，编译器报：

```
error C1090: PDB API 调用失败，错误代码"3": src\build\...\mbedtls_vendor.pdb
```

注意 PDB 路径以 `src\` 开头——那正是 `/pathmap` 的替换目标，等于把源码根改写进了 PDB 路径。

`SliverOptions.cmake` 的注释早就写着"只在丢弃符号时用"，但**用 `if()` 判断不了**：
Visual Studio 是多配置生成器，configure 阶段 `CMAKE_BUILD_TYPE` 为空，分不清 Debug 与 Release。
改用**生成器表达式**，让配置自己决定：

```cmake
add_compile_options(
  "$<$<NOT:$<CONFIG:Debug>>:/experimental:deterministic>"
  "$<$<NOT:$<CONFIG:Debug>>:/pathmap:${CMAKE_SOURCE_DIR}=/src>"
  "$<$<NOT:$<CONFIG:Debug>>:/Brepro>")
```

验证：Debug 配置构建成功，产物 1,233,408 字节；Release 可复现性不变——两次构建的 SHA-256
与修复前**完全一致**（`9121B5DB…`），说明这组表达式没有动产物，只去掉了 debug 的错误路径改写。

### 2.2 报错乱码

**现象**：`rpc error` 里夹着 `閫傜敤浜?.NET Framework MSBuild 鐗堟湰 …`。

**原因**：中文 Windows 的 MSBuild/cl.exe 按 GBK 输出，而这条流会作为文本经 RPC 返回，
到客户端就按 UTF-8 解释成乱码。

**修复**：构建子进程强制英文诊断（`VSLANG=1033`、`DOTNET_CLI_UI_LANGUAGE=en`、`LANG/LC_ALL=C`）。
只影响诊断语言，不影响构建行为。

### 2.3 失败信息补上现场位置

configure 失败时，错误尾部追加：

```
build tree kept for inspection: <build root>/<tree>
```

失败时构建树本来就保留（W3 的策略），但之前没人告诉操作者去哪儿看。

---

## 3. 仍未定位的一项

反馈里的 `.NET` 崩溃（`Exit code: -532462766`，即 `0xE0434352` CLR 异常）属于 **MSBuild 自身崩溃**，
与上面的 C1090 是两回事。本版做的是让它**可诊断**（英文输出 + 构建树路径），
但没有在反馈者的环境里复现，因此不宣称已修复。

排查顺序建议：

1. 先不带 `--debug` 试一次，确认是否与 debug 相关；
2. `--doctor` 确认 `cmake` / `ninja` / `msvc` 三项 PASS；
3. 失败后读错误里的 `build tree kept for inspection:` 路径下的 `logs/`；
4. 该路径可配：`SLIVER_CPP_BUILD_ROOT=<writable dir>`（避免程序目录只读或被杀软占用）。

---

## 4. 验证

| 项 | 结果 |
|---|---|
| Debug 配置构建 | 通过（1,233,408 字节） |
| Release 可复现性 | 两次构建 SHA-256 一致，且与 v0.30.2 相同（`9121B5DB…`） |
| `SLIVER_TOOL_PATHS` 下 zig 探测 | `linux/amd64` 与 `linux/arm64` 均为 `yes` |
| `go build -tags "go_sqlite,server" ./server/cppbuild/` | 通过 |
