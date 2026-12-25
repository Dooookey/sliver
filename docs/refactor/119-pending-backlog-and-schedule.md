# 119 - 待实现 / 待优化项汇总与排期（2026-12-25，WireGuard A–D 收口后）

> 口径：以 `104`（逐条验收单）、`97`（问题收口）、`114`（状态总表）、`111`（P1–P3 计划）、`118`（WG 设计与限制）、
> `64`（历史挂账，v0.27 基线，部分已过期）为准，去重后按「现在是否还缺」筛选。
> 已完成项（wg-*、grep 残留、mkdir、extensions、execute-shellcode/msf、portfwd 等）不再列入排期；
> `portfwd` 的“仅 dial”与上游 Go `PortfwdReqHandler`（dial-only）一致，**不属于缺口**。

## 1. 待实现 / 待优化项清单

| ID | 项 | 类别 | 来源 | 优先级 | 预估 | 前置 / 依赖 | 验收判据 |
|---|---|---|---|---|---|---|---|
| P-A1 | 免杀阶段：implant 生成物全量去 CRT（无 CRT / minicrt）；完成后复测 **MSVC `migrate`** | 构建/免杀 | `111 §4`、`97 #94`、`104 §52` 注 | P1（免杀阶段启动后） | 3–5 人日 | 操作者启动免杀阶段；需 PC 端 PE 校验工具 | 产物 `GuardFlags==0`、`TLS (0,0)`；VM 复测 `migrate`（MSVC）出现新 session；Windows 全量命令基线回归；MinGW 现行 PASS 不回退 |
| P-A2 | `dns` 传输复验 | 传输 | `114` C 区、`111 P2-2` | P2（受阻） | 0.5–1 人日（若环境可用） | 干净 DNS 环境：server 监听器能响应、官方 Go 植入体同环境可上线 | `104` dns 9–12 矩阵（session+dns PASS） |
| P-B1 | 客户端：上传 `Ctrl+C` 即时中断（与下载对齐） | 客户端 UX | `111`、`97 #64`、`114` C 区 | P3 | 0.5 人日 | 无 | 上传中 Ctrl+C 立即停止、无残留 goroutine；`S-HTTP-1`/`B-HTTP-1` 回归 |
| P-B2 | 客户端：`--dry-run`（只校验分片计划不发包） | 客户端 | `111 P3`、`114` C 区 | P3 | 0.5 人日 | 无 | dry-run 输出计划且不发包（测试/人工均可判） |
| P-B3 | 客户端：beacon 速度显示 | 客户端 UX | `114` C 区 | P3 | 0.5 人日 | 无 | beacon 传输时控制台显示速率（与 session 对齐） |
| P-B4 | harness `-Beacon` 夹具对齐 | 测试 | `111 P3`、`114` C 区、`64` | P3 | 0.5 人日 | 无 | `AUTO-1` 通过且夹具与真实服务端流程一致（不简化桩） |
| P-C1 | WG 硬化：cookie reply（type 3）/ MAC2 处理 | WG 传输 | `118 §3`（未做） | P2（生产健壮性） | 1.0 人日 | 无 | 服务端 under-load（cookie 回复）时 `wg://` 握手仍成功；`test_wg_noise`/`wg_bootstrap` + 真机 wg 会话回归 |
| P-C2 | WG 硬化：重放窗口（recv 计数器/重放过滤） | WG 传输 | `118 §3`（未做） | P3 | 0.5 人日 | 无 | 重放旧 transport 包被丢弃（单测/对拍向量）；正常会话不受影响 |
| P-C3 | WG 硬化：`wg_tcp` 乱序缓存 / window scale 评估（SACK/时间戳可选） | WG 传输 | `wg_tcp.h` 注释（已知限制） | P3 | 1.0–1.5 人日 | 无 | 乱序段不再依赖对端重传（或明确评估后记录不做的理由）；wg 基线回归 |
| P-C4 | `wg-socks` 失败回包细节：发送 0x05 应答并 flush 后再关闭（当前失败即 RST） | WG 打磨 | D-2 实现记录 | P3 | 0.5 人日 | 无 | 不可达目标时代理客户端收到 SOCKS 失败应答（而非仅 reset）；成功路径不变 |
| P-D1 | wasm：memfs 真正的层级目录（父子关系 / fd_readdir 语义） | 扩展运行时 | `64 §1`（需核对现状） | P3（评估） | 1–2 人日 | 需确认当前仍缺 | memfs 目录层级读写测试通过；`wasm ls` 输出层级正确 |
| P-D2 | 扩展产物落盘命名冲突（同名文件互相覆盖） | 扩展运行时 | `64 §1` | P3（评估） | 0.5 人日 | 无 | 两个扩展写同名文件不互相覆盖（按调用隔离）；回归 `extensions`/`wasm` |
| P-D3 | wasm 扩展的 POSIX 覆盖核对（`SLIVER_ENABLE_WASM_EXT` 在 POSIX 构建的开关与测试） | 扩展运行时 | `64 §1`（可能已被 Linux wasm 验收覆盖） | P3（核对） | 0.25 人日 | 无 | 明确 POSIX（zig）构建开关状态；如缺则补构建开关 + Linux wasm 验收 |
| P-E1 | `dns-stub-selftest` 偶发失败根因 | 测试稳定性 | `64 §4` | P3（nightly） | 0.5 人日 | 失败转储保留 | 复现或给出无法复现的长期观测结论（nightly 记录） |
| P-E2 | DNS 分块大小自适应（当前固定 182B） | 传输优化 | `64 §4` | P3 | 0.5 人日 | DNS 环境可用（P-A2） | 小 MTU 环境可传输（或文档记录不做） |
| P-E3 | CDN / 前置代理下的真实 IP（recon 能力，C 侧未实现） | 新功能 | `64 §4` | P3（评估） | 1–2 人日 | 需明确产品口径 | 能力调研 + 可行性结论（不默认实现） |
| P-F1 | 重连路径（C3）不稳定：断链后植入体重试/退避窗口与 harness 等待对齐 | 稳定性 | `64 §6` | P3（默认关闭） | 1 人日 | 需先复现 | 复现脚本可稳定走到 `RECONNECT ok: round 3`；否则保持关闭并记录 |
| P-F2 | 命令参数覆盖度盘点（服务端参数 vs C 端实现，逐命令对照） | 质量/文档 | `64 §6` | P3 | 0.5–1 人日 | 无 | 输出对照表并把差异登记到 104/97 或本文件 |
| P-F3 | `StartService` 真实效果验证（当前契约级） / 计划任务 SYSTEM 运行验证（需管理员） | 验收补强 | `64 §3` | P3（验收环境依赖） | 0.5 人日 | 管理员权限、真实服务/计划任务 | 104 新增验收记录（真实创建+启动成功；SYSTEM 任务成功） |
| P-F4 | 体积复盘（当前按操作者要求延后） | 非功能 | `64 §5` | P3（延后） | 0.5 人日 | 操作者要求 | 给出拆分/裁剪选项与取舍结论 |
| P-G1 | B 区 8 项补真机验收单或文档认领：`EXECUTE-CHILDREN`、`EXECUTE-WINDOWS`、`CONCURRENCY`、`RECONFIGURE`、`TASK`、`REGEXT-OS`、`REGEXT-INIT`、`EXT-REJECT` | 验收/文档 | `114` B 区 | P3 | 0.5 人日 | 无（以现有 harness 输出 + 真机补测为准） | 8 项进入 104 验收记录（或明确记录“仅 harness 可验、无真机面”） |
| P-G2 | 文档债：`64-known-debts.md` 内容在磁盘上为乱码（编码损坏），需修复并复核条目现状 | 文档 | 本次检索发现 | P3 | 0.25 人日 | 无 | 文件可读（UTF-8），过期条目标注“已解决/已核对” |

