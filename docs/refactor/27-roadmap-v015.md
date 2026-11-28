# 后续开发规划（v0.15.0 之后）

本文接 `25-handoff.md`：交接看 25，**排期看本篇**。所有结论基于 2026-11-27 的实测状态。

---

## 0. 结论先行

1. **传输层不再是短板**：mtls/http(s) × session/beacon 四条主线全通，HTTP 侧还有
   keep-alive + 批式 flush（1102 帧 / 1 条连接）、编码器矩阵 6/6、下行强制验签、离线回归网 8 道门。
2. **真正的缺口只剩两处**：
   - **传输**：DNS / WG 只有接缝（`channel_dns.c` / `channel_wg.c` 明确报未实现）；
   - **能力面**：命令对齐 **42 / 78**（Go implant 处理 78 类，我们有 42 个表项）。
3. 因此排期优先级 = **先补一条备份传输（DNS）→ 再补常用命令（低风险 wave）→ 最后做重型 Windows 手法**。
   重型手法（.NET / 注入 / BOF）OPSEC 风险最高、代码量最大，放在传输与基本功稳定之后。

---

## 1. 现状快照（可作为基线）

### 1.1 实测矩阵

| 组合 | 上线 | 命令 | 交互 shell | 大响应 | 备注 |
|---|---|---|---|---|---|
| session × mtls | ✅ | ✅ | ✅ | ✅ | 488~561 帧 shell 回归 |
| beacon × mtls | ✅ | ✅ | ⛔ 能力位 | ✅ | |
| session × http(s) | ✅ | ✅ | ✅ | ✅ | **真实 listener 实测通过（2026-11-27）**，含 keep-alive/批式 flush |
| beacon × http(s) | ✅ | ✅ | ⛔ 能力位 | ✅ | 离线桩已有 beacon 回归 |

### 1.2 门禁（8 道，全绿）

```
ctest --test-dir build/msvc-x64 -C Release                  # 7/7
tests\scripts\http-stub-selftest.ps1 -Port 9796             # 握手/注册/任务/结果
tests\scripts\http-stub-selftest.ps1 -Port 9797 -ShellBurst # 多帧一批 + keep-alive
tests\scripts\http-stub-selftest.ps1 -Port 9798 -Beacon     # beacon×http 闭环
tests\scripts\http-signature-selftest.ps1                   # 未签名拒 → 签名通
tests\scripts\http-encoder-selftest.ps1                     # AUTO/nop/b64/hex/b32/gzip
tests\scripts\inject-config-selftest.ps1 -Port 9794         # mtls 13 类 RPC + shell
tests\scripts\inject-config-selftest.ps1 -Port 9794 -Beacon # mtls beacon
```

### 1.3 规模

- `proto.h` 70 个消息 id，`dispatch.c` 42 个表项；
- 平台层 win32 完整、posix 有骨架（`privs/token/services/screenshot/dllload` 多为空实现）。

---

## 2. 阶段规划

> 粗估按"一个熟悉该代码库的人"计；每项都含门禁，不含 review 周转。

### P0. 收尾与工程化（0.5~1 天）

| 项 | 落点 | 状态 |
|---|---|---|
| 记录 session×http 真实 listener 实测 | `25-handoff §8`、`24-audit §3.3` | ✅ |
| **真实 listener 回归脚本化** | `implant-cpp/tests/scripts/live-listener-smoke.ps1` | ✅ `-All` 四组合全绿（2026-11-27） |
| 打 tag `v0.15.0` | 两仓库 | ✅ |
| 修 `24-audit §3.4` 的错误方向 | `24-audit` | ✅ |

> `live-listener-smoke.ps1` 做的事：起 server console → `mtls/http --lport N` →
> `generate-cpp [beacon]`（走真实 RPC + cppbuild）→ 跑产物 → `sessions/beacons` →
> `use <id>` → `cd` + `ls` + `pwd` 往返断言。**它抓到过 4 个只走真实 listener 才会出现的坑**
> （slivers 目录必须在 root 下 / 残留进程占产物 / 持久化 listener 抢端口 / beacon 间隔下限），
> 全部记在 `25-handoff §5`。

### P1. 传输补齐（6~9 天，**主线**）

> **进度（2026-11-28）**：DNS wire ✅、beacon 缓冲式 shell ✅、**F2 裁剪 ✅（实测省 39KB）**、
> **F3 心跳可配置 ✅**。P1 全部收口。

