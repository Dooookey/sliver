# 77 · 发行说明 v0.30.1（环境查询入口）

> 在 v0.30.0 之上追加，不改动已有行为。

---

## 1. 这个版本加什么

v0.30.0 的环境检查只在**拒绝**的时候出现——能不能编要先试着编一次才知道。
本版把它变成**可以先问**：

```text
sliver > generate-cpp --list-targets
sliver > generate-cpp --doctor
```

两者都**不编译、不写产物、不落库**：服务端在构建流程开始之前就返回文本。

### 实机输出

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

`--doctor` 额外给出**组件段**（cmake/ninja/MSVC/clang-cl/zig/mingw/aarch64/musl/xwin/wine 的
PASS/WARN/FAIL 与修复命令）。

---

## 2. 顺带补上的半交互：`--toolchain`

```text
sliver > generate-cpp --os linux --arch amd64 --toolchain=zig ...
```

- 名字不在该目标的可用列表里时**直接拒绝并列出候选**；
- **不静默回退**——否则操作者会以为用了 A，实际用了 B。

这就是 `74` 篇评估里的 B 方案（"半交互"）：先用 `--list-targets` 看选项，再带名字重跑，
不需要在控制台里弹交互菜单，也不需要为此改协议。

---

## 3. 协议改动

`clientpb.GenerateReq` 增加三个**附加**字段：

| 字段 | 编号 | 用途 |
|---|---|---|
| `Doctor` | 3 | 返回环境报告 |
| `ListTargets` | 4 | 返回目标表 |
| `Toolchain` | 5 | 强制指定工具链 |

**没有新增消息类型**：报告作为文本放在 `Generate.File` 里返回，客户端本来就会打印文件字节。
旧客户端不带这些字段时行为不变（全部为 false/空）。

生成物用 `protoc` 重新生成，`git status` 确认**只有 `client.pb.go` 变化**，其余 stub 无噪音。

---

## 4. 验证

| 项 | 结果 |
|---|---|
| `server/...` 编译（`go_sqlite,server`） | 通过 |
| `client/...` 编译（`go_sqlite,client`） | 通过 |
| `TestBuildHostReportDoctor` | 通过（含 `host:`/`component`/`cmake` 断言） |
| `TestBuildHostReportTargets` | 通过（含目标行断言，并把渲染结果写进日志） |
| `TestBuildHostReportPrefersTargets` | 通过（两个 flag 同开时取窄的那个，结果确定） |

**注意**：`go test ./server/rpc` 会撞上两处**既有**的 `vet` 报错
（`rpc-events.go:53`、`rpc-generate.go:783` 的非恒量格式串），与本次改动无关，测试用 `-vet=off` 运行；
那两处没有顺手改，避免把无关改动混进本版。

---

## 5. 与 v0.30.0 的关系

- 纯增量：不改变任何已有命令的行为与产物；
- `76-release-0.30.0.md` 的"已知限制"里 `--doctor` 一行由本版补齐，其余限制仍然成立
  （`msvc-wine` 未验证、无字节级可复现、交叉产物不在构建机执行）。
