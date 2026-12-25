# 120 · 免杀阶段范围清单与验收基线（2026-12-25）

> 编号说明：排期表（`119`）中免杀阶段原记 **W4**；操作者亦称 **W5 免杀**，本文指同一阶段。
> 本文汇总「操作者已列清单」+「补充清单」，并给出落地顺序与验收轨道；开工前先把结论落文件（`110` 门禁纪律）。

## 1. 与 W5/DNS 及 Backlog 的次序关系（摘要，详见 `119 §5`）

- W5（DNS 复验）只验证、不改 C 植入体，不阻塞免杀阶段；若复验暴露 C 侧缺陷（要改 transport）则在免杀阶段前完成。
- Backlog 中**改 C 植入体**的条目（P-D1 wasm memfs、P-D2 扩展产物命名、P-D3 wasm POSIX 开关核对、P-F1 重连 C3、P-C3 可选项）在免杀阶段前收口或明确“不做”，避免新代码再补做字符串/API/syscall/混淆。
- 免杀阶段之后做：P-F4 体积复盘、全矩阵真机回归；纯客户端/服务端/测试类（如 P-E3、P-F2 文档部分）可并行。

## 2. 操作者已列清单（8 项）

1. 全量去 CRT（无 CRT / minicrt）
2. 全量字符串加密存储
3. 全量 API 动态解析调用
4. 系统调用（direct / indirect syscall）
5. 导入表 / 导出表处理
6. 混淆模板 + 编译期混淆
7. implant 变种
8. 图标 / 资源 / 版本信息

## 3. 补充清单（按层，可直接拆成子任务包）

### A. 构建 / 链接 / PE 元数据

- 开关：`/GS-`（安全 cookie 自实现）、CFG off、`/DEBUG:NONE`、LTCG、`/OPT:REF,ICF`、`/Brepro`（可复现时间戳）；ASLR/DEP 的取舍单独做试验项。
- 去掉 Rich header、PDB 路径/调试目录、编译器/构建路径字符串（`strings` 不得出现 `GOPATH`、`sliver`、`implant-cpp`、`CMake` 等）。
- 节区名随机化、节区顺序/对齐、尾部 overlay 清理/填充；.reloc 与导出表按形态处理（exe 一般无导出；DLL 形态需最小/伪造导出）。
- 导入表最小化：目标为仅 `ntdll`/`kernel32` 或零 IAT（全自解析）；删未用导入、IAT 混淆/延迟解析（自实现）。

### B. 启动与运行时（去 CRT 的延伸）

- 自定义入口（`/ENTRY`，自写 `mainCRTStartup`），不链 CRT 初始化；评估 TLS 回调（兼容性/EDR 指纹）。
- 自实现最小 libc 清单：memcpy/memset/memmove/strlen/strcmp/strchr/strrchr/snprintf/atoi/qsort 等（按当前调用清单）；编译器生成符号（`__security_init_cookie`、stack guard、`_chkstk`）要 stub。
- `__try`（MSVC SEH 依赖 CRT，MinGW 已 `#if` 分支）→ 改为手动/VEH 或去掉；C 无 RTTI/异常。
- 启动时延迟解密（首次使用才解密）；注意 `.bss` 清零语义与自定义节。

### C. 字符串与配置

- 编译期加密（XOR/RC4/ChaCha，随机 key），按模块/按字符串；运行时临时解密到栈并清零。
  覆盖**所有**字面量：API 名、URL/URI、User-Agent/headers、C2 profile JSON、错误/日志文本、注册表路径、命令名。
- 宽/窄/UTF-16 统一；格式串也加密；`/GF-` 或逐字节构造防字符串池合并。
- 配置不落盘（现为编译期常量）；若走资源则加密 + 运行时解密。

### D. API 解析 / syscall / 导入导出

