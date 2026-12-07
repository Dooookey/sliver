# 88 · v0.31.0 收口规划（V5）

> 输入：`85` 的 V1–V4 已交付，`v0.30.10`～`v0.30.12` 三个热修也已完成并验证。
> 本文把 `85` 的 V5 展开成可执行任务，并**并入本轮排障暴露的新欠账**（不并入就会变成"下个版本再说"的黑洞）。

---

## 1. 现在的位置

| 阶段 | 版本 | 状态 |
|---|---|---|
| V1 可解释的第一次（工具链说明 / `--dry-run` / 分组指引） | v0.30.7 | ✅ |
| V2 构建过程可见（阶段 / 日志落盘 / 失败三件套 / `--build-type`） | v0.30.8 | ✅ |
| V3 默认与脚本化（musl、386、arm64-MinGW、`SLIVER_CPP_DEFAULT_TOOLCHAIN`、`--json`） | v0.30.9 | ✅ |
| V4 溯源（`environment.json`、seed 从配置摘要推导、字节级复现测试） | v0.30.10 | ✅ |
| 热修：zig Debug SIGILL（UBSan trap + ref10 负数左移） | v0.30.11 | ✅ 现场验证 |
| 热修：Debug 不剥符号 / Debug 尺寸上限 / 控制台 ASCII | v0.30.12 | ✅ 现场验证 |
| **V5 回归与发布** | 目标 v0.31.0 | ⬜ 本阶段 |

实测确认的能力（操作者环境）：windows/amd64 与 linux/amd64 均能生成并上线；Debug 与 Release 都可运行；
musl 静态产物约 600 KiB，Debug 约 3.6 MiB。

---

## 2. 本阶段任务（V5）

### T1 · 完整矩阵进入 nightly（1.0 天）

**现状**：`verify-build-matrix.ps1 -Profile full` 存在，但只手工跑过；`nightly.ps1` 目前只做 gates + soak。

**做法**：
- `nightly.ps1` 增加一步 `verify-build-matrix.ps1 -Profile full`，失败不阻断 soak，但记入汇总行；
- 每通道输出 `{channel, bytes, sha256}` 写入 `build/nightly/<date>-matrix.json`；
- 与**上一份**比较：大小变化 >5% 或哈希变化即标 `CHANGED`（不是失败，是提醒——工具链升级也会变）。

**验收**：
- [ ] nightly 跑完生成 matrix.json，含 ≥8 条通道；
- [ ] 故意把某通道产物换掉 → 报告标 `CHANGED`；
- [ ] 首次运行无上一份时标 `BASELINE`，不报错。

### T2 · 文档漂移检查（0.5 天）

**现状**：`75-build-matrix.md` 的通道表靠人工维护，本轮已出现两次漂移（zig 体积、arm64 结论）。

**做法**：
- `server/cppbuild` 导出 `CatalogJSON()`（复用 `catalog()`，输出 host/goos/goarch/toolchain/note）；
- 新增 `cmd/catalog-dump`（sliver 仓库内，10 行）打印 JSON；
- `tests/scripts/check-doc-drift.py`：读 JSON + 解析 `75` 篇表格行，比对**通道名集合**；
- 接入 `check-all` 作为一步（秒级）。

**验收**：
- [ ] 从 `75` 删一行 → 检查失败并点名缺哪条；
- [ ] 目录表加一行而文档没加 → 同样失败；
- [ ] 措辞改动（不改通道名）不触发失败。

### T3 · 命令验收断言细化（1.0 天）

**现状**：`66` 篇「断言」列只有"有/无"，看不出**每条命令被几条检查覆盖**。

**做法**：
- `command_verification.py` 把 `MARKER` 映射改为"该 msg 对应的标记集合"，输出**断言条数**；
- 条数为 1 的列一张"弱覆盖清单"（这些命令一旦回归最先漏）；
- 不新增 harness 断言（那是下一阶段的事），先把可见度做出来。

**验收**：
- [ ] 63 条命令全部显示条数；
- [ ] 条数与原"有/无"列一致（有 → ≥1）；
- [ ] 弱覆盖清单可点击定位到 `inject-config-selftest.ps1` 的标记行。

### T4 · ASCII 守卫进 CI（0.3 天）— ✅ 已完成

**现状**：GBK 写坏源码已发生 **三次**（`—`、`·`，以及注释里的中文乱码）。每次都是现场才发现。

**做法**：
- `tests/scripts/check-ascii.py`：扫描**面向控制台的文件**（`server/cppbuild/*.go`、`client/command/cppgen/*.go`、
  `implant-cpp/src/**/*.c` 中 `LOG_*` 所在行），发现非 ASCII 即失败并打印行号；
