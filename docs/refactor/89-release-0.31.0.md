# 89 · v0.31.0 发行说明（构建流水线收口）

> 分支 `feat/build-pipeline`。起点 `3ada6201`；本版本把 `85` 的五阶段全部交付，并吸收了这一周现场反馈的
> 两轮热修。

---

## 1. 能力总览

| 阶段 | 版本 | 交付 |
|---|---|---|
| V1 可解释的第一次 | v0.30.7 | 工具链说明、`--dry-run`、分组的缺失指引、`--doctor`/`--list-targets` |
| V2 构建过程可见 | v0.30.8 | 阶段计时、日志落盘、失败三件套、`--build-type` |
| V3 默认与脚本化 | v0.30.9 | musl 默认、windows/386、arm64-MinGW、`SLIVER_CPP_DEFAULT_TOOLCHAIN`、`--json` |
| V4 溯源 | v0.30.10 | `environment.json`、seed 由配置摘要推导、字节级复现测试 |
| 热修 | v0.30.11 | zig Debug SIGILL（UBSan trap 模式 + ref10 负数左移） |
| 热修 | v0.30.12 | Debug 不剥符号、Debug 尺寸上限、控制台 ASCII |
| **T4** | 本版 | 控制台 ASCII 守卫进 CI |
| **T2** | 本版 | 文档漂移检查（通道表 vs 目录表） |
| **T3** | 本版 | 命令验收的断言条数与弱覆盖清单 |
| **T1** | 本版 | 完整通道矩阵进 nightly，逐通道记录大小与 SHA-256 |

---

## 2. 本版新增的三道自动检查

| 检查 | 作用 | 触发方式 |
|---|---|---|
| ASCII 守卫 | 控制台字符串出现非 ASCII 即失败（一周内三次 `${em dash}`/中点被 GBK 写坏） | 门禁第 25 步 |
| 文档漂移 | `75` 篇的通道集合与 `server/cppbuild/target.go` 的目录表必须一致 | 门禁第 26 步 |
| 矩阵报告 | 每通道 `{bytes, sha256}` 与上一份比对，`CHANGED` 只报告不判失败 | `nightly.ps1` |

三者都验证过**会失败**（故意插入违规内容 → 非零退出并点名），不是"永远绿"的摆设。

---

## 3. 六项回归结果（本版发布前实测）

| # | 项 | 命令 | 结果 |
|---|---|---|---|
| 1 | 门禁 | `check-all.ps1` | **27 步 ok，0 失败，CHECK-ALL PASSED** |
| 2 | cppbuild 单测 | `go test -tags "go_sqlite,server" ./server/cppbuild/` | **ok（450s）** |
| 3 | Linux/跨平台通道 | `verify-build-matrix.ps1 -Profile full` | **8 条通道全部 `SAME`** |
| 4 | Windows 通道 | `verify-windows-channels.cmd` | **msvc-ninja 1,189,888 / clang-cl 943,104** |
| 5 | 字节复现 | `verify-reproducible.ps1` + `.sh` | **`REPRODUCIBLE`（msvc/zig；gcc/mingw/aarch64）** |
| 6 | Debug 现场 | 构建 Debug linux 产物并在 WSL 运行 | **无 SIGILL，正常进入重连循环** |

### 矩阵实测数值（Release）

| 通道 | 字节 | 形态 |
|---|---|---|
| win->linux (zig) | 886,184 | ELF x86-64 |
| lin->gcc-x64 | 1,723,528 | ELF x86-64 |
| lin->clang-x64 | 1,719,584 | ELF x86-64 |
| lin->musl-x64 | 673,216 | ELF x86-64（静态） |
| lin->mingw-x64 | 1,618,432 | PE32+ |
| lin->mingw-x86 | 1,738,240 | PE32 |
| lin->aarch64 | 1,515,496 | ELF ARM aarch64 |
| lin->xwin-x64 | 678,912 | PE32+（MSVC ABI） |

### Debug 构建

```
stages: configure 1m36.21s | build 32.139s | collect 13ms
[info ] starting from injected config: 172.30.224.1:8888 (mtls://172.30.224.1:8888)
```

产物带调试信息、不剥符号；`--build-type=debug` 同时开启运行时日志。

---

## 4. 已知限制

| 限制 | 说明 |
|---|---|
| Debug 产物不可字节比较 | 内含 PDB 签名（`RSDS` GUID）每次链接都变；比较用 Release |
| 交互式工具链选择 | 需改协议，`--toolchain` / `--tool-path` 已覆盖实操；留待 v0.32 |
| `msvc-wine` 通道 | 本机无 wine，无法验证 |
| arm64/aarch64 只做形态校验 | 无对应硬件，未执行产物 |
| 增量构建 | 仍用 `--fresh`，避免"改了默认值没生效"的陈旧缓存问题 |
| harness 解析启动行 | 植入体的 `starting from injected config` 一行被测试解析，改动它会让真实植入体 harness 失败（已回退一次并记录） |

---

## 5. 升级注意

1. 子模块有 C 代码与工具链改动，需 `git submodule update --init --recursive` 后重编服务端；
2. 通道验证脚本现在默认构建 **Release**（`SLIVER_CHANNEL_BUILD_TYPE=Debug` 可覆盖）——如果你依赖它产出 Debug 产物，需显式指定；
3. 门禁新增两步（ASCII、文档漂移），耗时约 +40 秒；
4. `nightly.ps1` 现在会跑完整矩阵（15–20 分钟），`-SkipMatrix` 可跳过。

---

## 6. 相关文档

- `83-build-pipeline-audit.md` — 流水线审计（含一处结论纠正）
- `85-vision-and-plan.md` — 五阶段愿景
- `86-release-0.30.11.md` — zig Debug SIGILL 定位全过程
- `87-release-0.30.12.md` — Debug 日志与 ASCII 根因
- `88-plan-v0.31.0-release.md` — 本版任务的展开、门禁阻塞与两次自我纠正
- `66-command-verification.md` — 63 条命令的验收表（含断言条数）
- `75-build-matrix.md` — 手工矩阵