## 2. 排期（建议）

> 起算 2026-12-26（周五）。人日为估，按「先收口、再低风险小项、后硬化、再大阶段」排序。

| 波段 | 日期（建议） | 内容 | 人日 | 出口标准 |
|---|---|---|---|---|
| W0 | 2026-12-25（已做） | 收尾：文档、最终门禁（WSL ctest 21/21、MinGW、MSVC、Go server）、tag `cpp-wg-transport-pass` | — | 已完成 |
| W1 | 12-26 | P-G1（B 区 8 项验收/认领）+ 114 C 区过期行刷新 + 97 补 #114–#124 记录 + P-G2（修 64 编码） | 1.0 | 文档一致；无代码变更；门禁仍绿 |
| W2 | 12-27 ～ 12-29 | P-B1 上传 Ctrl+C、P-B2 `--dry-run`、P-B3 beacon 速度、P-B4 `-Beacon` 夹具 | 2.0 | `AUTO-1` + `S-HTTP-1`/`B-HTTP-1` 真机回归；ctest 绿 |
| W3 | 12-30 ～ 01-04 | WG 硬化：P-C1 cookie/MAC2、P-C2 重放窗口、P-C3 wg_tcp 乱序/选项评估、P-C4 socks 失败应答 | 3.0–3.5 | `wg_noise`/`wg_bootstrap` 单测 + 一条真机 wg 基线（ping、空闲 5 分钟、wg-portfwd、wg-socks）回归 |
| W4 | 01-05 ～ 01-09（需操作者启动免杀阶段） | P-A1 无 CRT/minicrt 全量 + MSVC `migrate` 复测 + Windows 全量命令基线 | 3–5 | PE `GuardFlags==0`、`TLS (0,0)`；MSVC `migrate` PASS；基线不回退 |
| W5 | 环境可用时（插空） | P-A2 DNS 复验；顺带 P-E2 DNS 分块自适应（DNS 环境可用时） | 0.5–1.0 | dns 9–12 矩阵 PASS（或仍 N/A 并记录） |
| Backlog | 未排期 | P-C3 之外的 P-D*/P-E1/P-E3/P-F*/P-F4 等评估项 | — | 按操作者优先级再排 |

