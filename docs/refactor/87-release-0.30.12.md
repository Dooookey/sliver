# 87 · 发行说明 v0.30.12（Debug 日志与阶段串乱码）

> 反馈：`--build-type=debug` 生成并成功上线，但**没有调试输出**；`stages` 行里的分隔符是乱码 `路`。

---

## 1. 为什么之前没有调试输出

两层原因，都出在我这边：

| 层 | 问题 |
|---|---|
| 服务端 | `IMPLANT_DEBUG_LOG` 只跟 `--debug` 走，`--build-type=debug` 只切 CMake 配置。所以你看到 `build : Debug (runtime log OFF)` —— **构建是 Debug，日志没开** |
| 观感 | 即使日志开了，第一条 `[debug]` 也要等到传输层或 RPC 才出现；连接失败的植入体看起来与"没编日志"完全一样 |

**修复**：

1. `--build-type=debug` 现在**同时**开启运行时日志（服务端 `IMPLANT_DEBUG_LOG = config.Debug || BuildType=="Debug"`），
   控制台同步显示 `Debug (runtime log ON)`；
2. 启动时无条件报告日志状态，不再需要猜：

```
[info ] starting from injected config: 172.30.224.1:8888 (mtls://172.30.224.1:8888)
[debug] debug logging enabled at build time (SLIVER_DEBUG_LOG=1)
```

关闭时则是 `[info] debug logging disabled at build time; rebuild with --build-type=debug or --debug`。

**验证**：重新构建 Debug 产物后可直接看到上面两行；产物里也能找到调试字符串（`rpc: type`、`handler table row`）。

---

## 2. `路` 的根因：又是源码里的坏字节

`stages : configure 1m2.522s 路 build 18.896s` 里的 `路` 不是终端显示问题——**源码里就是这串字节**：

```go
return strings.Join(parts, " 路 ")   // 原本应是 " · "
```

写入时经过 GBK 代码页，`·` 被转成了 `路`。已改为纯 ASCII：`configure 1m34.789s | build 34.24s | collect 21ms`。

同时清理了两处注释里的同类坏字节（不影响运行，但会让文件看起来是坏的），
并确认 `server/cppbuild/*.go`、`client/command/cppgen/*.go` 已无任何非 ASCII 字节。

**教训（第三次了）**：所有面向控制台的字符串只能用 ASCII。这类终端常见代码页 936，
非 ASCII 字符没有任何收益，却会以"客户端打印错"的形式被误判成显示问题。

---

## 3. 现在的 Debug 构建行为

| 命令 | 构建配置 | 运行时日志 | 产物 |
|---|---|---|---|
| `generate-cpp ...` | Release | OFF | 约 600 KB（musl 静态） |
| `generate-cpp --debug ...` | Release | **ON** | 同上（日志不增大产物） |
| `generate-cpp --build-type=debug ...` | Debug | **ON** | 约 3.6 MB，带调试信息 |

三者都产出可运行植入体；Debug 版体积大是因为 `-g` 加上不剥符号。

---

## 4. 遗留

- `[debug]` 行仍只在具体路径（传输、RPC、调度）触发；启动那行只是证明"日志已编入"，不代表每个动作都有日志；
- Debug 产物约 3.6 MB、Release 约 600 KB，交付请用默认 Release。
---

> 下一步（V5 收口）见 `88-plan-v0.31.0-release.md`。
