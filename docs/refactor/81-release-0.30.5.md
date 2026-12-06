# 81 · 发行说明 v0.30.5（工具根目录与首个可用流程）

> 反馈原话：「正常流程来讲第一次使用 generate-cpp 命令需要检查编译环境，如果没有则需要设置，
> 这里设置时应该是可以直接设置编译目录，然后在该目录下查找相关工具的，为什么这里会出现 zig 找不到呢」
>
> 这个期望是对的，v0.30.4 没做到：它只查**配置目录本身**，而操作者给的是**工具的父目录**。

---

## 1. 为什么之前找不到

操作者的心智模型：`D:\dev\CMake` 是我的编译环境目录，里面有 `zig`、`llvm`、`mingw`、`ninja`。

v0.30.4 的行为：把那串目录当成**叶子目录**，只在目录里直接找 `zig.exe`。
于是 `SLIVER_TOOL_PATHS=D:\dev\CMake` 必然失败——`zig.exe` 在 `D:\dev\CMake\zig\zig.exe`，
差一层就看不见。这就是"我明明配了"和"服务端说没有"同时成立的原因。

---

## 2. 本版改了什么

### 2.1 配置的是根，搜索是递归的

找到工具的顺序：

```
PATH  →  配置的根（直接查找）  →  配置的根（子目录，最多 3 层）
```

递归有边界与跳过表（`.git`、`node_modules`、`AppData`、`ProgramData`、`tmp` 等），
所以把根指到 `C:\` 也不会变成全盘扫描。

**验证**（根 = `D:\dev\CMake`，zig 在其子目录）：

```
linux/amd64        yes       zig          0.13.0 (D:\dev\CMake\zig\zig.exe)
linux/arm64        yes       zig          0.13.0 (D:\dev\CMake\zig\zig.exe)
```

### 2.2 一条命令设置，立刻看到结果

```text
sliver > generate-cpp --tool-path D:\dev\CMake
tool path added: D:\dev\CMake
stored in: C:\Users\dell\.sliver\cpp-tool-paths.txt

<随后直接打印完整环境报告>
```

设计要点：

- **持久化**，不是进程内生效——重启服务端仍然有效；
- **落盘位置有回退链**：`~/.sliver/cpp-tool-paths.txt` → `<exe 同目录>/sliver-cpp-tools.txt` →
  `<cwd>/sliver-cpp-tools.txt`。本机（以及这类受限主机）用户目录可能拒绝写入，
  三道都试过仍失败才报错，并在错误里写明每条尝试的原因；
- **去重**：同一个目录重复设置不会写重复行；已存在时直接回报。

### 2.3 为什么还要环境变量

`SLIVER_TOOL_PATHS` 保留，用于 CI 或临时验证；持久设置走 `--tool-path`。

---

## 3. 关于 GoLand 那一轮

操作者反馈：**单独编译出 `sliver-server.exe` 后，`generate-cpp` 生成并上线成功**。
那之前的三轮失败，根因是 GoLand 直接调试启动的服务端：

| 影响 | 原因 |
|---|---|
| 构建根落在 `AppData\Local\JetBrains\...` | `os.Executable()` 指向 IDE 的临时输出目录，孙进程写不了 → MSBuild 崩溃 |
| 工具找不到 | 运行配置有自己的环境变量，没有 `SLIVER_TOOL_PATHS` |

v0.30.4 已经让构建根自动回落到源码树，本版让工具根可以持久设置。GoLand 里要调试，建议：

1. Run Configuration → **Go tool arguments** 填 `-tags go_sqlite,server`；
2. **Working directory** 设为仓库根 `D:\GOPATH\src\C2\sliver`；
3. 首次在控制台执行 `generate-cpp --tool-path D:\dev\CMake`（只需一次，之后一直有效）。

---

## 4. 验证

| 项 | 结果 |
|---|---|
| 递归查找（根 = 父目录） | `zig 0.13.0 (D:\dev\CMake\zig\zig.exe)`，linux/amd64 与 linux/arm64 均 yes |
| `server/...` 编译 | 通过 |
| `go vet ./server/cppbuild/` | 通过 |
| `server/rpc` 报告测试 | 3 项通过 |
| proto | 新增 `SetToolPath = 6`，只重生成 `client.pb.go` |

---

## 5. 仍未覆盖

- GoLand 调试启动的完整回归（构建根回落 + 工具根持久）只在命令行验证过，未在 IDE 里实测；
- `--tool-path` 不支持删除某个根（只能编辑文件）；
- 递归深度固定 3 层，深层布局需要把根指得更具体。