- 允许清单：注释中的中文（可选），但**字符串字面量**一律禁止；
- 接入 `check-all`。

**验收**：
- [x] 人为插入 `—` → 检查失败（实测 exit=1，还原后 exit=0）；
- [x] 现有代码零告警：103 个文件全部通过；
- [x] 中文注释不触发——扫描器只检查**字符串字面量**，注释与文档不受影响。

实现：`tests/scripts/check-ascii.py`，状态机解析（不剥注释，因为 `"mtls://..."` 里就有 `//`），
只对双引号字面量判非 ASCII；例外需写进 `ascii-allowlist.txt` 并附理由。
已接入 `check-all`，成为第 25 步。

### T5 · 发布前回归 + v0.31.0（0.7 天）

**回归清单**（全部记录进发行说明）：

| 项 | 命令 |
|---|---|
| 门禁 | `check-all.ps1`（24 步） |
| cppbuild 单测 | `go test -tags "go_sqlite,server" ./server/cppbuild/`（50 例） |
| Linux 通道 | `verify-linux-channels.sh`（gcc/clang/musl/mingw-x64/mingw-x86/aarch64/xwin） |
| Windows 通道 | `verify-windows-channels.cmd`（msvc-ninja/clang-cl） |
| 可复现 | `verify-reproducible.ps1` + `verify-reproducible.sh` |
| 现场路径 | Debug 产物在 WSL 启动一次，确认无 SIGILL 且打印日志自证 |

**验收**：
- [ ] 六项全绿，结果写进 `89-release-0.31.0.md`；
- [ ] 双仓库 tag `v0.31.0`，`ls-remote` 核对一致；
- [ ] `85`/`87`/`88` 交叉引用无死链。

**合计 3.5 人日**（约 2 个会话轮次）。

---

## 3. 本阶段不做（明确留到 v0.32）

| 项 | 理由 |
|---|---|
| 交互式工具链选择（`85` 的 W2b） | 需改协议 + 客户端交互；`--toolchain`/`--tool-path` 已覆盖实操 |
| `msvc-wine` 通道 | 本机与 WSL 都没有 wine，无法验证 |
| 去掉 `--fresh` 做增量构建 | 增量会重新引入"改了默认值没生效"这类陈旧缓存问题，收益不抵风险 |
| 批量多目标构建 | 需求未出现 |
| 真正执行 arm64/aarch64 产物 | 本机无对应硬件；只做到形态校验 |

---

## 4. 从本轮排障提取的流程欠账（一并处理）

| # | 现象 | 处置 |
|---|---|---|
| P1 | 我用 PowerShell 内联命令写多行内容，反复被引号/编码破坏（em dash、`·`、提交信息） | 计划写入文件（`build/*.py`）后执行；T4 的 ASCII 守卫把这类问题变成 CI 失败 |
| P2 | `git add` 因包含子模块路径整条失败，导致一次提交丢失 | 提交前后都跑 `git status --short` 并核对；子模块路径单独提交 |
| P3 | `gofmt -w` 全包会改动 70 个无关文件的行尾 | 只对改动文件 gofmt；提交前还原 `git status` 里的行尾噪音 |
| P4 | 诊断脚本散落在 `build/`（不入库），下次排障要重写 | 把 `diag-sigill.sh`/`diag-timeout.sh` 收进 `tests/scripts/diag/` 并写用途注释 |
| P5 | 测试用 `t.TempDir()` 在受限主机上不可用，必须用仓库内 scratch | 已在 `repoScratchDir` 中统一；补一句注释到测试模板 |

---

## 4.5 新发现：门禁需要可写的状态根（P6）

跑 T4 的门禁时，`Go implant templates (generate)` 步骤失败：

```
canary_state_test.go:52: create canary: attempt to write a readonly database (8)
```

**不是代码回归**：sliver 把状态（含 sqlite）放在用户目录下，而本机（以及这类受限主机）**拒绝子进程写用户目录**，
sqlite 于是报只读。同一个包单独跑、把状态根指到工作区内，立刻通过：

```
$env:SLIVER_ROOT_DIR = "<repo>/build/sliver-root"
go test ./server/generate/ -run Canary     -> ok
```

已把这一步加进门禁的环境准备（与 `TEMP`、`MSBUILDDISABLENODEREUSE` 放在一起）。
这是同一类限制的**第六种表现**（前五种：MSBuild 临时目录、构建树、zig 缓存、zig 链接临时文件、状态数据库），
它们都值得写进新机器接入清单。