| 项 | 落点 | 验收 | 粗估 |
|---|---|---|---|
| **DNS wire** | `src/proto/dns_proto.c`(新) + `src/transport/channel_dns.c` + resolver | 离线 DNS 桩全链（INIT → SESSION → POLL → 结果）+ 负例；真 listener `dns --domains` 实测 session 与 beacon | ✅ 已完成（见 25-handoff §6 E，剩系统 resolver 发现） |
| **beacon 缓冲式 shell** | `beacon.c`(sender+背压) + `rpc.h`(能力位) + `shell.c`(放行) + platform 条件变量 | 背压不丢帧（sequence 连续）+ `-BeaconShell` 端到端 + `beacon_queue` 单测 | ✅ 已完成（见 25-handoff §6 F1） |
| **产物裁剪** | `CMakeLists.txt` 按 `features` 过滤传输 + `channel.c` 分派裁剪 | 实测 **−39,936 B**（807,424 → 767,488，mtls-only）；`size-report.ps1 -MaxBytes` 当预算门禁 | ✅ 已完成 |
| **心跳间隔可配置** | `SLIVER_CPP_HEARTBEAT` → `cppbuild` → cmake 宏 → `session.c` | 生效值断言 + 真实 ping ≥2；夹在 [5s,1h] | ✅ 已完成 |

**为什么 DNS 优先**：它是唯一能穿"只放 DNS 出网"环境的通道，也是 Sliver 的差异化能力；
而且 crypto/编码/验签全部现成（见 `26-dns-wg-transport-plan.md` §2.4），
真正要写的只有 dnspb 编解码 + 分片 + 查询构造/应答解析 + resolver 发现。

**WG 放后面**：隧道内部就是 `MUX/1 + yamux + 签名帧`（`channel_mtls.c` 已有），
但 device 层要 Noise_IK + IP 栈，工作量与 DNS 同级且离线验证更贵。建议拆两步：
①TCP key-exchange bootstrap（可离线验证）②noise + L3。

### P2. 命令对齐 wave 1（4~6 天，低风险、双模式天然可用）

按"服务端有界面、operator 常用、无新平台原语"三条筛选：

| 命令 | 消息 | 落点 | 备注 |
|---|---|---|---|
| `setenv/unsetenv` | 新增 id | `domain_enc.c` + `proc.c` | 双模式 |
| `chown` | 新增 id | `fs.c` + `domain_enc.c` | |
| `kill-session`（自杀/卸载） | 新增 id | `implant.c` + 清理路径 | 注意 beacon 下要先把结果发出去 |
| `reconfigure`（改 interval/追加 C2） | 新增 id | `config.c` + `beacon.c` | 只允许改白名单字段 |
| `memfiles add/list/rm` | 新增 id | `docs/08-registry-memfiles-mapping.md` 已有映射 | |
| `process-dump`（minidump） | 新增 id | `proc.c` + `dbghelp` | Windows |
| `start/stop/remove service` | 新增 3 id | `services.c` | 现有只有 by-name 启动 |
| `execute -o`（PPID 伪造） | 新增 id | `exec.c` | |

每项统一工序（沿用 `22 §4` 的检查清单）：`proto.h` 加 id → `domain_enc.c` 编解码 →
`dispatch.c` 表项 → 平台实现 → harness 断言 → 双模式各跑一遍。

### P3. 隧道与横向（5~8 天，依赖 P1 的 beacon 缓冲隧道）

| 项 | 落点 | 说明 |
|---|---|---|
| SOCKS5 代理 | `proto.h`(SocksData) + 新 `modes/socks.c` + 复用 tunnel 框架 | 服务端 `socks` 命令的入口；session 先做，beacon 复用 P1 的缓冲隧道 |
| 反向端口转发 | `portfwd.c` 扩展（type 83/84 一族） | 服务端 `rportfwd`；需要 tunnel 双向语义 |
| pivot 客户端 | `channel.c` 新增 pivot 分派 | 需要先定"经父 implant 出网"的 channel 形态 |

### P4. 重型 Windows 手法（10~15 天，按需启动，OPSEC 风险最高）

优先级从低到高（越往后越贵越危险）：`sideload`（已有 spawn-dll 基础）→
`execute-assembly` / in-proc → `migrate`（注入/迁移）→ BOF/COFF → WASM 扩展。
每一项都要独立评估：检测面、内存特征、是否需要 reflective loader、是否引入新依赖。

