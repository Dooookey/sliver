# 110 - 变更门禁与 PASS 基线（防止改崩已验证点）

> 2026-12-14 建立。目的：**任何改动前**先声明"会不会碰到已 PASS 的点"，并把重测范围限定到最小，
> 避免一改就要把多平台/多模式全部重测，导致流程紊乱。
> 依据：`108 §7`（判定基准：真机为准，harness 仅参考）、`97 #145`（一次真实回归：`MaxBytes` 语义被改坏）。

## 1. PASS 基线（当前唯一权威清单）

任何"已通过"的结论只认这张表；表外的东西不算 PASS。

| ID | 模式 | 平台 | 内容 | 证据 |
|---|---|---|---|---|
| S-MTLS-1 | session + mtls | Win / Linux | `whoami`、`ls`、`upload` 300 MiB（30.4 / 56.5 MiB/s）、`download` 400 MiB | 真机 Release |
| S-MTLS-2 | session + mtls | Win / Linux | `shell`（PTY、resize 120×30、`vim`、`exit`）、`shell -y` | 真机 Release |
| S-HTTP-1 | session + http(s) | Win / Linux | `whoami`、`ls`、**`upload` 300 MiB（32 MiB 片，76–180 MiB/s）**、**`download` 400 MiB（1 MiB 片，6.2 MiB/s）** —— 两个方向分别记片大小 | 真机 Release |
| S-HTTP-2 | session + http(s) | Win | 下载中断（Ctrl+C）后可续传、会话不掉线 | 真机 Release |
| B-MTLS-1 | beacon + mtls | Win / Linux | `whoami`、`ls`（异步 task）、`upload` 300 MiB（10 task，1.4 MiB/s 真实速度）、`download` 400 MiB（3 task，2.1–2.6 MiB/s） | 真机 Release |
| B-HTTP-1 | beacon + http(s) | Win / Linux | `whoami`、`ls`、`upload` 300 MiB（10 task，1.4 MiB/s）、`download` 400 MiB：**1 MiB 片 / 400 task** 可完整推进（实测中断后 `--resume` 可续）；`shell`/`socks5` 被拒（session-only） | 真机 Release 2026-12-15 |
| SH-1 | session | Win / Linux | `shell` 服务端控制台路径可用（PTY） | 真机 Release |
| SOCKS-1 | session + mtls | Win / Linux | `socks5` V0：`curl --socks5` 取回页面、会话稳定 | 真机 Release |
| CMD-1 | session + beacon | Win / Linux | 30 条命令验收（`pwd/cd/env/ls/download/upload/mkdir/rm/cp/mv/chmod/chown/chtimes/screenshot/whoami/getprivs/rev2self/make-token/impersonate/ps/netstat/ifconfig/getuid/getgid/getpid/execute/shell/socks5/...`） | 真机 Release |
| REL-1 | 全部 | Win | Release 形态：无窗口、无输出、子进程不弹窗 | 真机 Release |
| AUTO-1 | session + mtls | 本机 | `ctest 16/16` + session harness 全绿（`P2 DOWNLOAD/UPLOAD/SHELL*`、`MAKE-TOKEN`、`TERMINATE`） | 自动化 |

**不在基线内**：`session+dns`（环境阻断，`97 #141`）、beacon+http 片 >1 MiB（`97 #144`）、`--debug-file` 已接线并验收；harness `-Beacon` 夹具已对齐（`104 §67`，2026-12-25）。

## 2. 变更门禁（四步，缺一不可）

### G0 变更分类与影响声明（**写代码之前**）

先落一条记录（提交信息或 issue 里），声明：

1. 改动落在哪一层：`src/modes/*` / `src/rpc/*` / `src/proto/*` / `src/transport/*` / `src/platform/*` / `client/**` / `tests/**` / `docs/**`；
2. 按第 3 节的**影响矩阵**推出"必须重测的基线 ID"；
3. 回滚方案（哪个提交、`git revert` 是否干净）。

### G1 自动化门禁（全部通过才能提交）

