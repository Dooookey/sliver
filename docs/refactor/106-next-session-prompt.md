# 106 新会话交接提示词（直接粘贴给下一个会话）

> 2026-12-15 刷新。用法：把下面整段（从「你在…」到结束）粘贴到新会话第一条消息。
> 权威文档：`105`（进度）｜`104`（验收单）｜`97`（缺陷台账，至 #60）｜
> `107`/`108`（模式矩阵与总结）｜`109`（beacon P0 记录）｜`110`（变更门禁 + PASS 基线）｜`111`（下一阶段规划）。

---

你在 `D:\GOPATH\src\C2\sliver`（主仓库，分支 `feat/implant-commands`）和它的子模块 `implant-cpp` 里工作。
目标：把 C 植入体的每条控制台命令逐步对齐官方 Sliver Go 服务端；**一条一条来**，不合并验收；
每条都要先给差异报告 → 实现 + 自测 → 7 段式验收单（会话/前置、技术对比、带参数的命令、期望 vs 实测、错误用例、排障、判定）；
**用户测试通过（PASS）之后才允许提交**。

## 当前状态（2026-12-15）
- 分支：`feat/implant-commands`；主仓库 `bb38985f`、子模块 `da2dab8`，**均已推送**。
- 模式矩阵**全部收口**（详见 `107` / `108` / `110 §1`）：
  - session+mtls（1–4）**PASS**；session+http(s)（5–8）**PASS**（下载 1 MiB 片 / 上传 32 MiB 片）；
  - beacon+mtls（13–16）**PASS**（190 MiB 片）；beacon+http(s)（17–20）**PASS**（1 MiB 片、400 task、`--resume` 可续）；
  - session+dns（9–12）**N/A**：服务端监听器不响应（`nslookup` 超时、官方 Go 植入体同样失败）。
- 已验收命令：30 条（见 `104` / `110` 的 CMD-1 基线）。
- 下一阶段规划：**`111-next-phase-plan.md`**。P1-1（`--debug-file` 接线）**已完成并双平台 Release 验收通过**（见 `97 #61`）；P1-2（上传 `--resume`）**已验收通过**（见 `97 #64`）；P1-3（`--background` + `transfers`）**已验收通过**（`97 #66`）；P1 阶段完成，下一步 P2：`socks5` V1 流控（需先在 A/B/C 中定方案，见 `113`）或 DNS 干净环境复验；P2-3 `registry` 已通过。

## 工作方式（重要，务必遵守）
1. **先读 `110-change-gate.md`**：改动前写 G0 声明（改动层 / 必测基线 ID / 回滚），按影响矩阵决定重测范围；
   **禁止改崩已 PASS 点**（尤其 `client/**` 与 `src/rpc`、`src/proto` 这类共享层）。
2. 改 `implant-cpp` 必跑门禁：Windows Release 构建 → WSL 构建 + `ctest`（现 16/16）→ session harness（`P2 … ok`）；
   改客户端必跑 `go build`/`go vet`；**自动化门禁不覆盖的路径必须明确告诉用户需真机验证**。
3. 真机证据优先于 harness：harness 夹具与真实服务端可能不一致（`-Beacon` 夹具当前红灯，属已知差异，不计入门禁）。
4. 结论**即时落文件**（`97` 记缺陷/结论、`107`/`108` 记模式矩阵、`110` 更新基线、`111` 记计划），
   并标注证据等级（真机 / harness / 代码推断）——此前因把夹具当权威导致过数轮跑偏。
5. 临时诊断日志统一用 `…-diag:` 前缀（`LOG_INFO`），任务完成后删除或降级为 `LOG_DEBUG`。
6. 发现回归：**先 revert 再分析**，不要在同一提交上叠修。
7. 现场经验（踩过的坑）：
   - 传输上限要按"片 + 信封开销"算（1 MiB 片需要 >1 MiB 的结果上限，现 beacon poll 上限 2 MiB）；
   - http 下载可用片 1 MiB、上传可用片 32 MiB，**两个方向分别记录**；`-c` 是显式参数，不能被默认值吞掉；
   - beacon 模式下小片也要等一个 check-in（`-S 10` ≈ 20 s/片），大文件慢是预期；
   - 会话/传输层"无数据"不等于故障（http 长轮询），重连判定要用静默时长（60 s）。

## 提交与工具约定
- 改 `implant-cpp` 内文件必须**在子模块里** `git add <file> && git commit`，再在主仓库提交子模块指针，两边都 push 用 `git ls-remote` 校验。
- 提交信息用 `git commit -F <文件>`（PowerShell 多行引号会被拆坏）。
- 批量改动写成 `.py` 文件再执行（PowerShell 内联 Python 易被转义破坏）。
- Windows 构建：`cmake --build build\injected --config Release`（需 `SLIVER_TOOL_PATHS=D:\dev\CMake`，`TEMP/TMP` 指到 `build\tmp`）。
- WSL：`cmake -S /mnt/d/GOPATH/src/C2/sliver/implant-cpp -B /tmp/werr-c -DCMAKE_BUILD_TYPE=Release && cmake --build /tmp/werr-c -j8 && (cd /tmp/werr-c && ctest)`。
- harness：`powershell -NoProfile -ExecutionPolicy Bypass -File .\tests\scripts\inject-config-selftest.ps1`。
- 代码规范：控制台/错误文案 ASCII；`src/rpc` 不出现平台条件分支；C11 `-Wall -Wextra -Wpedantic -Wshadow -Wmissing-prototypes`，WSL `-Werror`。

## 立即要做的下一步
**P1-2 上传 `--resume`**：先给 G0 声明与差异报告（当前项见 111）；原 P1-1 已完成
（生成器传 `-DDEBUG_FILE` → `cmake/SliverConfigGen.cmake` 生成默认路径宏 → `log.c` 初始化使用 → 生成日志回显路径），
必测 AUTO-1、B-MTLS-1、S-MTLS-1；实现后交用户一条真机验收（`generate-cpp ... --debug-file C:/x.log` 后运行应自动写文件）。
之后依次：P1-2 上传 `--resume`、P1-3 `--background`、P2 `socks5` V1 流控 / DNS 复验 / `registry` 命令。