- PEB→Ldr 遍历取模块基址（不调 `GetModuleHandle`）；导出表手动解析；API 名 hash（ROR13/djb2/crc32）比较，不存明文；`LdrLoadDll`/`LdrGetProcedureAddress` 亦自解析。
- Syscall：直/间接 stub（Hell's Gate / Halo's Gate 或按 Windows build 映射 SSN；`syscall` 指令自建 stub），覆盖高频 Nt*（VirtualAlloc/ProtectVirtualMemory/WriteVirtualMemory/CreateThreadEx/OpenProcess/QuerySystemInformation/QueryInformationProcess/ReadVirtualMemory/CreateFile/ReadFile…）；保留 fallback。
- ntdll inline hook 检测/绕过（或全走 syscall）；kernel32 API 用 ntdll 等价 syscall 封装。
- 动态解析覆盖**全平台全部 API**（`src/platform/win/*`、`src/platform/linux/*`）；POSIX 侧 dlopen/dlsym 或直接 syscall 同样处理。
- **wasm 扩展运行时（自实现 WASI）的 libc 调用链**也要动态解析或留极小静态导入白名单（易漏）。
- （后续可选）调用栈/返回地址抗 EDR、stack spoofing。

### E. 混淆 / 编译模板

- 编译期 pass：OLLVM 类（控制流平坦化、虚假控制流、指令替换、字符串混淆）或源码级变体模板；注意 **MSVC 不支持 LLVM pass** → 需 clang/clang-cl（或 zig），工具链一变必须重跑 Windows/Linux 全矩阵（migrate、wasm、wg）。
- 变体模板随机选择；strip 符号（现 `-s`）；`volatile`/逐字节初始化/`#pragma optimize` 防常量折叠。
- 可选的代码签名（证书/自签名；按检测场景评估）。

### F. implant 变种 / 随机化 / 资源

- 构建 seed / variant：节区名、填充、字符串 key、API hash 盐、资源、图标、模板选择、时间戳、导入顺序；**保留默认确定性**（`TestRebuildIsByteIdentical` 保持绿；随机化走 variant 开关）。
- 图标/资源：icon、VERSIONINFO（公司/产品/版本伪装）、manifest（asInvoker、compatibility、supportedOS、longPathAware），资源编译（.rc）；可加密内嵌 payload 资源。
- 元数据清理：PDB/证书/路径/构建目录名；`strings`、`dumpbin /headers`、`pefile` 扫描检查。

### G. 反分析 / 反调试 / 反沙箱 / 内存

- 反调试：PEB BeingDebugged/NtGlobalFlag、NtQueryInformationProcess(DebugPort/DebugFlags/DebugObjectHandle)、硬件断点 Dr0-7、CheckRemoteDebuggerPresent、时间差；POSIX：TracerPid/ptrace(PTRACE_TRACEME)。
- 反虚拟机/沙箱：CPUID hypervisor 位/厂商串、MAC OUI、磁盘/内存大小、注册表/进程/模块（VMware/VBox 工具）、时间加速检测。
- 睡眠混淆（memory evasion）：睡眠期间加密/翻页自身代码与数据（Ekko/Foliage 类），与现有 beacon 5s/10s 与 wg rekey（100 s）计时兼容；不破坏 ping/idle 基线。
- 内存保护：敏感缓冲清零、W^X（VirtualProtect 切换，不长期 RWX）、堆/栈字符串生命周期；崩溃与日志默认关（`--debug-file` 默认 OFF）。

### H. 验收（免杀阶段特有）

- **双轨门禁**：功能基线（ctest 21/21、session/beacon/wg/mtls/http/wasm/migrate/sideload/命令矩阵）＋**检测基线**（本地 Defender 静态扫描、多引擎/沙箱、`strings`、PE 检查：GuardFlags/CFG/TLS/IAT/节区熵/时间戳/Rich）。
- 工具链矩阵：MSVC / MinGW / zig；每个免杀开关的产物都跑 `104` 回归并记「开关→影响基线」。
- 可复现 vs 变种：默认 seed 固定；variant 模式随机；两条出口都保留测试。
- 体积：免杀增大（字符串/解密/syscall stub）；先设软上限（当前 950 KB 预算），P-F4 在免杀阶段后做。

## 4. 建议落地顺序（每步单独提交 + 回归，遵循 `110`）

1. **去 CRT + 最小 libc**（先过 migrate / 基线）
2. **字符串加密**
3. **API 动态解析 + 最小导入**
4. **syscall / ntdll**
5. **混淆模板 / 编译**
6. **变种 / 资源 / 图标**
7. **反调试 / 反沙箱 / 睡眠**

## 5. 状态

**范围清单已冻结（2026-12-25）**；Backlog 先行，随后启动免杀阶段（每步给差异报告 + 验收单）。
