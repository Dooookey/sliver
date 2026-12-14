# 109 - P0（beacon 派发解耦）重做计划

> 2026-12-14。第一次尝试（子模块 `4f2603b`）已回滚（`0855cf2`）：把任务交给 worker 线程后，
> VM 上 **所有** beacon 任务（`whoami`/`ls`）都停在 `sent`、`Response Size 1 B` → `No task response`。
> 本文记录失败原因、替代方案与验证顺序，避免再犯"只编译不验证"。

## 1. 第一次尝试为什么失败

| 观察 | 事实 |
|---|---|
| 改动内容 | `beacon_dispatch_task` 改为入队，8 槽队列 + 单个 detached worker 执行 `sliver_rpc_dispatch` |
| 构建 | Windows Release、POSIX `-Werror`、`ctest 16/16` 全部通过 |
| 真机 | **所有**任务不再完成（连 15 B 的 `CurrentTokenOwnerReq` 也是 `sent`） |
| 结论 | handler 依赖**调用线程的上下文**（或 worker 未被调度/未正确 detach），而编译期无法发现 |

**教训**：`src/modes/*` 里涉及线程/上下文的改动，必须先有 **beacon 功能自测**，再上真机。

## 2. 两条路线（建议先做 A'，再考虑 A）

### A'. 结果尺寸护栏（低风险，先做）

不引入线程，只在**结果过大时明确拒绝**，让"卡死"变成"明确报错 + 客户端自动缩小片"：

1. `beacon.c` 暴露 `int sliver_beacon_result_cap(void)`（返回允许的单结果字节数，如 1 MiB）与
   `int sliver_beacon_mode_active(void)`；
2. 下载 handler（`src/rpc/dispatch.c`）在 beacon 模式下：若请求窗口 > cap → 返回现有错误文案
   `download <path>: N bytes exceeds the M byte limit of one response (request Start/Stop ranges instead)`；
3. 客户端把该错误当作"片太大"信号：**减半并从同一偏移重试**（与 `errBeaconSliceTimeout` 同一处理分支）。

收益：beacon+http 不再死锁；片大小自动收敛到可用值；**无并发改动**，风险最低。

### A. 真正的派发解耦（高风险，后做）

若 A' 之后仍需要（例如想让 4–8 MiB 片成功），再做线程化，但必须先满足：

- 明确 handler 是否依赖线程上下文（查 `sliver_rpc_dispatch` 是否使用线程局部/全局会话状态）；
- worker 启动后**立刻**打一条 `LOG_INFO("beacon: worker started")`、每次执行前后各打一条（`--debug` 可见），
  用 VM 日志确认"是否真的跑起来"；
- 队列/停止条件与 `g_pending_stop` 的交互要有单元测试。

## 3. 验证顺序（必须按此顺序）

| 步 | 内容 | 判据 |
|---|---|---|
| 1 | **补 beacon 功能自测**：`tests/mtls-testserver` 增加 beacon 场景（服务端下发一条 task，校验植入体回 result） | 自测能在本地红/绿，且**回滚前那次提交在自测里应当失败** |
| 2 | 实现 A'（护栏 + 客户端缩小） | 自测绿；`download -c 4194304` 在 beacon+http 上**不再有永久 sent**，而是明确报错后自动降到可用片并完成 |
| 3 | 真机验证（VM）：`whoami`/`ls` 正常、4 MiB 片自动收敛、`tasks` 无 1970 僵尸 | 会话稳定 |
| 4 | 视情况做 A（线程化），每步都先过自测 | 同上 |

## 4. 回滚与开关

- A' 完全是"加一条拒绝 + 客户端减半"，出问题 `git revert` 即可，不涉及状态机；
- 若后续做 A，保留一个编译开关（例如 `SLIVER_BEACON_INLINE_DISPATCH`）以便快速回到已知可用的内联派发。

## 5. 现状（回滚后）