## 4.6 一次失败的尝试：启动自证日志（已回退）

为了让"日志有没有编进去"在启动时就能看到，我加了两版启动输出，**两版都让真实植入体 harness 失败**：

| 尝试 | 结果 |
|---|---|
| 在 `starting from injected config` 之后加一条 `LOG_DEBUG` | 会话在 TLS 握手后立刻断开，peer 只 ACCEPT 1 次，后续 P0/P2 标记全缺 |
| 把信息并入原行：`... [debug build: logging enabled]` | 同样断开 |

**二分确认**：移除这段后 harness `exit 0` 通过；加回任一版本即失败。结论：**harness 会解析那一行**，
它的格式是一份没写进任何文档的契约。

处置：**回退**（`revert(implant): drop the startup debug-log self-report`）。
用户实际需求（`--build-type=debug` 有调试输出）已由服务端改动满足；自证只是锦上添花。

新增待办（不计入 v0.31.0）：**查清 harness 到底期望这行是什么**，再把自证做进合适的位置
（例如 stderr，或改由 `--doctor` 回报）。

**教训**：一行"无害的日志"可以改变运行时行为——因为它可能是测试的解析目标。
改动植入体的任何启动输出前，先确认没有人解析它。

## 4.7 T5 的门禁阻塞（已解决，门禁 25 步全绿）

### B1 · `Go implant templates (generate)` 曾经进程级退出

真因不是代码缺陷，而是**测试需要一个被"开垦过"的状态根**。三种失败形态依次暴露：

| 现象 | 原因 |
|---|---|
| 无 `--- FAIL:`、进程直接 `FAIL` | `certs.go` 签发证书时找不到 CA → `certsLog.Fatalf`（进程退出），日志只写在 `<root>/logs/sliver.log` |
| `invalid compiler target: windows/amd64` | 根目录里没有 Go 工具链资产（`<root>/go`） |
| `failed to initialize build cache ... Access is denied` | 把整个 `go/` 链到只读的用户目录，`go/cache` 无法创建 |

解决办法（已固化进门禁的 generate 步骤前）：

1. `SLIVER_ROOT_DIR` 指向工作区（可写）；
2. 用 `TestProvisionGateRoot` 调 `certs.SetupCAs()` 生成 CA，并**验证** `mtls-implant` CA 可读；
3. `go/` 建成真目录，`bin/lib/pkg/src` 各建 **junction** 指向 `~/.sliver/go`，`cache` 保留为本地可写目录；
4. 每次运行前清掉上次失败留下的 `<root>/slivers`（失败用例不清理，会撞 "target exists"）。

**结果**：`Check-All` **25 步全绿**（含新增的 ASCII 守卫、build-channel matrix、generate）。

### B2 · 门禁重放缓存失败（已修）

该步骤缺 `-count=1`，Go 会把旧失败原样重放。已补。

## 5. 风险

| 风险 | 对策 |
|---|---|
| nightly 变慢（全矩阵约 15–20 分钟） | 只在 nightly 跑；门禁保持 25 分钟 |
| 文档漂移检查误报（表格格式细微变化） | 只比通道名集合，不比措辞；解析失败要报"无法解析"而不是"无差异" |
| ASCII 守卫误伤中文注释 | 只检查字符串字面量；注释单独规则 |
| 发布回归占用整块时间 | 六项回归并行：cppbuild 单测 + 通道脚本可同时跑 |

---

## 6. 完成定义（v0.31.0）

1. `check-all` 全绿，且**新增步骤**（文档漂移 + ASCII 守卫）在其中；
2. nightly 能产出通道报告并与前一日比较；
3. `66` 篇显示断言条数与弱覆盖清单；
4. 六项回归全部通过并记录；
5. 双仓库 `v0.31.0` tag 推送并核对；
6. `89-release-0.31.0.md` 写清：能力矩阵、实测证据、已知限制、升级注意。

---

## 7. T1 完成情况（矩阵报告）

`verify-build-matrix.ps1` 现在会记录每个通道的**大小与 SHA-256**，并在每次运行后与**最新一份**报告比对：

| 结论 | 含义 |
|---|---|
| `BASELINE` | 没有可比的上一次（首次运行，或上一份损坏） |
| `SAME` | 同一通道、同一字节 |
| `CHANGED` | 同一通道、字节不同——**只报告，不判失败**（工具链升级本来就会改变字节） |
| `NEW` | 上一份里没有这个通道 |

