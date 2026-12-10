# 98 · 交接说明（构建流水线分支收口）

> 面向接过这块工作的人：从哪跑、怎么看、坏了先查什么、哪些事**还没做**。

---

## 1. 一分钟上手

```bash
# 服务端（Windows 或 Linux 均可）
cd /path/to/sliver
git submodule update --init --recursive
go build -tags "go_sqlite,server" -o sliver-server ./server

# 检查构建环境（缺什么会给出安装命令）
./sliver-server
sliver > generate-cpp --doctor
sliver > generate-cpp --list-targets

# 生成（mTLS 是唯一端到端验证过的传输）
sliver > generate-cpp --mtls <host>:8888 --os windows --arch amd64
sliver > generate-cpp --mtls <host>:8888 --os linux   --arch amd64
```

生成时控制台会说明四件事，**都是真的**，不是装饰：

```
[*]   build     : Release (runtime log ON)
[*]   toolchain : <工具> (<路径>) - auto | flag | env
[*]   source    : <implant-cpp 目录> @ <提交>
[*]   artifact  : <大小>, sha256 <前 16 位>, <耗时>ms
[*]   stages    : configure 3.1s | build 12.4s | collect 12ms
```

---

## 2. 源码树怎么放

服务端需要一份 `implant-cpp`。三种方式，**任选一种**，不要混用：

| 方式 | 做法 | 更新方式 |
|---|---|---|
| **子模块（推荐）** | 仓库内 `implant-cpp/`，从仓库根启动服务端 | `git pull` + `git submodule update` |
| 独立 clone | `git clone -b feat/build-pipeline <url> ~/sliver-implants/sliver-implant-cpp`，设 `SLIVER_CPP_SRC` | **两处都要拉**（sublime 更新不到它） |
| 每请求指定 | `generate-cpp --cpp-src /path/to/implant-cpp` | 同上 |

搜索顺序见 `90-release-0.31.1.md`；报错时会列出每一个尝试过的绝对路径。

**混用会产生"改了没生效"**——v0.31.5 起每次构建都打印 `source : 目录 @ 提交`，先看这一行。

---

## 3. 坏了先查什么

| 现象 | 先看 | 常见原因 |
|---|---|---|
| 构建失败 | 控制台 `first error in the log:` 那几行 | 编译器/工具版本；缺依赖 |
| `toolchain : ... (?)` 或构建说找不到工具 | `generate-cpp --doctor` | 工具不在 PATH，或 `--tool-path` 没设 |
| 失败信息里出现 `found but not usable on this host` | 那就是原因 | WSL/Linux 上混入了 Windows 的 `.exe` 工具 |
| `https://` 植入体连不上 | `jobs` 看监听器类型 | scheme 与监听器不匹配（明文 vs TLS） |
| `--lets-encrypt` 启动被拒 | 报错正文 | 需要公共域名；IP 永远不行 |
| 产物运行即崩 | 用 `--build-type=debug` 重建，带符号 | 见 `86`（SIGILL 案例） |
| 通道产物每次字节不同 | `build/nightly/*-matrix.json` 的 `comparison` | 比的是 Debug；或真有非确定性 |

---

## 4. 门禁与 nightly

```bash
# 门禁：28 步，约 25 分钟，提交前跑
pwsh -File implant-cpp/tests/scripts/check-all.ps1

# 完整矩阵：8 条通道，含字节比对，约 15-20 分钟
pwsh -File implant-cpp/tests/scripts/verify-build-matrix.ps1 -Profile full -ReportDir implant-cpp/build/nightly

# 只要一条通道
wsl -- bash implant-cpp/tests/scripts/verify-linux-channels.sh --only=mingw-x64

# 全功能构建（含 http/dns/wg，这些文件默认不编译）
wsl -- bash implant-cpp/tests/scripts/verify-all-transports.sh

# 源码静态检查（不需要编译器）
python3 implant-cpp/tests/scripts/check-forward-decls.py
python3 implant-cpp/tests/scripts/check-ascii.py
python3 implant-cpp/tests/scripts/check-doc-drift.py
```

**环境要求**（这台机器上是这样配的）：
- `SLIVER_TOOL_PATHS` 指向工具根目录，或 `--tool-path` 指定；
- 门禁自己会把 `TEMP`、`SLIVER_ROOT_DIR` 指到工作区内——用户目录在受限主机上不可写；
- generate 步骤会先补 CA 与 Go 工具链目录联接（`TestProvisionGateRoot`）。

---

## 5. 还没做的事（按价值排序）

| 项 | 为什么值得做 |
|---|---|
| **真实监听器 ↔ C 植入体的 HTTP(S) 端到端测试** | 唯一"代码在但没验证过"的传输；目前只对自建 stub 验证 |
| 客户端预检：URL scheme 与该端口监听器类型是否匹配 | 能省掉一整类"握手失败"的反复试错 |
| 打开完整 `-Werror` 并清掉既有警告 | 现在只开了两条；`-Wpedantic` 那批（函数指针转换、`format-truncation`、未用变量）仍会在更严的编译器上炸 |
| 交互式工具链选择 | 需改协议；`--toolchain` / `--tool-path` 已覆盖实操 |
| `msvc-wine` 通道 | 需要 wine 环境 |
| 去掉 `--fresh` 做增量构建 | 收益不抵陈旧缓存类问题的风险 |

---

## 6. 这套东西的设计约定

1. **凡"选了哪个"都要打印**：工具链、源码树、配置、日志路径；
2. **失败信息回答三个问题**：哪一步、哪个文件哪一行、下一步做什么；
3. **控制台只用 ASCII**：终端代码页不由我们决定（`check-ascii.py` 守着）；
4. **能"只报告"的绝不"判失败"**：字节变化是信号（`CHANGED`），不是错误；
5. **不假装验证过**：不可复现、不可执行、未端到端跑通的，都写进"已知限制"。

以上五条在 `97-field-issues-and-fixes.md` 里都有对应的踩坑记录。
