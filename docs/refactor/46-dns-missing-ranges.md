# 46 · 提案：DNS 上游缺块报告（missing ranges）

v0.21 · A1。目标：让"上游中间块在传输中丢失"从**不可见**变成**可恢复**。
本文件只定协议与算法，不含实现（A2/A3）。

## 1. 现状（实测）

| 事实 | 位置 |
|---|---|
| 上游块除末块外均 **fire-and-forget**；末块 `dns_ask` 等 ack | `implant-cpp/src/transport/channel_dns.c` |
| ack 是 **A 记录**，携带 `checksum`（CRC32 of subdata） | `server/c2/dns.go` `handleDataFromImplant` |
| 服务端按 `msg.ID` 维护 `PendingEnvelope{Size, received, messages map[Start][]byte, complete}` | `server/c2/dns.go` |
| `complete = received >= Size`，其中 `received` 是**各块长度之和** | `PendingEnvelope.Insert` |

两个后果：

1. **中间块丢失不可见**：末块 ack 只说明"末块到了"，不说明前面的块是否到齐。
2. **`received` 之和 ≠ 覆盖**：同一 `Start` 重复到达会覆盖写入（幂等），但 `received`
   仍按长度累加，**重复块会把 `received` 推高**。极端情况下 `received >= Size` 而实际有洞。

第 2 条是既有缺陷，本提案顺带修正（见 §5）。

## 2. 提议

### 2.1 新增字段（`protobuf/dnspb/dns.proto`）

```proto
message DNSMessage {
    DNSMessageType Type = 1;
    uint32 ID    = 2;
    uint32 Start = 3;
    uint32 Stop  = 4;
    uint32 Size  = 5;
    bytes  Data  = 6;

    // v0.21：末块应答里的缺失区间（仅服务端 → 植入体，Type = MANIFEST）
    repeated MissingRange Missing = 7;   // 新 field number：老植入体按 proto3 规则忽略
}

message MissingRange {
    uint32 Start = 1;
    uint32 Stop  = 2;
}
```

- **只用新 field number**，老植入体解析时忽略未知字段 → 无需版本协商；
- `Type` 复用 `MANIFEST(6)`，避免新增枚举值（老端对未知枚举也安全，但复用更省字节）。

### 2.2 交互

```
植入体                                     服务端
  A  DATA_FROM_IMPLANT[0,153)   ─────────►  Insert（fire-and-forget）
  A  DATA_FROM_IMPLANT[153,306) ─────────►  Insert
  ...
  TXT DATA_FROM_IMPLANT[末块]   ─────────►  Insert → 计算缺口
                                ◄─────────  TXT DNSMessage{Type=MANIFEST, Missing=[...]}
  若 Missing 非空：只重发这些区间（每轮 ≤ 1 次，最多 2 轮）
  然后再发一次末块 TXT 确认；仍缺则走既有"整条重发"兜底
```

**末块用 TXT** 是必要的：A 记录的应答空间只有 4 字节（checksum），放不下区间列表。

### 2.3 上限与溢出

| 情形 | 服务端应答 |
|---|---|
| 无缺失 | `Missing` 为空（= 已完成） |
| 缺失 1–4 段 | 逐段列出 |
| 缺失 > 4 段 | **单段 `[0, Size)`** ——语义为"整条重发"，与既有兜底一致，无需新字段 |

TXT 记录可用空间约 180 字节（base64 后 255 以内），单段 ≤ 10 字节，4 段有充足余量。

### 2.4 重发预算

- 每轮只重发 `Missing` 里的区间；**最多 2 轮**；
- 2 轮后仍缺 → 记 WARN 并按既有路径整条重发**一次**；
- 全过程受 `dns_send_envelope` 既有的"整条重发一次"约束，不会无限放大。

## 3. 兼容矩阵

| 植入体 ↓ / 服务端 → | 老服务端（只回 checksum，A 记录） | 新服务端 |
|---|---|---|
| **老植入体** | 现状不变 | 末块仍是 A 查询 → 服务端按 A 应答（checksum），`Missing` 不会发出；行为不变 |
| **新植入体** | 末块改 TXT → 老服务端对 TXT 不返回记录 → 解析为空 → 视为"已确认"（与今天等价） | 完整缺失报告 |

**关键点**：新植入体必须把"TXT 应答解析失败/为空"当作**成功确认**（而不是失败），否则与老服务端配对时会退化成整条重发。这一条要写进 A3 的验收。

## 4. 服务端算法（A2）

```go
// 覆盖率由区间决定，而不是长度之和（同时修正 §1 的第 2 条缺陷）
func (p *PendingEnvelope) MissingRanges(max int) [][2]uint32 {
    // 1) keys 排序；2) 从 0 走到 Size，遇到空档即一段
    // 3) 合并相邻/重叠区间，超出 Size 的部分截断
    // 4) 若 len(ranges) > max，返回 [[0, Size]]
}
```

`Insert` 改为：

```go
p.messages[dnsMsg.Start] = data
p.complete, p.covered = coverage(p.messages, p.Size)   // 区间覆盖，不再用长度之和
```

新增单测：重叠块、乱序块、超 Size 块、缺口 > max 段。

## 5. 顺带修正：`complete` 的判定

现在的 `received >= Size` 在**重复块**场景下会误判完成（重复累加）。改为"区间覆盖 == Size"：

- 行为变化：以前可能"提前完成"并转发一个中间有洞的信封（服务端解包会失败），现在会等齐；
- 对现有用例无影响（正常路径没有重复块）；新增两个单测覆盖重复/重叠。

这条要在 A2 里**单独一个提交**，便于回滚。

## 6. 夹具与验收（A4/A5）

夹具新增 `STUB_DROP_UPSTREAM_BLOCK=<start[,start...]>`：对指定 `Start` 的上传**不插入、不应答**，
模拟"在传输中丢失"。stub 同时实现 §2.3 的缺失报告，使 §3 的四象限都能在离线环境验证。

| 用例 | 期望 |
|---|---|
| 丢 1 个中间块 | 消息完成；stub 侧看到该块被重发 1 次 |
| 丢 3 个中间块（≤ 4 段） | 消息完成；重发 3 次 |
| 丢 > 4 段 | 服务端回 `[0,Size)` → 整条重发一次后完成 |
| 新植入体 + 老行为（TXT 空应答） | 视为确认，**不**触发整条重发 |
| 重复块 | 不误判完成（§5） |

## 7. 风险

| 风险 | 应对 |
|---|---|
| 末块改 TXT 与老服务端不兼容 | §3 明确"空应答视为确认"；先用 stub 的"老行为"模式验证 |
| 服务端 `Missing` 计算错（区间合并 bug） | 独立函数 + 4 个单测（重叠/乱序/超界/>max） |
| 改 `complete` 判定影响面 | 单独提交；三平台 `ctest` + 四通道 soak 必须全绿 |
| TXT 空间不足 | 上限 4 段 + `[0,Size)` 兜底；实测 TXT 负载上限约 180 字节 |

## 8. 落地顺序

1. A2-a：`MissingRanges` + `coverage` 纯函数 + 单测（**不动协议**）；
2. A2-b：末块 TXT 应答携带 `Missing`（服务端开始发送，植入体尚未使用 → 无行为变化）；
3. A3：植入体解析并只重发缺块；
4. A4/A5：夹具与门禁用例。

前两步合并后老植入体行为完全不变——这保证了跨仓合并期间**任何一侧单独上线都不会破坏现状**。
