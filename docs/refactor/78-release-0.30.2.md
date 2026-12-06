# 78 · 发行说明 v0.30.2（可复现构建）

> 在 v0.30.1 之上追加。本版只影响产物的确定性，不改变任何功能与命令。

---

## 1. 结论

**五条通道实测"同输入 → 同字节"：**

| 通道 | 产物大小 | 两次构建 SHA-256 | 结果 |
|---|---|---|---|
| Windows 主机 → windows/x64（MSVC，VS 生成器） | 728,064 | `9121B5DB21FE183CD9F61EF5C9F4D7BC…` | ✅ 一致 |
| Windows 主机 → linux/x64（zig） | 2,510,744 | `1E416466F8D254E32ACA376E811F57B6…` | ✅ 一致 |
| Linux 主机 → linux/x64（gcc） | 1,899,656 | `f448acd595aff46f…` | ✅ 一致 |
| Linux 主机 → windows/x64（MinGW） | 1,772,544 | `f573dde048b9dcaf…` | ✅ 一致 |
| Linux 主机 → linux/arm64（aarch64） | 1,712,104 | `83cc834661e4c0de…` | ✅ 一致 |

---

## 2. 做了什么

可复现性不是某一个开关，而是**编译、归档、链接、资源编译**四方都不能写入时间戳或绝对路径。
按编译器分派：

| 编译器/通道 | 措施 | 原因 |
|---|---|---|
| MSVC（含 clang-cl） | `/Brepro`（编译 + 链接） | 把 PE 头的时间戳换成输入哈希；两者都接受这个拼写 |
| MinGW（PE） | `-Wl,--no-insert-timestamp` | MinGW 默认往 PE 头写构建时间 |
| gcc / clang / MinGW | `-ffile-prefix-map=<源码根>=/src` | `__FILE__` 与断言字符串会把绝对路径带进产物 |
| MSVC（真 MSVC，strip 时） | `/experimental:deterministic` `/pathmap` | 既有行为，仅真 MSVC 接受；clang-cl 用 `-ffile-prefix-map` |

`/Brepro` **无条件开启**：它不改变语义，输入相同就字节相同，输入不同本来就会不同。

---

## 3. 过程中修掉的一个错误

MinGW 通道第一次比对**失败**：两次构建大小相同（1,772,544）但字节不同，
首个差异在偏移 **137（0x89）**——正好落在 PE 的 `TimeDateStamp` 字段内。

原因是守卫写错了：

```cmake
if(SLIVER_TGT_OS STREQUAL "windows")   # 此处 SLIVER_TGT_OS 还是空的
  add_link_options("-Wl,--no-insert-timestamp")
endif()
```

`SliverOptions.cmake` 在 `SliverTargetDetect.cmake` **之前**被 include，此时 `SLIVER_TGT_OS` 尚未赋值，
条件恒为假。改用 `WIN32`（来自 `CMAKE_SYSTEM_NAME`，工具链文件已设置，交叉构建同样有效）后通过。

这个错误很典型：**开关写了但没生效**，只有字节级比对能发现——只看"构建成功"永远不会暴露。

---

## 4. 怎么自己验

```powershell
# Windows 主机（默认 MSVC + VS 生成器）
pwsh -File tests/scripts/verify-reproducible.ps1

# Windows 主机 → Linux（zig）
pwsh -File tests/scripts/verify-reproducible.ps1 `
     -Toolchain cmake\toolchains\windows-zig-linux.cmake `
     -Extra "-DSLIVER_TARGET_ARCH=amd64;-DSLIVER_ZIG_BIN=D:/dev/CMake/zig"
```

```bash
# Linux 主机：gcc / MinGW / aarch64 三条一起验
bash tests/scripts/verify-reproducible.sh
```

脚本行为：两个独立目录各构建一次，比较 SHA-256；不一致时打印**首个差异偏移**与两侧大小，
并给出 `cmp` 位置——偏移落在头部通常意味着时间戳，落在中段通常意味着嵌入路径或 build-id。

---

## 5. 已知边界

| 项 | 说明 |
|---|---|
| 结论只覆盖实测的 5 条通道 | clang-cl + xwin、musl、windows/386、windows/arm64 未做字节比对 |
| 不同目录的源码树未验证 | `-ffile-prefix-map` 已把源码根映射为 `/src`，但未在两个不同检出路径下实测 |
| 构建时间未注入产物 | 产物的 VERSIONINFO 只有版本号（`SLIVER_META_FILEVER`），不含构建时间 |
| 未进门禁 | 每次比对要构建两遍（约 2 分钟/通道），放在手工或 nightly，不进门禁 |

---

## 6. 与前面版本的关系

- v0.30.0：通道扩展、环境检查、构建根与清理；
- v0.30.1：`--doctor` / `--list-targets` / `--toolchain`；
- **v0.30.2（本版）**：可复现性开关与验证脚本，修掉 MinGW 时间戳未生效的问题。
