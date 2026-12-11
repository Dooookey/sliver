# 103 · 对齐官方命令面的深度规划（严格串行）

> 输入（2026-12-11 第二轮确认）：
> 1. 植入体以**管理员**运行（提权/服务/注入的成功路径可验收）；
> 2. 远程桌面走方案 A（内置 VNC），**排在 63 条对齐之后**；
> 3. 验收**严格一条一条**：每条命令先 review → 测试 → 你验收通过，才进入下一条；
> 4. 可用 VMware（本机 `D:\VMware\vmrun.exe`，Workstation 17，当前 0 台运行）。
>
> 本文取代 `101` 的"波次制"，`101` 保留为方法说明书；`102` 保留为 7 项补实现的评估。

---

## 1. 官方命令面：69 条控制台命令的四类映射

官方控制台（你贴的 `help`）列出 **69 条命令**。它们并不都需要改植入体：

| 类别 | 条数 | 含义 | 我方工作量 |
|---|---|---|---|
| **A. 控制台本地** | 12 | 完全不发植入体 RPC | 抽查即可（确认不发 RPC） |
| **B. 客户端编排** | 9 | 由控制台用现有 RPC 组合完成 | 逐条验证编排依赖的 RPC 语义 |
| **C. 植入体 RPC（已有路由）** | 46 | 落到我们的 63 条路由表 | 主队列，逐条对齐 |
| **D. 植入体缺口** | 2 | `rportfwd`、`socks5` 需要新实现 | 新工作（不在 63 条里） |

### 1.1 逐条映射

