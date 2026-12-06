# 80 · 发行说明 v0.30.4（按真实启动方式修）

> v0.30.3 的两处修复在真实服务端上**没有生效**，原因不是修复错了，而是我把探测做在了错误的层级。
> 本版按操作者真实的启动方式修正。

---

## 1. 真正的原因：服务端是从 IDE 启动的

报错里这一行是决定性证据：

```
build tree kept for inspection: C:\Users\dell\AppData\Local\JetBrains\GoLand2026.2\tmp\GoLand\builds\...
```

服务端由 **GoLand 启动**，于是：

| 现象 | 原因 |
|---|---|
| 构建根落在 `AppData\Local\JetBrains\...` | `os.Executable()` 指向 GoLand 的 tmp 目录，构建根按 `<exe目录>/builds` 推导 |
| MSBuild 崩溃 `-532462766`（栈顶 `FileUtilities.ClearCacheDirectory`） | 该目录**服务端能写、孙进程不能写**——正是本机反复出现的"用户目录拒绝子进程" |
| `--doctor` 看不到 zig | GoLand 的运行配置里没有 `SLIVER_TOOL_PATHS`，也没有把 `D:\dev\CMake\zig` 放进 PATH |

**v0.30.3 错在哪**：可写性探测用的是**服务端自己**写一个文件。可失败的从来不是服务端，而是它下面两层的
MSBuild / cl.exe / 链接器。服务端在用户目录里写得好好的，于是探测判定"可用"，构建随后崩在孙进程。

---

## 2. 本版改了什么

### 2.1 探测换成真正的子进程

用 `cmake -E touch <绝对路径>` 作为探测动作：

- 它就是**将要写这个目录的那个子进程**；
- 不经过 shell，路径引号与重定向无法把真实失败伪装成通过
  （`cmd /c echo x> "路径"` 这种写法实测在嵌套引号下会给出**假阴性**）；
- cmake 本来就是硬依赖，不需要额外工具。

### 2.2 候选链补上源码树

```
$SLIVER_CPP_BUILD_ROOT → <exe目录>/builds → <cwd>/builds → 系统临时目录 → <源码树>/build/cppbuild
```

IDE 启动时前两个都在用户目录里，必然被拒；源码树在真实盘上，是可靠的兜底，也正是本功能之前构建所在的位置。

### 2.3 工具路径可以写进文件

环境变量依赖启动方式，而 IDE 的运行配置往往没人愿意为每个工具改一次。所以新增三个**路径文件**位置，
一行一个目录，`#` 注释：

```
<exe目录>/sliver-cpp-tools.txt
<cwd>/sliver-cpp-tools.txt
~/.sliver/cpp-tool-paths.txt
```

优先级：`PATH` → `SLIVER_*` 变量 → 路径文件 → 常见安装位置。

---

## 3. 验证

| 项 | 结果 |
|---|---|
| 探测结论与本机现实一致 | 用户目录 `children=false`；源码树 `children=true` |
| 路径文件生效（无环境变量） | `linux/amd64 yes zig 0.13.0 (D:\dev\CMake\zig\zig.exe)` |
| `server/cppbuild` 全部测试 | 12 项通过（含 `TestChildWriteProbeAgreesWithReality`） |
| `go vet` | 通过 |

新增测试 `TestChildWriteProbeAgreesWithReality` 会同时报出两个位置的探测结果，并在探测说"可写"时
真的派一个子进程去写——**探测与现实施不能脱节**，这一条正是本版两次返工的教训。

---

## 4. 操作者要做的两件事

1. **构建根**：不需要配置。从 GoLand 启动时若 `<exe>/builds` 不可用，会自动落到源码树；
   若想固定，设置 `SLIVER_CPP_BUILD_ROOT=D:\sliver-builds`。
2. **zig**：在下列任一位置放一行 `D:\dev\CMake\zig`：

   ```
   <服务器 exe 同目录>\sliver-cpp-tools.txt
   C:\Users\<你>\.sliver\cpp-tool-paths.txt
   ```

   或直接在 GoLand 运行配置的环境变量里设 `SLIVER_TOOL_PATHS=D:\dev\CMake\zig`。

配置正确后 `generate-cpp --doctor` 应显示：

```
zig                    PASS  0.13.0 (D:\dev\CMake\zig\zig.exe)
linux/amd64            yes   zig   0.13.0 (...)
```

---

## 5. 教训（写进文档避免第四次）

**探测必须探测真正会失败的主体。** 前两版都在测"服务端能不能写"，而失败的永远是孙进程；
同理，工具探测不能只测"我看得见吗"，还要让真正调用它的那一层看得见——这就是路径文件存在的理由。