报告写入 `build/nightly/<时间戳>-matrix.json`，形状：

```json
{ "version": 1, "profile": "full", "generated_at": "...",
  "results": [ { "channel": "lin->mingw-x64", "state": "PASS", "bytes": "1772544",
                 "sha256": "f573dde0..." } ],
  "comparison": [ { "channel": "lin->mingw-x64", "verdict": "SAME",
                    "sha256": "...", "previous_sha256": "..." } ] }
```

`nightly.ps1` 在门禁之后、soak 之前跑 `-Profile full`，把结论折进日志行：

```
2026-12-07T22:30:00  PASS  gates=ok  matrix=[2 passed, 0 skipped, 0 changed, 0 failed]  soak=...  port=15050
```

`-SkipMatrix` 可跳过（约 15–20 分钟；没有 WSL 的主机也应该跳过）。

**验证**：首次运行 `BASELINE` → 第二次 `SAME` → 人为篡改上一份报告里的哈希 →
`CHANGED  12345 -> 886184 bytes`，且退出码仍为 0。

**同时补的一处**：WSL 侧脚本原本只输出大小与 `file(1)` 一行，没有路径与摘要，导致 Windows 侧无从比对；
现在每个通道都会打印 `path:` 与 `sha256:`。

### T1 实测结果与一个真实发现

完整矩阵（`-Profile full`）跑出 **8 条通道，逐条上报大小与摘要**：

| 通道 | 字节 | 形态 |
|---|---|---|
| win->linux (zig) | 886,184 | ELF x86-64 |
| lin->gcc-x64 | 1,899,656 | ELF x86-64 |
| lin->clang-x64 | 1,912,064 | ELF x86-64 |
| lin->musl-x64 | 853,440 | ELF x86-64（静态，无 glibc） |
| lin->mingw-x64 | 1,772,544 | PE32+ |
| lin->mingw-x86 | 1,747,456 | PE32（32 位） |
| lin->aarch64 | 1,712,104 | ELF ARM aarch64 |
| lin->xwin-x64 | 927,744 | PE32+（MSVC ABI） |

连续两次运行：**7 条 SAME，1 条 CHANGED**。

**发现：`xwin-x64` 不可复现。** 同一配置两次构建大小相同（927,744）但字节不同：

```
run 1: 6c01d5b6765b4aca...
run 2: 09da327a0a15a00b...
first diffs: offset 0x80: 211 vs 210
```

此前只验证过 5 条通道的字节级复现（msvc / zig / gcc / mingw / aarch64），**恰好没包含 clang-cl + xwin**。
这是 nightly 的第一份真实产出：不是"又一次通过"，而是"发现一条通道一直在悄悄变化"。

**定位过程（含一次错误结论，值得记录）**：

| 观测 | 结论 |
|---|---|
| 两次产物只有 **20 字节**不同：`0x80-0x83`（COFF `TimeDateStamp`）与 `0xD6F04-0xD6F43`（CodeView `RSDS` 的 PDB GUID） | 典型的"PE 非确定性"两件套 |
| 我先假设 `SliverOptions.cmake` 的 `if(MSVC)` 分支对 clang-cl 不生效，于是改成 `if(MSVC OR FRONTEND_VARIANT)` | **错的**。复查 `bin/implant.exe` 自己的 `LINK_FLAGS`，`/Brepro /DEBUG:NONE /OPT:REF` 本来就在里面；我先前 grep 到的是**另一个目标**的规则行。该改动已还原，没有留下任何东西 |
| 直接对比 Release 两次构建 | `d38808e948b8…` 两次相同 → **Release 可复现** |

**真因**：`verify-linux-channels.sh` 从来没有传 `CMAKE_BUILD_TYPE`，CMake 默认进 **Debug**。Debug 产物带 PDB，
其 `RSDS` GUID 每次链接都变（连同未抑制的时间戳），所以 nightly 把这条通道报成 `CHANGED`。
不是链接器参数的问题，是**比较了不该比较的产物**。

**修复**：通道验证默认构建 **Release**（`SLIVER_CHANNEL_BUILD_TYPE` 可覆盖为 Debug），理由写进脚本注释：
Release 是交付物，也是唯一能在两次运行间比较字节的配置。

**验证**：修复后连续两次完整矩阵 **8 条通道全部 `SAME`**，含 `xwin-x64`（678,912 字节，`/Brepro` + `/DEBUG:NONE`）。

**Debug 产物说明**：不可字节比较属正常——它内含 PDB 签名。要比较 Debug 就必须放弃 PDB，那就不是 Debug 了。