| # | 控制台命令 | 类别 | 依赖（我方） | 现状 / 备注 |
|---|---|---|---|---|
| 1 | `ai` | A | — | 独立 TUI，需要模型配置 |
| 2 | `aka` | A | — | 别名管理 |
| 3 | `background` | A | — | 控制台状态 |
| 4 | `close` | A | — | 只关控制台 |
| 5 | `docs` | A | — | 内嵌文档 |
| 6 | `help` | A | — | — |
| 7 | `pivots` | A | — | 服务端 pivot 状态 |
| 8 | `rename` | A | — | 服务端改名 |
| 9 | `getpid` | A | — | 会话元数据 |
| 10 | `getuid` | A | — | 会话元数据 |
| 11 | `getgid` | A | — | 会话元数据 |
| 12 | `info` | A | — | 会话元数据 |
| 13 | `kill` | C | KillSession 4 | 已有 |
| 14 | `ping` | C | Ping 3 | 已有（P0） |
| 15 | `env` | C | Env 66 | 已有 |
| 16 | `extensions` | C | 90/91/92 | wasm 门控构建 |
| 17 | `registry` | C | 71/72/73/88/89/97/133 | 7 条 |
| 18 | `screenshot` | C | 47 | 已有 |
| 19 | `whoami` | C | 100 | 已有 |
| 20 | `cat` | B | Download 7（`RestrictedToFile`） | **我方忽略 `RestrictedToFile`**：`cat <目录>` 现在会返回目录标记而不是报错 |
| 21 | `head` | B | Download 7（`Start`/`Stop`/`MaxBytes`） | 已有字段，需验证边界 |
| 22 | `tail` | B | 同上 | 同上 |
| 23 | `edit` | B | Download + Upload | 需验证往返不破坏文件 |
| 24 | `hex-edit` | B | Download + Upload | 同上 |
| 25 | `backdoor` | B | Upload（服务端注入 shellcode 后上传） | 需验证植入体只做"写文件" |
| 26 | `cursed` | B | Upload/Execute/Download | Chrome 后渗透编排 |
| 27 | `dllhijack` | B | Upload + spawndll/服务 | 依赖注入四件套 |
| 28 | `psexec` | B | StartService 60 | 服务端远程服务创建，植入体只做 start-service |
| 29 | `cd` | C | 11 | — |
| 30 | `ls` | C | 5 | **缺 `timezone`/`timezoneOffset`** |
| 31 | `cp` | C | 127 | — |
| 32 | `download` | C | 7 | 目录下载/`MaxLines` 未实现 |
| 33 | `grep` | C | 129 | 递归/上下文行待对 |
| 34 | `memfiles` | C | 115/116/118 | Linux memfd 未实现 |
| 35 | `mkdir` | C | 16 | 不建父目录（官方 `MkdirAll`） |
| 36 | `mount` | C | 134 | — |
| 37 | `mv` | C | 98 | — |
| 38 | `pwd` | C | 12 | **W0，验收单已发** |
| 39 | `rm` | C | 14 | — |
| 40 | `upload` | C | 9 | 目录上传(tar.gz)/`FileName` 缺失 |
| 41 | `ifconfig` | C | 42 | 协议无 MTU/掩码 |
| 42 | `netstat` | C | 49 | — |
| 43 | `portfwd` | C | 80 + Tunnel 22 | 只有 dial |
| 44 | `rportfwd` | **D** | 无 | **新实现**（implant 监听 → 回连隧道） |
| 45 | `socks5` | **D** | 无 | **新实现**（Socks 消息族 + SOCKS5 握手 + 流控能力） |
| 46 | `execute` | C | 44 | — |
| 47 | `execute-assembly` | C | InvokeExecuteAssembly 34 | 只支持拒绝路径 |
| 48 | `execute-shellcode` | C | Task 2 | 已有（需验收编码器/`Pid`） |
| 49 | `migrate` | C | 37 | stub |
| 50 | `msf` | C | Task 2 | 同 execute-shellcode |
| 51 | `msf-inject` | C | Task 2（带 `Pid`） | 同上 |
| 52 | `shell` | C | 20 | 管道壳 |
| 53 | `sideload` | C | 38 | 只支持拒绝路径 |
| 54 | `spawndll` | C | 40 | 只有失败路径 |
| 55 | `ssh` | C | 86 | — |
| 56 | `wasm` | C | CallExtension 91 | 同 extensions |
| 57 | `chmod` | C | 109 | — |
| 58 | `chown` | C | 111 | — |
| 59 | `chtimes` | C | 113 | — |
| 60 | `getprivs` | C | 87 | — |
| 61 | `getsystem` | C | 32 | 需管理员（已具备） |
| 62 | `impersonate` | C | 26 | 需 token |
| 63 | `make-token` | C | 64 | 需真实账号 |
| 64 | `rev2self` | C | 31 | — |
| 65 | `runas` | C | 28 | 需凭据 |
| 66 | `procdump` | C | 24 | — |
| 67 | `ps` | C | 18 | — |
| 68 | `services` | C | 60/62/63/130/131/132 | 6 条 |
| 69 | `terminate` | C | 45 | — |

**两个新缺口（D）**：`rportfwd`、`socks5`。其余 67 条都在现有 63 条路由 + 控制台本地范围内。

---

## 2. 严格串行流程（替代波次）

每条命令走同一个状态机，**上一条没到 `已验收`，下一条不开工**：

```
待对齐 → 差异报告 + 验收单（你 review） → [你确认验收单] → 实现 + 双端构建 + 断言
      → 自测证据（harness 标记 + ctest） → [你测试] → PASS → 合入(97/66/账本) → 下一条
                                            └ FAIL → 回到差异报告
```

### 2.1 每条命令我交给你的东西（固定格式，见 `104-acceptance-pwd.md`）

1. **差异报告**：官方三处实现（implant handler / server rpc / client command）摘录 + 我方现状 + 逐条差异 + 是否需要改协议字段。
2. **验收单（7 段式）**：① 会话与前置 ② 技术对照（RPC 字段）③ **命令与参数（可直接复制）**
   ④ **验收对照表：逐字期望输出 + 判定标准 + 实测回填列** ⑤ 反例与错误文本 ⑥ 不通过时的定位 ⑦ 判定。
   验收单必须以"能直接粘进控制台的命令 + 参数"为单位，不能只写"验证绝对路径"。
   命令名与参数个数要对照 `client/command/**` 的 cobra 定义逐条核对（例如 set/unset 是 `env` 的子命令，
   不是顶层 `setenv`/`unsetenv`）。