| 项 | 状态 |
|---|---|
| beacon 任务执行 | ✅ 恢复（`source @ 0855cf2`，VM 已验证 `whoami`/`ls` 正常） |
| beacon+http 片大小 | 客户端强制 **1 MiB**（`125448be`）；≥4 MiB 仍会卡队列（`97 #144`） |
| beacon+mtls | PASS（190 MiB 片，3 个 task） |
| 自动化覆盖 | session+mtls 有 harness；**beacon 无任何自动化覆盖**（本计划第 3 步补上） |

## 6. 1a 排查进展（2026-12-14，未收敛）

| 项 | 结论 |
|---|---|
| harness 覆盖 | `inject-config-selftest.ps1 -Beacon` 已覆盖 beacon：对端下发 `ls`(type=5,id=7) 与 `portfwd`(type=80,id=8)，断言**下一次 check-in 报告 `tasks=2`**（即结果入队） |
| 对端缺陷 1（已修 `22aac25`） | 原实现把任务回复写到**新开的 yamux 流**；改为在**同一条流**回复 |
| 对端缺陷 2（已修） | 回复写完立刻关闭连接 → 植入体读到 EOF（诊断日志 `recv rc=1 len=0`）；改为写完延迟 500 ms 再关闭 |
| 植入体诊断（已加，临时） | `beacon_checkin` 的 recv 处打印 `recv rc/len`、信封 `type`、`beacon_tasks_decode rc/count` |
| 现状 | **harness 仍红**：`MISSING: BEACON CHECKIN ok: tasks=2`；`beacon-diag` 只在 register 连接出现一次，check-in 轮次无输出 |

**推断**：check-in 轮次并没有走到"等待任务"的那个 recv 分支（或走了另一个函数）。下一步：

1. 在 `beacon_checkin` 入口打印 `to_send`、`ch->kind`，确认是否进入等待任务的分支；
2. 找到 mtls（STREAM）通道下读取 `MsgBeaconTasks(94)` 回复的真实位置；
3. 修好后 harness 应出现 `BEACON CHECKIN ok: tasks=2`，再回到 `109 §2` 的 A′。

## 7. 1a 决定性证据（2026-12-14）

加入 `beacon_checkin` 入口诊断后，harness 输出：

```
beacon-diag: checkin enter to_send=0 kind=0      << 进入"无结果待上报"分支
beacon: check-in sent (0 results)                << 请求已发
beacon-diag: waiting for tasks (to_send == 0)    << 进入等待任务
beacon-diag: recv rc=1 len=0                     << recv 立刻返回 1（无数据/连接关闭）
BEACON REGISTER ok / BEACON CHECKIN ok: tasks=0 / BEACON TASKS sent: ls + portfwd
beacon-diag: recv rc=1 len=0                     << 即使是刚写过回复的那一轮，仍是 rc=1
```

**结论**：植入体确实进入"等待任务"分支并 `recv`，但 **`recv` 恒定返回 1 且长度 0**，包括对端刚刚写入
`BeaconTasks` 回复的那一轮。因此任务从未被解析，`to_send` 永远 0，harness 断言 `tasks=2` 永不出现。

`kind=0` 说明走的是 STREAM 通道（mtls）。下一步要查的是**我方 mtls 通道 `recv` 的返回语义**：

1. `recv` 返回 1 到底表示"连接关闭"还是"没有可读流"？（session 路径把 1 当"连接已关闭"）
2. 对端把回复写在**植入体自己发起的流**上；我们需要确认通道是否只监听"服务端新开的流"而忽略了回写到本流的帧；
3. 若确认是后者，修法是在 `recv` 里同时读取"本流上服务端回写的帧"（会话路径下服务端是每条 RPC 新开流，所以没暴露这个问题）。

这条修好后，`BEACON CHECKIN ok: tasks=2` 才可能通过；`harness` 才是有效的安全网。