### 依赖与风险

- **P-A1（去 CRT）** 是唯一“大阶段”项，需要 免杀阶段 启动；在它之前 MSVC 产物的 `migrate` 保持“不通过”的已知状态（MinGW 通过）。
- **P-A2（DNS）** 完全受环境制约；没有可响应的 DNS 监听器时标 N/A，不排代码。
- **P-C1/C2/C3** 属健壮性投入：不影响已验收的 wg-portfwd / wg-socks 路径；若排期紧，可只做 P-C1（cookie）以覆盖服务端 under-load 场景。
- **B 区 8 项（P-G1）** 是文档/验收债，不改代码，优先做掉可减少“状态表与 104 不一致”的认知成本。

## 3. 已完成、无需再排期（旧文档仍可能显示待办，已在 114 收尾表中体现）

- WireGuard `wg://` 阶段 A/B/C/D 全部 PASS（`104 §59–§64`；会话上线/空闲稳定性/rekey/keepalive/kill FIN、`wg-portfwd`、`wg-socks`、`wg-config`）。
- `grep` 残留（递归/`-i`/`-e`/上下文/无效正则/二进制）、`mkdir` 父目录、`extensions load/install/rm`、`wasm`、`execute-shellcode`/`msf`/`msf-inject` 均已双平台 PASS（`104 §56–§58`）。
- `portfwd` “仅 dial”= 上游 Go `PortfwdReqHandler` 也是 dial-only，**非缺口**。
- `97 #84`（`--debug-file` Release 日志）已修并验证；`97 #94` 的残留即 P-A1。

## 4. 进度