3. **自测证据**：`inject-config-selftest` 的该命令标记输出（双端能跑的另有 WSL ctest 结果）。
4. **回填位**：`PASS` 或 `FAIL <条号> <你看到的原文>`。

### 2.2 我的 review 自查清单（每条都要过，不过不交给你）

- [ ] 请求/响应字段与官方 proto 一致（编号、可选性、默认值）
- [ ] 错误文本与官方语义一致，且能定位到"哪条命令、哪个参数"
- [ ] 异步/同步语义一致（`Async`/`TaskID`、谁回包、回包类型）
- [ ] Windows 与 Linux 行为都写清；不支持的一侧走 dispatcher 的 `unsupported on this platform`
- [ ] 断言检查的是事实（字段/字节/前后对比），不是"没报错"
- [ ] 不改变其他命令的行为（改动面只在该命令 + 必要平台层）
- [ ] 双端构建通过（msvc + WSL `-Werror`），`check-ascii` / 前向声明 / 分层检查通过

---

## 3. 串行队列（65 个植入体条目 + 9 个编排 + 12 个抽查）

顺序按"先验证流程 → 被依赖的先做 → 高频 → 有已知缺口 → Windows 专属 → 新缺口"。

| 序 | 条目 | 类型 | 已知缺口 | 轮次 |
|---|---|---|---|---|
| 1 | `pwd` | C | — | 1（验收单已发） |
| 2 | `cd` | C | — | 1 |
| 3 | `env` / `setenv` / `unsetenv` | C | 子进程可见性已断言 | 1 |
| 4 | `ls` | C | **timezone/timezoneOffset 缺失** | 2 |
| 5 | `cat`（Download.`RestrictedToFile`） | B→C | **`RestrictedToFile` 被忽略** | 1 |
| 6 | `head` / `tail`（Download 区间） | B→C | `Start`/`Stop`/`MaxBytes` 边界 | 1 |
| 7 | `download` | C | 目录下载/`MaxLines` | 2 |
| 8 | `upload` | C | 目录上传(tar.gz)/`FileName` | 2 |
| 9 | `edit` / `hex-edit` | B | 往返完整性 | 1 |
| 10 | `mkdir` | C | 父目录（官方 `MkdirAll`） | 1 |
| 11 | `rm` | C | — | 1 |
| 12 | `cp` / `mv` | C | — | 1 |
| 13 | `chmod` / `chtimes` / `chown` | C | Windows 语义 | 1 |
| 14 | `grep` | C | 递归/上下文/二进制 | 2 |
| 15 | `ps` | C | 字段齐全度、性能 | 1 |
| 16 | `terminate` | C | `Force` | 1 |
| 17 | `procdump` | C | `Timeout` | 1 |
| 18 | `execute` / `execute-windows` | C | ① 客户端 `-c` 会被当未知 flag 吞掉，需 `--`；② 子进程 stdin 是常开管道（官方是 /dev/null），读 stdin 的子进程会阻塞到 60 s 超时 | 1–2 |
| 19 | `shell` + PTY 重构 | C | **ConPTY/PTY（含 `shell-resize`）** | 4 |
| 20 | `execute-shellcode` / `msf` / `msf-inject` | C | Task 编码器/`Pid` | 1 |
| 21 | `ssh` | C | sshpass | 1 |
| 22 | `migrate` | C | stub → 注入 | 2 |
| 23 | `spawndll` | C | 成功路径 | 2 |
| 24 | `sideload` | C | 远程注入 | 2 |
| 25 | `execute-assembly` | C | fork&run | 2 |
| 26 | `ifconfig` / `netstat` / `mount` | C | — | 1 |
| 27 | `portfwd` | C | bind 模式 | 1 |
| 28 | `rportfwd` | **D** | 新实现 | 2 |
| 29 | `socks5` | **D** | 新实现 | 3 |
| 30 | `whoami` / `getprivs` / `rev2self` | C | — | 1 |
| 31 | `make-token` / `impersonate` / `runas` | C | 需真实账号 | 2 |
| 32 | `getsystem` | C | 需管理员（已具备） | 2 |
| 33 | `registry` ×7 | C | `read-hive` 成功路径 | 1～2 |
| 34 | `services` ×6 | C | 需管理员（已具备） | 1～2 |
| 35 | `memfiles` ×3 | C | Linux memfd；Windows 保持不支持 | 1 |
| 36 | `extensions` ×3 / `wasm` | C | wasm 门控构建 | 1 |
| 37 | `screenshot` / `reconfigure` / `kill` / `ping` | C | 多显示器；参数面 | 1 |
| 38 | `backdoor` / `cursed` / `dllhijack` / `psexec` | B | 依赖前面几条 | 1（每条） |
| 39 | A 类 12 条 | A | — | 抽查 1 次（确认不发 RPC） |

