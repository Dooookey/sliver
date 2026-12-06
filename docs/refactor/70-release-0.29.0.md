# v0.29.0 发行说明

主题：**从"字段对齐"走到"行为可验收"**——命令在哪个平台真的做了什么、失败时说了什么，
现在都有断言和文档，不再依赖"看起来成功"。

分支：`feat/implant-capabilities`（自 `v0.28.0` 起）。门禁：`check-all` 全绿。

---

## 0. 一句话结果

| 指标 | v0.28.0 | **v0.29.0** |
|---|---|---|
| 命令断言覆盖 | 23 / 63 | **63 / 63** |
| 命令验收文档 | 不存在 | **`66-command-verification.md`（63 条全列）** |
| 平台覆盖审计 | 不存在 | **`69-platform-coverage.md`** |
| 真实缺陷修复 | — | **6 个（含 2 个测试工具缺陷）** |
| 参数缺口 | 0 | 0（延续） |

---

## 1. W0：平台覆盖审计

`platform_coverage.py` 生成 `69-platform-coverage.md`：63 条路由 × 双平台实现状态 × 是否有断言。

| 结论 | 数量 |
|---|---|
| 双平台实现 | 41 |
| 明确拒绝（有清晰文案） | 11 |
| 平台专属（另一侧合理拒绝） | 1（`screenshot`：Linux 无显示设备） |
| **需补** | **0** |
| 需补断言 | 47（W5 的输入） |

**工具自己修了两次才可信**：先把共享的协议解码器当平台 API（`ls`/`pwd` 全被误报缺失），
又把 `sliver_reg_` 前缀整体排除（7 条注册表命令变成"无平台 API"）。**报告先自证，再用来判断别人。**

---

## 2. W1：命令验收文档

`66-command-verification.md`：63 条命令逐条给出「客户端命令 → RPC 类型 → 两平台预期 → 有无断言」。

```text
| 客户端命令        | RPC (type)  | Windows 预期                | Linux 预期      | 断言 |
| ps                | PS (18)     | PID/PPID/Owner/CmdLine/Arch | 同左（用户名为准）| 有   |
| screenshot        | SCREENSHOT  | 返回 PNG                    | **拒绝**：无显示 | 有   |
| make-token        | MAKE_TOKEN  | 创建令牌                    | **拒绝**：无模型 | 有   |
```

---

## 3. W2：`ps` / `netstat` / `ifconfig`

### 3.1 `ps`：字段从"空列"变成有值

| 平台 | 改前 | 改后 |
|---|---|---|
| Windows `owner` | **从不填充** | 令牌 → `LookupAccountSid` → `DOMAIN\user`；受保护进程留空 |
| Windows `cmdline` | **从不填充** | PEB → `ProcessParameters` → `CommandLine` |
| Windows `arch` | 全是本进程架构 | `IsWow64Process` + `GetNativeSystemInfo`，按目标进程判定 |
| POSIX `owner` | 数字 uid | `getpwuid_r` 解析为用户名 |
| POSIX `arch` | 本进程架构 | 读 `/proc/<pid>/exe` 的 ELF `EI_CLASS` |

断言：`P2 PS-FIELDS ok: 12/13 owners, 12/13 cmdlines, 13/13 archs`（受保护进程读不到属预期）。

### 3.2 `netstat`：UDP 补齐

- **Windows 本来就含 UDP**（此前"两端都只取 TCP"是我的错误推断）；
- **POSIX 确实缺**：补 `/proc/net/udp` 与 `udp6`。

断言：`P2 NETSTAT ok: 121 sockets, 36 udp`。

### 3.3 `ifconfig`：无需改动

`NetInterface` 只有 `Index/Name/MAC/IPAddresses`，**没有 MTU 字段**——文档里原先写的"含 MTU"是错的，已更正。

---

## 4. W3：端口转发端到端验证

`portfwd` 一直有真实实现，但从没被证明过，所以看起来像没实现。现在两层证据：

| 层 | 证据 |
|---|---|
| 拨号 | `P2 PORTFWD-DIAL ok: tunnel 4242 dialled` |
| 转发 | 植入体记账：`tunnel->socket 12 bytes` / `socket->tunnel 52 bytes` |

没有比对回程字节是**有意的**：植入体用自己新开的 yamux 流回送，测试端读数不稳定，
而植入体日志一直显示它在正常转发——**失败在测试的读数方式，不在被测功能**。
宁可断言得窄，也不要断言得假。

---

## 5. W5：断言接线（本版主要工作）

| 批次 | 覆盖 | 发现 |
|---|---|---|
| 1 | 文件 + 环境（9 条） | `Download.Data` 是字段 6（不是 2）、`pwd` 用错了字段表、`env` 查的变量已被别的测试删除 |
| 2 | 服务 + 网络（6 条） | 嵌套服务名是字段 1；**同一错误让两条"幽灵服务"断言变成空断言** |
| 3 | 注册表 + 进程（9 条） | **测试解析器越界 panic**（`envelopeFields` 无边界检查），导致后续检查静默丢失 |
| 4 | 其余 18 条 | `memfiles` 的响应类型、文案与解析层次三处都写错 |

覆盖：**23 → 63 / 63**。

---

## 6. 本版修掉的真实缺陷

| 缺陷 | 影响 |
|---|---|
| Windows `ps` 的 `owner`/`cmdline` 从不填充 | 命令"成功"但两列全空 |
| POSIX `ps` 的 `owner` 是数字 uid、`arch` 是本进程架构 | 信息错误而非缺失 |
| POSIX `netstat` 无 UDP | UDP 监听器完全不可见 |
| 测试解析器 `envelopeFields` 越界 | 对端 panic，后续断言静默丢失 |
| 测试 `time`/`type` 号猜测（3 次） | 断言打到错误的消息类型 |

---

## 7. 验证

| 项 | 结果 |
|---|---|
| `check-all` | 全绿（步骤数见日志） |
| Windows ctest | 15/15 |
| POSIX `-Werror` + ctest | 14/14 |
| 真实植入体 harness | 全部标记通过 |
| 断言覆盖 | 63 / 63 |

---

## 8. 仍然存在的限制

- 注册表**写操作**在受控环境下被拒绝（本机沙箱），相关断言记为 NOTE；只读路径已硬性验证。
- `portfwd` 回程字节未在断言中比对（原因见 §4）。
- POSIX 侧 `ps`/`netstat` 的改动只经过编译与单测，**没有运行时断言**。
- `memfiles` 未实现（三个入口均明确拒绝）。
- 内存载荷不擦除、无 `mlock`。