| 项 | 状态 | 备注 |
|---|---|---|
| W1 / P-G1 | 已完成（2026-12-26） | `104 §65`：B 区 8 项协议级验收认领（harness markers + 真机入口说明） |
| W1 / P-G2 | 已完成（2026-12-26） | `64-known-debts.md` 重写为 UTF-8 并复核条目；开放项映射到本文件 ID |
| W1 验收单 | PASS（2026-12-25 用户验收） | `104 §66` |
| W2 / P-B1 | 已实现（2026-12-26） | 单发/目录上传 RPC 绑定 signal ctx；beacon 等待中断报 Interrupted；`104 §67` |
| W2 / P-B2 | 已实现（2026-12-26） | `upload`/`download --dry-run`（`dryrun.go`），不发 RPC |
| W2 / P-B3 | 已实现（2026-12-26） | `transfers` SPEED 滚动窗口 30 s，完成后总平均 |
| W2 / P-B4 | 已完成（2026-12-26） | 夹具对齐（多 check-in、新 stream 回复）；本机 `-Beacon` harness PASS |
| W2 验收单 | **PASS（2026-12-25 用户验收）** | P-B1/P-B2/P-B3/P-B4 全过（`104 §67.6`）；P-B2 需用 16:13 新 exe 重启控制台 |
| W3 / P-C1 | 已实现（2026-12-26，子模块 `5a917fc`） | XChaCha20-Poly1305 + cookie/MAC2（wg_noise/wg_device）；wgstub -cookie + device 测试 PASS |
| W3 / P-C2 | 已实现（2026-12-26） | 2048 包重放窗口（transport_open 查+记；换钥重置）；wg_noise 单测覆盖 |
| W3 / P-C3 | 已实现（2026-12-26） | wg_tcp 8 段乱序缓存；window scale/SACK/时间戳评估不做（`104 §68.5`） |
| W3 / P-C4 | 已实现（2026-12-26） | wg-socks 失败应答 flush 后 FIN（不再 RST 抢先） |
| W3 验收单 | **PASS（2026-12-25 用户验收）** | 双端 wg 基线回归全过（`104 §68.7`） |

## 5. W4 免杀阶段：与 W5/Backlog 的次序关系 + 范围补充（2026-12-25，启动前）

> 完整清单与验收基线已单列：`120-anti-forensics-plan.md`（操作者已列 8 项 + 补充 A–H）。

### 5.1 W5 / Backlog 会不会影响 W4

| 类别 | 项 | 与 W4 的关系 | 建议 |
|---|---|---|---|
| 只验证 / 不改 C 植入体 | W5/P-A2 DNS 复验、P-E1（nightly）、P-F2（参数盘点）、P-F3（验收环境）、P-G1/G2 | 不进生成物，不冲突 | 可并行或之后；**若 DNS 复验暴露 C 侧缺陷（要改 transport）则改动须在 W4 前完成** |
| **改 C 植入体（代码/构建/行为）** | P-D1 wasm memfs 层级、P-D3 wasm POSIX 构建开关、P-F1 重连 C3、P-C3 可选项（SACK 等） | 免杀后任何新的 C 代码/构建开关都要补做字符串加密、API 解析、syscall、混淆，并重跑基线 → 成本翻倍 | **W4 前收口或明确‘不做’——冻结功能边界** |
| 免杀后才能做/才有意义 | P-A1（W4 本身）、P-F4 体积复盘、全矩阵真机回归 | 免杀层显著改变产物与行为 | W4 完成后做（体积先设软上限） |
| 纯客户端/服务端/测试 | P-D2（扩展产物命名）、P-E3（CDN 真实 IP，recon 侧） | 不进生成物 | 可并行 |

**结论**：W5 不阻塞 W4；Backlog 中只有“改 C 植入体”的条目需先决定做/不做（建议 W4 前冻结，W4 后只做客户端/服务端/文档类）。

### 5.2 用户已列计划

1. 全量去 CRT（无 CRT / minicrt）
2. 全量字符串加密存储
3. 全量 API 动态解析调用
4. 系统调用（direct / indirect syscall）
5. 导入表 / 导出表处理
6. 混淆模板 + 编译期混淆
7. implant 变种
8. 图标 / 资源 / 版本信息

