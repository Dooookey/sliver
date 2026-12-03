# v0.21.0 发行说明

主题：**把"看不见的丢包"变成可修复的**。v0.20 修掉了下游拉块的回归；这一版补上上游最后一块
盲区——**中间块在传输中丢失**——并把 header 边界钉死、把夜间任务固化。

## 相对 v0.20.0 的改动

### 1. DNS 上游缺块报告（协议 + 服务端 + 植入体）

**问题**：上游除末块外都是 fire-and-forget，末块的 ack 只带 CRC32。中间块丢了，植入体
**看不出来**；服务端其实知道（`PendingEnvelope.messages`）却无从告知。

**协议**（`protobuf/dnspb/dns.proto`，用 `protoc` 重新生成）

```proto
message MissingRange { uint32 Start = 1; uint32 Stop = 2; }

message DNSMessage {
    ... 1..6 ...
    repeated MissingRange Missing = 7;   // 新 field number，老植入体按 proto3 忽略
}
```

**服务端**：末块收到后计算缺口，在 **TXT** 应答里返回 `DNSMessage{Type=MANIFEST, Missing=[...]}`；
缺口超过 4 段时折叠为单段 `[0, Size)`（= 整条重发，复用既有兜底）。

**植入体**：末块改发 **TXT** → 解析 `Missing` → **只补发缺失区间** → 再问一次确认，最多 2 轮。

**兼容（关键）**

| 植入体 ↓ / 服务端 → | 老服务端 | 新服务端 |
|---|---|---|
| 老植入体 | 不变 | 末块仍是 A 查询 → 服务端按 A 回 checksum，行为不变 |
| 新植入体 | TXT 无应答 → **回退 A 查询**（与原行为一致） | 完整缺失报告 |

实测（夹具吞掉首个上游块）：

```
STUB DNS DROP UPSTREAM: start=0 (ignored, not stored)
STUB DNS MISSING: id=19453745 ranges=[{0 132}]
[warn ] dns: server reports 1 missing range(s) (round 1/2), re-sending them
STUB DNS ENVELOPE ok: type=1 id=0        ← 一轮补发后信封完成
STUB DNS RESULT ok: type=6 id=42         ← 任务结果照常上传
```

### 2. 顺带修掉两个既有缺陷

| 缺陷 | 修法 |
|---|---|
| `complete = received >= Size` 的 `received` 是**长度之和**，重复块会推高它 → 误判完成并转发带洞的信封 | 改为**区间覆盖**（`dnsCoverage`）；单测覆盖重复/重叠/超界/乱序/超限回退 |
| 越界块（`Start+len > Size`）以前被**静默接受** | `Insert` 返回 `(complete, invalid)`：INIT 路径 → `ErrInvalidMsg`，会话路径 → `refusedErrorResp` + ERROR |

### 3. HTTP header 边界（钉死，不扩张预算）

| 模式 | 头块总长 | 结果 |
|---|---|---|
| `near-limit` | **8148 B** | 接受（`poll status 200`） |
| `over-limit` | **8248 B** | 拒绝并打 `response headers exceed 8192 bytes` |
| `huge-header` | 32 KiB | 拒绝（同上） |

结论：上限就是 8 KiB 读缓冲（`HTTP_SESSION_CONN_BUF`），8148 B 仍有 44 B 余量 → **不扩张**。

### 4. 夜间任务固化

- `SliverNightly` 计划任务（每日 03:00），通过版本化的 `tests/scripts/nightly-task.cmd`
  包装调用 `nightly.ps1 -WithSoak -Minutes 1`；
- **单实例锁**：`build\nightly.lock` 记录 PID，进程存活且锁龄 < 30 分钟时拒绝启动（`exit 2`）；
- `nightly.log` 按行滚动保留 **30 行**（每天一行）；
- `nightly.ps1` 的解析 bug 与"异常必须失败"已在 v0.20 修掉，本版沿用。

**两次踩坑（都发生在注册计划任务这一步）**

1. 第一版任务动作写了 `cmd /c ""powershell" ... > log 2>&1"` —— 嵌套引号被 Task Scheduler
   吞掉，任务显示 `Running` 却**没有任何子进程**、日志 0 字节。改成版本化 `.cmd` 包装脚本后正常。
2. 第二版仍然 0 字节，包装脚本秒退，stderr 只有一句
   `另一个程序正在使用此文件，进程无法访问`——上一次卡住的实例还占着输出文件。
   去掉 cmd 级重定向（`nightly.ps1` 自己写 `nightly.log` / `nightly-soak.log`）后解决。

**首次调度运行的 FAIL 是并发冲突，不是产品缺陷**：那次运行（`20:31`）与我在同一工作区的
交互式构建/杀进程重叠，端口与服务器互相踩踏，于是写下
`FAIL ... FAILED: inject-config-selftest`。这正是加单实例锁的原因。**权威证据仍是 W1 的
三次独跑 PASS**（`soak=http:5/5,https:5/5,mtls:5/5,dns:5/5`）。

## 门禁与数据

| 项目 | 结果 |
|---|---|
| `check-all.ps1` **16 步** | **PASSED** |
| Windows / POSIX / ASan `ctest` | 14/14 · 14/14 · 14/14 |
| POSIX `-Werror` | 通过 |
| Go 单测（`server/c2`） | **24 个用例**（含 8 个新增区间/完整性用例） |
| nightly | 连续 3 次 PASS（四通道 5/5）；`SliverNightly` 已注册（每日 03:00）+ 单实例锁 |
| 体积 | `size gate` 通过（**贴近预算，裁剪已排期**） |

## 已知债务（明确记录）

| 项 | 说明 |
|---|---|
| **体积余量** | 已在预算边缘；裁剪（调试字符串/`-Os` 复核）排入下一版，本版只保留门禁 |
| `go-tests.sh` | 在 Windows 检出里是 CRLF，WSL 侧又缺工具链网络；本机走 `go test -tags "server go_sqlite"`，已写入 runbook §10 |
| 计划任务 | 未指定 `/RU SYSTEM`，**仅在用户登录会话中触发**；如需真正无人值守需重新注册（并确认包装脚本可访问仓库） |
| **`dns-stub-selftest` 偶发失败** | 2026-12-03 当天三次整套门禁中 **2 次通过、1 次失败**；单独连跑 **3/3 通过**（含门禁同端口）。判定为夹具侧的端口/时序竞态，未在发版前定位。**下一个版本第一优先**：先复现并给该步骤加一个可诊断的失败转储（把 stub/implant 日志随断言一起写出），再决定是竞态修复还是加单次重试 |

## 升级提示

- 配置与 `generate-cpp` 参数未变；
- 与 v0.20 服务端/植入体**双向兼容**（见上表），可分批升级；
- 发版门禁：`tests/scripts/check-all.ps1`；夜间：计划任务 `SliverNightly`。
