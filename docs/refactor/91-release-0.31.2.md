# 91 · 发行说明 v0.31.2（Linux 服务端误用 Windows 工具）

> 现场反馈（Linux 服务端生成 Windows 植入体）：
> ```
> -- Check for working C compiler: /usr/bin/x86_64-w64-mingw32-gcc - broken
>   Run Build Command(s): "/mnt/d/Microsoft Visual Studio/.../Ninja/ninja.exe" -v cmTC_4149b
>   ninja: fatal: CreateProcess: The system cannot find the path specified.
> ```

---

## 1. 根因

编译器找对了（`/usr/bin/x86_64-w64-mingw32-gcc`，Linux 上的 MinGW），**构建工具找错了**：
CMake 被指定用 `/mnt/d/Microsoft Visual Studio/.../ninja.exe` 当 `CMAKE_MAKE_PROGRAM`——那是 **Windows 的可执行文件**，
在 Linux 上无法启动，于是编译器的试探编译失败，CMake 报"C compiler is broken"。

工具探测只看"文件存在"，**没看它能不能在本机运行**。WSL 里 `/mnt/d` 下的 Windows 工具与 Linux 工具混在同一个目录树里，
这个错误几乎必然发生：`SLIVER_TOOL_PATHS` / `~/.sliver/cpp-tool-paths.txt` 里只要有 Windows 路径就会撞上。

---

## 2. 改了什么

### ① 探测阶段过滤掉不能在本机运行的工具

`hostRejectReason(path)`：非 Windows 宿主上，以下一律拒绝——

- 扩展名 `.exe / .bat / .cmd / .ps1 / .com / .msi / .dll`
- 没有扩展名但文件头是 `MZ`（Windows PE）

Windows 宿主不设限（`.exe` 本来就该用）。过滤同时作用于 PATH 查找与目录树查找。

### ② 失败信息说明"找到了但用不了"

```
cppbuild: configure stage failed after 2.562s
...
found but not usable on this host:
  /mnt/d/Microsoft Visual Studio/.../Ninja/ninja.exe - Windows binary (this host is linux)
install the native package for this host (for example: apt install ninja-build cmake)
```

没有这一行时，用户看到的是"ninja 不存在"，而实际是"你有一个 Windows 的 ninja"——两者的修法不同：
前者装包，后者要来装包**并且**别再指向 Windows 目录。为空时不打印该段落，避免训练人忽略它。

---

## 3. 你现在怎么解决

**立刻可用**（不用等新版）：

```bash
sudo apt install ninja-build cmake     # Linux 侧的原生工具
```

如果 `~/.sliver/cpp-tool-paths.txt` 或环境变量 `SLIVER_TOOL_PATHS` 里写着 Windows 路径（如 `D:\dev\CMake`），
在 Linux 服务端上删掉它们：

```bash
grep -v '^[A-Za-z]:' ~/.sliver/cpp-tool-paths.txt > /tmp/p && mv /tmp/p ~/.sliver/cpp-tool-paths.txt
unset SLIVER_TOOL_PATHS
```

然后重启服务端再生成。用 `generate-cpp --doctor` 可以先确认 `ninja`/`cmake`/`mingw` 三项都是 PASS。

---

## 4. 验证

| 测试 | 断言 | 结果 |
|---|---|---|
| `TestHostRejectReason` | 非 Windows 宿主拒绝 `.exe`/`.cmd`/无扩展名 PE，接受 ELF | 通过 |
| `TestFindInSkipsWindowsTools` | 目录树里的 `ninja.exe` 不会被返回，且被记录 | 通过（Windows 宿主上按设计跳过，Linux/CI 上执行） |
| `TestBuildFailureNamesSkippedTools` | 失败信息含工具路径、原因、安装建议 | 通过 |
| `TestBuildFailureWithoutRejectionsStaysQuiet` | 没有被跳过的工具时不打印空段落 | 通过 |

**说明**：`TestFindInSkipsWindowsTools` 在 Windows 开发机上会 skip——过滤逻辑只在非 Windows 宿主生效，
在本机跑它没有意义。它在 CI 的 Linux 任务里执行。这一点写在测试里，不假装跑过。

---

## 5. 遗留

- 探测目前只判"能不能运行"，不判"版本是否够"（如 cmake ≥ 3.25）。版本不足仍由 CMake 自己报错；
- 交叉编译 Windows 的合法路径是 **MinGW（Linux 原生）** 或 **clang-cl + xwin（Linux 原生 LLVM）**，
  不是调用 Windows 的工具链。