### 5.3 补充清单（按层；可作 W4 子任务拆分包）

**A. 构建 / 链接 / PE 元数据**
- 开关：`/GS-`（安全 cookie 自实现）、CFG off、`/DEBUG:NONE`、LTCG、`/OPT:REF,ICF`、`/Brepro`（可复现时间戳）；ASLR/DEP 的取舍单独做试验项。
- 去掉 Rich header、PDB 路径/调试目录、编译器/构建路径字符串（`strings` 不得出现 `GOPATH`、`sliver`、`implant-cpp`、`CMake` 等）。
- 节区名随机化、节区顺序/对齐、尾部 overlay 清理/填充；.reloc 与导出表按形态处理（exe 一般无导出；DLL 形态需最小/伪造导出）。
- 导入表最小化：目标为仅 `ntdll`/`kernel32` 或零 IAT（全自解析）；删未用导入、IAT 混淆/延迟解析（自实现）。

**B. 启动与运行时（去 CRT 的延伸）**
- 自定义入口（`/ENTRY`，自写 `mainCRTStartup`），不链 CRT 初始化；评估 TLS 回调（兼容性/EDR 指纹）。
- 自实现最小 libc 清单：memcpy/memset/memmove/strlen/strcmp/strchr/strrchr/snprintf/atoi/qsort 等（按当前调用清单）；编译器生成符号（`__security_init_cookie`、stack guard、`_chkstk`）要 stub。
- `__try`（MSVC SEH 依赖 CRT，MinGW 已 `#if` 分支）→ 改为手动/VEH 或去掉；C 无 RTTI/异常。
- 启动时延迟解密（首次使用才解密）；注意 `.bss` 清零语义与自定义节。

**C. 字符串与配置**
- 编译期加密（XOR/RC4/ChaCha，随机 key），按模块/按字符串；运行时临时解密到栈并清零；覆盖所有字面量：API 名、URL/URI、User-Agent/headers、C2 profile JSON、错误/日志文本、注册表路径、命令名。
- 宽/窄/UTF-16 统一；格式串也加密；`/GF-` 或逐字节构造防字符串池合并。
- 配置不落盘（现为编译期常量）；若走资源则加密 + 运行时解密。

**D. API 解析 / syscall / 导入导出**
- PEB→Ldr 遍历取模块基址（不调 `GetModuleHandle`）；导出表手动解析；API 名 hash（ROR13/djb2/crc32）比较，不存明文；`LdrLoadDll`/`LdrGetProcedureAddress` 亦自解析。
- Syscall：直/间接 stub（Hell's Gate / Halo's Gate 或按 Windows build 映射 SSN；`syscall` 指令自建 stub），覆盖高频 Nt*（VirtualAlloc/ProtectVirtualMemory/WriteVirtualMemory/CreateThreadEx/OpenProcess/QuerySystemInformation/QueryInformationProcess/ReadVirtualMemory/CreateFile/ReadFile…）；保留 fallback。
- ntdll inline hook 检测/绕过（或全走 syscall）；kernel32 API 用 ntdll 等价 syscall 封装。
- 动态解析覆盖**全平台全部 API**（`src/platform/win/*`、`src/platform/linux/*`）；POSIX 侧 dlopen/dlsym 或直接 syscall 需同样处理。
- wasm 扩展运行时（自实现 WASI）里的 libc 调用链：要么动态解析，要么保留极小静态导入白名单。
- （后续可选）调用栈/返回地址抗 EDR、stack spoofing。

**E. 混淆 / 编译模板**
- 编译期 pass：OLLVM 类（控制流平坦化、虚假控制流、指令替换、字符串混淆）或源码级变体模板；注意 **MSVC 不支持 LLVM pass** → 需 clang/clang-cl（或 zig？），工具链一变必须重跑 Windows/Linux 全矩阵（migrate、wasm、wg）。
- 变体模板随机选择；strip 符号（现 `-s`）；`volatile`/逐字节初始化/`#pragma optimize` 防常量折叠。
- 可选的代码签名（证书/自签名；按检测场景评估）。