**轮次合计**：约 **75～85 轮**（实现+双端构建+证据），外加 **65 次你的逐条验收**。
日历进度 ≈ 你的验收节奏 × 条目数；我这边每条命令交付"差异报告+验收单"平均 1 轮。

---

## 4. 两个新增缺口的实现要点

### 4.1 `socks5`（新实现，**5 轮**；流控要做，能力位要上报）

- 官方消息族：`Socks{TunnelID=8, SessionID=9, Capabilities=10}`、`SocksData{Data=1, CloseConn=2, Username=3}`；
  能力位含 `IMPLANT_CAPABILITY_SOCKS_FLOW_CONTROL_V1=4`。
- 植入体侧要做：SOCKS5 握手（无认证/用户名密码）、`CONNECT`（IPv4/域名/IPv6）、双向转发；每个 TCP
  连接映射到一条隧道流。
- **流控（你已决定要做）**：按官方 `FLOW_CONTROL_V1` 的窗口语义实现——每条连接维护接收窗口，
  窗口耗尽时暂停从本地 socket 读、向对端回信用窗口；窗口恢复后续传。**上报该能力位之前必须能用**，
  否则服务端会按流控发送而植入体不按窗口回收 → 连接卡死。
- 拆成 5 个子步：① 握手+CONNECT（1 轮）② 双向转发与关闭（1 轮）③ 窗口记账/信用回收（1 轮）
  ④ 能力位上报名与背压联调（1 轮）⑤ 双端验收（1 轮）。
- 验收：`socks5 start` → 本机 `curl --socks5 127.0.0.1:1080 http://<靶机内网地址>` 通；再跑
  `curl --limit-rate` 大文件传输，确认窗口/背压不卡死。

### 4.2 `rportfwd`（新实现，2 轮）

- 官方：`Tunnel` 消息内嵌 `RPortfwd`；语义是**植入体监听**目标端口，把入站连接经隧道送回服务端（服务端侧再连到操作员指定的目标）。
- 植入体侧：监听（`sliver_tcp_listen` 目前没有！需要新增平台函数）、accept 循环、每条连接开一条隧道流、双向 relay、关闭与错误上报。
- 验收：`rportfwd add -b 0.0.0.0:8080 -r 127.0.0.1:80` → 从靶机所在网段访问 `http://<靶机>:8080` 能到服务端侧的 80。

---

## 5. 优化清单（跟随对应命令，不单独排期）

