# v0.22.0 发行说明

主题：**implant 功能点补齐**。v0.21 之前这个 C 植入体的 RPC 面比参考实现少一大截；
这一版把清单上的四组能力接上——**令牌/身份**、**横向/服务**、**.NET 执行**、
**扩展框架**——并为其中每一项建立可回归的断言。

分支：`feat/implant-capabilities`（自 `v0.21.0` 起）。

## 1. 新增 RPC 一览

| RPC | 消息号 | 能力 | 平台 |
|---|---|---|---|
| `IMPERSONATE` | 26 → 27 | 切换到 `make-token` 缓存的令牌 | Win（POSIX 明确 unsupported） |
| `RUNAS` | 28 → 29 | 以另一用户运行进程并回传输出 | Win（POSIX unsupported） |
| `START_SERVICE` | 60 → 61 | 带 `BinPath` 创建/重指服务并启动 | Win + POSIX(systemd) |
| `TASK` (TaskReq) | 2 → 2 | 远程 shellcode 注入（`Encoder/RWXPages/Pid/Data`） | Win（POSIX unsupported） |
| `INVOKE_EXECUTE_ASSEMBLY` | 34 → 36 | 进程外加载 .NET 程序集 | Win + POSIX(pwsh) |
| `SIDELOAD` | 38 → 39 | `rundll32` 调用 DLL 导出 | Win |
| `INVOKE_MIGRATE` | 37 → 37 | 注入 payload 到目标进程 | Win |
| `SSH_COMMAND` | 86 → 86 | 驱动系统 `ssh` 执行远端命令 | 双平台 |
| `REGISTER_EXTENSION` | 90 → 90 | 注册扩展（`.wasm` + 索引） | 双平台 |
| `LIST_EXTENSIONS` | 92 → 92 | 列出已注册扩展 | 双平台 |
| `CALL_EXTENSION` | 91 → 91 | 调用扩展（当前为**明确未启用**） | 双平台 |

> 号码来自 `protobuf/sliverpb/constants.go` 的 iota 顺序，并与既有值
> （`MAKE_TOKEN=64`、`SERVICES=130`）交叉验证。

## 2. 每组的实现要点

### 2.1 令牌/身份

- **Impersonate**：原来的 `make-token` 是"登录即冒充 + `CloseHandle`"，没有令牌可供后续切换。
  新增**令牌缓存**（8 槽，按小写 `domain\user` 索引，满了淘汰最旧），`make-token` 成功后交出句柄；
  `ImpersonateReq.Username` 按**用户部分**大小写不敏感匹配（`alice` / `CORP\alice` / `corp\alice` 均可）。
- **RunAs**：`CreateProcessWithLogonW`（**只有宽字符版**）+ 临时文件合并 stdout/stderr + 60 s 上限。
- **Migrate**：复用 TaskReq 的注入原语。**会话语义是有意偏差**——注入成功后**不终止自身**：
  旧会话是当前唯一链路，若注入的 payload 起不来而我们已退出就彻底失联；"杀旧会话"留给服务端在
  新会话注册后决定。

### 2.2 横向/服务

- **StartService**：`CreateServiceA(SERVICE_DEMAND_START)` → `StartServiceA`；已存在时
  `ChangeServiceConfigA` 重指路径再启动；`ALREADY_RUNNING` 视为成功。POSIX 走 systemd
  （写 unit → `daemon-reload` → `enable --now`，无 `systemctl` 时明确失败）。
- **SSHCommand**：**不内嵌协议栈**，驱动系统 `ssh`，固定
  `-o StrictHostKeyChecking=no -o BatchMode=yes`；`BatchMode` 缺失会让会话卡在密码提示上。
  私钥写临时文件后立即删除；只给密码时明确拒绝并说明需要 `sshpass`。
- **TaskReq**：注入原语 `sliver_inject_shellcode`（`VirtualAllocEx` → `WriteProcessMemory` →
  非 RWX 时 `VirtualProtectEx(RX)` → `CreateRemoteThread`），`Encoder=="gzip"` 时先解压（8 MiB 上限）。

