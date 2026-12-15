# 112 - P1-3 `--background` 设计（下载/上传后台传输）

> 2026-12-15。目标：命令立即回提示符，传输在**客户端进程内**后台逐片推进；
> 需要可查进度、可看成功/失败、可取消，且多平台（Win/Linux）+ session/beacon 一致。

## 1. 用法

```text
download --background big400.bin D:/out.bin
upload   --background big300.bin re_up300.bin
transfers                 # 列出所有后台传输（进行中 + 最近完成/失败）
transfers 3               # 详情：一条传输的状态、字节数、速度、错误
transfers --cancel 3      # 取消（可选）
transfers --clear         # 清除已结束记录
```

## 2. 后台传输注册表（`client/console` 新文件）

```go
type Transfer struct {
    ID      int
    Kind    string    // download / upload
    Target  string    // session/beacon 名称
    Remote  string
    Local   string
    Total   int64
    Done    int64
    State   string    // running / completed / failed / cancelled
    Err     string
    Start   time.Time
    End     time.Time
}
```
- 进程内全局注册表（带锁），ID 自增；**状态与结果保留**到 `transfers --clear`；
- 进度回调（每片/每 ~1 s 更新 `Done`），不向控制台逐片打印（避免刷屏）。

## 3. 进度查看（回答"怎么查看进度"）

- `transfers` 表格：`ID | KIND | STATE | PROGRESS | SPEED | TARGET | REMOTE -> LOCAL`
  - `PROGRESS` 形如 `131072000/419430400 (31%)`，`STATE` 为 running/completed/failed；
- `transfers <id>`：详情（起点/总大小/已完成/耗时/平均速度/错误文本/远端与本地路径）；
- 没有"实时刷新"屏幕：需要时重复 `transfers` 即可（不做全屏 TUI，避免影响现有控制台输出）。

## 4. 成功/失败提示（回答"怎么提示"）

- **完成时**由后台 goroutine 打印一行（使用现有 `con.PrintSuccessf/PrintErrorf`）：
  - `[+] Background download #3 complete: big400.bin -> D:/out.bin (419430400 bytes, 2.1 MiB/s)`
  - `[!] Background download #3 failed: <错误文本>`（同样一行，`#3` 可在 `transfers` 中复查）
- 即使提示被后续输出顶掉，记录仍在注册表里，`transfers` 可随时查状态与错误。
- 不在提示里重复打印逐片进度（避免与提示符交错）。

## 5. 关键实现点

| 点 | 约定 |
|---|---|
| 并发 | `--background` 时命令校验参数后立即 `go func()`，**不**复用前景的 `signal.NotifyContext`（前景 Ctrl+C 不应杀掉后台任务）；后台用 `context.Background()`，靠 `transfers --cancel` 取消 |
| 与 `--resume` 组合 | 先做远端大小判断（与 P1-2 同一路径），再进后台传 |
| beacon | 后台等待 beacon task 的方式与前景一致（`waitBeaconTask`），只是不打印逐片 |
| 流控 | 同一时间允许多个后台传输？先限制 **同目标同文件同一时刻只有一个**（重复启动时报错） |
| 输出顺序 | 完成行只是一个原子 `Print*` 调用；控制台提示符可能重排，属已知限制 |

## 6. 门禁（按 `110`）

- 改动层：`client/**`（新注册表 + 两个命令的 flag + 新 `transfers` 命令），**不碰** `src/rpc`/`src/proto`；
- 必测基线：**AUTO-1**、**S-HTTP-1**（下载 1 MiB/上传 32 MiB）、**B-HTTP-1**（上传 + 下载 1 MiB 片）、**S-MTLS-1**、**B-MTLS-1** 抽查；
- 回滚：单提交 `git revert`。

## 7. 实现状态（2026-12-15）

已按本设计实现：`client/console/transfers.go`（注册表）、`client/command/filesystem/transfers.go`（命令）、`download.go`/`upload.go` 分片循环接入 `bg *console.Transfer`。
已确认的实现选择：完成/失败打印一行（带 `#ID`）；`--background` 同时支持 download 与 upload；`transfers` 名称与参数照 §1。
已知限制：`--recurse` 与 `-c 0` 仍走前景；同目标同文件重复后台启动报错；`transfers` 无实时刷新（重复执行看最新值）。