| 步 | 命令 | 期望 | 覆盖 |
|---|---|---|---|
| 1 | Windows `cmake --build build\injected --config Release` | 0 error / 0 warning | 编译 |
| 2 | WSL `cmake --build /tmp/werr-c -j8 && cd /tmp/werr-c && ctest` | **16/16** | 单元/分发表/编码器 |
| 3 | `tests\scripts\inject-config-selftest.ps1`（session） | `selftest passed`（含 `P2 DOWNLOAD / UPLOAD / SHELL* / MAKE-TOKEN / TERMINATE`） | session+mtls 主链路 |
| 4 | 改客户端时：`go build -o slv-cli.exe .\client` + `go vet ./client/...` | 通过 | 客户端 |

> `-Beacon` 夹具已对齐（2026-12-25，`104 §67`）：同一 yamux 会话多次 check-in、回复开新 stream；本机 harness PASS，**纳入门禁**（`inject-config-selftest.ps1 -Beacon`）。

### G2 真机重测（只测受影响的基线 ID）

按第 3 节矩阵执行，**不多测、不少测**。重测清单必须在 G0 里预先声明，避免"改完再想测什么"。

### G3 提交与回滚纪律

- 一个改动一个提交，提交信息写：影响层、受影响基线 ID、重测结果、回滚命令；
- 触碰共享层（`dispatch/proto/transport/frame`）时，默认按"全矩阵"重测（第 3 节最后一列）；
- 发现回归：**先 revert 再分析**，不要在同一提交上继续叠加修复（`97 #145` 就是这么被及时抓住的）。

## 3. 影响矩阵（改哪一层 → 必测哪些基线）

| 改动层 | 必测基线 | 备注 |
|---|---|---|
| `docs/**`、注释 | 无 | 仅 G1 的 1–2 |
| `client/**`（下载/上传/任务等待） | AUTO-1、S-MTLS-1、S-HTTP-1、B-MTLS-1、B-HTTP-1 | 客户端是所有模式的入口 |
| `src/modes/beacon.c` | **B-MTLS-1、B-HTTP-1**、AUTO-1 | 只影响 beacon |
| `src/modes/shell.c`、`src/platform/*/pty.c` | S-MTLS-2、SH-1、AUTO-1 | 只影响 shell |
| `src/modes/socks.c` | SOCKS-1、AUTO-1 | 只影响 socks |
| `src/rpc/dispatch.c`、`src/proto/*` | **全矩阵**（S-MTLS-1/2、S-HTTP-1/2、B-MTLS-1、B-HTTP-1、SOCKS-1、AUTO-1） | 共享层，最易回归（`#145` 即此类） |
| `src/transport/*` | 对应传输 + AUTO-1；http 改动加 S-HTTP-1、B-HTTP-1 | 传输专属 |
| `tests/**` | AUTO-1 | 夹具改动 |

## 4. 减少真机负担的长期手段

| 手段 | 收益 |
|---|---|
| harness 扩展到 session 的分片下载/上传（含 `MaxBytes`、`Start/Stop`、`--resume` 语义） | 把 `#145` 这类回归挡在提交前 |
| harness 增加"响应大小分档"（1 B / 32 KiB / 1 MiB / 8 MiB） | 提前暴露传输层上限问题（`#133/#135/#144` 都是此类） |
| ~~修好 `-Beacon` 夹具（按真实服务端：同一连接多次 check-in、回复开新 stream 返回）~~ ✅ 2026-12-25 | beacon 改动可自动化 |
| 客户端加 `--dry-run`（只校验参数/分片计划，不发包） | 客户端参数与语义可自测 |

## 5. 本轮据此执行的示例（即将做的 P0）

| 项 | 内容 |
|---|---|
| G0 声明 | 改动层：`client/**`（片大小/重试）+ 可能的 `server/c2/http.go` 常量核对；预期**不碰** `dispatch/proto` |
| 必测基线 | B-HTTP-1（目标就是它）、B-MTLS-1（回归）、S-HTTP-1（回归）、AUTO-1 |
| 不需要重测 | S-MTLS-2（shell）、SOCKS-1、CMD-1 |
| 回滚 | 单提交 `git revert`，客户端改动不涉及协议 |