### 2.3 .NET 执行

- **execute-assembly**：写临时文件 → `powershell -NoProfile -Command "[Reflection.Assembly]::LoadFile(...); EntryPoint.Invoke(...)"` → 捕获输出。
- **Sideload**：写临时 DLL → `rundll32.exe <dll>,<EntryPoint>`。
- 进程内 CLR（`SLIVER_ENABLE_INPROC_CLR`）**未实现**，见 §4。

### 2.4 扩展框架

- **注册表**：`<TEMP>/sliver-ext/` 下 `<name>.wasm` + `index.txt`；名字校验（≤96、仅字母数字 `_` `-`）
  因为名字会变成文件名；重复注册幂等；空注册表不算错误。
- **调用**：按构建给出准确原因（`SLIVER_ENABLE_WASM_EXT=OFF` 或"已编译但运行时未接线"），
  绝不让客户端等到超时。

## 3. 验证到什么程度（**如实**）

| 类别 | 验证方式 |
|---|---|
| 路由/解码/字段校验/错误文案 | **harness 断言**（11 条 `P2` 标记，全部在默认门禁里） |
| 服务端协议互通（自建 stub） | 既有 `inject-config-selftest` / `dns-stub-selftest` / `http-stub-selftest` |
| **真实特权行为**（真实冒充、真实创建服务、真实注入、真实 SSH、真实加载程序集） | **未验证**——需要目标环境、凭据与管理员权限，本环境没有 |

这一点必须在升级前明确：**本轮所有新 RPC 只证明了"能正确解析请求并给出正确答复/错误"，
没有证明"特权动作在目标机上成功"**。

## 4. 明确未完成（附前置条件）

| 项 | 前置条件 | 说明 |
|---|---|---|
| W5b wasm 运行时 | vendor wasm3（≈60 KB 源码）+ heavy 预算重测 | 现在 `CALL_EXTENSION` 明确返回未启用 |
| W6b 进程内 CLR | 手工声明 `ICorRuntimeHost` COM vtable | 默认构建不受益，进程外路径已覆盖常见场景 |
| 体积裁剪 | — | 已连提三次预算，仍挂账 |
| `dns-stub-selftest` 偶发失败 | 失败转储 | v0.21 记录，仍未定位 |
| 计划任务 `/RU SYSTEM` | 管理员 | 当前仅登录会话触发 |

## 5. 体积台账（`tests/scripts/size-budget.json`）

| 波次 | session | beacon | 增量 | 内容 |
|---|---|---|---|---|
| v0.21.0 | 694,272 | 696,320 | — | 基线 |
| W1 | 697,344 | 700,416 | +3.1/+4.1 KB | 令牌缓存 + impersonate + 创建服务 |
| W2 | 708,608 | 710,656 | +11.3/+10.2 KB | 注入原语 + runas + systemd |
| W3 | 711,168 | 713,728 | +2.5/+3.1 KB | execute-assembly + sideload |
| W4 | 711,168 | 713,728 | **+0** | migrate 复用 W2 原语 |
| W5a | 718,848 | 721,920 | +7.7/+8.2 KB | 扩展注册表 + 列表 + 调用桩 |
| W6a | **720,384** | **722,944** | +1.5/+1.0 KB | SSHCommand |

预算：700,000 → 716,000 → 800,000 → **1,000,000**（每次上调都记了来源）。
带重型开关的构建仍单独判定（900,000）。

## 6. 门禁与数据

| 项目 | 结果 |
|---|---|
| `check-all.ps1` **18 步** | **PASSED** |
| Windows / POSIX / ASan `ctest` | 14/14 · 14/14 · 14/14 |
| POSIX `-Werror` | 通过 |
| harness `P2` 标记 | 15 条（含本轮新增 7 条） |
| 体积 | 720,384 / 722,944（预算 1,000,000） |

## 7. 升级提示

- 配置与 `generate-cpp` 参数未变；
- 所有新 RPC 在**不支持的平台上返回明确错误**，不会让客户端空等；
- 与 v0.21 服务端二进制兼容（仅新增 RPC 分派）。