| 优化 | 归属命令 | 现状 | 目标 |
|---|---|---|---|
| `SERVICES` 列表慢 | services | 每条服务 `OpenService`+3 次查询，256 条要数秒 | 只查一次 `EnumServicesStatusEx` 的字段 + 懒加载 details |
| `PS` 开销 | ps | 每进程 `OpenProcess`×2 + PEB 读取 + 令牌查询 | 批量/延迟取 CmdLine，按需 |
| 大目录 `LS` | ls | 回复受 `SLIVER_LS_MAX_ENTRIES` 与传输预算裁剪 | 明确截断提示 + 分页（若协议允许） |
| 下载上限 | download | 单条消息 6 MiB 上限 | 与官方对齐（官方也是单条），把截断说明写清 |
| 栈占用 | services/registry | handler 内 64 KiB 数组 | 移到堆或缩小上限 |
| 注入体积 | 注入四件套 | 无 | 复用同一套 RPC/spawn 代码，避免四份 |
| 产物大小 | 全局 | 约 870 KiB | 每加一个子系统都过 size gate，设预算告警 |
| 重连/心跳 | reconfigure | 只改间隔 | 对齐官方的 jitter/失败上限参数面 |

---

## 6. VM 能力（已实测）

| 项 | 结论 |
|---|---|
| VMware 是否可用 | **可用**：`D:\VMware\vmrun.exe`，Workstation 17.0.0（20800274）；`vmnat`/`vmnetdhcp`/`vmware-authd` 在跑；VMnet8(NAT) 已启用；当前 **0 台 VM 运行** |
| 我能做 | `vmrun start/stop/reset/suspend`、`list`、`snapshot/revert`、`captureScreen`（我能读 PNG）、`copyFileFromHostToGuest`/`FromGuestToHost`、`runProgramInGuest`（需 guest 凭据 + VMware Tools） |
| 我不能做 | 看/点 GUI（除非 `captureScreen`）；操作另一台物理机上的 VM |
| 需要你提供 | `.vmx` 路径（已给：`F:\Windows10-x64-免杀测试环境（金山毒霸）\...vmx`，**当前正在运行**）、**一个非空密码的 guest 账号**、是否装了 VMware Tools、网络模式、是否允许我在 guest 里执行任意命令 |
| 已实测的阻塞点 | ① 空密码被拒：`Error: 客户机操作系统不支持空密码`；② 用 `Dokey/123465` 仍被拒：`Invalid user name or password for the guest OS`（`Dokey` 与 `.\Dokey` 都试过）。启动/关机/快照/截图不需密码，**guest 内执行与文件复制需要可用的本地账号密码**（并确认 VMware Tools 在运行） |
| 用途（不替代你的验收） | ① 每条命令交付前我先在干净快照上自跑一遍，把失败挡在你前面；② 复现你的 FAIL；③ VNC 扩展阶段用 `captureScreen` 做画面比对 |

**注意**：VM 里跑植入体会触发"同一台机器上两个服务端/两个植入体"的混淆，所以快照要按
"Windows 验收快照"和"Linux 验收快照"分开，并且 VM 只用于**我的预验收**，你的验收仍在真机/WSL 上。

---

## 7. 风险与需要你确认的事

| # | 风险/决策 | 说明 |
|---|---|---|
| R1 | `socks5` 流控能力位 | 若上报支持却不实现流控，服务端会按窗口发送导致卡死；我默认**不上报**该能力位，除非你要 |
| R2 | `rportfwd` 需要新增监听 API | 平台层目前只有 connect；新增 `sliver_tcp_listen/accept` 会影响两个平台 |
| R3 | ConPTY 与 Win7 | 动态加载 + 管道壳降级，`_WIN32_WINNT` 保持 0x0601 |
| R4 | 注入类跨位数 | 32 位目标要 32 位 payload；验收矩阵先同位数 |
| R5 | 管理员环境 | 已确认；但 `getsystem`/服务/`read-hive` 仍需 SYSTEM 或特定权限才能验"成功" |
| R6 | 你的验收节奏 | 严格串行意味着总时长 ≈ 条目数 × 你的单条验收时间；我按"你验 N，我做 N+1 的差异报告"并行 |