**F. implant 变种 / 随机化 / 资源**
- 构建 seed / variant：节区名、填充、字符串 key、API hash 盐、资源、图标、模板选择、时间戳、导入顺序；**保留默认确定性**（`TestRebuildIsByteIdentical` 保持绿；随机化走 variant 开关）。
- 图标/资源：icon、VERSIONINFO（公司/产品/版本伪装）、manifest（asInvoker、compatibility、supportedOS、longPathAware），资源编译（.rc）；可加密内嵌 payload 资源。
- 元数据清理：PDB/证书/路径/构建目录名；`strings`、`dumpbin /headers`、`pefile` 扫描检查。

**G. 反分析 / 反调试 / 反沙箱 / 内存**
- 反调试：PEB BeingDebugged/NtGlobalFlag、NtQueryInformationProcess(DebugPort/DebugFlags/DebugObjectHandle)、硬件断点 Dr0-7、CheckRemoteDebuggerPresent、时间差；POSIX：TracerPid/ptrace(PTRACE_TRACEME)。
- 反虚拟机/沙箱：CPUID hypervisor 位/厂商串、MAC OUI、磁盘/内存大小、注册表/进程/模块（VMware/VBox 工具）、时间加速检测。
- 睡眠混淆（memory evasion）：睡眠期间加密/翻页自身代码与数据（Ekko/Foliage 类），与现有 beacon 5s/10s 与 wg rekey（100 s）计时兼容；不破坏 ping/idle 基线。
- 内存保护：敏感缓冲清零、W^X（VirtualProtect 切换，不长期 RWX）、堆/栈字符串生命周期；崩溃与日志默认关（`--debug-file` 默认 OFF）。

**H. 考核 / 验收（免杀阶段特有）**
- 双轨门禁：**功能基线**（ctest 21/21、session/beacon/wg/mtls/http/wasm/migrate/sideload/命令矩阵）＋**检测基线**（本地 Defender 静态扫描、多引擎/沙箱、`strings`、PE 检查：GuardFlags/CFG/TLS/IAT/节区熵/时间戳/Rich）。
- 工具链矩阵：MSVC / MinGW / zig；每个免杀开关的产物都跑 `104` 回归并记“开关→影响基线”。
- 可复现 vs 变种：默认 seed 固定；variant 模式随机；两条出口都保留测试。
- 体积：免杀增大（字符串/解密/syscall stub）；先设软上限（当前 950 KB 预算），P-F4 在 W4 后做。
- 分步落地顺序建议（每步单独提交 + 回归，遵循 `110`）：① 去 CRT + 最小 libc（先过 migrate/基线）→ ② 字符串加密 → ③ API 动态解析 + 最小导入 → ④ syscall/ntdll → ⑤ 混淆模板/编译 → ⑥ 变种/资源/图标 → ⑦ 反调试/反沙箱/睡眠。
| Backlog / P-D1 | **PASS（2026-12-25 用户验收）** | memfs 真层级；WASM_EXT=ON ctest 23/23；双端真机 wasm/extensions + wasi-memfs 通过（`104 §69.7`） |
| Backlog / P-D3 | 已关闭（2026-12-26 核对） | cppbuild 所有目标 `-DSLIVER_ENABLE_WASM_EXT=ON`；CMakeLists MSVC/POSIX 均编译；Linux wasm 已 PASS |
| Backlog / P-F2 | 已完成（首轮，2026-12-26） | `121-command-param-coverage.md`：D1 `UploadReq.IsIOC`、D2 `ExecuteWindowsReq`(4–8 未读)、D3 `ServiceInfoReq.Hostname` 未解码；D4 Request/D5 预期；剩余：D2 对齐修复、D1/D3 低优先、空请求/内联 decode 命令人工复核 |
