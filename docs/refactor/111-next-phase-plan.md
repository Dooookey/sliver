# 111 - 下一阶段规划（模式矩阵收口后）

> 2026-12-15。模式矩阵已全部收口（session mtls/http、beacon mtls/http 均 PASS，dns 环境阻断记 N/A）。
> 本文列出剩余事项的优先级、改动层、验收基线与门禁要求（遵循 `110`）。

## 1. 状态回顾

| 组 | 结果 |
|---|---|
| session+mtls（1–4） | PASS（Win+Linux，Release） |
| session+http(s)（5–8） | PASS（下载 1 MiB 片 / 上传 32 MiB 片） |
| beacon+mtls（13–16） | PASS（190 MiB 片，真实速度） |
| beacon+http(s)（17–20） | **PASS**（1 MiB 片 / 400 task，可 `--resume`） |
| session+dns（9–12） | N/A（服务端监听器不响应，官方植入体同样失败） |

## 2. 待办（按优先级）

| 优先级 | 事项 | 改动层 | 必测基线 | 说明 |
|---|---|---|---|---|
| ~~P1-1~~ ✅ | `generate-cpp --debug-file` 接线（`97 #137` 关闭，双平台 Release 验收通过） | 生成器 + `cmake/SliverConfigGen.cmake` + `log.c` | AUTO-1、B-MTLS-1、S-MTLS-1 | Release 下取证用；当前只能靠运行时 `SLIVER_LOG_FILE` |
| ~~P1-2~~ ✅ | 上传 `--resume`（真机验收通过；Ctrl+C 不能中断上传列为优化项） | `client/**` | S-HTTP-1、B-HTTP-1、AUTO-1 | 对称于下载：先 `Ls` 取远端大小，从该偏移发 `Append` 片 |
| ~~P1-3~~ ✅ | 大传输 `--background` + `transfers`（双平台真机验收通过，见 `97 #66`） | `client/**` | S-HTTP-1、B-HTTP-1、B-MTLS-1、AUTO-1 | 命令立即回提示符，后台逐片推进并打印进度；可选 |
| **P2-1** | `socks5` V1 流控 | `implant-cpp/src/modes/socks.c` | SOCKS-1、AUTO-1 | 高吞吐场景才需要 |
| **P2-2** | DNS 复验（干净环境） | 无（验证） | dns 9–12 | 先能做 `nslookup` 通再谈植入体 |
| ~~P2-3~~ ✅ | `registry` 六条（含 read hive）——session+http 与 beacon+http 双通过，见 `97 #67` | `src/rpc/dispatch.c`、`src/platform/*` | CMD-1 + 全矩阵（共享层） | 沿用"差异报告 → 实现 → 验收单"节奏 |
| **P3** | harness `-Beacon` 夹具对齐 | `tests/` | AUTO-1 | 夹具与真实服务端流程不一致，降级项 |
| **P3** | 客户端 `--dry-run` | `client/**` | 无 | 只校验分片计划不发包 |
| 优化 | 上传 Ctrl+C 即时中断（同下载） | `client/**` | S-HTTP-1、B-HTTP-1 | 见 `97 #64` |

## 3. 建议顺序与门禁

1. **P1-1 `--debug-file` 接线**：Release 下唯一缺失的取证能力；改动跨生成器与 C 侧配置，先给差异报告再实现，
   完成后按 AUTO-1 + 一条真机（`--debug` 生成后看文件是否自动写入）。
2. **P1-2 上传 `--resume`**：纯客户端，与下载对称，风险低。
3. **P1-3 `--background`**：改善体验；可先做 `download --background` 一个方向。
4. 之后进 P2（socks5 V1、DNS 复验、registry）。

**P1 阶段完成**（P1-1/P1-2/P1-3 均已验收）；下一步从 P2 开始，建议顺序：P2-1 `socks5` V1 流控 → P2-3 `registry` 六条 → P2-2 DNS 复验（需干净环境）。

每个事项开工前先按 `110 §2` 写 G0 声明（改动层 / 必测基线 / 回滚），完成后填验收记录。


## 4. 排期补充（2026-12-16）

| 优先级 | 事项 | 改动层 | 必测基线 | 说明 |
|---|---|---|---|---|
| 待排期（免杀阶段） | **implant 生成物全量去除 CRT（无 CRT / minicrt）**；完成后复测 MSVC 下的 `migrate` | `implant-cpp` 构建/启动层（CMakeLists + startup + 最小 libc） | AUTO-1、Windows 全量命令基线、`104 §52`（migrate） | 起因：MSVC 静态 CRT（`libcmt/libvcruntime`）带 CFG 插桩，Donut 映射进 notepad 时 fast-fail，`migrate` 断连（`97 #94`）。当前临时方案：`--toolchain mingw`（migrate 已验证 PASS）。无 CRT 接入后验证 PE `GuardFlags==0`、`TLS (0,0)`，再 VM 复测 `migrate` |