### P5. 质量与长稳（持续）

- 长稳：session 24h（心跳/重连/内存）、beacon 24h（jitter/队列水位）；
- POSIX 端到端：posix 平台骨架补实（`privs/token/services/screenshot`），Linux 上跑同一套 harness；
- 体积预算：给产物设阈值并在 CI 里断（超阈值即失败）；
- 负向测试：坏签名、坏 nonce、超长 body、cookie 轮换、403 重连，各一条断言。

---

## 3. 命令对齐差距（42 / 78）

已实现 42（见 `dispatch.c` 表）。**未实现**按类分组，括号内为是否需要新 proto id：

- **小件（需新增 id）**：SetEnv / UnsetEnv / Chown / KillSession / Reconfigure / Task / Ping(已有特判)
- **文件-内存**：MemfilesAdd / MemfilesList / MemfilesRm
- **进程**：ProcessDump / ExecuteWindows(PPID) / Impersonate / RunAs / SSHCommand
- **服务**：StartService / StopService / RemoveService（现有只有 by-name 启动）
- **注入/执行**：InvokeMigrate / Sideload / InvokeExecuteAssembly / InvokeInProcExecuteAssembly
- **扩展**：RegisterExtension / ListExtensions / CallExtension / RegisterWasmExtension /
  ListWasmExtensions / ExecWasmExtension / DeregisterWasmExtension + BOF(COFF)
- **隧道/横向**：SocksData / WG\\*（6 类，依赖 WG 通道）/ pivot 系列

> 注意：`proto.h` 现在**没有** SetEnv/KillSession/ProcessDump/Memfiles/Reconfigure/
> ExecuteWindows/Chown/Socks/pivot 的任何 id。也就是说这些命令不是"写个 handler"就行，
> 要先补 wire 定义（服务端 proto 里已有对应消息，按编号抄过来即可）。

---

## 4. 每个 PR 的 Definition of Done

1. 代码：分层不变（`entry → modes → rpc → proto/wire → transport → crypto`），
   `modes/` 不出现 `sliver_yamux_*` / `sliver_tls_*`；
2. 门禁：`ctest` + 受影响的 harness（HTTP 相关再跑 encoder/signature/stub），
   双模式（session/beacon）各一遍；
3. 新命令：必须有 harness 断言（不是"手工点一下"）；
4. 文档：`25-handoff` 的代码地图/已知坑同步，必要时新开一篇；
5. 提交：implant-cpp 一次 + sliver 里 `git add implant-cpp` 一次（铁律）；
   改源文件列表后**删构建目录**重建；
6. PowerShell 传含引号消息用 `-F 消息文件`；脚本用
   `powershell -NoProfile -ExecutionPolicy Bypass -File`（本机无 `pwsh`）。

---

## 5. 风险与开放问题

| 风险 | 影响 | 处置 |
|---|---|---|
| DNS 的 resolver 发现各平台差异大 | DNS 通道在部分环境起不来 | 先支持 `?resolvers=` 显式指定，再补系统发现 |
| beacon 缓冲 shell 改动会破坏现有断言 | `inject-config -Beacon` 的 `tasks=` 计数 | 同 PR 内同步改断言 + 新增"背压不丢帧"用例 |
| WG 的 L3 载体 | 需要 IP 栈或 TUN（后者多一个 DLL 依赖） | 先做 key-exchange + 复用帧管道，L3 单独评估 |
| 重型手法引入检测面 | OPSEC | 单独分支/单独文档，默认不编入产物（编译开关） |
| 真实 listener 只有人手实测 | 回归靠运气 | P0 的 `live-listener-smoke.ps1` 必须做 |

---

## 6. 建议节奏

- **Sprint 1（本周）**：P0 全部 + P1 的 beacon 缓冲 shell（有背压用例才算完）；
- **Sprint 2**：P1 的 DNS wire（桩 + 门禁 + 真 listener 实测）；
- **Sprint 3**：P2 wave 1（setenv/unsetenv/chown/killsession/reconfigure/memfiles/processdump/services）；
- 之后：P3（SOCKS5 → rportfwd → pivot），P4 按需求排。

每完成一项，`v0.15.x` 递增打 tag，`25-handoff §8` 表里补一行。
