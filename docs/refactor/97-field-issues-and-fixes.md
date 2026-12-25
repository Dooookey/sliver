# 97 · 现场问题总账（构建流水线分支）

> 范围：`feat/build-pipeline` 从 `3ada6201` 到 `v0.32.0`。
> 收录这段时间里**每一个**由现场反馈或自测暴露的问题：症状 → 根因 → 修复 → 版本 → 现在由什么防线挡住。
> 各条的详细过程在对应的发行说明里（`86`、`87`、`90`～`96`）。

---

## 1. 一览

| # | 症状 | 根因 | 修复版本 | 现有防线 |
|---|---|---|---|---|
| 1 | `cmake -S: exit status 1`，MSBuild 抱怨 `VCTargetsPath` | 构建子进程的 TEMP 落在不可写位置 | v0.30.x | 构建树内 TEMP + `MSBUILDDISABLENODEREUSE` |
| 2 | zig 报 `AccessDenied` / `unable to make temporary file` | zig 缓存与临时目录指向用户目录 | v0.30.x | 缓存/TEMP 重定向进构建树，包装器写入绝对路径 |
| 3 | `--doctor` 说 zig 可用，构建却说找不到 zig | 探测与构建用了两套搜索 | v0.30.8 | `EnvironmentFor` 把探测结果作为 `-DSLIVER_ZIG_BIN` 传入 |
| 4 | `cl.exe ... - broken` | 给 Visual Studio 生成器传了 `CMAKE_MAKE_PROGRAM` | v0.30.8 | 仅单配置生成器才传 |
| 5 | zig 的 gnu 目标产物仍是动态链接 | 目标三元组用了 gnu | v0.30.9 | 默认改 musl |
| 6 | 改了默认值构建却不生效 | 复用了旧的 CMakeCache | v0.30.8 | 每次 `--fresh` |
| 7 | **Debug 植入体一运行就 SIGILL** | zig 在 Debug 下开 UBSan（trap 模式），ref10 的负数左移是 UB | v0.30.11 | zig 工具链加 `-fno-sanitize=undefined` |
| 8 | Debug 产物被剥符号、且撞 5 MiB 上限 | `IMPLANT_STRIP` 默认 ON，尺寸上限只有发布档 | v0.30.11 | Debug 不剥符号；Debug 上限 32 MiB |
| 9 | 控制台出现 `鈥?`、`路` | 源码里的非 ASCII 字面量被 GBK 写坏 | v0.30.12 / v0.31.0 | **ASCII 守卫**（门禁第 25 步） |
| 10 | `--build-type=debug` 却没有调试输出 | `IMPLANT_DEBUG_LOG` 只跟 `--debug` 走 | v0.30.12 | Debug 构建同时开日志，控制台如实显示 |
| 11 | 源码树放在 `~/sliver-implants/` 找不到 | 只搜 cwd 与可执行文件旁 | v0.31.1 | 扩大候选 + `--cpp-src` + 报错列出全部搜索路径 |
| 12 | **同一行编译错误报了两次** | 修在子模块，`SLIVER_CPP_SRC` 指向另一份独立 clone | v0.31.5 | 成功/失败都打印 `source : 目录 @ 提交` |
| 13 | 构建失败信息是 `%!w(*fmt.wrapError=…)` | 在 `fmt.Sprintf` 里用了 `%w` | v0.31.3 | 单测断言消息里不得出现 `%!` |
| 14 | 失败信息只显示日志尾部（全是成功行） | ninja 并行，错误在更早处 | v0.31.3 | 从日志提取**第一条错误**+上下文 |
| 15 | Linux/WSL 上 CMake 选中 Windows 的 `ninja.exe` | 工具探测只看文件存在，不看能否在本机运行 | v0.31.2 | 宿主兼容过滤 + 失败时列出被跳过的工具 |
| 16 | `implicit declaration of 'http_session_send_inner'` | GCC 14 把隐式声明当错误；GCC 13 只警告 | v0.31.4 | 前置声明 + `-Werror=implicit-function-declaration` + MSVC `/we4013` |
| 17 | `implicit declaration of 'session_flush_locked'`（同类第三次） | 这些文件**从未被编译**（transport 按 config 开关裁剪） | v0.31.6 | 扫描器（门禁第 28 步）+ 全功能构建 + `TestHTTPTransportCompiles` |
| 18 | DNS 解析器签名不匹配（`char[][64]` vs `char[][128]`） | 步长不一致，写入偏移错位 | v0.31.6 | 同上（`-Werror=incompatible-pointer-types` 抓出） |
| 19 | `xwin-x64` 每次构建字节都不同 | 比的是 **Debug** 产物（PDB 的 RSDS GUID 每次变） | v0.31.0 | 通道验证默认构建 Release；矩阵记录并比对摘要 |
| 20 | 命令验收表声称 63/63 全覆盖 | 前缀启发式把"一个标记覆盖 17 条命令"算成已验证 | v0.31.0 | 专属/共享断言分列 + 弱覆盖清单 |
| 21 | 文档通道表与代码目录表分叉 | 两处人工维护 | v0.31.0 | 文档漂移检查（门禁第 26 步） |
| 22 | 门禁里 DB 测试报 `readonly database` | 状态目录在不可写的用户目录 | v0.31.0 | 门禁设 `SLIVER_ROOT_DIR` 到工作区 |
| 23 | generate 步骤失败但无测试名 | 空根目录没有 CA，`certs.go` 直接 `Fatalf` | v0.31.0 | `TestProvisionGateRoot` + Go 工具链目录联接 |
| 24 | 门禁重放旧的失败结果 | 缺 `-count=1` | v0.31.0 | 已补 |
| 25 | 改动植入体启动日志后真实 harness 失败 | 测试**解析**那行输出 | v0.30.12（回退） | 该行不再改动；自证改由控制台 `build:` 行承担 |
| 26 | `https://` 植入体连明文 `http` 监听器失败 | scheme 与监听器类型不匹配 | —（诊断） | 错误信息直接提示 `use http://` |
| 27 | `--lets-encrypt` + IP/无域名，握手永远失败 | ACME 只为公共域名签发，且无自签兜底 | v0.31.7 | `validateACMEDomain` 启动前拒绝；`-0x7780` 说明原因 |
| 28 | 门禁的 `doc drift` 步骤失败，却只输出 "catalog dump failed" | 该步骤把 `go test` 的输出丢给了 `Out-Null` | v0.32.0 | 失败时打印最后 12 行；重跑即恢复（当时是 `catalog.json` 被短暂占用） |
| 29 | 把 `SLIVER_ROOT_DIR` 指向别处后，`generate-cpp` 报 `create bin dir ... 拒绝访问` / `invalid path` | `cppbuild` 硬编码 `~/.sliver` 作为产物目录，无视 `SLIVER_ROOT_DIR` | 本分支 | 优先读 `SLIVER_ROOT_DIR`，并由完整 server 进程测试覆盖 |
| 30 | `generate-cpp` 报 `load http c2 config "": record not found` | 新服务器库里没有 HTTP C2 profile，而 RPC 按名解析 | 本分支（文档） | 用 `--c2profile` 指向已有 profile；测试改为启动前建好 profile |

---

## 2. 三类反复出现的问题

把 27 条按根因归类，真正反复的只有三类。每一类都已经从"靠人发现"转成"机器拦截"。

### 2.1 「我的环境比现场宽松」

| 表现 | 现场更严的地方 | 现在的拦截 |
|---|---|---|
| #16 #17 #18 | GCC 14 把隐式声明/指针类型当错误，本机 GCC 13 只警告 | `-Werror=implicit-function-declaration`、`-Werror=incompatible-pointer-types`、MSVC `/we4013` |
| #17 | 现场编译 http/dns/wg，本机只编 mtls | 全功能构建脚本 + `TestHTTPTransportCompiles` + 源码扫描器 |
| #11 #15 | 现场有 `/mnt/d` 混入的 Windows 工具与独立源码副本 | 宿主兼容过滤、多路径搜索、`source:` 行 |

**做法**：把现场的严格性搬到本机能跑的地方；本机跑不了的（如 GCC 14），用静态检查代替。

### 2.2 「实际用了什么只存在于人的记忆里」

#3 探测与构建两套搜索、#6 陈旧缓存、#12 编的是另一棵树、#19 比的是另一份配置、#20 覆盖率是高估。

**做法**：凡"选了哪个"都打印出来——`toolchain:`、`source:`、`build:`、`stages:`；凡"和上次比"的都有报告（矩阵 JSON）。

### 2.3 「报告本身是坏的」

#13 `%!w` 结构体转储、#14 只看日志尾部、#15 不说跳过了什么、#16 空括号、#27 `rc=-0x7780 ()`。

**做法**：失败信息必须回答**三个问题**——哪一步、哪个文件哪一行、下一步做什么。每条都有单测守着。

---

## 3. 现在的门禁包含什么

`check-all.ps1`，28 步，最近一次结果：**CHECK-ALL PASSED**。

除常规单测与真实植入体 harness 外，与本次工作直接相关的四步：

| 步骤 | 拦什么 |
|---|---|
| `ascii guard (console literals)` | 控制台字符串里的非 ASCII（#9） |
| `doc drift (channel table)` | 手册通道表与代码目录表分叉（#21） |
| `forward declarations (implicit decls)` | 静态函数在声明前被调用（#16 #17） |
| `build-channel matrix (quick)` | 通道产物形态与字节（#19 的同类） |

`nightly.ps1` 另外跑**完整矩阵**（8 条通道，逐条记录字节与 SHA-256，与上一份比对）。

---

## 4. 已知限制（交接时必须知道）

| 限制 | 说明 |
|---|---|
| HTTP(S) C2 在 C 运行时仍是骨架 | 会话层代码在，但只对自建 stub 验证过，**未与真实 sliver 监听器做过端到端互通** |
| `--lets-encrypt` 需要公网域名 | IP、内网、无 `--domain` 一律启动即拒绝（v0.31.7） |
| Debug 产物不可字节比较 | 内含 PDB 签名；比较用 Release |
| 交互式工具链选择 | 需改协议，`--toolchain` / `--tool-path` 已覆盖实操 |
| `msvc-wine` 通道 | 本机无 wine，无法验证 |
| arm64/aarch64 | 只做形态校验，无硬件执行 |
| 增量构建 | 仍用 `--fresh`，避免陈旧缓存类问题 |

---

## 5. 版本链

| 版本 | 内容 |
|---|---|
| v0.30.7 ～ v0.30.10 | V1 可解释的第一次 / V2 过程可见 / V3 默认与脚本化 / V4 溯源 |
| v0.30.11 | zig Debug SIGILL（UBSan trap）、Debug 不剥符号 |
| v0.30.12 | Debug 日志、控制台 ASCII |
| v0.31.0 | ASCII 守卫、文档漂移检查、断言条数、矩阵进 nightly（T4/T2/T3/T1） |
| v0.31.1 | 源码树搜索扩大、`--cpp-src`、报错列出搜索路径 |
| v0.31.2 | 拒绝不能在本机运行的工具 |
| v0.31.3 | 失败信息提取第一条错误、修 `%w` |
| v0.31.4 | 隐式声明修复 + GCC 14 平价 |
| v0.31.5 | 打印实际使用的源码树与提交 |
| v0.31.6 | 五处前置声明、全功能构建、DNS 签名 |
| v0.31.7 | ACME 域名校验、fatal alert 说明 |
| **v0.32.0** | 本文档（问题总账），**无功能改动**；分支收口 |

---

## 6. 文档索引

| 文件 | 内容 |
|---|---|
| `66-command-verification.md` | 63 条命令的验收表（含断言条数与弱覆盖） |
| `75-build-matrix.md` | 手工通道矩阵 |
| `83-build-pipeline-audit.md` | 流水线审计（含一处结论纠正） |
| `85-vision-and-plan.md` | 五阶段愿景 V1–V5 |
| `86-release-0.30.11.md` | SIGILL 定位全过程（栈、指令、UB 证据） |
| `87-release-0.30.12.md` | Debug 日志与 ASCII 根因 |
| `88-plan-v0.31.0-release.md` | V5 任务展开、门禁阻塞、两次自我纠正 |
| `89-release-0.31.0.md` | v0.31.0 发行说明（六项回归实测） |
| `90-release-0.31.1.md` | 找不到源码树 |
| `91-release-0.31.2.md` | Windows 工具被用于 Linux 构建 |
| `92-release-0.31.3.md` | `%w` 与日志尾巴 |
| `93-release-0.31.4.md` | GCC 14 隐式声明 |
| `94-release-0.31.5.md` | "你改的是哪一棵树" |
| `95-release-0.31.6.md` | 从不编译的文件是根因 |
| `96-release-0.31.7.md` | `--lets-encrypt` 与 IP |
| **`97-field-issues-and-fixes.md`** | 本文（总账） |

---

## 7. `feat/implant-commands` 分支（批次 1）

> 范围：`docs/refactor/100-plan-implant-commands.md` 的批次 1（文件与环境，9 条命令）。
> 每条都按"写断言 → 先看到红 → 修实现 → 转绿"走；没有红的断言也记在这里，写明它固定的是什么事实。

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 31 | **所有拨 IP 的 mTLS 会话握手失败**（`tls: handshake failed rc=-0x5d80`），真实植入体 harness 从第一步就红 | `451bcaa` 为了"不给 IP 发 SNI"改成按条件**不调用** `mbedtls_ssl_set_hostname()`；mbedTLS 3.6.8 在 `authmode=REQUIRED` 且该函数从未被调用时直接返回 `MBEDTLS_ERR_SSL_CERTIFICATE_VERIFICATION_WITHOUT_HOSTNAME`，ClientHello 都发不出去 | 对 IP 显式调用 `mbedtls_ssl_set_hostname(ssl, NULL)`：标记"已调用"、不发 SNI、不做 CN 校验，证书链仍按固定 CA 验证（与 Go 植入体一致） | 门禁新增一步 `tls handshake (client dials an IP literal)`（约 15 秒，先重编 implant 再握手；打印被测二进制的构建时间） |
| 32 | `mkdir <已存在的文件>` 返回成功，操作员看到"已创建" | `mkdir(2)`/`CreateDirectoryA` 对"已存在的文件"和"已存在的目录"都报 EEXIST，实现把两者都当成功（本意只是对齐 Go 的 `os.MkdirAll`） | 只有"已存在的**目录**"算成功；路径是文件时返回带标签错误 | `P2 MKDIR ok`（文件碰撞断言）+ `platform_units` 单测 `mkdir over an existing file fails` |
| 33 | `cd`/`rm`/`mkdir` 失败只说 `...: failed`，不说原因；同类 `cp`/`mv`/`chmod`/`chtimes` 都带原因 | 三个 handler 没调 `sliver_fs_error_message`，平台层也没记录 `errno`/`GetLastError` | 平台层在 chdir/remove/mkdir 失败时记录错误码；三个 handler 输出 `命令 路径: 系统原因`；Win32 的 FormatMessage 文本去掉尾部 CRLF | `P2 CD ok`（要求错误含路径，且**不是**以 `failed` 结尾）+ `P2 MKDIR ok` 的失败文本 |
| 34 | **控制台上传的文件在目标端是 gzip 流**：`upload` 之后 `download` 回读与本地不一致 | 控制台始终 `Encoder="gzip"`（`client/command/filesystem/upload.go`），植入体从未读取 `UploadReq.Encoder`（字段 2），把压缩后的字节直接落盘 | 解码 `Encoder`：`gzip` 走 `sliver_gzip_decompress`（上限 `SLIVER_UPLOAD_MAX_BYTES`，防解压炸弹），解码失败返回错误 | `P2 UPLOAD ok`（gzip 载荷 → 明文落盘 + 回读比对），原有 raw 路径断言保留 |
| 35 | 目标文件已存在时 `upload` 不带 `-o` 会**追加**内容，且报 `WrittenFiles=1` | 实现用 `fopen(overwrite ? "wb" : "ab")`，把"未要求覆盖"当成"追加"；Go 植入体用 `os.Create` 并明确拒绝未带 overwrite 的覆盖 | 目标存在且未带 overwrite 时返回 `<path> exists, but the overwrite flag was not set` | `P2 UPLOAD ok` 的 no-overwrite 断言 |
| 36 | `rm -r C:\`（或 `/`）会真的递归删除卷根 | `rm` 没有 Go 植入体的卷根保护（`cowardly refusing to remove volume root without force`） | 新增平台函数 `sliver_fs_is_volume_root`，`rm` 在非 force 时拒绝 | `P2 RM ok`（对当前盘卷根发**非递归**请求，要求错误里出现 `force`）+ `platform_units` 单测 |
| 37 | `cp <目录> <目标>` 在 POSIX 上"成功"，目标是个空文件 | `sliver_fs_copy` 的 `fread` 循环把读错误当成 EOF（POSIX 上目录能打开、读取失败），0 字节被当成复制完成 | 循环后检查 `ferror(in)` 并返回错误 | `platform_units` 单测 `copying a directory fails`（两个平台都跑） |
| 38 | 门禁里 `dns block retry (drop 3)` 红：`STUB DNS RESULT ok` 缺失，看上去像植入体丢了任务结果 | 该用例连丢 3 个块请求，植入体要走完 3 次内部尝试（各 3 s）再重问，约 16 s 后才发送结果；脚本固定 `Start-Sleep -Seconds 20`，只剩约 4 s 给上传。植入体日志停在传输中途，说明它在干活，是**窗口**不对 | 改为等 stub 报出 `STUB DNS RESULT ok`（最少 5 s，上限 45 s），超时仍然失败 | `dns-stub-selftest -DropBlock 3` 本身；与 reconnect 检查同一套「等事件、时钟只兜底」的写法 |

### 7.1 批次 1 里没有红的断言

`PWD` `DOWNLOAD` `CP` `MV` `ENV` 五次断言写好后**第一次跑就是绿的**：它们固定的可观察事实（绝对路径、字节数 + `Stop` + 截断说明、`BytesWritten` + 目标内容 + 源仍在、源消失 + 目标内容、键值 + unset 后消失）在当前实现上本来就成立。

`100` 第 2 节写"断言写好后先确认它在当前实现上是失败的——否则这条断言没有价值"，这句话**过强**：它把"断言的价值"绑在"当前有缺陷"上。上面五条的价值是回归网——没有它们，`cd` 截断路径、`mv` 退化成复制、`download` 静默截断都不会有人发现。真实判据应该是"断言能否指出哪条命令、哪个字段不对"，这一批九条都满足。

### 7.2 同批次发现、但明确不在这批修的问题

| 现象 | 为什么不修 |
|---|---|
| `upload -d`（目录上传：`IsDirectory` + tar.gz）未实现，植入体会把归档写成单个文件 | 需要 tar 解包器，属批次外的新功能；断言目前只固定"文件上传"语义，目录上传仍是已知缺口 |
| `mkdir a/b/c` 不建父目录（Go 是 `os.MkdirAll`） | 语义扩大，需单独评估；现在至少返回带原因的错误，不再"假成功" |
| `command_verification.py` 的 `MARKER` 里 `LS` 被定义两次（前一处 `P0 RPCERR ok` 被后一处 `P2 MISC ok` 覆盖） | 属批次 5（`LS`），届时一并清理 |

---

## 8. `feat/implant-commands` 分支（批次 2：注册表）

> 7 条命令：`REGISTRY_READ` `REGISTRY_WRITE` `REGISTRY_CREATE_KEY` `REGISTRY_SUBKEYS_LIST`
> `REGISTRY_LIST_VALUES` `REGISTRY_DELETE_KEY` `REGISTRY_READ_HIVE`。Windows 专属，断言在 Windows
> 上做真实往返；Linux 一侧由 ctest 断言「按名字拒绝」（`platform_units`）。

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 39 | `registry read-hive -k HKLM\\SAM` 要么失败，要么**保存的根本不是 SAM** | 实现把 `RootHive` 整个保存，`RequestedHive` 只写进日志；也从不启用 `SeBackupPrivilege`（Go 植入体先 `SePrivEnable` 再 `RegSaveKey`） | 打开 `RootHive\\RequestedHive` 再保存；保存前启用 `SeBackupPrivilege`（新增 `sliver_priv_enable`）；错误信息点名请求的子键 | `P2 REGISTRY-HIVE ok`（返回 `regf` 或错误里必须出现 `HKLM` 与 `SAM`）+ `platform_units` 的 POSIX 拒绝断言 |
| 40 | 门禁绿，但 peer 日志里明明有 `P2 REG FAIL: grep setup upload refused` | harness 只匹配裸的 `P2 FAIL`，而 62 处命令级失败是 `P2 <CMD> FAIL:`；只要同一块里还有别的行打印共享标记，整轮仍然是绿的 | 匹配 `P2 (?:[A-Z0-9\\-]+ )?FAIL`，命中即红并打印原行 | `inject-config-selftest` 本身（本批次修完后再跑，日志里不再有 FAIL 行） |
| 41 | 旧注册表断言「读回的值必须相同」永远不会红也永远不会绿 | 它从 `RegistryRead` 的**字段 5**取值，而消息是 `Value=1 / Binary=2 / Type=8`；且 create/write/read/delete 被拒时只打印 `P2 REG NOTE`，共享标记由 list-subkeys 等行照常发出 | 每个命令一条专属断言，读 `Value(1)`/`Type(8)`/`Binary(2)`，拒绝即失败 | `P2 REGISTRY-READ ok` 等 7 条 |

### 8.1 环境事实（不是缺陷，但会误判成本机缺陷）

本机（DSH 沙箱）把子进程放在 **Low 完整性级别**：`whoami /groups` 在测试进程内显示
`Mandatory Label\\Low Mandatory Level`，于是 `HKCU\\Software`（Medium 标签）上的写操作被
`RegCreateKeyEx/RegOpenKeyEx(KEY_SET_VALUE) -> 5 (ACCESS_DENIED)` 拒绝，读却正常——这正是第一次跑
批量断言时看到的「create/write/read/delete 全被拒，list-subkeys 正常」。

Windows 为这种情况专门给 `HKCU\\Software\\Microsoft\\Internet Explorer\\LowRegistry` 打了 Low
标签，所以断言（和 `platform_units`）先试它，再退到 `Software`，并把最终使用的根打印在证据行里：
绿不能读成"在正常主机上也验过 `Software`"。

### 8.2 批次 2 未验证的部分

| 项 | 原因 |
|---|---|
| `read-hive` 的**成功**分支（真的拿到某个子键的 hive 字节） | `RegSaveKeyEx` 需要 `SeBackupPrivilege`，本机非管理员拿不到；断言在该环境下固定的是"拒绝且点名子键"这一半 |
| `HKCU\\Software` 作为写入根 | 同上（Low IL）；代码里保留了这条路径，但没有在本机跑过 |

---

## 9. `feat/implant-commands` 分支（批次 3：进程与执行）

> 4 条命令：`TERMINATE` `EXECUTE_CHILDREN` `EXECUTE` `EXECUTE_WINDOWS`。此前 `EXECUTE` 与
> `EXECUTE_WINDOWS` 共用一个 `P2 EXECW ok`（它断言的是"长命令期间会话仍应答"），两条命令各自的
> 退出码与输出都没人验过；`TERMINATE`/`EXECUTE_CHILDREN` 则共用 `P2 REG ok` 的"有应答"。

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 42 | `execute --background` 启动的子进程继承了管道的读端已被关闭的那一端：Windows 上写入报 `ERROR_NO_DATA`，POSIX 上子进程写一行就吃 `SIGPIPE` 死掉 | 后台分支用交互式 `sliver_child_spawn()` 起进程，然后立刻 `sliver_child_free()`；free 会关掉子进程 stdout/stderr 管道的读端 | 新增 `sliver_child_spawn_detached()`（Win32：NUL 标准流 + 不保留句柄；POSIX：`setsid` + `/dev/null`），后台分支改用它 | `P2 EXECUTE-CHILDREN ok`（子进程在 execute-children 里可见且可被 terminate）；POSIX 侧的 SIGPIPE 语义没有本机可跑的断言，已在 §9.2 说明 |
| 43 | 断言里"用 `ps` 查子进程的父 pid"在本机永远查不到：`ps` 只返回 142～226 个进程，而系统里有 331 个 | **不是缺陷**：沙箱给植入体进程的表本身是过滤过的——让植入体自己跑 `tasklist` 只看到 21 行。`ps` 与微软自带工具看到的是同一份过滤视图 | 断言改为条件式：`ps` 能看到该 pid 时必须等于植入体 pid，看不到就在证据行写明"本机 ps 只看到 N 个进程，父 pid 检查跳过" | `P2 EXECUTE-CHILDREN ok` 的证据行；环境事实记在此处 |
| — | `EXECUTE` 与 `EXECUTE_WINDOWS` 共用一个标记 | 两条命令的退出码/输出从未被分别断言，`exit 7` 的 `Status` 只在旧的对数行里打印过 | 各自一条断言：stdout 内容、`Status`（含 `exit 7` → 7）、`Pid != 0` | `P2 EXECUTE ok`、`P2 EXECUTE-WINDOWS ok` |

### 9.1 为什么 #42 没有"先红"

它是读代码时发现的，不是断言跑红的：本机的 `cmd /c ping` 写入失败后仍会继续跑，所以断言看到的子进程
在两个版本里都活着。修复仍然保留，因为 POSIX 上这不是"写入失败"而是 `SIGPIPE` 直接杀进程，而本机没有
能跑 Linux 植入体的环境。**这条按"已修、未由红变绿"记录，不当成验证过的修复。**

### 9.2 批次 3 未验证的部分

| 项 | 原因 |
|---|---|
| POSIX 上后台子进程不再被 `SIGPIPE` 杀死 | 本机只跑 Windows 植入体；posix 侧只有 `-Werror` 编译与 ctest |
| `EXECUTE_CHILDREN` 的"父 pid 是植入体" | 见 #43：本机沙箱过滤进程表，`ps` 看不到该子进程；有可见时才断言 |

---

## 10. `feat/implant-commands` 分支（批次 4：服务与系统）

> 7 条命令：`SERVICES` `SERVICE_DETAIL` `START_SERVICE_BY_NAME` `STOP_SERVICE` `REMOVE_SERVICE`
> `MOUNT` `IFCONFIG`。此前 6 条共用 `P2 SVC ok`，`STOP_SERVICE` 还在 `P2 MISC ok` 里；动作类只断言
> 过"幽灵服务被拒"，而错误文本不说明原因。

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 44 | `start-service-by-name` / `stop-service` / `remove-service` / `service-detail` 失败时只说 "cannot start/stop/remove/query"，**服务不存在（1060）和权限不足（5）读起来一样** | 平台层把 `GetLastError()` 丢了，handler 也没把服务名写进错误 | 新增 `sliver_service_last_error`，四处失败路径都记录 SCM/系统码；handler 输出 `命令 服务名: …（win32 码）` | `P2 START-SERVICE-BY-NAME ok` / `P2 STOP-SERVICE ok` / `P2 REMOVE-SERVICE ok` / `P2 SERVICE-DETAIL ok` 都要求错误里同时出现**命令名、服务名、1060** |
| 45 | `P2 SVC ok` 覆盖 6 条命令：`SERVICES`/`SERVICE_DETAIL`/`IFCONFIG`/`MOUNT` 只断言"有应答"，`START_SERVICE_BY_NAME`/`REMOVE_SERVICE` 只断言"幽灵被拒" | 共享标记 + 弱断言；`SERVICE-DETAIL` 连返回的名字是否就是查的那个都没比对 | 每条一条专属断言：列表要求名字唯一且 DisplayName/BinPath 真的填了；详情要求 `Detail.Name` 等于查询名；挂载要求每个条目有 MountPoint 且**植入体所在卷**在列表里、总空间非 0；网卡要求名字非空、至少一个带地址、至少一个带 MAC | `P2 SERVICES ok`、`P2 SERVICE-DETAIL ok`、`P2 MOUNT ok`、`P2 IFCONFIG ok` |

### 10.1 批次 4 未验证的部分

| 项 | 原因 |
|---|---|
| 真实服务的 start/stop/remove 成功路径 | 本机是 Low 完整性、非管理员，且对真实服务做启停/删除会改变系统状态；断言只做"幽灵服务必须被明确拒绝并给出原因"这一半 |
| Linux 侧的服务动作 | POSIX 由 dispatcher 按名字拒绝（`unsupported.c`），本批没有改它；ctest 已覆盖注册表同类事实，服务未加断言（POSIX 服务实现是 stub） |

---

## 11. `feat/implant-commands` 分支（批次 5：令牌与杂项，收口）

> 15 条命令：`LS` `CHMOD` `CHTIMES` `CURRENT_TOKEN_OWNER` `GETPRIVS` `REV_TO_SELF` `MAKE_TOKEN`
> `INVOKE_GETSYSTEM` `SHELL` `SHELL_RESIZE` `SCREENSHOT` `RECONFIGURE` `MEMFILES_LIST`
> `MEMFILES_ADD` `MEMFILES_RM`。这一批清掉了最后一个共享标记 `P2 MISC ok`。

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 46 | 15 条命令共用一个 `P2 MISC ok`：只要有一条打了 ok，其余 14 条的失败都看不见；块内 5 处失败还被写成 `P2 MISC NOTE`（`shell` 被拒、`screenshot` 被拒、`read-hive` 被拒……），永远不会让门禁变红 | 共享标记 + "环境可能不支持，所以只记 NOTE"的写法；`SHELL` 真正的断言 `P2 SHELL order ok` 甚至没登记进 `MARKER`，所以它既不算专属也不算共享 | 每条命令一条专属断言（15 个新标记），失败即 FAIL；`SHELL` 登记 `P2 SHELL ok` 主标记 + `P2 SHELL order ok` 作为额外标记 | `inject-config-selftest` 的 15 个新标记 + 批次 2 起生效的"命令级 FAIL 必红"检查 |
| 47 | `command_verification.py` 里 `MARKER` 有**两个 `"LS"` 键**（先 `P0 RPCERR ok`、后 `P2 MISC ok`），前者是死代码 | 手工追加映射时的重复键，Python 后值覆盖前值，不报错 | 只保留一个有意义的映射（`P2 LS ok`），`P0 RPCERR ok` 走 `EXTRA_MARKERS` | `66` 的专属/共享统计（重复键会让统计与事实不符） |

### 11.1 明确记录、不修的行为

| 现象 | 说明 |
|---|---|
| `SHELL_RESIZE` 只回一个空响应，**不会真的改窗口尺寸** | 管道式 shell 没有窗口概念，ConPTY 未实现。断言只固定"同一 envelope id 上有答复且无错误"，不假装尺寸生效 |
| `CHMOD` 在 Windows 上是空操作 | NTFS 无 POSIX 权限位；断言固定"接受请求且文件内容不被破坏"（10 字节仍是 10 字节） |
| `MEMFILES_*` 明确不支持 | 断言固定"三个入口都点名 memfiles 拒绝"，防止将来悄悄返回空列表冒充成功 |

### 11.2 分支收口数据

| 项 | 数值 |
|---|---|
| 66 概览「至少一条专属断言」 | **63 / 63** |
| 66 概览「仅被共享标记覆盖」 | **0** |
| 剩余共享标记 | 无（`P2 MISC ok`、`P2 SVC ok`、`P2 REG ok`、`P2 FILES ok`、`P2 EXECW ok` 全部退役） |
| 本分支记入本文件的缺陷 | #31 ～ #47，共 17 条（含 3 条环境事实/测试缺陷） |

---

## 12. 逐命令验收阶段（2026-12-11 起，一命令一验收）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 48 | `env <未设置的变量>` 控制台**什么都不打印** | 实现按名字过滤后一个都没匹配上就返回 0 项；官方 `getEnvHandler` 返回一项 `{Key: Name, Value: ""}`，控制台打印 `NAME=` | 请求带名字时恒返回一项：值取自平台查找，查不到为空 | `P2 ENV ok`（"after unsetenv and for a never-set name the answer is `<name>=`"） |
| 49 | Windows 上 `env username`（小写）查不到值；且返回的 Key 是环境里的原始大小写而非操作员输入的名字 | 用 `strcmp` 比较名字（区分大小写）；匹配后用 `vars[i].key` 作为 Key | 新增 `sliver_env_key_equal`（Win32 `_stricmp`、POSIX `strcmp`），Key 回显请求里的名字 | `P2 ENV ok` 的 Windows 小写用例 + `platform_units` 的 `env key compare` 单测 |
| 50 | `cd` 失败时错误里的路径被截断到约 85 字节（我自己在批次 1 修 #33 时引入的回归：256 字节缓冲 + `%.*s` 取 1/3） | 格式化时给路径和原因各留了缓冲的三分之一 | 缓冲 1280 字节、路径完整输出 | `P2 CD ok` 的 106 字节路径断言（错误里必须能读到 `tail-marker-w33`） |

---

## 13. 逐命令验收（续，`setenv` 迭代发现）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 51 | 设一个 5000 字节的值后，`env <name>` 回读为空 | 环境列表用定长 `value[4096]`，`WideCharToMultiByte` 目标缓冲不够时返回 0，代码把值置空 | `sliver_env_t` 改为堆字符串（`key`/`value` 指针 + `sliver_env_free` 逐个释放） | `P2 SETENV ok` 的 5000 字节回读断言 |
| 52 | `setenv` 收到超过 4096 的值时报 `setenv: missing variable`（既不对也不可行动） | handler 用 4096 栈缓冲，解码器**拒绝**超长（不是截断），而失败一律报"缺变量" | 值缓冲 32768（堆）、键 1024；解析失败改为 `malformed request (needs EnvVar{Key, Value}; key < 1024 bytes, value < 32768 bytes)`；`sliver_env_set` 失败带 `win32/errno` 码 | `P2 SETENV ok` 的"garbage → field list"断言 + 错误文本 |

---

## 14. 逐命令验收（`execute` 预诊，2026-12-11）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 53 | Linux 上 `execute -o sh -c 'echo $X'` 报 `DeadlineExceeded desc = implant timeout` | 客户端 `execute` 设了 `ParseErrorsWhitelist.UnknownFlags = true`，`-c 'echo $X'` 被静默吞掉 → 植入体无参启动 `sh` → `sh` 读 stdin；而植入体给子进程的 stdin 是**常开管道**（官方 Go 在 `cmd.Stdin == nil` 时给 `/dev/null`，读即 EOF），于是阻塞到 60 s 上限 | 待 `execute` 迭代修：子进程 stdin 改 NUL（Win32）/ `/dev/null`（POSIX）；验收单用 `execute -o sh -- -c '...'` | 未修（排队到 execute 回合）；本条先记录，避免被当成 `env set` 的问题 |

---

## 15. 逐命令验收（`ls` 第二轮，2026-12-11）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 54 | Windows 上 `ls` 一个含中文名的目录 → `rpc error: string field contains invalid UTF-8` | 列目录与 stat 用 ANSI API（`FindFirstFileA`/`GetFileAttributesExA`），中文名是 GBK 字节而 protobuf `string` 必须 UTF-8 | 改用 W API + `wide_to_utf8` | `P2 LS ok` 的 "UTF-8 name kept"（宿主侧先放一个中文名文件再列） |
| 55 | `ls <不存在的目录>` 只回空表、无错误 | 只用 `exists` 判断，未回 `Response.Err` | 目录打不开时回 `ls <dir>: <系统原因>` | `P2 LS ok` 的 "missing dir refused" |
| 56 | `ls <dir>/<pattern>` 与 `ls <文件>` 不生效 | 未实现官方的目录+模式拆分与通配过滤 | 新增 `sliver_path_match`（Win 不区分大小写、POSIX 区分）+ 拆分逻辑；带模式的列表不输出 `.` | `P2 LS ok` 的 "2 matched *.txt" |
| 57 | 用 `upload` 建中文名文件后 `ls` 看到的是乱码名（**待修，归 upload 回合**） | 写文件的路径仍走 ANSI（`fopen`），UTF-8 字节被当成 ACP | 待 upload 回合改成 `_wfopen`/`CreateFileW` | 暂无（已记入 upload 的验收要点） |

---

## 16. 逐命令验收（`ls` 第三轮，2026-12-11）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 58 | `ls C:/NoSuchDir_w33/x.txt` → `ls C:/NoSuchDir_w33: 操作成功完成。` | 平台层新加的 `sliver_fs_stat`/`sliver_fs_list` 失败时**没有调用 `sliver_fs_set_error()`**，错误码还是上一次成功操作留下的 0；`FormatMessageW(0)` 就是"操作成功完成" | 失败时记录 `GetLastError()`（Win32）/`errno`（POSIX） | `P2 LS ok` 的 missing-dir 断言新增"错误文本不得是 success 文案" |

---

## 17. 逐命令验收（`download`，2026-12-11）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 59 | `download <目录>` → `No files downloaded from the implant` | tar 遍历把磁盘路径与归档前缀混成一个变量，顶层成员被拼成 `/名字` | `root` 与 `prefix` 分开 | `test_tar`（按块走完归档）+ harness `downloadEdges` |
| 60 | 下载的 `.tar.gz` 解压软件打不开 | ① size/mtime 用 `%llo` 写成十六进制；② 用 `sliver_buf_put_bytes(buf,0,…)` 写原始字节（会插 protobuf tag） | 八进制 + `sliver_buf_append` | `test_tar` 逐字段校验头与校验和 |
| 61 | `download <不存在>` → `操作成功完成。` / `No error information` | 用 `sliver_fs_is_dir()` 判存在性，它不记录错误码 | 改用 `sliver_fs_stat()` | harness 的 missing-dir 断言（并要求错误文本不是 success 文案） |
| 62 | `download <大目录>` 几秒后**会话断连** | 打包成 35.8 MB 单条消息，超过 `SLIVER_FRAME_MAX_ENVELOPE`(8 MiB)，写帧失败即断链 | tar 遍历按 `SLIVER_DOWNLOAD_MAX_BYTES`(6 MiB) 提前停止并返回可执行错误 | `test_tar` 的截断标记 + 真机验证"会话存活" |
| 63 | `head -n/-c` 行为不对（**不是植入体问题**） | 控制台 `-n`=`--name`、`-c`=`--colorize-output`；正确是 `--lines`/`--bytes` | 验收单更正 | 验收单模板新增"命令名/参数核对"步骤（第 2 次踩到） |

---

## 18. 逐命令验收（`upload`，2026-12-11）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 64 | 上传 `中文.txt` 后 `ls` 看到乱码名 | 写文件走 ANSI `fopen`、`abspath` 走 `GetFullPathNameA`、`mkdir` 走 `CreateDirectoryA` | 新增 `sliver_fs_fopen`（`_wfopen`），路径相关 API 全换 W 版 | `P2 UPLOAD ok` 的 `uploadEdges`：中文名写入后 `ls` 能原样列出且内容正确 |
| 65 | `Path` 是已存在目录时落到兜底名 | `FileName`(5) 解码了但没用 | 目录目标拼 `Path/FileName` | 同上（`FileName` 用例） |
| 66 | 目录上传不支持 | `IsDirectory`(6) 没解码 | 加字段 + ustar 解包器 `sliver_tar_extract`（含 pax/GNU 长名） | `uploadEdges` 的 tar.gz 目录用例（2 个文件） |
| 67 | 重复上传目录后文件内容翻倍 | 解包时用追加模式写 | 成员已存在且无 `Overwrite` → **跳过并计数** | `uploadEdges` + 真机 `0 written, 2 skipped` |
| 68 | 回包 `Path` 是请求里的相对路径；失败文本 `No error information` | 官方回 `filepath.Abs`；`fopen` 失败没记录 errno | 回绝对路径；`fileio.c` 每个打开失败都记录 `errno`/`GetLastError` | 真机：`write failed (No such file or directory)` |

---

## 20. 逐命令验收（`rm`，2026-12-11）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 72 | `rm` 回包 `Path` 是请求字符串；失败文本前缀是 `rm` 且路径被截断 | 未取绝对路径；256 缓冲 + `%.*s` 取 1/3 | 回 `abspath`；1280 缓冲；前缀改 `remove`（`os.Remove` 的文案） | `P2 RM ok` + 真机 `remove …: 目录不是空的。` |
| 73 | 卷根拒绝文案带 `rm <路径>:` 前缀 | 官方是纯文本（`errors.New`） | 逐字对齐 | 真机 `cowardly refusing to remove volume root without force` |
| 74 | `rm C:\` 被控制台吃成 `rm C:` → Windows 把它当"当前目录"并真的去删（桌面） | 别名解析；官方同样会中招 | **有意差异**：`X:` 形式按卷根拒绝 | 真机 `rm "C:/"` 与 `rm C:` 均被拒绝 |

---

## 21. 逐命令验收（`cp` / `mv`，2026-12-11）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 75 | `cp`/`mv` 失败时每条路径只显示约 63 字节 | 256 字节缓冲 + `%.*s` 取 1/4 | 1400 缓冲 + 显式精度（源码/目标各 600、原因 190） | `P2 CP ok` / `P2 MV ok` + 真机两条完整路径 |

---

## 22. 逐命令验收（`chmod`，2026-12-11）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 76 | Windows 上 `chmod 0444` 毫无效果 | 平台层读出属性又原样写回（空转） | 解析 mode，`0200` 位控制 `FILE_ATTRIBUTE_READONLY`（`os.Chmod` 语义），改用 `SetFileAttributesW` | 真机：`-r--r--r--` + 覆盖上传被拒 |
| 77 | Linux 上 `chmod` 报 `No error information` | 平台层解析失败时不记 `errno` | 失败记录 `EINVAL`；mode 接受 `0644`/`0o644`/`0x1a4`/十进制 | 真机权限位变化 |
| 78 | 参数写反时报 `file operation failed (see the implant log)` | 解码失败只回 -1；且 mode 缓冲放不下长路径时解码直接失败 | 解码失败回带 usage 的文本；mode 不像权限时给提示 | 真机：`chmod: cannot parse the request (usage: chmod <path> <mode>)` |

---

## 23. 逐命令验收（`chown`，2026-12-11）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 79 | `chown --recursive` 直接回 `recursive is not supported yet` | 只用单层 `sliver_chown` | 遍历目录逐项 chown，失败计数 | 真机：`3 item(s) could not be changed` |
| 80 | Linux 上错误标签写成 `win32/errno 1` | 文本里写死了两个平台的词 | 新增 `sliver_fs_error_tag()`（`win32` / `errno`） | 真机：Windows `win32 1332`、Linux `errno 1` |

---

## 24. 逐命令验收（`chtimes`，2026-12-12）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 81 | Windows 上给中文名文件 `chtimes` 失败 | `CreateFileA` 走 ANSI 代码页 | `CreateFileW`（`utf8_to_wide`） | 真机：`中文.txt` 改时间成功 |
| 82 | 时间越界时控制台显示**上一次**的错误原因 | 越界分支只 `return -1`，没记录错误码 | 记录 `ERROR_INVALID_PARAMETER` | 代码审查 + harness `P2 CHTIMES ok` |
| 83 | `chtimes` 失败文本路径被截断到约 85 字节 | 256 缓冲 + `%.*s` 取 1/3 | 1280 缓冲、完整路径 | 真机：`chtimes C:/NoSuchDir_w33/x.txt: 系统找不到指定的路径。` |

---

## 25. 逐命令验收（`screenshot`，2026-12-12）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 84 | 大屏（4K/多屏）PNG 可能超过单条消息上限，传输层拒收后会话直接断开 | 没有大小预算 | `sliver_screenshot_capture(…, max_bytes)` 超过 6 MiB 时减半重抓（1/2…1/8），仍超才报错 | `P2 SCREENSHOT ok` + 代码里的 `LOG_WARN` 分支 |

---

## 26. 逐命令验收（`whoami`，2026-12-12）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 85 | `whoami` 的 `Logon ID` 与官方不一致（裸用户名） | 注册 Username 只取 `USERNAME`；POSIX 只读环境变量 | Windows 用 `USERDOMAIN\\USERNAME`（退回令牌 SID 解析）；POSIX 用 `getpwuid(geteuid())` | harness `P2 WHOAMI ok: "DESKTOP-V3AV2PG\\dell"` + 真机两行都带域名 |
| 86 | **zig/musl 的 Linux 构建失败**：`call to undeclared function 'getpwuid'`、`struct passwd` 不完整 | `posix/net.c` 缺 `<pwd.h>`/`<unistd.h>`，glibc 靠间接包含通过、musl 不通过 | 补两个头文件 | 我用真机那条 zig 构建命令复现并验证到 `Linking C executable` |
| 87 | zig 构建刷 `-Wnewline-eof`（9 个文件末尾缺换行） | 历史遗留 | 统一补末尾换行 | 构建输出干净 |

---

## 27. 逐命令验收（`getprivs`，2026-12-12）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 88 | 管理员令牌下 `getprivs` 让植入体**瞬间退出**（无任何日志） | `LookupPrivilegeDisplayNameW` 第 5 参数是 `LPDWORD`，传了 `LANGID*`（2 字节）→ API 写 4 字节覆盖栈帧 | 改 `DWORD lang`；并给该调用加 SEH 兜底（故障只退回内置表并打 WARN） | 行级日志 + 真机 5 行中文描述 |
| 89 | `privs_query` 在尺寸探测失败时用 4096 写进小分配（潜在堆越界） | 首次 `GetTokenInformation` 返回 `size==0` 时没有拦 | `size < sizeof(TOKEN_PRIVILEGES)` 直接返回 NULL；按 size 校正 `PrivilegeCount` | harness `P2 GETPRIVS ok` |
| 90 | `handle_getprivs` 在会话读取线程上用 25 KiB 栈数组 | 固定 `sliver_priv_t privs[64]` | 改堆分配（96 行）+ 进出日志 | 同左 |

---

## 28. 逐命令验收（`rev2self` / `make-token`，2026-12-12）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 91 | `rev2self` 失败时没有原因 | 只回 `RevertToSelf failed` | 带 `win32 N`（`sliver_token_set_error`） | 真机 `Back to self...`；harness `P2 REV2SELF ok` |
| 92 | `make-token -u … -p …` 报 `Win32 1367` | `LogonUser` 的 provider 没跟着 logon type 走：`NEW_CREDENTIALS` 只接受 `LOGON32_PROVIDER_WINNT50` | 按类型选择 provider（与 Go 相同），空 domain 传空串而非 NULL | 真机 `Successfully impersonated`；`-T LOGON_INTERACTIVE` 下 `Current Token ID` 切到 `slivertest`、错误密码 `Win32 1326`；harness `P2 MAKE-TOKEN ok` |

---

## 29. 逐命令验收（`getsystem` 暂挂，2026-12-12）

| # | 症状 | 根因 | 状态 |
|---|---|---|---|
| 93 | `getsystem` 让会话断连：`yamux: frame type 0 claims 262066 bytes (limit 65536)` | `SLIVER_YAMUX_MAX_FRAME` 只有 64 KiB，服务端一条帧 262 KB | **已修**：1 MiB（并把按帧上限开在栈上的 I/O 缓冲改为固定 16 KiB 循环读） |
| 94 | `getsystem` 报 `implant timeout` + `bad frame (rc=-2)`，与大窗口无关 | **yamux 流生命周期**：读完整条信封后 `forget`，后续帧进入被重建的空流，跨帧消息永远拼不完整 | **未修（已知问题）**，实现与追踪保留，单独一轮修 |
| 95 | 原 `getsystem` 用具名管道等 3 秒再 `RevertToSelf`，实际什么都不做 | 机制与官方完全不同 | **已改**为"注入新植入体到 SYSTEM 进程"，等 #94 修好再验 |

---

## 30. 逐命令验收（`ps`，2026-12-12）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 96 | `ps` 无论是否 `--full` 都做全量查询（每进程一次 OpenProcess + 令牌查询），大机器上明显慢 | 没有解 `PsReq.FullInfo`，平台层也没有快路径 | 解字段并透传 `sliver_proc_list(full, …)`；Windows 快路径跳过 arch/owner/cmdline，POSIX 跳过 stat 与 cmdline | harness `P2 PS-FIELDS ok: 11/12 owners, 11/12 cmdlines, 12/12 archs`（带 FullInfo）+ 真机 `ps`/`ps --full` 对照 |

---

## 31. 逐命令验收（`netstat`，2026-12-12）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 97 | `netstat` 的 `-u/-6/-l` 无效，永远全量返回 | `NetstatReq` 的 5 个过滤字段没解 | 解字段 + 按协议/地址族/状态过滤 | 真机 `netstat`/`-l`/`-u`/`-6`/`-4` 组合全部正确 |
| 98 | 空结果返回错误文本 | 把"0 条"当成失败 | `n==0` 返回空列表，只有枚举失败才报错 | 同左 |
| 99 | Linux `State` 是 `0A`/`01`，`-l` 空表 | `/proc/net/tcp` 状态码未映射 | 映射 11 个状态名（大小写不敏感） | 真机 `ESTABLISHED`/`LISTEN`/`CLOSE` |
| 100 | Linux `PID/Program Name` 全空 | 没做 inode → pid 反查 | 扫 `/proc/<pid>/fd` 建 inode 表 | 真机 `5531/ARBITRARY_IMPOR` |
| 101 | Linux IPv6 地址错乱（`::100:0`） | `/proc/net/tcp6` 是四个主机序 32 位字，取字节顺序错 | 小端展开 + `inet_ntop` | 待真机复验（`::1:323`） |

---

## 32. 逐命令验收（`ifconfig`，2026-12-12）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 102 | Linux 的 `#` 列是 0/1/2 位置序号，与 `ip link` 对不上 | POSIX 枚举时按出现顺序编号 | 改用 `if_nametoindex()` | 真机 `lo`=1、`eth0`=2 |
| 103 | Linux `lo` 的 MAC 显示 `00:00:00:00:00:00` | `sockaddr_ll` 对回环返回全零且长度 6 | 全零视为无 MAC（与 Go 的 nil 一致） | 已改，待真机复验 |

---

## 33. `getsystem` 专项（2026-12-12）——**撤回 #94 的错误结论**

| # | 症状 | 真因 | 修复 |
|---|---|---|---|
| 104 | `yamux: frame type 0 claims 262066 bytes (limit 65536)`，会话直接断 | `SLIVER_YAMUX_MAX_FRAME` 64 KiB 小于服务端一帧的大小 | 1 MiB（并把按帧上限开在栈上的 I/O 缓冲改为固定 16 KiB 循环读） |
| **105** | `implant timeout` + `bad frame (rc=-2)`，同一条流上反复重发 | **`SLIVER_FRAME_MAX_ENVELOPE` 8 MiB < 实际信封 23,210,182 字节**（`getsystem` 请求里带整个新植入体）→ 合法帧被判"错位"后整条流被排空 | 64 MiB；`SLIVER_YAMUX_MAX_BUFFERED` 32 MiB（原 `window×2` = 2 MiB 会 RST 掉合法大消息） |
| **#94（撤回）** | 曾判定为 "yamux 流生命周期缺陷（读完信封即 forget）" | **误判**。单元用例 `test_split_envelope`（74+4+300 三帧）证明跨帧拼接正常；十六进制前缀证明 74 字节签名 + 4 字节长度布局与我们一致 | 记录保留以说明排查过程，结论以 #105 为准 |
| 106 | `frame: prefix ... len=23210182 looks misaligned` | 同上（8 MiB 上限）+ 读取器没有自愈能力 | 帧读取器改为**有界重同步**（64 KiB 窗口内找下一个 `Ed` 魔数），失败才丢流 |
| 107 | `SeDebugPrivilege unavailable (win32 0)` | `sliver_priv_enable` 失败不记错误码（真实是 1300 `ERROR_NOT_ALL_ASSIGNED`） | 记录并回报真实码 |
| 108 | `injection into spoolsv.exe failed` 无细节 | 注入失败不记录失败步骤 | `inject.c` 记录 `OpenProcess`/`VirtualAllocEx`/`WriteProcessMemory`/`VirtualProtectEx`/`CreateRemoteThread` 与错误码 |

---

## 34. 逐命令验收（`getuid` / `getgid`，2026-12-12）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 109 | Windows 上 `getuid`/`getgid` 输出空白 | 注册消息的 `Uid`/`Gid` 从未填充（Go 用 `user.Current()`） | 平台函数 `sliver_uid`/`sliver_gid`（win32 令牌 SID 字符串、posix `geteuid/getegid`），两处注册点填入 | harness `REGISTER uid="S-1-5-21-…"` + 真机 Windows SID / Linux `1000` |

---

## 35. 逐命令验收（`execute`，2026-12-12）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 110 | `--env-inheritance` 无效 | `ExecuteReq.EnvInheritance`（字段 6）从未解码 | 解码并透传到平台层 | 真机三种语义对照 |
| 111 | `--env k=v` 在 Windows 仍继承全部环境变量；**POSIX 完全忽略 env** | Windows 环境块永远"继承+覆盖"；POSIX 用 `execvp` 根本不传 envp | Windows 按语义构建（不继承时只用给定变量）；POSIX 自建 `envp` + `execvpe` | 同上 |
| 112 | Linux `execute -o /bin/sh` 挂到 RPC 超时 | 子进程继承植入体 stdin，shell 等输入 | 子进程 stdin 重定向到 `/dev/null`（Go 的 `cmd.Stdin == nil`） | 真机立即返回 |
| 113 | Windows `execute -o cmd.exe` 挂到 RPC 超时 | 同上，`NUL` 只在 capture 且句柄无效时使用 | 无条件给子进程 `NUL` stdin | 真机立即返回 |

---

## 36. 大文件下载（2026-12-12）

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 114 | 80 MiB 文件 `download` 提示成功，但只落盘 **50331648** 字节（48 MiB） | `SLIVER_DOWNLOAD_MAX_BYTES` 48 MiB 把读取**静默截断** | 上限提到 192 MiB，信封上限提到 256 MiB | 真机 Linux 83886080 字节 / Windows 81943040 字节 |
| 115 | 超限时仍是静默截断而非报错 | 拒绝逻辑本轮误改被回退 | **待办**（独立小修） | — |

---

## 37. `shell` 的 PTY 接线（2026-12-12）

> 步骤 1 交付 PTY 层时只保证"能编过"：`src/modes/shell.c` 仍走管道，`src/platform/win32/pty.c`
> 从未被执行过。接线（步骤 2）第一次真正跑起来，暴露了下面 4 个缺陷和 1 个**主机侧**限制。
> **撤回的结论**：`105`/`106` 曾写"PTY 层已就绪，按 6 步接线即可"。实际是：Windows 侧的
> ConPTY 通路在本机（Windows 11 24H2）**无法把子进程 stdio 送到 master**，与我们的代码无关，
> 因此接线必须带一个"真的能用吗"的功能自检，并在自检失败时回落到管道。

| # | 症状 | 根因 | 修复 | 现在由什么防线挡住 |
|---|---|---|---|---|
| 116 | `shell` 走 PTY 后子进程退出，隧道却永不关闭（日志停在最后一条 `tunnel ... opened`） | Linux 上 slave 全部关闭时 master 的 `read()` 返回 **EIO**，不是 0；`sliver_pty_read` 把它当 `-1`（错误），读线程的循环条件只在 `<=0` 时 break —— 但上层拿到的是"错误"而非 EOF，`-1` 与 `-2` 混在一起后语义就丢了 | `EIO` 明确映射成 `0`（EOF），并在 `pty.h` 写明"0 = 终端结束" | `tests/unit/test_pty.c` 的 `read reports EOF after the child exits`（POSIX ctest 常态断言） |
| 117 | 真机 `ShellReq{EnablePTY:1}` 直接失败：`Shell.Response.Err` 为空但隧道从未建起 | `CreateProcessA(path="cmd.exe")` 的 `lpApplicationName` **不查 PATH**，返回 `ERROR_FILE_NOT_FOUND(2)`；管道那条路用的是 `sliver_child_spawn`（内部会解析） | win32 `pty.c` 先调 `sliver_resolve_exe()`（同时把 `/` 归一成 `\`）再建进程 | 单元测试 `spawn`（Windows 上用 `cmd.exe` 裸名启动）；harness `P2 SHELL-PTY` 同时覆盖 |
| 118 | **本机** ConPTY 子进程的 stdio 不通：`cmd.exe /K` 启动后约 100 ms 退出（exit 0），控制台只吐出 `ESC[?9001h ESC[?1004h` 两条初始化序列；`cmd /c echo hi` 的输出跑到**调用方控制台**而不是 pty | 与本项目代码无关：用与微软样例等价的最小探针（无 implant 代码，`CreateProcessW` + `PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE`）同样复现 —— 子进程**确实**挂在伪控制台上（其 `mode con` 报的是请求的 100x30），但**标准句柄仍是调用方的**；写 `CONOUT$` 能进 pty，写 stdout 不能。已排除：`bInheritHandles` TRUE/FALSE、ANSI/W 入口、`cb` 104/112、`CREATE_NEW_CONSOLE`、`STARTF_USESTDHANDLES(NULL)`、调用方 `FreeConsole()`、建后 `ResizePseudoConsole`（后者只让整屏重绘，stdout 仍不通） | 新增 `sliver_pty_available()`：首次请求 PTY 时**功能自检**（起 `cmd /c echo pty-selftest-ok`，要求 marker 出现在 master 上，2 s），结果进程内缓存；不通则 `shell` 回落管道，并在 `Shell.EnablePTY` 里**如实回答 0** | 单元测试在自检失败时打 `skip:`（不算失败）；harness `P2 SHELL-PTY` 断言"应答里说用哪个载体，就必须用那个载体跑通 echo"，绝不允许"活着但没输出" |
| 119 | 某些 ConPTY 版本建好伪控制台后不吐流（只在初始化序列后静默） | 第三方 ConPTY 封装里记录的 workaround：建后需显式 `ResizePseudoConsole` 一次 | `sliver_pty_spawn` 成功后按同尺寸 kick 一次 | 同上（本机 kick 后确实出现整屏重绘） |
| 120 | MSVC `C4701: 使用了可能未初始化的局部变量 "si"` | `CreatePseudoConsole` 失败分支 `goto fail` 在 `memset(&si, ...)` 之前，`fail:` 里读 `si.lpAttributeList` 可能是野指针 | `si`/`pi` 在第一个可失败调用之前清零 | 本分支 `implant.vcxproj` 构建零警告（该告警曾在本分支被忽略过一次） |
| 121 | Windows 测试构建红了：`test_platform.c(84): error C2198: sliver_build_env_block 参数太少`，而 `ctest` 仍报 15/15 全绿 | `execute` 回合（#111）给 `sliver_build_env_block` 加了 `env_inherit` 参数，**Windows-only** 的单测没跟着改；编译失败后 ctest 跑的是上一次的旧 `test_platform.exe`——"绿"是假的 | 单测补上新参数，并按 #111 语义加断言（`env_inherit=0` 时块里**只有**这两个变量） | `build/msvc-x64` 构建零错误零警告 + `test_platform` 的 `env block: only the two overrides = 2`；**注意**：`ctest` 全绿不能证明构建成功，构建步骤本身要单独看 |
| 122 | 验收时 `shell --pty` 报 `unknown flag: --pty`；Windows 目标跑 `shell` 只能证明管道；Linux 目标跑 `shell`（默认要 PTY）只打印 `[!] Failed to save terminal state` 就退回提示符 | 两个**客户端侧**闸门，都在 `client/command/shell/shell.go`：① 只有 `-y/--no-pty`，**没有** `--pty`；② `if session.OS != linux && != darwin { noPty = true }` —— **按目标 OS** 决定，所以 Windows 目标永远走管道；③ `enablePTY` 时先 `term.MakeRaw(0)`，失败就 `管理 shell 置为 detached` 并返回，一个字节都不转发（控制台不在真终端上时必然失败） | 不改客户端（上游行为）；改为用单测 `shell_pty_wiring` 直接驱动 `sliver_rpc_handle_shell`/`_tunnel_data`/`_resize`/`_tunnel_close`，把"EnablePTY=1 → 终端 → 隧道 → resize → 关闭"整条链在 POSIX 上端到端证明 | `ctest` 的 `shell_pty_wiring`（7 条断言：载体应答、TunnelID、Pid、回显、`stty size`=30 100、关闭后子进程消失、不回发 close）；验收文档 `104` §30.8 写明每个平台该跑什么、看哪里的真值 |

**验收边界**：POSIX 侧 PTY 已端到端证明（echo 回显、`stty size` 等于请求行列、resize 后随即变化、
子进程退出后 EOF 关隧道）。Windows 侧真正的终端语义（回显 + 几何）只能在 **stdio 能进 master 的主机**
上验证；本机（含验收用 Win10 VM 待测）暂时只能证明"如实回落 + 管道 shell 不回归"。

---

## 37. `shell` / PTY（2026-12-12）

| # | 症状 | 根因 | 修复 | 防线 |
|---|---|---|---|---|
| 116 | Linux 目标 `shell` 得到 0x0 终端，`vim`/`top` 空白 | `ShellReq.Rows/Cols` 为 0 时 POSIX 侧"保持内核默认"，而默认就是 0x0 | `rows==0→24`、`cols==0→80`（spawn 与 resize 两处） | `pty: child … (80x24)` + `shell_pty_wiring` |
| 117 | 日志把可用 PTY 打成 `0x0`，误导排查 | `LOG_INFO` 打印的是请求值而非生效值 | 打印生效尺寸并用 `[console sent no size, 80x24 default]` 注明来源 | 同上 |
| 118 | **Windows 控制台**对 Linux 目标执行 `shell` 必报 `Failed to save terminal state` | 官方 `term.MakeRaw(0)` 在 Windows 把 `0` 当句柄 → `GetConsoleMode(0)` 失败 | **有意偏离上游**：改为 `term.MakeRaw(int(os.Stdin.Fd()))`（含 `term.Restore`），2 文件 4 行 | 回退见 `104` §30；植入体不受影响 |

---

## 38. `shell` / PTY 收尾（2026-12-12）

| # | 症状 | 根因 | 修复 | 防线 |
|---|---|---|---|---|
| 119 | `seq 1 5000` 后控制台卡死、`exit` 发不出、客户端无法输入 | 每读到 1–4 字节就发一帧，**每帧占一条 yamux 流**，数十秒耗尽对端流表 | 合并发送：攒到 4 KiB 或 PTY 暂无数据（`-2` 是天然 flush 点）再发 | 真机 `len=8190` 帧、`exit`/`ping` 正常；`ctest` 16/16 |
| 120 | 方向键显示 `^[[A`、无历史 | 默认 `/bin/sh`（Kali 上是 dash，无行编辑器） | 默认优先 `/bin/bash`，不存在回落 `/bin/sh` | 真机 bash 提示符；或 `shell -s /bin/bash` |
| 121 | 拖动窗口后 `tput cols` 仍 80 | **客户端**取不到自身终端尺寸，请求与 resize 都带 0 | 植入体按 80×24 兜底并如实回报；客户端待修（见 `104` §31） | `P2 SHELL-RESIZE ok`、`shell_pty_wiring`（子进程 `stty size` 断言 30×100→50×132） |

---

## 39. 大文件传输能力（2026-12-12）

| # | 症状 | 根因 | 处理 | 防线 |
|---|---|---|---|---|
| 115 | >192 MiB 的文件下载被静默截断（80 MiB 曾被切成 48 MiB） | 单响应上限，超限不报错 | 先补**明确报错**（真机双端 PASS），再给客户端加**分片+续传**（`--chunk-size 190MiB`、`--resume`） | `download big300.bin` → `exceeds the 201326592 byte limit of one response`；分片路径验收单见 `104` §32 |
| 122 | 上传大文件无分片能力 | `UploadReq` 无 offset，官方 `upload` 是覆盖式 | **待办**：客户端切片上传到 `name.partNN` + 靶机 `execute` 拼装（零协议改动）；或加 `Append` 标志（动服务端） | — |

---

## 40. 分片下载收尾（2026-12-13）

| # | 症状 | 根因 | 修复 | 防线 |
|---|---|---|---|---|
| 123 | Windows VM 上 400 MiB 下载 `DeadlineExceeded`，且 `Ctrl+C` 打不断 | 190 MiB 一片超过该机 60 s gRPC 预算；循环用 `context.Background()` 不可取消 | 失败自动减半（下限 8 MiB）重试；改用 `signal.NotifyContext`，Ctrl+C 立即停止并提示续传偏移 | 真机：`retrying at 95 MiB` 后成功；`Interrupted … from N bytes` |
| 124 | 分片下载无进度显示 | 只用了 spinner | 每片打印 `[pct] done/total  speed`；远端大小用一次 `Ls` 取（best effort） | 真机进度行 |

---

## 41. 分片上传（2026-12-13）

| # | 症状 | 根因 | 处理 | 防线 |
|---|---|---|---|---|
| 122 | 大文件上传无分片能力 | `UploadReq` 无 offset/append | 新增 `Append = 8`（implant 扩展）+ 客户端 `--chunk-size` 切片；首片覆盖、其余追加 | 待真机验收（Windows/Linux 各 300/400 MiB） |

---

## 42. 分片上传收尾（2026-12-13）

| # | 症状 | 根因 | 修复 | 防线 |
|---|---|---|---|---|
| 122 | 大文件上传无分片能力 | `UploadReq` 无 offset/append | `Append = 8`（implant 扩展）+ 客户端 `--chunk-size`（32 MiB） | 真机 300 MiB 双端 PASS（47.9 / 126.8 MiB/s） |
| 125 | 修完上限仍整文件单发、300 MiB 撑掉会话 | `upload` 的 `--chunk-size` flag 被一次 `git checkout` 回退，`GetInt64` 返回 0 静默降级 | 补回 flag（32 MiB 默认） | 真机进度行 + 上传成功 |
| 126 | 片超限时只报"cannot decode the gzip payload" | 解压器把"超出 max_out"与"数据损坏"报成同一句 | 上限提到 256 MiB；错误文案待细化（低优先） | — |

---

## 43. `socks5` 实现过程（2026-12-13）

| # | 症状 | 根因 | 修复 |
|---|---|---|---|
| 127 | 首个 socks 帧到达后**整个会话掉线** | handler 返回 0，分发表去发 0 字节响应 → `mtls: frame write failed` | handler 全部返回 `-2`（8 条路径统一） |
| 128 | 关闭帧（close=1）后再次掉线 | 仅改了部分返回路径，`close_conn` 分支仍是 0 | 统计函数内所有 return，全部改 -2 |
| 129 | 关闭后出现 `socks: tunnel 0 send … close=1` | `socks_release()` 用 memset 清了 `stop`/`id`，读线程据此误发 | release 只清必要字段，读线程缓存自己创建时的 id |
| 130 | 早期把 `Username/Password` 当目标 | 误读协议：那是代理自身凭据，目标是 CONNECT 报文里的地址 | 改为在植入体实现 SOCKS5 服务端状态机 |

---

## 44. `shell` resize（2026-12-14）

| # | 症状 | 根因 | 修复 | 防线 |
|---|---|---|---|---|
| 121 | 拖窗口后 `tput cols` 恒为 80 | 控制台 `term.GetSize(stdout/stdin)` 失败 → 请求带 0/0，我们只能兜底 80x24 | 新增 `terminalSize()`：Windows 用 `CONOUT$` + `GetConsoleScreenBufferInfo`；POSIX 依次 stdout/stdin//dev/tty | 真机 `PTY 120x30`、`stty size` = `30 120`、`type 135` 生效 |

---

## 45. Release 模式与模式矩阵（2026-12-14）

| # | 症状 | 根因 | 修复 | 防线 |
|---|---|---|---|---|
| 130 | Release 下 `shell`/`execute` 在桌面弹出 cmd 窗口 | GUI 子系统进程无控制台，`CreateProcess` 给子进程新建了控制台 | 两处 spawn 加 `STARTF_USESHOWWINDOW`+`SW_HIDE` 与 `CREATE_NO_WINDOW` | 真机 Release `shell` 无弹窗 |
| 131 | Windows 上 `download <相对文件名>` 没有进度显示 | `remoteFileSize()` 需要目录做 `Ls`；无分隔符的路径直接返回 0 → 无 total | 无分隔符用 `.`、`C:file` 用盘根 | 待 Release 复测 |
| 132 | Release 无任何日志，排障困难 | `LOG_DEBUG` 编译期移除，`[info]` 写 stderr 而 GUI 进程无 stderr | 用 `generate-cpp --debug-file` 或运行时 `SLIVER_LOG_FILE` | 矩阵 1.2 节写明取证方式 |

---

## 46. http(s) 传输与大文件（2026-12-14）

| # | 症状 | 根因 | 修复 |
|---|---|---|---|
| 134 | http 大响应失败后会话**挂死**（心跳堆积，最终 `implant timeout`，没有重连） | session 读循环把 `recv < 0` 当成"继续重试"，在已污染的连接上死循环 | 连续 3 次读错误 → `LOG_WARN` 并 `rc = -1` 走既有重连路径 |
| 133 | session+http(s) 下 `download 400 MiB` 全部超时（190→95→47→23→11→5 MiB 逐级失败），Windows 会话还掉线；`upload` 却正常（86–180 MiB/s） | 故障在**响应路径**：http 通道读到 `SLIVER_HTTP_MAX_RESPONSE`（4 MiB）就 `break`，响应体没读完、信封解析失败 → RPC 超时；连接被污染后后续请求全部超时 | ① 上限提到 **64 MiB**，超限时**明确报错并关连接**（不再静默 break）；② 客户端按**传输类型**限制片大小：http(s) **32 MiB**、dns **32 KiB**、mtls/wg 保持 190 MiB（`capChunkForTransport`），并在下载/上传前打印 `chunk capped at N bytes for this transport` |

---

## 47. http(s) 大文件下载（2026-12-14 收尾）

| # | 项目 | 结论 |
|---|---|---|
| 135 | http 片大小与超时 | 实测边界：1 MiB 可行（6.0 MiB/s），8 MiB 及以上超时；客户端默认已固定 1 MiB |
| 136 | 中断后会话 | Release http 下 Ctrl+C 中断下载后 `ping`/`getprivs` 正常，**不再掉线** |
| 137 | `generate-cpp --debug-file` 不生效 | `SliverConfigGen.cmake` 未处理 `DEBUG_FILE`，日志只进控制台；落文件需运行时 `SLIVER_LOG_FILE`（待实现接线） |

---

## 48. beacon 模式验收（2026-12-14）

| # | 症状 | 根因 | 状态 |
|---|---|---|---|
| 138 | beacon `download` 400 MiB 只回 190 MiB 且不报错；相对路径还先报 `does not exist` | 单响应上限（192 MiB）在 beacon 路径下变成静默截断；相对路径按 beacon 的 cwd 解析 | **待修**：截断必须报错；beacon 下载建议走分片（每片一个 task） |
| 139 | `tasks fetch` 无法保存：`open : The system cannot find the file specified` | 保存时没有文件名来源（响应 `Download.Path` 未被使用） | **待修**：用 `Download.Path` 的 basename，缺失时要求 `--save` |
| 140 | beacon `upload` 显示 789–886 MiB/s | 控制台的进度是"本地读+入队"速度，未等 task 完成 | 文档说明（`107 §4.3`），必要时改为按 task 完成回调推进 |

---

## 49. beacon 大文件传输收尾（2026-12-14）

| # | 状态 | 结论 |
|---|---|---|
| 138 | **已修** | 控制台在 beacon 下按片循环、每片一个 task；不再出现"只回 190 MiB" |
| 139 | **已修** | `tasks fetch` 用 `Download.Path` 预填文件名，空输入明确报错 |
| 140 | **已修** | beacon upload 进度改为等待 task 完成后的真实速度（1.4 MiB/s），不再是入队速度（789 MiB/s） |

---

## 50. DNS 通道无法验收（2026-12-14）

| # | 结论 | 证据 |
|---|---|---|
| 141 | **环境阻断，非代码缺陷** | 服务端 UDP 15353/15354 均已绑定（netstat 可见 PID），但 `nslookup` 对 `127.0.0.1` 与 `192.168.109.1` 全部超时；官方 Go 植入体同样连不上；`sliver.log` 无任何查询记录。我方 URL 解析/分片字段/TXT 类型/发送端口均已核对正确。 |

---

## 51. 片大小与请求标志（2026-12-14）

| # | 症状 | 根因 | 修复 |
|---|---|---|---|
| 142 | `download -c 8388608` 仍打印 `chunk capped at 1048576` | `capChunkForTransport()` 无条件下压到 1 MiB，吞掉了显式 `-c` | 拆成 `defaultChunkForTransport()`（未传 `-c` 时用：http 8 MiB / dns 32 KiB / 其它 190 MiB）与 `maxChunkForTransport()`（上限：http 16 MiB），仅上限会打印提示 |
| 143 | beacon 等待单片 10 分钟后报 `did not complete in time` | 等待超时固定 10 分钟，长片（1 MiB×400）累计超出 | 与 #142 同源：放大片后片数从 400 降到 25–50；后续再把超时按传输放宽 |

---

## 52. beacon 大结果卡死派发（2026-12-14）

| # | 症状 | 证据 | 根因判断 | 处置 |
|---|---|---|---|---|
| 144 | beacon+http 用 4 MiB 以上片下载时，Download 任务永远停在 `sent`，**排在它后面的任务（含 `Ls`）也不再执行**；之后连 1 MiB 片也超时 | `tasks` 中 `cd5bc279 Download sent`、`9d965184 Ls sent`，`Completed` 停留在 1970 | beacon 的任务在派发循环里**串行执行**；超大结果无法随一次 check-in 送出，循环被占住 → 整条队列死锁（1 MiB 时结果较小可通过，与实测一致） | **临时**：客户端禁止 beacon+http 超过 1 MiB 的片（`f52d1ca2`+本次）；**根治（下一轮，方案 A+B）**：① 任务改由工作线程执行，派发循环只收发；② 结果投递加"容量 + 超时"，投不进就回明确错误而不是阻塞 |

---

## 53. MaxBytes 语义回归（2026-12-14）

| # | 症状 | 根因 | 修复 |
|---|---|---|---|
| 145 | session harness `P2 DOWNLOAD FAIL: MaxBytes=5 returned 0 bytes` | 为修 `#138` 在 `MaxBytes` 分支加了"超限即报错"，把合法的前缀读取（`head`/`hexedit`/`--bytes`）判成截断 | 撤销该拒绝逻辑，恢复"按上限截断"；beacon 大文件由控制台 `Start/Stop` 分片覆盖 |

---

## 54. P0 首轮验收（2026-12-14 晚）

| # | 症状 | 根因 | 处置 |
|---|---|---|---|
| 146 | **S-HTTP-1 回归**：session+http `download big400.bin` 立即 `DeadlineExceeded`，停在 0 字节（此前 PASS） | 上一轮"默认值 vs 上限"改动把 **http 默认片设成 8 MiB**，而 8 MiB 正是本机实测过不去的尺寸（`#135`） | 客户端 http 默认改回 **1 MiB**（上限仍 16 MiB，显式 `-c` 可放大）；需重测 S-HTTP-1 |
| 147 | B-HTTP-1 用 `-c 4194304` 时任务变成 `Response Size 103 B`，控制台显示 `Remote file … does not exist`（误导） | 植入体按新上限把超大结果**替换成错误响应**（这一步生效了，任务不再卡死），但控制台把这条错误解码成了"文件不存在"，没有把错误文案显示出来 | 控制台对"缩小后的错误响应"应显示其错误文本并把片减半重试；**待修** |
| 148 | B-MTLS-1 回归中 `whoami` 完成但取结果时 `context deadline exceeded` | 紧随 400 MiB 下载之后，beacon 队列仍有大结果在传输；与本次改动无直接关系（下载本身成功 419430400 字节、2.6 MiB/s） | 观察项，未定性；若复现再查 |

B-MTLS-1 结论：400 MiB 下载仍成功（3 个 task，2.6 MiB/s）→ **mtls 路径未受本次改动影响**。

---

## 55. 上传与下载的 http 片大小必须分开（2026-12-14）

| # | 症状 | 根因 | 处置 |
|---|---|---|---|
| 149 | session+http `upload big300.bin` 首片即 `upload: cannot decode the gzip payload (truncated or not gzip)` | 上传与下载共用 `defaultChunkForTransport()`，http 一并变成 **1 MiB**；而 1 MiB 上传片在该链路上失败（32 MiB 片正常，73–180 MiB/s） | `upload.go` 使用自己的默认/上限：**http 上传 32 MiB**、dns 32 KiB、其它不变；`download` 保持 http **1 MiB** |

---

## 56. S-HTTP-1 回归复核与 P0 收尾顺序（2026-12-14 晚）

**复核结果（新客户端 `3c61d933`，Release 植入体不变）**

| 操作 | 结果 |
|---|---|
| `download big400.bin`（http 默认 1 MiB 片） | `Wrote 419430400 bytes`，6.2 MiB/s |
| `upload big300.bin`（http 默认 32 MiB 片） | `Uploaded 314572800 bytes`，76.7 MiB/s |

→ **S-HTTP-1（下载 + 上传）恢复 PASS**；`#146`（http 默认 8 MiB 导致下载回归）与 `#149`（上传被误设为 1 MiB）均关闭。

**剩余第一步：`#147`（beacon+http 的"缩小错误响应"未被控制台识别）**

现状：植入体对 poll 传输声明 1 MiB 结果上限（`ab1fc64`），超限结果被替换成错误响应（实测 `Response Size 103 B`、任务正常 `completed`），**卡死已消除**；但控制台把这条响应解码成 `Remote file … does not exist`，既没显示错误文本，也没按"片太大"减半重试。

计划（只改 `client/**`）：
1. 识别"缩小错误响应"（`Response.Err` 非空，或非首片却 `Exists=false` 且无数据）；
2. 打印真实错误文本；
3. 与超时同一分支：**把片减半，从同一偏移重试**（1 MiB 为止）。

门禁（110）：改动层 `client/**` → 必测 B-HTTP-1（目标）、S-HTTP-1（下载 + 上传）、B-MTLS-1、AUTO-1。

---

## 57. `#147` beacon 缩小错误响应识别（2026-12-15）

| 项 | 内容 |
|---|---|
| 症状 | beacon+http 用 `-c 4194304` 下载，任务 `completed`（不再卡死），控制台却显示 `Remote file big400.bin does not exist`，且不重试 |
| 根因 | 植入体把超限结果替换为错误响应（`Response.Err = "result too large for this transport …"`）；控制台在 **`resolveAsyncDownload` 之前**检查 `Response.Err`，而 beacon 的错误只有等 task 完成后才出现 → 走到 `!download.Exists` 分支 |
| 修复 | 在 `resolveAsyncDownload` 之后再次检查 `Response.Err`：`sliceTooLarge()` 命中（too large / byte limit / exceeds）且片 >1 MiB → **片减半、同偏移重试**；否则显示真实错误并返回 |
| 门禁 | 改动层 `client/**`；`go vet` + 客户端构建通过；真机必测 B-HTTP-1、S-HTTP-1（下载+上传）、B-MTLS-1 |

---

## 58. beacon poll 结果上限 1 MiB 过紧（2026-12-15）

| 项 | 内容 |
|---|---|
| 症状 | 客户端已把 beacon+http 片限到 1 MiB，仍收到 `result too large for this transport …`；`tasks` 显示 Download `completed`，无进度、无文件 |
| 根因 | 植入体 poll 传输的 `max_envelope` 设成 **1 MiB**，而 1 MiB 下载片的响应信封 ≈ 1.048 MB（+ 信封开销）→ 刚好越线，被替换成错误响应 |
| 修复 | 上限提到 **2 MiB**：1 MiB 片可过，>1 MiB 的片仍会被缩成明确错误（由客户端 `#147` 的 `sliceTooLarge` 减半重试） |
| 门禁 | Windows Release 构建 ✓、POSIX 构建 + `ctest 16/16` ✓、session harness `selftest passed` ✓；真机必测 B-HTTP-1、B-MTLS-1 |
| 备注 | 该上限是"结果信封"上限，不是片大小；计算时要算入片 + 信封开销 |

---

## 59. 2026-12-15 回归结果与剩余问题

**通过**

| 基线 | 平台 | 结果 |
|---|---|---|
| S-HTTP-1 | Windows | 下载 400 MiB（1 MiB 片，续传，10.1 MiB/s）+ 上传 300 MiB（32 MiB 片，96.1 MiB/s）✅ |
| S-HTTP-1 | Linux | 下载 400 MiB（1 MiB 片，8.5 MiB/s）+ 上传 300 MiB（56.9 MiB/s）✅ |
| B-MTLS-1 | Windows / Linux | 400 MiB 下载（3 个 task）+ 300 MiB 上传（10 个 task）✅ |

**B-HTTP-1（beacon + http）仍不完全通过**

| 项 | 结果 |
|---|---|
| 上传 300 MiB | ✅ 10 个 task，1.4 MiB/s（Windows / Linux） |
| 下载 400 MiB（1 MiB 片） | ⚠️ 能推进但会**间歇性**出现 `beacon slice timed out: task …`：Windows 到 130 MB（124 片）、Linux 到 4–8 MB 时触发 |
| 关键事实 | 超时后该 task **紧接着显示 completed**（`[+] … completed task 40af113d`）→ 任务并未丢失，只是**比控制台等待上限（10 分钟）晚完成** |
| 另见 | 大传输后 `whoami` 出现 `Could not get beacon task content: DeadlineExceeded`（取内容 60 s 默认 RPC 超时） |

**下一步（先诊断，不盲改）**

1. 查明为何个别 1 MiB 片会拖到 10 分钟以上：怀疑点是控制台 `waitBeaconTask` 超时与 beacon 串行 check-in 的叠加（超时后任务其实完成了）；
2. 方向：等待超时后**先查 task 状态再决定**（已 completed 就直接取内容续跑），而不是直接判失败；
3. 传输后取 task 内容的 60 s RPC 超时也需要复核（大响应对应时间）。

---

## 60. B-HTTP-1 收口（2026-12-15，PASS）

操作者澄清：之前的 `beacon slice timed out: task …` 是**主动 Ctrl+C**，不是任务异常——400 MiB 按 1 MiB 片需要 400 个 task，
中途中断属预期；中断后 `--resume` 可继续、`ping` 正常。

结论：beacon+http（Windows/Linux，Release）**PASS**：
- 上传 300 MiB：10 个 task，1.4 MiB/s；
- 下载：1 MiB 片、`--resume` 可续（实测推进到 124 片后主动中断）；
- `shell`/`socks5` 被客户端拒绝（session-only）。

`97 #59` 中"超时后任务随即 completed"的现象据此解释为：中断时已下发的那个 task 在之后完成。无需再做"超时后查状态"的改动。

---

## 61. P1-1 `--debug-file` 收口（2026-12-15，双平台 Release 验收通过）

| 项 | 内容 |
|---|---|
| `#137` | **关闭**。Release + `--debug-file <path>` 现在会自动写该文件（INFO 级别，控制台仍静默）；`--debug --debug-file` 为 DEBUG 级别 + 控制台 |
| 修复链 | ① `server/cppbuild/config.go` 把 `ImplantConfig.DebugFile` 进配置 JSON（`debug_file`）；② `SliverConfigGen.cmake` 生成 `SLIVER_LOG_FILE_DEFAULT`（反斜杠转义）与 `SLIVER_LOG_FILE_PRESENT`；③ `log.c` 环境变量未设时用默认路径；④ `main.c` 的 Windows `%TEMP%` 兜底改为仅在**没有**其它日志路径时生效（此前会覆盖 `--debug-file`，表现为文件 0 字节）；⑤ `log.h`/`main.c`：`SLIVER_LOG_FILE_PRESENT` 让 Release 也编译进 INFO 日志并通过 `#elif` 初始化（此前 Release 下 LOG_* 全是 no-op，不写文件） |
| 优先级 | `SLIVER_LOG_FILE` 环境变量 > `--debug-file` > Windows `%TEMP%\sliver-implant.log` 兜底（**仅 `_WIN32` 编译；POSIX 无此兜底**） > 无日志。即 Linux 只有前两级：环境变量或 `--debug-file`；debug 构建不带路径时也不写文件 |
| 验收 | Windows Release：`imp.log` 88 B 并随连接写入；Linux Release：`imp.log` 87 B；两者 `upload 300 MiB` / `download 400 MiB` 正常（session+http 回归） |
| 说明 | 生成日志仍显示 `Release (runtime log OFF)` = 控制台/调试日志关闭；显式 `--debug-file` 单独启用文件日志 |

---

## 62. 决定：POSIX 不加日志兜底路径（2026-12-15）

Windows 的 `%TEMP%\sliver-implant.log` 兜底仅 `_WIN32` 编译；Linux 无此目录，也**不新增** `/tmp` 兜底。
Linux 日志只来自 `SLIVER_LOG_FILE` 环境变量或 `--debug-file`（`SLIVER_LOG_FILE_DEFAULT`）；两者都没有时不写文件。
理由：`--debug-file` 已覆盖 Release 取证诉求，新增 `/tmp` 兜底会引入遗留文件且需多平台重测。

---

## 63. P1-2 上传 `--resume`（2026-12-15，实现完成待真机验收）

| 项 | 内容 |
|---|---|
| 参数 | `upload` 新增 `-R/--resume`（与下载的 `-R` 一致） |
| 流程 | `--resume` 时先用 `Ls` 取远端父目录（beacon 走 task 等待）判断存在与大小：不存在 → **报错**；远端 >= 本地 → 提示无需上传；否则从远端 size 起按片上传，首片 `Append=true, Overwrite=false` |
| 关键实现 | 新增 `remoteUploadInfo()`（区分"不存在"与"0 字节"，并解析 beacon 的异步 `Ls`）；`UploadInChunks(..., start)` 新增起始偏移；`Overwrite` 改为 `overwrite && offset == 0`（续传时即使带 `-o` 也不覆盖） |
| 边界 | 远端不存在 → 报错（用户确认）；`-c` 与 `--resume` 同用：从远端 size 起按片大小推进（用户确认） |
| 门禁 | `go vet ./client/command/filesystem/` ✓、客户端构建 ✓、session harness `selftest passed` ✓；必测 S-HTTP-1（上传 32 MiB 片）、B-HTTP-1（上传）、AUTO-1 |

---

## 64. P1-2 收口（2026-12-15）

`upload --resume` 真机验收通过：`--resume` 能从远端大小继续、上传结果正确。

**优化项（不计缺陷）**：上传过程中 **Ctrl+C 无法中断上传**（下载可以）。原因：`UploadInChunks` 的 ctx 来自
`signal.NotifyContext`，但每个 `Upload` RPC 仍会在中断前的分片上跑完才检查 `ctx.Err()`，且 gRPC 调用未绑定该 ctx 的取消
（对 `con.Rpc.Upload` 传的是 `ctx`；中断时若正处在 RPC 内部需等服务端返回）。列为优化项：让上传像下载一样在片间即时响应 Ctrl+C。

---

## 65. P1-3 大传输 `--background`（2026-12-15，实现完成待真机验收）

| 项 | 内容 |
|---|---|
| 用法 | `download -B big400.bin out.bin` / `upload -B big300.bin re_up300.bin`；`transfers`、`transfers <id>`、`transfers --cancel <id>`、`transfers --clear` |
| 实现 | 新 `client/console/transfers.go`：进程内传输注册表（ID 自增、带锁；Kind/Target/Remote/Local/Total/Done/State/Err/Start/End），`NewTransfer/SetTotal/Progress/Finish/SetCancel/List/Get/Cancel/HasRunning/Clear`；新 `client/command/filesystem/transfers.go` 注册 `transfers` 命令；`download.go`/`upload.go` 的分片循环加 `bg *console.Transfer` 参数：后台时逐片打印换成注册表更新，完成/失败由 goroutine 打一行 `[+]/[!] Background <kind> #ID complete/failed: …` |
| 行为约定 | 后台用独立 `context.WithCancel`（前景 Ctrl+C 不影响后台；`transfers --cancel <id>` 取消）；同目标同文件重复启动报错；beacon 仍走 `waitBeaconTask`；`--resume` 的远端大小判断在启动前同步完成 |
| 不支持 | 目录下载（`--recurse`）与 `-c 0` 单发路径仍走前景（未加后台）；`--background` 对它们无效 |
| 门禁 | `go vet`（filesystem + console）✓、客户端构建 ✓、session harness `selftest passed` ✓；真机必测：AUTO-1、S-HTTP-1、B-HTTP-1、S-MTLS-1、B-MTLS-1 |

---

## 66. P1-3 `--background` 收口（2026-12-15）

真机验收通过：
- Windows Release session+http：下载 400 MiB 后台完成（14.5 MiB/s），`transfers` 进度从 30%→83%→100%，完成行带 `#1`；上传 300 MiB 后台完成（208.9 MiB/s）；
- Windows Release beacon+http：后台下载（1 MiB 片，可 `transfers 3/4` 查进度）、`--cancel 3` 生效（状态 cancelled、进度停在 6291456）、`--resume` 续传启动、重复启动被拒、失败用例 `no files match pattern` 记入 `transfers` 的 error；`--clear` 只清已结束记录；
- Linux Release session+http：下载 400 MiB 后台完成（9.1 MiB/s）、上传 300 MiB 后台完成（54.8 MiB/s）。

**观察项（不计缺陷）**

| 项 | 现象 | 说明 |
|---|---|---|
| beacon 前台 Ctrl+C | beacon+http 测 `--resume` 时控制台无法输入 Ctrl+C，点击退出窗口时显示 sliver 客户端命令行 | 疑为 PS 控制台焦点/终端问题；后台传输本就不受前台 Ctrl+C 影响，`transfers --cancel` 可用 |
| beacon 后台速度显示 | `transfers` 的 SPEED 在 beacon 下显示 `0.0 MiB/s`（1 MiB/10 s ≈ 0.1 MiB/s） | 速度按"总耗时"算，beacon 片间隔长；可改为滚动窗口 |
| 取任务内容超时 | beacon 后台传输中出现一次 `[!] Could not get beacon task content: DeadlineExceeded` | 控制台取 task 内容的 RPC 超时（大传输/多任务时）；不影响传输本身 |

---

## 67. P2-3 `registry` 收口（2026-12-15，session+http 与 beacon+http 双通过）

| 项 | 结果 |
|---|---|
| 验收平台 | Windows Release，session+http 与 beacon+http 各一轮 |
| 通过项 | `create`、`write`（string + dword）、`read`（string 输出 `reg-value`、dword 输出 `0x12345678`）、`list-values`、`list-subkeys`、`delete`（键移除）、两个错误用例（`could not read value`；`read hive` 的 `HKLM\SAM` 拒绝且点名 `HKLM` 与 `SAM`） |
| 备注 | beacon 下 `read hive --save C:/Users/Dokey/Desktop/sam.hive` 报 `Could not write registry hive data … The system cannot find the path specified`：这是**控制台侧写本地文件**时路径不存在（操作机不是目标机），不是植入体缺陷；植入体已按预期返回拒绝 |
| 结论 | **P2-3 收口**；registry 六条（+read hive）纳入 `110` 的 CMD-1 |

---

## 68. B 区命令验收：`services` 收口（2026-12-15）

Windows Release session+http 通过（`104 §37.8`）：列表非空；`info Spooler` 字段齐全；非管理员 start/stop 拒绝
（win32 5，含服务名）；不存在服务 info/start/stop 均报 win32 1060 且含命令名与服务名；会话未掉线。

---

## 69. `mount` 在 POSIX 被“不支持的平台”门禁误拦（2026-12-15，已修）

| 项 | 内容 |
|---|---|
| 症状 | Linux Release session：`mount` → `FailedPrecondition desc = mount: unsupported on this platform` |
| 对照 | 官方 Go 植入体 Linux 走 `/proc/mounts` + `statfs` 实现 `mount` |
| 现状（已修） | POSIX **已有** `sliver_fs_mounts`（`src/platform/posix/fs.c:385`，解析 `/proc/mounts` + `statvfs`），但 `src/platform/posix/unsupported.c` 的 `g_windows_only[]` 把 `SLIVER_MSG_MOUNT_REQ` 列为 Windows-only，dispatch 在调用 handler 之前就返回 `mount: unsupported on this platform` → 已删掉该条目（一行） |
| 修复方向 | 在 `src/platform/posix/` 实现 `sliver_fs_mounts`：解析 `/proc/mounts`，每行取 device/mountpoint/fstype，`statfs` 取 Used/Free/Total（`VolumeName=device`、`MountPoint`、`FileSystem=fstype`、`Label` 可留空），失败返回负值由 handler 报 `mount: enumeration failed` |
| 门禁 | 改动层 `src/platform/posix/unsupported.c`（POSIX-only）→ WSL `-Werror` 构建 ✓、`ctest 16/16` ✓、Windows 构建 ✓；**需重新生成 Linux 植入体**复测 `mount` |


**收口（2026-12-15）**：Linux 二次验收通过（`104 §38.9`）：`mount` 列出 25 条、字段齐全。`mount`（Windows+Linux）PASS。

---

## 70. Linux `memfiles` 实现（2026-12-16）

按官方 `handlers_linux.go` 语义实现（Windows 继续明确拒绝，与官方对齐）：

| 项 | 内容 |
|---|---|
| 新增 | `include/sliver/memfiles.h`；`src/platform/posix/memfiles.c`（`__NR_memfd_create` + `MFD_CLOEXEC`、扫 `/proc/self/fd` 的 `/memfd:` 链接、`readlink/lstat/stat`、`close`）；`src/platform/win32/memfiles.c`（返回 UNSUPPORTED） |
| 路由 | `handle_memfiles_list` → `Ls`（`sliver_ls_encode`，路径 `/proc/self/fd/`）；`handle_memfiles_add` → `MemfilesAdd{Fd=1,Response=9}`；`handle_memfiles_rm` 解析 `Fd(1)` 校验 `/memfd:` 后 `close` → `MemfilesRm{Fd=1,Response=9}`；`dispatch.c` 三条消息改接新 handler；CMake 加入平台文件 |
| 门禁 | WSL `-Werror` 构建 ✓、`ctest 16/16` ✓、Windows 构建 ✓、session harness（Windows 拒绝断言 `P2 MEMFILES-* ok`）✓ |
| 待验收 | Linux Release：`memfiles add` 返回描述符、`memfiles` 列出该 fd（link 含 `/memfd:`）、`memfiles rm <fd>` 后消失；Windows 仍拒绝（已 PASS，无需重测） |
| 提交 | 子模块 @bf67c00 |
---

## 71. `memfiles` 收口（2026-12-15）

Linux Release session+http：`memfiles add` → fd 5；`memfiles` → `/proc/self/fd/` 列出 `5 -> /memfd:sliver-686610-… (deleted)`；
`memfiles rm 5` 成功；`rm 0`/`rm 999999` → `file descriptor does not represent a memfd`；`whoami`/`ping` 正常（`104 §39.8`）。
Windows 拒绝路径此前已 PASS（官方 Windows 无 handler，保持拒绝=对齐）。`memfiles` 收口。
---

## 72. `terminate` 收口（2026-12-15）

Windows（mtls session：notepad 6104/5216）与 Linux（sleep 300：691497/691723）双通过：`terminate <pid>` 成功、
`terminate 999999(-9)` 明确失败 `terminate …: failed`、`-F` 强杀成功、`whoami`/`ping` 正常（`104 §40.8`）。
记录两条与官方的差异（不改）：无 `Cowardly refusing…` 文案；失败文案不带 win32 码/errno。
---

## 73. `tasks` 收口（2026-12-16）

Windows（SCATTERED_HORNET）与 Linux（ANCIENT_BENCH）beacon+http 通过：`tasks` 列表/pending→completed 正确、
`tasks cancel <已完成 id>` → `Invalid beacon task ID`、`tasks fetch 111111` → `No beacon task found with id 111111`。
**更正**：`ping` 是 session 模式命令，beacon 下不可用（41.4 的"回归 ping"写错，已改口径）。
---

## 74. `extensions list` 收口（2026-12-16）

Windows（IMMEDIATE_WHARF）与 Linux（ILL_PROSE）session+mtls：`extensions list` 返回空、无报错；`whoami`/`ls` 正常。
更正：命令是 `extensions list`（`extensions` 只打印帮助）；服务端控制台下只有 `list` 子命令（load/install/rm 在客户端命令集）。
---

## 75. `grep` 验收未通过（2026-12-16）

Windows、Linux session+mtls 双端证据一致：

| # | 症状 | 根因 | 修复方向 |
|---|---|---|---|
| 75a | 命中行只显示 `result.txt: Line 20:`，**没有行文本** | `sliver_grep_encode` 不写 `Positions(2)`；客户端用 `grepLineResult(Positions, …)` 渲染 | 用匹配偏移生成 `GrepLinePosition{Start=1,End=2}` 并写入 |
| 75b | `-A 1`/`-B 1` 无效果 | 编码器不写 `LinesBefore(4)`/`LinesAfter(5)`（handler 已填但没序列化） | 在 `GrepResult` 里写入 before/after |
| 75c | `-r` 目录：Windows `cannot read path`，**Linux 静默 0 命中** | `fopen(dir)` Windows 失败、Linux 成功但读不到；`recursive` 解码后未用 | 先 `stat` 判目录：未实现递归时双端一致明确报错（或实现递归） |

命中数与行号本身正确（Windows http 2 行、hello 1 行；Linux hello 1 行）。修复涉及 `src/proto` + `src/rpc`（共享层），按 `110` 全矩阵 + 双平台 grep 复测。

---


**修复（2026-12-16，子模块 @3a4ab8a）**：`sliver_grep_hit_t` 增 `match_start/match_end` + before/after；`sliver_grep_encode` 写 `Positions(2)`（`{Start=1,End=2}`，由 `strstr` 偏移算出）与 `LinesBefore(4)`/`LinesAfter(5)`；`handle_grep_v2` 先 `sliver_fs_is_dir(path)==1` → 双端一致返回 `grep: path is a directory (recursive search is not supported)`。门禁：WSL `-Werror` + ctest 16/16、Windows 构建、session harness 均通过；**待真机复测 `grep`**。

**复测（2026-12-16）：用户验收通过**（`104 §43.9`）。残留观察项：Windows `-A 1`/`-B 1` 无上下文块（`-A 3` 有）；
Windows `-r` 仍报 `cannot read path`（未走目录守卫，疑 `sliver_fs_is_dir` 在 Windows 返回非 1）；递归仍未实现；`-i`/`-e` 未解码。
---

## 76. `procdump` 收口（2026-12-16，PASS）

Windows session+mtls：`procdump -p 1632 -s test.dmp` → `Process dump stored in: test.dmp`；文件实为**控制台侧**
`D:\GOPATH\src\C2\sliver\test.dmp`（32988 B，头 `MDMP`）。`-s` 是控制台本地路径（`PrintProcessDump` 用 `os.OpenFile`），
不是目标机路径——这解释了用户"找不到文件"；`C:/Users/Dokey/...` 在操作机不存在 → `Error creating file`。
Linux 无参数调用 `procdump` → `Invalid process target`（预期）。**结论：PASS**；使用提示已写入 `104 §44.8`。

---

## 77. `runas` 导致会话掉线（2026-12-16，已修）

| 项 | 内容 |
|---|---|
| 现象 | `runas -u dokey -P 123465. -p notepad -a ""` → `[!] Lost session 662757af OUTSTANDING_EXTREME …`、`Active session disconnected` |
| 根因 | `src/platform/win32/runas.c` 的 `sliver_run_as` **等待子进程退出（最多 60 s）** 并抓输出；而 handler 跑在 session 读循环上（同步 dispatch），GUI 子进程（notepad）把这 60 s 全占住 → 心跳/读超时 → 服务端判会话丢失。Go 参考的 `runAsHandler` 调 `priv.RunAs` 后**立即返回**（`RunAs{Response}`，不抓输出） |
| 修复 | `sliver_run_as` 改为 `CreateProcessWithLogonW` 成功后**立即 `CloseHandle` 返回**（保留 `hide_window` / `net_only` 的启动参数，不再建临时文件/不等待/不抓输出；签名不变，`out` 为空） |
| 门禁 | Windows 构建 ✓、WSL `-Werror` ✓、`ctest 16/16` ✓、session harness ✓；**待真机复测**（子模块 @98004c1） |
| 复测账号 | VM 里的测试用户 `slivertest`，密码 `P@ssw0rd!`（见 `104 §18` 的 make-token 验收行；本地账号，`-d` 可留空） |

**复测口径**：`runas -u slivertest -P P@ssw0rd! -p notepad -a ""` → 命令立即返回、**会话不掉线**、目标机 `ps` 出现 notepad（owner slivertest）；
错误密码（如 `-P wrongpass`）→ 明确失败（win32 1326），会话不掉线。
---

## 78. `runas` 收口（2026-12-16，PASS，`97 #77` 修复后复测）

修复后复测（Windows session+mtls，子模块 `98004c1`）：`runas -u slivertest -P P@ssw0rd! -p notepad -a ""` → 立即返回
`Successfully ran notepad`，会话不掉；`ps -f` 见 `notepad.exe` owner `DESKTOP-MD1B0D6\slivertest`；错误密码/不存在用户
→ `runas: could not start '<prog>' as '<user>'`（明确失败，会话不掉）；无用户名 → 客户端侧 `Please specify a username`；
`terminate` 可清理。差异记录：失败文案不带 win32 码。`104 §45.8`。

---

## 79. `ssh` 导致会话掉线（2026-12-16，待修）

| 项 | 内容 |
|---|---|
| 现象 | Windows session+mtls：`ssh -l kali -p 22 -i D:/GOPATH/src/C2/sliver/id_ed25519 192.168.109.142 "id"` → `[!] Lost session ab42199a …`、`rpc error: code = Internal desc = implant connection closed` |
| 已定位的同类根因 | `handle_ssh_command` 在 session 读循环里同步调用 `sliver_ssh_exec → sliver_proc_exec("ssh.exe", …)`；`src/platform/win32/exec.c:459` 的 `sliver_proc_exec` **最多等 60 s**（`WaitForSingleObject(pi.hProcess, 20)` 循环 + deadline 60 s）→ 读循环被占、心跳超时 → 服务端判 `Lost session`。与 `runas`（`#77`）同一类问题（同步等待子进程） |
| 还需排除 | ① Kali `sshd` 是否在 `192.168.109.142:22` 监听（`ss -ltn | grep :22` 未起 / 密码 / 权限问题会让 ssh 挂或慢）；② `-i` 已是控制台侧路径（`os.ReadFile`，见 `104 §46.8`），本轮路径正确 |
| 修复方向 | 不在 session 读循环里同步等待子进程：把 `ssh` 的执行+等待+输出收集放到 worker 线程（回复由 dispatch 线程异步回写），或给 `sliver_ssh_exec` 设较短上限并保证会话心跳不被阻塞 |
| 备注 | `104 §46.8` 的验收命令不变（路径正确）；修复后复测同一条 |


**修复（2026-12-17，子模块 @ffebbd8）**：`handle_ssh_command` 改为 `run_ssh_command`（原同步逻辑）；新 `handle_ssh_command` 复制请求到 `ssh_job_t`、起 detached worker（execute 同款）并返回 `-2`；worker 用 `sliver_rpc_send_async(SLIVER_MSG_SSH_COMMAND_REQ)` 回写结果。Kali 环境已确认正常（`sshd` 监听 22，手工 `ssh -i ~/.ssh/id_ed25519 -l kali 192.168.109.142 id` 成功）。门禁：Windows 构建 ✓、WSL `-Werror` ✓、`ctest 16/16` ✓、session harness `P2 SSH ok` ✓；**待真机复测**。
---

## 80. `ssh` 收口（2026-12-16，PASS）

修复后真机：`ssh -l kali -p 22 -i D:/GOPATH/src/C2/sliver/id_ed25519 192.168.109.142 "id"` → Output `uid=1000(kali) …`，
会话保持在线；日志 `rpc: ssh kali@192.168.109.142 exit 0 (229/41 bytes)`。StdErr 有一行
`fcntl(-2, F_GETFL): Bad file descriptor`（Windows OpenSSH 在 NUL stdin 下的噪音，观察项）。
两次修复：#79 worker 线程（会话不再掉）+ 捕获缓冲按长度编码（输出不再为空）。`104 §46.9`。
---

## 81. `ssh` 在 Release（runtime log OFF）输出为空（2026-12-16，未通过）

| 项 | 内容 |
|---|---|
| 现象 | 同源码 `ffebbd8`/`04a3825`：`--debug --debug-file` 生成（Release, runtime log ON）→ `ssh … "id"` 输出 `uid=1000(kali)`；**Release（runtime log OFF）→ 输出为空**（会话不掉） |
| 排除 | 同一命令、同一 controller 侧 key、同一 Kali sshd；debug 日志显示 `rpc: ssh kali@192.168.109.142 exit 0 (229/41 bytes)`，说明处理逻辑本身正确 |
| 待查 | 两构建唯一差异是 `SLIVER_DEBUG_LOG`/`SLIVER_LOG_FILE_PRESENT`；疑似与日志带来的时序有关（worker 线程回包过快/过慢的竞态），或 release 构建下 `ssh.exe` 启动/捕获路径的某个条件 |
| 下一步 | 用 Release + `--debug-file`（INFO 日志开、DEBUG 编译掉）并在 `handle_ssh_command`/`ssh_worker`/`run_ssh_command` 加临时 `LOG_INFO`（入口、线程启动、执行前、收到捕获长度、发送结果）再对比输出 |

---

## 82. `ssh` 输出与构建/命令量相关（2026-12-16，未收口）

证据（同一源码 `04a3825`）：

| 构建 | 命令 | 结果 |
|---|---|---|
| Release + `--debug-file`（`SLIVER_LOG_FILE_PRESENT=1`、`SLIVER_DEBUG_LOG=0`） | `ssh … "id"` | 输出正常（229 B，`uid=1000(kali)`），会话不掉 |
| 同上 | `ssh … "cat /etc/passwd"` | **输出为空**，会话不掉 |
| 纯 Release（runtime log OFF，无 debug-file） | `ssh … "id"` | 输出为空（`#81`），会话不掉 |

结论：问题与新发现的 `SLIVER_LOG_FILE_PRESENT` 编译开关（日志代码是否编入）以及输出大小/内容都有关。
- `id` 229 B 在 `LOG_FILE_PRESENT=1` 下能回，说明 worker 线程回包路径本身通；
- `cat /etc/passwd`（约 1.5–2.5 KB、多行）在同样构建下为空 → 疑似回包大小/多行相关（暂未定位）；
- `id` 在无日志构建下为空 → 说明 `LOG_FILE_PRESENT=0` 时仍有问题（与 `#81` 同一现象）。

**下一步诊断**：在 `run_ssh_command`/`ssh_worker` 用 `LOG_INFO`（`--debug-file` 构建下可见）打印：
`handle entry len`、`worker start/end (out.len)`、`exec rc/captured.len/stderr.len`、`send result`；
并用 `ssh … "echo hello"`（小、单行）、`ssh … "ls /"`（中、多行）、`ssh … "head -3 /etc/passwd"` 区分"大小" vs "多行"。

---

## 83. `ssh` 时有时无（`dup() in/out/err failed`）与 cmd 弹窗（2026-12-16，已修，待复测）

| 项 | 内容 |
|---|---|
| 症状 | `ssh …` 有时输出、有时空；`ssh-diag.log` 显示空的那几次：`exec … status=255 cap=0 err=62`，`errtext: dup - ERROR: DuplicatedHandle() :50  dup() in/out/err failed`；另外会出现 cmd 窗口 |
| 根因 | `src/platform/win32/exec.c` 的 `sliver_proc_exec` 把 NUL stdin 句柄用 `NULL` 安全属性创建（**不可继承**），而子进程用 `STARTF_USESTDHANDLES` + `bInheritHandles=TRUE` 启动；OpenSSH 在 CreateProcess 之后 `dup()` stdin 失败 → ssh 退出 255。是否失败取决于句柄值 → **时有时无**。控制台窗口则是 `create_flags` 未带 `CREATE_NO_WINDOW` |
| 修复 | NUL stdin 改为 `&sa`（`bInheritHandle=TRUE`，与 stdout/stderr 管道一致）；`CreateProcessA` 前 `create_flags |= CREATE_NO_WINDOW`（子模块 @b0de7dd） |
| 门禁 | Windows 构建 ✓、WSL `-Werror` + `ctest 16/16` ✓、session harness ✓；**待真机复测**（纯 Release 的 ssh：多次都应有输出、无弹窗） |
| 关联 | `97 #79`（worker 线程）、`#81`（Release 输出为空）、`#82`（时有时无）、`4db523c`（stderr 走 Response.Err）、`5ed51bb`（errtext 诊断）；这些诊断日志修好后应移除 |

---

## 84. `--debug-file`（Release, runtime log OFF）日志文件只写启动行（2026-12-16 报告，2026-12-17 已修）

| 项 | 内容 |
|---|---|
| 现象 | `--debug-file C:/Users/Dokey/Desktop/imp_rel.log` 生成的 Release（runtime log OFF）植入体：日志文件只有第一行 `[info ] starting from injected config …`，后面的 `handshake ok` / `registered as` 等 INFO 都没有；同一源码用 `--debug`（runtime log ON）生成时日志完整 |
| 根因（2026-12-17 找到） | `SLIVER_LOG_FILE_PRESENT` / `SLIVER_DEBUG_LOG` 来自生成头 `implant_build_config.h`，而该头只在 `config.c`、`log.c`、`main.c`、`implant.c`、`channel.c` 里被 include。`socks.c`、`http_session.c`、`session.c` 等 TU 里这两个宏**未定义** → `log.h` 把 `LOG_INFO/WARN/ERROR/DEBUG` 全展开成 `((void)0)`，只有 main.c/implant.c 的启动日志被编进来。`--debug` 能出日志是因为 cmake 用 `add_compile_definitions(SLIVER_DEBUG_LOG=1)` 全局定义（SliverOptions.cmake） |
| 修复 | `include/sliver/log.h` 在 `#if !defined(SLIVER_BUILD_CONFIG_H) && defined(__has_include) && __has_include("implant_build_config.h")` 保护下 include 生成头（测试/无生成头环境不受影响）。预处理验证：只 include `sliver/log.h` 的 TU 在 `SLIVER_LOG_FILE_PRESENT=1` 时 `LOG_INFO` 展开为 `sliver_log_write(SLIVER_LOG_INFO, ...)`；Release 无 `--debug-file` 仍为 no-op |
| 自测 | MinGW / MSVC / WSL Linux 构建通过；ctest 15/16（旧 `config_self_check`） |
| 待确认 | 用 `--debug-file` 重新生成 Release 植入体，跑一次确认日志文件出现 `socks: tunnel … opened` / `relay finished`、`http-c2: …` 等 INFO/WARN 行 |

---

## 85. `ssh` 双平台收口（2026-12-16，PASS）

Linux Release session+mtls（源码 `ec16dcf6`）复测通过：`ssh … "id"` 输出 `uid=1000(kali)`；`cat /etc/passwd`
全文输出（连续 3 次）；无 `UNPROTECTED PRIVATE KEY FILE` 报错；会话不掉线。
至此 ssh 在 Windows（`97 #79–#83` 修复后连续 5 次有输出、无弹窗、会话不掉）与 Linux（`ec16dcf6` chmod 0600）
均通过 → **ssh PASS**。
遗留（已排期，非阻塞）：`97 #84`（`--debug-file` 只写启动行）。

---

## 86. `portfwd` 收口（2026-12-16，双平台 PASS；验收单错误用例预期修正）

Windows（00e09121，id 1，2222→Kali:22）与 Linux（878ec6c6，id 3，2224→Kali:22）：`portfwd add` 成功、控制台端口可连、
经端口 ssh 拿到 `uid=1000(kali)`、`portfwd rm -i <id>` 后端口 refused、会话不掉。
- 验收单原错误用例（add 到 127.0.0.1:59999 应报错）**预期写错了**：参考 `portfwd add` 只在控制台起本地监听
  （`client/command/portfwd/portfwd-add.go`），dial 在每次连接时经 `ChannelProxy.dialImplant` 发生
  （`client/core/portfwd.go`）→ add 成功属正常，失败表现为连上后连接被关闭 + 服务端 `log.Printf("[tcpproxy] Failed to dial implant …")`。
- `portfwd rm -i 0` 报 `Must specify a valid portfwd id`：id 从 1 自增，正常。
- `-k/--keepalive` 只在每连接 `Portfwd` RPC 的 `KeepAlive` 字段出现，`add` 不发；与我方一致。

---

## 87. `sideload` 完整功能补齐（2026-12-16，实现完成，待真机验收）

| 项 | 内容 |
|---|---|
| 背景 | 之前只做拒绝路径（ProcessName 非空即拒）→ 用户指出本分支目标是对齐官方、必须实现完整功能 |
| 参照 | `implant/sliver/taskrunner/task_windows.go: SpawnDll`、`task_linux.go: Sideload`；服务端 `server/rpc/rpc-tasks.go: Sideload` 在 Windows 上先 `generate.DonutShellcodeFromPE`（Args/EntryPoint/IsDLL/IsUnicode 在服务端消耗掉），植入体只收 Data/ProcessName/Kill/PPid/ProcessArgs |
| 改动 | 解码补齐 Args(3)/Kill(5)/PPid(10)/ProcessArgs(11)（repeated 以空格 join）；Windows 平台：挂起创建宿主 + 管道 + 可选 PPid 伪造 → VirtualAllocEx/WriteProcessMemory → VirtualProtectEx(PAGE_EXECUTE_READ) → CreateRemoteThread(payload, args 或 NULL)；Kill=1 等线程结束、TerminateProcess、Result=stdout+stderr；Kill=0 立即返回空 Result、宿主存活。Linux 平台：memfd(0755) + LD_PRELOAD=/proc/<pid>/fd/<fd> + LD_PARAMS=<args>，等待宿主退出，stderr 非空即报错（丢 stdout），否则 Result=stdout；macOS：临时文件 + DYLD_INSERT_LIBRARIES + LD_PARAMS |
| handler | 放到 worker 线程（等待宿主/线程不能阻塞 session 读循环），`sliver_rpc_send_async(SLIVER_MSG_SIDELOAD)` 回写；Result 用 field 1 按长度编码 |
| harness | `SIDELOAD-REMOTE` 改为验证"宿主无法启动时明确报错 `sideload: cannot start the host process`"（不再期待旧拒绝）；空请求仍答 `Data is required` |
| 门禁 | Windows 构建 ✓；WSL `-Werror` + `ctest 16/16` ✓；session harness ✓（本轮 9448 端口被 DSH GUI 占用，用 `-Port 19448` 跑通） |
| 待验收 | 见 `104 §48`：Windows（DLL/EXE 经 Donut 注入 notepad 等宿主，产出标记文件）与 Linux（.so 经 LD_PRELOAD 注入宿主，stdout 经 LD_PARAMS 验证） |

---

## 88. Windows `sideload` 静默成功但无输出/无标记文件（2026-12-16，未通，待诊断日志）

| 项 | 内容 |
|---|---|
| 现象 | Windows Release session+mtls（227c9e90）：`sideload -p notepad.exe D:/GOPATH/src/C2/sliver/sl_marker.dll` → `[*] Output:` 为空，桌面没有 `sl_ok.txt`；会话正常。Linux（同提交）`sideload -p /bin/bash D:/.../sl.so hello world` → `sideload ok hello world` **PASS** |
| 可能方向 | 宿主已启动且线程已创建但 Donut shellcode 未执行 DllMain（宿主主线程保持挂起、参数为 NULL、payload 是否为 Donut 转换后的 shellcode、DLL 自身是否为 x64 且含 DllMain）；或线程立即异常退出被我们当作成功等待结束 |
| 已加诊断 | `src/platform/win32/sideload.c`：`LOG_DEBUG` 记录 CreateRemoteThread 的 tid/remote/arg/kill、线程退出码（`GetExitCodeThread`）与 captured 字节数；`OpenProcess`/`WriteProcessMemory`/`CreateRemoteThread` 失败时 `LOG_WARN` 打 Win32 码（`@a089c89`） |
| 下一步 | 用 `--debug --debug-file C:/Users/Dokey/Desktop/sl.log` 生成 Windows 植入体复测同一条命令，把日志里 `sideload:` 行发我（重点 remote thread exit code） |
| 备注 | 另请确认 `sl_marker.dll` 是 x64 且 DllMain 里写的路径为 `C:\Users\Dokey\Desktop\sl_ok.txt` |


**2026-12-16 诊断（`a089c89`）：** `--debug` 日志给出：
```
sideload: host pid 2288 thread 5900 remote 000001EF6AFA0000 len 122996 arg 0000000000000000 kill 1
sideload: remote thread exit code 0xc0000409 (wait rc 0)
sideload: host pid 2288 terminated, captured 0 bytes
```
线程确实启动（tid 5900，payload 122996 B）后以 `0xC0000409`（STATUS_STACK_BUFFER_OVERRUN / fast-fail，常见于 CFG/GS/CRT invalid-parameter 的 `__fastfail`）退出，
所以没有标记文件。下一步对照：用**官方 Go 植入体**（`generate --mtls …`）在同一 VM 上跑同一条 `sideload -p notepad.exe …/sl_marker.dll`：
官方同样失败 → payload/DLL/Donut 环境问题；官方成功 → 我方 `CreateProcess(CREATE_SUSPENDED)` 的宿主状态与 Go 参考的 `exec.Command` 有差异，需逐项比对。


**2026-12-16 对照（官方 Go 植入体）：** 官方 `generate --mtls … --os windows --arch amd64 --format exe`
（WIDE_WRIST，session 04459565）执行同一条 `sideload -p notepad.exe D:/GOPATH/src/C2/sliver/sl_marker.dll`
**同样只有空 Output**（桌面也没有标记文件）。→ 与 C 植入体行为一致，**不是 C 植入体的缺陷**；问题在
payload（Donut 转换后的 shellcode）或 VM 环境。`0xC0000409`（fast-fail）常见于 Exploit Protection / CFG / ACG
拦截手动映射的 shellcode 线程（网络检索有"关掉 Exploit Protection 开关后同类崩溃消失"的报告）。
下一步（用户侧，可选）：在 VM 的 Windows 安全中心 → Exploit protection 中为 notepad.exe 关闭 CFG/ACG 等开关后，
对 C 植入体复测同一条命令；或用 EXE 型 payload（Donut 走 exe 入口）再对照。


**2026-12-16 关 Exploit Protection 后复测：** 对 notepad.exe 关闭 CFG/ACG 等开关后，C 植入体（SILKY_FLAT/cbc12537）
与官方 Go 植入体（WIDE_WRIST/04459565）跑同一条 `sideload -p notepad.exe …/sl_marker.dll` **仍为空输出**。
已确认 `sl_marker.dll` 为 PE32+ x64 DLL（machine 0x8664, chars 0x2022），`sl_marker.c` 的 DllMain 写
`C:\Users\Dokey\Desktop\sl_ok.txt`。下一步：① `--debug` 复测看 remote thread exit code 是否仍为 0xC0000409；
② 换 EXE payload 走 Donut EXE 路径；③ 用无 CRT 的 DLL（`cl /LD /NODEFAULTLIB /ENTRY:DllMain`）。


**2026-12-16 收口（`sideload` PASS）：** ① `sl_marker.dll` → 线程退出 `0xC0000409`（CRT 在 Donut 手动映射下 fast-fail，官方 Go 植入体一致）；
② `sl_marker.exe` → 线程退出 `0x00000000`，桌面出现 `sl_ok.txt`（内容 `ok`），宿主被终止、会话不掉。
控制台 Output 为空属预期（Result=宿主 stdout/stderr，Donut shellcode 的输出不接宿主管道；官方同）。`sideload` 双平台 PASS。

---

## 89. `spawndll` 完整功能补齐（2026-12-16，实现完成，待真机验收）

| 项 | 内容 |
|---|---|
| 参照 | 服务端 `server/rpc/rpc-tasks.go: SpawnDll`（先 `getExportOffsetFromMemory(Data, EntryPoint)` 求导出函数**文件偏移**，再发 `SpawnDllReq{Data, ProcessName, Offset, Args, Kill, PPid, ProcessArgs}`）；植入体 `taskrunner.SpawnDll` |
| 改动（子模块 @2ace6a2） | `sliver_sideload_req_t` 增加 `offset`；win32 `spawn_dll_run` 的 `CreateRemoteThread` 起始地址改为 `remote + offset`；`sliver_sideload_run` / `sliver_spawndll_run` 共用；POSIX `sliver_spawndll_run` 返回 UNSUPPORTED（Windows-only）；`handle_spawn_dll` 改为完整解码 + worker 线程（`sliver_rpc_send_async(SLIVER_MSG_SPAWN_DLL)`），Result 写 field 1；空请求 → `Data is required`，Data 无 ProcessName → `ProcessName is required` |
| harness | spawn-dll 三条改为：空请求 `Data is required`、不可达宿主 `cannot start the host process`、缺 ProcessName `ProcessName is required` |
| 门禁 | Windows 构建 ✓、WSL `-Werror` + `ctest 16/16` ✓、session harness ✓（`-Port 19448`） |
| 待验收 | 见 `104 §49`：最小"反射 DLL 桩"（导出 `ReflectiveLoader` 返回特征退出码 0x1234）在 `--debug` 日志里看 remote thread exit code |
| 备注 | 宿主启动失败文案前缀仍是 `sideload:`（共用 spawn_dll_run 的错误文本），仅文案不统一 |


**2026-12-16 `spawndll` 收口（PASS）：** 真机 `--debug` 日志：`host pid 5228 … offset 1024 len 84480`，
`remote thread exit code 0x00001234`（= 桩函数返回值，证明确在导出偏移执行），宿主终止、会话在线。`104 §49.3`。

---

## 90. `execute-assembly` 对齐官方实现（2026-12-16，实现完成，待真机验收）

| 项 | 内容 |
|---|---|
| 参照 | `server/rpc/rpc-tasks.go ExecuteAssembly`：服务端先 `generate.DonutFromAssembly` 把 .NET 程序集转成 Donut shellcode，再发 `InvokeExecuteAssemblyReq{Data=shellcode, Process, PPid, ProcessArgs}`（非 in-process 路径）；植入体 `taskrunner.ExecuteAssembly` 与 SpawnDll 同构：挂起建宿主 → 写 shellcode → 远程线程（入口=Data 基址，无参数）→ 等线程 → 杀宿主 → 返回 stdout+stderr |
| 旧实现 | 只支持 `Process` 为空：把程序集写临时文件用 PowerShell `EntryPoint.Invoke` 跑（与官方语义差异大，Process 非空即拒） |
| 新实现 | `handle_execute_assembly` 完全解码 `Data(1)/Process(2)/PPid(10)/ProcessArgs(11)`，校验 Data、Process 必填；调用 `sliver_spawndll_run`（offset=0、args=""、kill=1）；async worker + `sliver_rpc_send_async(SLIVER_MSG_EXECUTE_ASSEMBLY)`；输出写 `ExecuteAssembly.Output(1)`；POSIX 返回 `execute-assembly: not implemented on this platform`（参考实现在 Linux 也没注册该消息） |
| 已知差异 | `--in-process`（`InvokeInProcExecuteAssemblyReq`，CLR 进程内托管）未实现——与 `spawndll/execute-assembly` 的进程内 CLR 托管是另一条链路，本提交只对齐默认（out-of-process）路径 |
| harness | EXECASSEMBLY-PROC 改为验证"宿主无法启动→`cannot start the host process`"；EXECASSEMBLY-ARGS 现返回 `Process is required`（断言仍是"不报 not implemented"） |
| 门禁 | Windows 构建 ✓、WSL `-Werror`+`ctest 16/16` ✓、session harness ✓（`-Port 19448`） |
| 待验收 | 见 `104 §50`：.NET 测试程序集（csc 编译）经 `execute-assembly -p notepad.exe` 运行，检查桌面标记文件与 Output |


**2026-12-16 `execute-assembly` 收口（PASS）：** Windows Release（24b867b8）`execute-assembly -p notepad.exe asm_ok.exe hi there` →
`Output: exec-assembly ok hi,there`；Linux 侧客户端限 Windows-only（与官方一致）。`-i/--in-process` 仍未实现（差异记录）。`104 §50.5`。

---

## 91. `execute-assembly -i`（in-process CLR 托管）实现（2026-12-16，实现完成，待真机验收）

| 项 | 内容 |
|---|---|
| 消息 | `SLIVER_MSG_INVOKE_IN_PROC_EXECUTE_ASSEMBLY_REQ 102`，响应 `SLIVER_MSG_EXECUTE_ASSEMBLY(36)`；字段 `Data(1)`（原始程序集，服务端不做 Donut）、`Arguments(2)` repeated、`Runtime(3)`、`AmsiBypass(4)`、`EtwBypass(5)` |
| 实现（`src/platform/win32/execasm.c`，子模块 @006a257） | 按 go-clr 顺序：`CLRCreateInstance`（mscoree.dll）→ `ICLRMetaHost::GetRuntime`（空/`v4` → `v4.0.30319`，否则用 `-r`）→ `ICLRRuntimeInfo::GetInterface(CLSID_CorRuntimeHost)` → `ICorRuntimeHost::Start` → `GetDefaultDomain` → `AppDomain.Load_3(SAFEARRAY<byte>)`（vtable 下标 45）→ `Assembly.get_EntryPoint`（16）→ `MethodInfo.ToString()`（7，签名含 `System.String[]` 才建参数）→ `MethodInfo.Invoke_3`（37：`VT_NULL` 目标 + `SAFEARRAY<VARIANT>` 包 `SAFEARRAY<BSTR>`） |
| 输出 | 首次调用时 `AllocConsole`（隐藏窗口）+ `CreatePipe` 1 MiB 管道 + `SetStdHandle(STD_OUT/ERR)`；Invoke 后 5×5 ms 静默判断地 drain；`Result = stdout + "\n" + stderr`（与 go-clr `fmt.Sprintf("%s\n%s", …)` 一致） |
| 旁路 | `-M` 按参考 patch `amsi.dll!AmsiScanBuffer/AmsiInitialize/AmsiScanString` 首字节 0xC3；`-E` patch `ntdll!EtwEventWrite` 首字节 0xC3；`-r` 传给 `GetRuntime` |
| dispatch | 消息 102 解码 + worker 线程（CLR 加载/调用不阻塞 session 读循环）+ `sliver_rpc_send_async(SLIVER_MSG_EXECUTE_ASSEMBLY)`；POSIX `src/platform/posix/execasm.c` 返回 `not implemented on this platform` |
| CMake | 平台源列表加 `execasm.c`；`sliver_core` 追加链接 `oleaut32`（SAFEARRAY/SysAllocString） |
| 门禁 | Windows 构建 ✓、WSL `-Werror` + `ctest 16/16` ✓、session harness ✓（`-Port 19448`） |
| 待验收 | 见 `104 §51`：`execute-assembly -i …/asm_ok.exe hi there` → Output `exec-assembly ok hi,there`，且不产生宿主进程 |


**2026-12-16 in-process 修复链与收口：**
1) `GetDefaultDomain` 返回裸 IUnknown CCW，必须 `QueryInterface(IID_AppDomain)` 后再按 `AppDomainVtbl` 调 `Load_3`（否则下标 45 是堆内 stub，调用崩溃）→ `70378ed`；
2) 参数 `SAFEARRAY<VARIANT>` 清理时 `VariantClear` 已释放内层 `SAFEARRAY<BSTR>`，又 `SafeArrayDestroy` 一次 → double free，Invoke 后崩 → `38e4bff`；
3) 真机通过：`execute-assembly -i …/asm_ok.exe hi there` → `Output: exec-assembly ok hi,there`；`-r v4.0.30319`、`-M -E` 同样通过；日志 `drain done out=27 err=0`、会话不掉；
4) 纯 Release 首次执行闪 cmd 窗口（`AllocConsole` 导致）→ 去掉 `AllocConsole`，仅 `CreatePipe`+`SetStdHandle`（.NET Console 对非控制台句柄按重定向处理）→ `e948047`，待 Release 复测确认。
`104 §51.5`。


**2026-12-16 in-process 最终收口（PASS）：** 纯 Release（`560f86b7`）三条命令（`-i`、`-i -r v4.0.30319`、`-i -M -E`）均
`Output: exec-assembly ok hi,there`、桌面 `asm_ok.txt` 内容正确、**无 cmd 闪窗**、会话在线。闪窗的两轮修复：`e948047` 去
`AllocConsole` → Release 无输出（.NET Console 无控制台时不写）→ `560f86b` 隐藏 helper 控制台（`CREATE_NEW_CONSOLE`+`SW_HIDE`
→ `AttachConsole` → 终止 helper）+ `SetStdHandle` 管道。`104 §51.6`。

---

## 93. `migrate` 对齐官方 handler（2026-12-16，实现完成，待真机验收）

| 项 | 内容 |
|---|---|
| 参照 | `implant/sliver/handlers/handlers_windows.go migrateHandler` + `taskrunner.RemoteTask`（Windows-only；`handlers_linux.go` 未注册 `MsgInvokeMigrateReq`） |
| 官方行为 | `Pid==0` 且 `ProcName==""` → `Migrate{Success=false, Response={}}`（**无 Err 文本**）；`ProcName` 用 `strings.EqualFold(proc.Executable(), ProcName)` **精确忽略大小写匹配**（非子串）；找不到 → 同样空 Response；找到后 `RemoteTask(pid, Data, rwx=false)`（OpenProcess + injectTask：Alloc/Write/VirtualProtectEx(PAGE_EXECUTE_READ)/CreateRemoteThread，不等线程），成功 `Success=true, Pid`，失败 `Success=false, Response.Err=err`；不终止自己 |
| 我方改动（子模块 @85851e8） | `migrate_name_matches` 由子串改为精确忽略大小写；`pid==0`（无 pid、名字未找到）→ `sliver_empty_response_encode(out, NULL)`（Success 缺省=false + Response{}，无 Err）；`Data` 为空才报 `migrate: Data is required`；注入仍走 `sliver_migrate_inject → sliver_inject_shellcode(pid,data,len,1)`（成功/失败响应形态不变） |
| harness | 两条 migrate 断言从"报错文本"改为"Err 为空（Success=false）"；`P2 MIGRATE ok` / `P2 MIGRATE-NAME ok` 通过 |
| 门禁 | Windows 构建 ✓、WSL `-Werror` + `ctest 16/16` ✓、session harness ✓（`-Port 19448`） |
| 待验收 | 见 `104 §52`：`migrate -n notepad.exe` / `migrate -p <pid>` → 新 session 注册，旧 session 保留（不自杀）；错误用例 |


**2026-12-16 `migrate` 收口（PASS，MinGW 构建）：** `--toolchain mingw` 生成（575 KiB）→ `migrate -n notepad.exe --shellcode-encoder none` →
`Successfully migrated to 2560`，新 session `f2a2ce19` 宿主 `NOTEPAD.EXE (2560)` ALIVE，旧 session 仍在线；notepad 存活。
根因：MSVC 静态 CRT 的 CFG 插桩在 Donut 手动映射下 fast-fail（0xC0000409）；Go 官方植入体无 CFG 故成功。
配套修复：`GenerateCpp` 丢 Toolchain（5e71f763）、Windows 主机 mingw 探针+catalog+toolchain 文件（bae42aaa/ec9660b）、
MinGW `__try` 守卫（423ff28）、artifact 检查去掉 api-ms-win-crt（57dee9c3）。`104 §52.5`。

---

## 94. MSVC 产物 `migrate` 断连（静态 CRT 的 CFG，Donut 映射 fast-fail）与暂定方案（2026-12-16）

| 项 | 内容 |
|---|---|
| 现象 | Windows 主机默认 `msvc` 生成的 C 植入体：`migrate -n notepad.exe --shellcode-encoder none` → 服务端 `Successfully migrated to <pid>`，但 notepad 崩溃退出、无新 session；日志 `rpc: migrate injected 851060 bytes into pid …`。官方 Go 植入体同命令成功（新 session、notepad 存活） |
| 根因 | 服务端 migrate 对 **C exe（getSliverShellcode 的 EXECUTABLE 分支）做 Donut 转换**再注入；MSVC 14.44 工具集静态 CRT（`libcmt.lib`/`libvcruntime.lib`）带 **CFG 插桩**（扫描确认含 `__guard_dispatch_icall*`），产物 `GuardFlags=0x100 CF_INSTRUMENTED`。Donut 手工映射的镜像不在 notepad 的 CFG 位图 → 首次 guarded 间接调用 **fast-fail 0xC0000409** → 宿主进程退出。官方 Go 植入体由 Go 链接器生成，无 CFG 插桩，故 migrate 成功 |
| 已排除 | ① TLS：`__declspec(thread)` 已删（PE `TLS (0,0)` 验证过），删后仍崩；② 控制流保护开关（Exploit Protection）关掉仍崩；③ 注入动作本身：`RemoteTask` 语义（VirtualAllocEx RW → 写 → VirtualProtectEx(PAGE_EXECUTE_READ) → CreateRemoteThread(lpParameter=0)、不等待）与官方一致，harness + 日志证实注入成功；④ 我们的 .obj 已无 `__guard_dispatch_icall` 符号（`/guard:cf-` 生效） |
| 已尝试 | `/guard:cf-`（`SliverOptions.cmake` 全局 + `SliverWarnings.cmake` 每目标）、link `/GUARD:NO`（CMakeLists）→ 生成工程都带上了，但 `GuardFlags` 仍 `0x100`：因为工具集预编译的 `libcmt/libvcruntime` 自带 CFG 对象，编译/链接开关去不掉 |
| 已验证的替代方案 | `--toolchain mingw`（Windows 主机）：`GuardFlags=0x0`、无 TLS 问题 → `migrate -n notepad.exe` 成功（新 session `f2a2ce19` 宿主 `NOTEPAD.EXE (2560)` ALIVE，notepad 存活）。配套改动：`GenerateCpp` 传播 `req.Toolchain`（`5e71f763`）、Windows 主机 mingw 探针 + catalog 行 + `windows-mingw-native.cmake`（`bae42aaa`/`ec9660b`）、MinGW `__try` 守卫（`423ff28`）、artifact 检查去掉 `api-ms-win-crt`（`57dee9c3`） |
| 排期（用户决定） | **全量去除 CRT（无 CRT / minicrt）放到 implant 生成物免杀阶段统一接入**；"MSVC 构建下 migrate 断连" 的根因与本次方案先记入文档，**等全量去 CRT 完成后用无 CRT 的 MSVC 产物再复测 migrate**（预期：无 libcmt → 无 CFG → Donut 可跑）。在此之前 migrate 的验收结论基于 MinGW 构建 |
| 备注 | 无 CRT 接入时注意：自写 startup（WinMainCRTStartup 等价物）、`__security_*`、`_initterm`、最小 libc；保持 `/guard:cf-` + `/GUARD:NO`；确认第三方静态库（mbedtls/wasm3）不吃回 CFG；PE 解析验收 `GuardFlags==0`、`TLS (0,0)`；然后在 VM 上重测 `migrate` |


---

## 95. `rportfwd` 实现（2026-12-17，Windows+Linux 双平台 PASS）

| 项 | 内容 |
|---|---|
| 参照 | `client/command/rportfwd/*`、`server/rpc/rpc-rportfwd.go`（授权注册表）、`server/handlers/sessions.go`（CreateReverse 校验）、`implant/sliver/handlers/tun-rportfwd.go`、`implant/sliver/rportfwd/*`、`protobuf/sliverpb` 字段号；差异报告 `116` |
| 协议 | 消息 **103 Stop / 104 Start / 107 List** → 响应 **105 / 105 / 106**；`TunnelData` 增加字段 `Resend(5)`、`CreateReverse(6)`、`Rportfwd(7)`（RPortfwd：Port=1、Protocol=2、Host=3、AuthorizationID=4、TunnelID=8）。**不改 wire/protobuf** |
| 改动（子模块） | `include/sliver/proto.h` + `src/proto/proto.c`：常量 103–107、`RportFwdStartListenerReq/StopReq/Listener/Listeners` 与 `RPortfwd` 编解码、`TunnelData` 解码扩展、`sliver_tunnel_data_encode_reverse`（CreateReverse 首帧）、`sliver_tunnel_close_encode_reverse`（Closed + 空 Rportfwd 标记）；`include/sliver/platform.h` + `src/platform/{win32,posix}/net.c`：`sliver_tcp_listen`、`sliver_tcp_accept(timeout)`、`sliver_socket_set_keepalive`；新模块 `src/modes/rportfwd.c`：监听表（自增 ID、重复 bind 检查、按 ID 停止）、accept 线程、每连接 relay 线程（首帧 CreateReverse+Rportfwd{AuthorizationID,TunnelID,Protocol=1}，legacy 无授权时带 Host/Port）、入站 TunnelData→socket、MsgTunnelClose 清理、keepalive（-1 关 / 0→30s / >0 秒）；`src/rpc/dispatch.c` 三条 handler 行；`src/modes/shell.c` 入站分发/关闭钩子；`src/modes/session.c` 设置 sender + 退出 shutdown；`CMakeLists.txt` 加入 `rportfwd.c` |
| 对齐细节 | 重复 bind 回复 `Already listening on <bind>\n`；未知 ID 回复 `Invalid ID\n`；响应 `BindPort`/`ForwardPort` 都填 `req.ForwardPort`（照 Go 原样）；回显 `AuthorizationID`（服务端 `ActivateProtocol` 要求一致且 `ID != 0`）；首帧须满足服务端 `canonicalReverseTunnelCreate`（CreateReverse、Sequence=0、Ack=0、无 SessionID、Rportfwd 非空）；beacon 下返回 `reverse port forwarding is not available in beacon mode` |
| 自测 | 本地 MinGW 构建通过（`rportfwd.c` 编译、链接成功）；WSL Linux 构建通过；MSVC 构建通过；ctest 15/16（`config_self_check` 失败是注入了 harness 的 `injected-config.json` 缺 http headers/extensions，与本次无关，之前本地注入构建同样如此）；WSL 的 `-Werror` 构建在旧代码 `posix/net.c fgets` / `memfiles.c format-truncation` 上失败（gcc 15 既有告警，非本次改动） |
| 验收 | **PASS（2026-12-17，Windows+Linux，Release session+mtls）**：`104 §53.8`；Windows（MinGW）与 Linux（zig）均 `add` 成功 → 目标网段 `curl http://<目标机>:8080/` 返回操作员主机 `127.0.0.1:9000` 的目录列表；重复 bind/无效 ID 文案一致；首次 `ERR_EMPTY_RESPONSE` 是操作端 9000 未起（非实现缺陷） |


**`rportfwd` 补录（2026-12-17，`-k` 冒烟 PASS）：** Windows（session `fc7e5e70`）与 Linux（session `c12bd831`）分别
`rportfwd add ... -k 5` 与 `... -k -1` 均成功，列表都显示两条、`curl` 两个端口都拿到操作员主机 9000 的目录列表，
`rm` 后列表为空、`whoami`/`ping` 正常。`-k` 语义（<0 关 / 0→30s / >0 秒）与 help 一致；`-t` 为客户端 gRPC 超时。
`rportfwd --help` 全部子命令与 flag 已对齐并有真机证据（`104 §53.8/§53.9`）。


---

## 96. `socks5` 流控 V1 实现（2026-12-17，方案 A，Windows+Linux session+mtls PASS）

| 项 | 内容 |
|---|---|
| 决策 | 用户选方案 A（完整实现）；开工前 tag `pre-socks5-v1`（主 `b3e02816`，子模块 `caf7e07`）；核对结论见 `113 §5.1` |
| 改动（子模块） | `proto.h`/`proto.c`：`SLIVER_REG_CAP_SOCKS_FLOW_CONTROL_V1=4`、窗口 64 / ACK 批 16、`sliver_socks_data_encode_ack`（`SocksData{TunnelID,Ack}`）；`implant.c`/`main.c`：session Register 带 capabilities=4（beacon 不置位）；`socks.c`：`flow_enabled/outbound_ack/inbound_consumed/inbound_ack_sent`、首帧（Sequence 0）`Capabilities&4` 启用 V1、发送窗口 64（满则等 ACK）、接收按序（`sequence == inbound_consumed`）、每 16 帧累计 ACK、终止前 flush、纯 ACK 帧不建隧道、`Ack > sequence` 违规关闭 |
| 自测 | MinGW / MSVC / WSL Linux 构建均通过；ctest 15/16（`config_self_check` 仍因 harness 注入配置缺 http headers/extensions 失败，与本次无关） |
| 验收 | 见 `104 §54`：`--debug` 日志 `flow=V1` + 40 MiB 文件经 socks5 `curl` 完整下载 + sha256 一致 + 目录页回归 + `socks5 stop`；Windows + Linux |


**`socks5` V1 验收收口（2026-12-17，session+mtls 双平台 PASS）：** Windows（MinGW `741cd528`，session `8b2cd55a`）与 Linux（zig `741cd528`，session `a7292fc7`）：
`socks5 start -H 127.0.0.1 -P 1081` 成功；经 socks 下载 40 MiB `big40.bin` 完整（Windows ≈100 KB/s / 6:49，Linux ≈268 KB/s / 2:32）、目录页正常；
`whoami`/`ping`/`shell` 正常、会话不掉；Windows `socks5 stop -i 1` 后正常。观测：吞吐偏低（可优化：16 KiB→32 KiB 分块对齐 Go、5 ms 轮询→条件变量），非验收失败项；
日志证据已补（`104 §54.8`）：Windows/Linux 均有 `opened (…, flow=V1)`；Linux 有 `frame seq=0 ack=16 len=0`（纯 ACK，16 帧一批）后继续 `send seq=17..31`；Windows 有关闭前 flush `ack=3`、`send seq=4 len=0 close=1`。吞吐偏低非 V1 窗口（日志里窗口未满仍持续发送、ACK 及时），主因是每帧独立 envelope/新 yamux stream 的往返 + `--debug` 每行 fflush 的日志开销；待优化（不阻塞）：16→32 KiB 分块、5 ms 轮询→条件变量。transport 矩阵见 `104 §55`（session+http(s) 补测建议）。`104 §54.8`。


---

## 97. `socks5` V1 吞吐优化（2026-12-17，Windows+Linux 复测完成）

| 项 | 内容 |
|---|---|
| 起因 | `104 §54.8` 观测：经 socks5 V1 的 40 MiB 下载 Windows ≈100 KB/s、Linux ≈268 KB/s（传输/完整性通过，属可优化项；日志显示不是窗口卡住——窗口未满仍持续发送、`ack=16` 及时；主因是每 16 KiB 帧一个 envelope、mTLS 每 envelope 一条新 yamux stream 的往返 + `--debug` 每行 fflush 日志开销） |
| 改动（子模块 `src/modes/socks.c`） | ① `SLIVER_SOCKS_READ_CHUNK` 16384 → **32768**（对齐官方 relay 的 32 KiB 帧，同样字节数帧数减半）；② 窗口等待：`socks_tunnel_t` 增加 `flow_cond`，slot 级 lock/cond 常驻（`socks_alloc` 复用、`socks_release` 在锁内 `sliver_cond_broadcast` 后不再 destroy）；ACK 推进 `outbound_ack` 时 `sliver_cond_broadcast` 唤醒；`socks_send_frame` 用 `sliver_cond_wait(cond, lock)`（释放并重取锁，循环重查窗口/stop），仅 cond 创建失败时回落 5 ms 轮询 |
| 协议 | 未改；`flow=V1` / `ack=16` 行为不变（窗口 64、ACK 批 16） |
| 自测 | MinGW（Windows 目标）/ MSVC / WSL Linux 构建通过；ctest 15/16（`config_self_check` 仍为 harness 注入配置缺 http headers/extensions 的旧有失败） |
| 待复测 | 重新生成植入体（含此提交）→ 按 `104 §54.8` 同文件同链路下载对比速度（建议不带 `--debug` 测真实吞吐）；若仍偏慢，用 `pre-socks5-v1` V0 对比，并看每帧一条 yamux stream 的往返开销 |


**复测（2026-12-17）：** 同 40 MiB 经 socks5 V1 下载 —— Windows 10 s / 平均 3858 KB/s（优化前 6:49 / ≈100 KB/s，≈38×）；Linux 1:40 / 平均 405 KB/s（优化前 2:32 / ≈268 KB/s，≈1.5×）。Windows 提升显著（32 KiB 分块 + 条件变量唤醒），Linux 剩余瓶颈疑为每帧一条 mTLS yamux stream 的往返/环境开销；功能仍 PASS（`104 §54.8`）。


---

## 98. `info` 的 `Active C2` 对 http(s) 会话显示成 `mtls://`（2026-12-17，已修，待复测）

| 项 | 内容 |
|---|---|
| 现象 | Windows `session+https`（`generate-cpp --http https://192.168.109.1:8443`）验收时，`sessions` 的 Transport 是 `http(s)`，但 `info` 的 `Active C2:` 显示 `mtls://192.168.109.1:8443` |
| 根因 | `src/modes/session.c` 与 `src/modes/beacon.c` 把 `reg.active_c2` 硬编码为 `"mtls://%s:%u"`，没有使用注入的完整 C2 URL（`cfg->url`，由 `sliver_runtime_c2_url()` 提供） |
| 官方 | `implant/sliver/runner/runner.go:643` `register.ActiveC2 = connection.URL()`（真实 scheme，例如 `https://…`） |
| 修复 | `session.c` / `beacon.c`：`cfg->url` 非空时填 `cfg.url`，否则回落 `mtls://host:port` |
| 验证 | MinGW / MSVC 构建通过；重新生成植入体后 `info` 的 `Active C2:` 应为 `https://192.168.109.1:8443`（http 为 `http://…`，mtls 不变） |
| 备注 | 与 socks5 V1 无关，是 session+http(s) 验收过程中顺带发现的显示缺陷；协议字段未变 |


---

## 99. session+http(s) 下经 socks5 做小请求后植入体掉线（2026-12-17，已修，待复测）

| 项 | 内容 |
|---|---|
| 现象 | Windows `session+https`（implant `4aa9891`，session `6345…` RAINY_RHINOCEROS）`socks5 start -H 127.0.0.1 -P 1082` 后经代理 `curl http://192.168.109.154:8000/`，随后 `ping` 报 `rpc error: code = Internal desc = implant connection closed`（会话掉线） |
| 服务器日志佐证 | 14:11:00 `handlers/sessions` `Data sent on nil tunnel 9930283533331274215`（植入体在隧道已被服务端移除后仍发了一帧）；该 http 会话的请求在 14:11:04 后停止；14:11:09 `grpc finished unary call with code Internal`（ping 报 implant connection closed） |
| 根因（代码审查） | socks 隧道关闭时 handler（session 读循环线程）与 reader 线程并发进入 `socks_release(t)`：旧实现直接在 handler 线程 `sliver_socket_close(t->sock)` 并置 NULL，而 reader 线程可能正阻塞在 `sliver_socket_recv(t->sock, …)` 或正在发送路径里 → **use-after-free**（Windows 上访问冲突 → 植入体进程退出 → 服务端 implant connection closed）；且 handler 与 reader 可能双双调用 `socks_release`（双重释放）。小请求（目录页）很快结束，控制台 terminal close 与目标端 EOF 几乎同时，最容易踩到；大文件下载时通常 reader 先收尾。mtls 下此前验过目录页未复现（时序不同），http(s) 下更易触发 |
| 修复（子模块 `src/modes/socks.c`） | `socks_tunnel_t` 新增 `reader_running` / `closing`；`socks_release` 在 reader 存在时只置 `stop/closing`、broadcast cond、`sliver_socket_shutdown(t->sock)`（唤醒 reader），**不再 close/free socket**；由 reader 线程退出时自己 `sliver_socket_close(sock)` 并清 slot（`used=0`）；`socks_find` 跳过 `closing` 的隧道；`socks_start_relay` 在起线程前置 `reader_running=1`（线程创建失败回退）；reader 结束时的 ack flush / CloseConn 终止帧逻辑保持不变 |
| 自测 | MinGW（Windows 目标）/ MSVC / WSL Linux 构建通过；ctest 15/16（`config_self_check` 旧有失败） |
| 待复测 | 用新代码重新生成 https（及 mtls）植入体 → 按 `104 §55`：`socks5 start … -P 1082` → `curl --socks5-hostname 127.0.0.1:1082 http://192.168.109.154:8000/` → `ping` / `whoami` / `socks5 stop -i <id>`，重复 3–5 次；Windows + Linux 都测，期望**不再掉线** |

---

## 100. socks5 over http(s) 复测仍掉线 + 诊断增强（2026-12-17，待复测）

| 项 | 内容 |
|---|---|
| 复测现象 | 在 `544e594`（socket 生命周期修复）上：`--debug` 生成（runtime log ON，DEBUG 级）**不复现**；非 `--debug`（Release，含 `--debug-file`）**必现**。`socks5 start -H 127.0.0.1 -P 1083` 后经该代理 `curl http://192.168.109.154:8000/` 返回后，`ping` 立即 `rpc error: code = Internal desc = implant connection closed`。**植入体进程仍在运行，但 CPU 占用高** |
| 服务器日志时序（14:36 实例） | 14:36:52 `CreateSocks` RPC + 6 个 HTTP 请求（51750×4、51749×2）；14:36:54 `51749` 上 3 个请求后该会话**静默**（无任何 HTTP 请求）；14:36:57→59 `Ping` gRPC 2.1 s 后 `implant connection closed`（服务端 `ImplantConn` 在 ~59 被关）；14:37:09 起同一会话端口 ~1650 req/s 持续轮询（到 14:38:56 仍在打，大量 `Invalid data length` 告警） |
| 推断 | ① 植入体会话线程（或持 `tx_lock` 的发送线程）在某个 POST 响应读上阻塞约 15 s（`HTTP_SESSION_RECV_TIMEOUT_MS=15000`），期间不 poll；② 服务端 `sendSocksDataToImplant` 等 poll 超过 5 s（`writeTimeout`）→ `connection.Close()` → 会话死；③ 15 s 后植入体恢复，但服务端会话已从 map 移除 → poll/HTTP 得到非信封响应 → `sliver_http_session_recv` 按 idle/坏包返回 → `session` 循环 `continue` 空转 → **100% CPU + 请求风暴**。为何 `--debug` 不复现：仅日志量差异 → 时序竞态 |
| 本轮改动（诊断 + 缓解） | `include/sliver/log.h` 修复 #84（`--debug-file` Release 现在能出 INFO/WARN 的 socks/http 日志）；`sliver_http_session_recv` 的静默失败分支（flush 致命、poll 建连/发包/读响应失败、未建立会话）加 `LOG_WARN` 便于定位；`session.c` 在 `recv()<0` 后 `sliver_sleep_ms(10)`，避免会话已死时空转烧 CPU（轮询风暴缓解，60 s 重连逻辑不变） |
| 自测 | MinGW / MSVC / WSL Linux 构建通过；ctest 15/16（旧 `config_self_check`）；预处理验证 `LOG_INFO` 展开 |
| 待复测 | 用 `--debug-file <path>`（**不加** `--debug`）重新生成 https 植入体 → 复现 → 把日志文件 `sock5.log` 的完整内容发回（应含 `socks: tunnel … opened (…, flow=V1)` / `closed by the peer` / `relay finished` 以及 `http-c2: …` 告警），据此定位是卡在哪个读/锁；同时观察 CPU 是否仍飙高 |

---

## 101. socks5 over http(s) 掉线的真正根因：会话读循环阻塞在 POST 响应读（与服务器 ToImplantMux 死锁）（2026-12-17，已修，待复测）

| 项 | 内容 |
|---|---|
| 现场（9a19903 之后、`--debug-file` Release 构建） | 植入体日志：`socks: tunnel … opened (auth=none, flow=V1)` → `relay to 192.168.109.154:8000 open` → `relay finished`，之后**没有任何日志**；进程还在、CPU 高、轮询持续。服务端 `sliver.json`（会话 14:59:04，5085 代理）：`14:59:22–25` post 连接（51780）共 6 个请求（2+3）后会话静默 **15 s**；`14:59:30` Ping 报 `implant connection closed`（在上次请求后约 5 s，正是服务端发送超时）；`14:59:40` 起 poll 连接（51781）以 **~60 req/s** 空转（10 ms 退避生效；之前是 ~1700/s），服务端全是会话已移除后的 `Invalid data length` |
| 根因（死锁环） | ① 植入体发送线程把 socks 数据/ACK/终止帧放进 HTTP 发送队列；② **会话读循环**（poll 线程）在 `sliver_http_session_recv` 顶部调 `session_flush`，把这批 POST 发出去并**阻塞读响应**（15 s 超时）；③ 该批 POST 里的 **纯 ACK 帧** 在服务端 `socksDataHandler → RelayImplantAcknowledgement` 中需要 `tunnel.ToImplantMux`；④ 服务端 `sendSocksDataToImplant` 正持有该锁在 `SendEnvelopeUntil(..., writeTimeout=5s)` 里**等植入体来 poll 消费 toImplant 队列**（控制台刚发的 CloseConn/后续帧）；⑤ 植入体唯一能 poll 的会话读循环被②卡死 → 环。5 s 后服务端发送超时 → `connection.Close()` → 之后 ping 报 `implant connection closed`；植入体到 15 s POST 响应读超时才退出 flush，此后 poll 只拿到会话已不存在的默认 200 页面 → `recv` 按 idle 返回 → 循环空转（退避后 60/s）。官方 Go 植入体的 poll 与 send 分属各自 goroutine，不会进这个环；`--debug` 因为每帧日志变慢，时序不满足 |
| 修复（`src/transport/http_session.c`） | POST 路径归**发送线程**所有：`sliver_http_session_send` 入队后**无条件 `session_flush`**（自己发 POST、自己读响应，一帧一个 POST，与 Go 植入体一致）；`sliver_http_session_recv` **不再 flush**，只做 GET poll（并加注释说明原因）。这样会话读循环永远在 poll，服务端 `SendEnvelopeUntil` 能被消费、`ToImplantMux` 及时释放、ACK 的 202 能返回，死锁环被打断。另：`session_flush_locked` 读 POST 响应失败加 `LOG_WARN` |
| 影响评估 | 每帧一个 POST 往返（不再 8 帧/5 ms 合批）；`--debug` 下此前的 https 吞吐（Windows 7 MB/s / Linux 5 MB/s）是 socks 数据流场景，发送线程逐帧 flush 会略降吞吐，正确性优先；后续如需要可再做「发送线程批处理 + 独立 flusher 线程」优化 |
| 自测 | MinGW / MSVC / WSL Linux 构建通过；ctest 15/16（旧 `config_self_check`） |
| 复测 | **Windows session+https PASS（2026-12-17 15:14）**：`EXCITED_FILL @ a84dd439`，会话 `c9428d7d`，`socks5 start -P 1082` → `curl` 返回目录 → `ping` `Pong 229902`，不掉线；`sock5.log`：`socks: tunnel … opened (flow=V1)` → `relay to 192.168.109.154:8000 open` → `closed by the peer` → `relay finished`。细节见 `104 §55.11.1` |
| 待补测 | Linux `session+https` 同流程；`session+mtls` 目录页回归；40 MiB 吞吐（取消 POST 合批后可能变化）；重复 3–5 次 |

---

## 102. `extensions` / `wasm` 的 WASI 运行时与 `wasm` RPC 族（2026-12-17，已实现，待验收）

| 项 | 内容 |
|---|---|
| 缺口 | ① C 植入体的 `CallExtension`/`RegisterExtension`/`ListExtensions` 已有，但 WASI 运行时一直受 `SLIVER_ENABLE_WASM_EXT` 门控且 `generate-cpp` 从不开启；② `wasm` 控制台命令依赖的 `Msg*WasmExtension*`（120–126）四个请求在 C 植入体完全缺失（`unknown message type`）；③ `CallExtensionReq.Args` 被忽略（未按 `51-wasm-abi.md` 变成 argv）；④ `sliver_ext_run` 只把 stdout+stderr 合并，无法满足 `ExecWasmExtension` 的独立字段 |
| 实现 | `include/sliver/proto.h` / `src/proto/proto.c`：消息号 120–126 与 `ListWasmExtensions`/`ExecWasmExtension` 编码器；`src/rpc/handlers/ext.c` + `handlers.h` + `dispatch.c`：四个 wasm handler（内存 gz 缓存；Register/Deregister/List/Exec；Exec 支持 Args→argv、MemFS→preopen、Stdout/Stderr 分离、ExitCode、非零退出在 stderr 追加 `exit_code: N`、缺失模块回 Response.Err；`--pipe` 明确拒绝）；`src/ext/ext_run.c` + `include/sliver/ext.h`：`sliver_ext_run_mem()`（内存模块、分离 stdout/stderr）并保留旧 `sliver_ext_run()` 合并输出语义；`CallExtension` 的 Args 按空白切分并前置 `wasi` 作为 argv；`server/cppbuild/cppbuild.go`：configure 参数加 `-DSLIVER_ENABLE_WASM_EXT=ON`；CMake：wasm3 在 Unix 链 `-lm`；`tests/unit/test_ext.c` 修 POSIX `setenv`；新增 `tests/unit/test_wasm_rpc.c`（真实 handler：gzip 注册→list→exec hello→缺失→deregister→二次报错） |
| 自测 | WSL gate-ON ctest 18 项/17 通过（旧 `config_self_check`）；MinGW gate-ON（763904 B）与 MSVC gate-ON 构建通过；gate-OFF 构建（WSL/MinGW/MSVC）仍通过；预编译修复不涉及 Go 测试（`assetsFs` 由构建期生成，属既有环境限制） |
| 待验收 | 按 `104 §56.3` 在 Windows VM 上验收：`wasm ls` / `wasm wasi-hello.wasm` / `wasm -f … wasi-cat.wasm` / `extensions install|load|rm` + 扩展命令 |
| 验收结果 | **Windows + Linux PASS（2026-12-17 / 12-19）**：`104 §56.6.2`；Linux zig 产物 842 KiB / 861480 B；Linux `wasm -f D:/…/output/data.txt` 无输出的原因是本机 data.txt 为 0 字节（`Adding … (0 bytes)`），非缺陷 |
| 复测踩坑（15:51） | `wasm` 报 `SLIVER_ENABLE_WASM_EXT=OFF`、产物 597 KiB：运行中的 `sliver-server.exe` 是 12-16 旧构建，不带 `cppbuild.go` 的 `-DSLIVER_ENABLE_WASM_EXT=ON`。用当前源码重编 server（`go build -mod=vendor -trimpath -tags "go_sqlite,server" -o sliver-server-wasm.exe ./server`，本机已编好 `sliver-server-wasm.exe`）并重启后重生成：产物应 ~763904 B（746 KiB）→ 再验 `wasm`。默认 gate 仍 OFF 是为了守住 default 760000 字节预算（gate-ON 属 heavy 950000 预算），详见 `104 §56.5` |

---

## 103. 会话菜单里 `extensions install` 打印帮助（SliverCommands 只注册了 `list`）+ 安装后命令不即时出现（2026-12-17，已修，待复测）

| 项 | 内容 |
|---|---|
| 现象 | Windows Release session+mtls：`wasm ls` / `wasm wasi-hello.wasm` / `wasm -f data.txt wasi-cat.wasm` 全部 PASS（`wasm ls` 缓存出现两个模块）；但 `extensions install <dir>` 输出 `extensions` 帮助，只列 `list` |
| 根因 | 客户端侧：server console 有两套命令树，会话（植入体）菜单绑定的是 `extensions.SliverCommands`（`client/command/extensions/commands.go`），它只注册 `list`；`load/install/rm` 只在 client 级 `Commands` 里。另外 `extensions install` 只拷文件、不注册命令（已安装扩展在 console 启动时才由 `client/command/sliver.go` 注册），`extensions rm` 也不从 cobra 菜单移除命令 |
| 修复 | `commands.go`：抽出共享的 `extensionLoadCmd/extensionInstallCmd/extensionRemoveCmd`，两套菜单都挂载；`install.go`：安装成功后读装好的 manifest 并立即 `LoadExtensionManifest` + `ExtensionRegisterCommand`（打印 `Added <cmd> command: …`）；`load.go`：登记 `命令名→{cmd,root}`；`remove.go`：`rm` 后 `root.RemoveCommand` 立即移除 |
| 生效方式 | 服务端 console 内嵌 client 命令树 → 必须重启 server。本机已编 `sliver-server-wasm2.exe`（16:24，含本次 client 修复）；植入体代码无变化，旧植入体重连即可（FASHIONABLE_CAMEO @ 2569ccd8） |
| 复测 | 按 `104 §56.6`：`extensions` 帮助出现 install/load/rm/list → install → 立即有 `hello` 命令且 `Got output: hello` → rm 后 `hello` 立即消失 → load 再加回 |
| 备注 | `wasm -f C:\Users\Dokey\Desktop\data.txt` 曾报 `Added 0 file(s)`：`-f` 读**操作者本机**文件，Dokey 的桌面在目标 VM 上；改为本机路径后 `memfs-ok` 正常（§56.3 已写明） |

---

## 104. `execute-shellcode` / `msf` / `msf-inject`：`TaskReq.Pid == 0` 被 C 植入体拒绝（2026-12-19，已实现，待验收）

| 项 | 内容 |
|---|---|
| 根因 | Go 植入体 `taskHandler`：`Pid == 0` → `taskrunner.LocalTask`（本进程/子进程执行），`Pid != 0` → `RemoteTask`；Linux `RemoteTask` 直接 `return nil`。C 植入体 `handle_task` 原来要求 `pid != 0`（"task: Pid and Data are required"），所以 `execute-shellcode`（不带 `--pid`）和 `msf`（服务端发 `Pid=0, RWXPages=true, Encoder=raw`）必定失败；Linux 上 `--pid` 会报注入失败（应为 no-op 成功） |
| 实现 | `sliver_local_shellcode()`（`include/sliver/inject.h`）：Windows `VirtualAlloc`(RW/RWX)→拷贝→`!rwx` 改 RX→`CreateThread`；POSIX `mmap` RW→拷贝→`mprotect` RX→`fork` 子进程（关 fd≥3）→调用→`_exit(0)`，父 `waitpid`（信号/非零退出=失败）。`handle_task`：`pid==0` 走本地；`pid!=0` 走 `sliver_inject_shellcode`。POSIX `sliver_inject_shellcode` 改为 no-op 返回 0（对齐 Go `RemoteTask`）。`Encoder="gzip"` 兼容保留 |
| 测试 | 新增 `tests/unit/test_local_shellcode.c`（ret 成功；POSIX ud2 失败）；夹具 `shellcode-ret.bin`、`shellcode-linux-x64-writefile.{s,bin}`（写 /tmp/sliver_task_ok）。WSL gate-ON ctest 19 项 18 通过（旧 `config_self_check`）；MinGW/MSVC 的 gate-ON/OFF 构建通过 |
| 验收 | `104 §57`（A 本地 Pid=0 双平台、B Windows 远程注入、C msf/msf-inject；本机无 msfvenom 时用 `output/msfshim/msfvenom.exe` 替身；注意上游 `PrintMsfRemote` 打印判反） |
| 提交 | 子模块 `8da913e`；文档 `104 §56.6.3`, `§57` |
| 验收进展（12-19） | **PASS**：Windows `execute-shellcode`（ret / -r / `--pid 4292 w64_notepad.bin`）、Linux `execute-shellcode`（writefile → `/tmp/sliver_task_ok`=`ok`）、两平台 `msf --payload … --lhost … --lport …`（Task 成功；控制台因上游 `PrintMsfRemote` 判反显示 `Failed to inject payload:` 空错误）。待补：Windows `msf-inject`（上次缺 `--lhost`，client 报 `Invalid lhost ''`）、Linux `--pid`/`msf-inject` no-op 两条；`104 §57.2` S1–S3 |
| 最终验收（12-19 12:22） | **双平台 PASS**：Windows `msf-inject --pid 5048 …` 两次（第二次 VM 弹新 notepad 窗口）；Linux `execute-shellcode --pid 1` 与 `msf-inject --pid 1` 均成功（no-op 对齐 Go）；`104 §57.6` |

---

## 105. `mkdir` 父目录 / `grep` 递归 · `-i` · `-e` · 上下文（2026-12-19，已实现，待验收）

| 项 | 内容 |
|---|---|
| 根因 | `grep` 的 C 实现是 `strstr` 子串匹配且目录一律报错（`recursive` 解了不用）；client 的 `-i`/`-e` 实际是把 Go 正则前缀 `(?i)` / `(^|\s)…(\s|$)` 塞进 `SearchPattern`，子串匹配无法解释；`mkdir` 文档里"不建父目录"是旧记录，代码早已是 `sliver_fs_mkdirs`（`os.MkdirAll` 语义），缺测试 |
| 实现（子模块 `8552d14`） | 新增 `src/core/regex.c` + `include/sliver/regex.h`（自包含 Go-regexp 子集：`(?i)` 等内联 flags、分组、分支、`* + ? {m,n}`、字符类、`\d \s \w \b`、`^ $ .`）；`dispatch.c` 的 grep：正则编译失败 → `There was a problem with the supplied search pattern: ...`；文件/目录（`Recursive`）/`dir/glob` 遍历（跳过符号链接目录、深度 16）；多文件 `Grep.Results`（`sliver_grep_encode_files`，`test_grep.c` 验 9 组）；非 UTF-8 行 → `IsBinary` + 仅 `LineNumber`；上下文 before/after 重写（pending 队列，≤3）；每行全部 `Positions`；`test_platform.c` 增 `mkdirs` 5 条断言 |
| 测试 | WSL gate-ON ctest 20 项 19 通过（旧 `config_self_check`）；MinGW/MSVC gate-ON/OFF 构建通过；grep_rpc 通过 |
| 验收 | `104 §58`（S1 mkdir 父目录、S2 上下文、S3 `-i/-e`、S4 `-r` 目录、S5 无命中/无效正则）；夹具 `a.txt`/`b.txt` 见 §58.2 |
| 验收进度（13:36） | **PASS**：mkdirdemo 层级链（双平台）、grep 单文件/上下文/`-i`/`-e`/`-r`/非递归/无命中（双平台）；S5 `grep "("` 由 client 先拦截（`( is not a valid regex: …`，official 行为）。待补：Windows `mkdir C:/Users/Dokey/Desktop/grepdemo/a.txt`（上次路径笔误成 `gredemo`）。附：`sliver_fs_mkdirs` 现在保留第一个失败组件的错误（`7d38aea`），`/tem` 笔误现在报 `Permission denied` |
| 最终验收（13:49） | **双平台 PASS**：Windows `mkdir …/grepdemo/a.txt`（已存在文件）→ `当文件已存在时，无法创建该文件。`（Win32 本地化文案）；Linux `/tem` → `Permission denied`；`grep "("` → client 校验文案；`104 §58.6` |

---

## 106. WireGuard 传输（阶段 A：配置管线 + key-exchange 解析，2026-12-19）

| 项 | 内容 |
|---|---|
| 缺口 | C 植入体的 `wg://` 传输只有接口占位（`channel_wg.c` 的 dial 返回 not implemented）；Go 的 `wg-*` 控制台命令只在 `session.Transport == "wg"` 可用 → 需要 WireGuard 传输本身；设计见 `118-wireguard-transport-design.md` |
| 协议事实 | key exchange 在**隧道内**（先用 build 期静态 WG keys 建隧道）；bootstrap：TCP `100.64.0.1:<WGKeyExchangePort>`（默认 1337）→ 服务端回写 `"<植入体新私钥hex64>|<服务端公钥hex64>|<隧道IPv4>"` → 用会话密钥重建设备 → TCP `100.64.0.1:<WGTcpCommsPort>`（默认 8888）→ `"MUX/1"`+yamux+签名字帧 |
| 阶段 A（`f6182dc` + `server/cppbuild/config.go`） | cppbuild 输出 `wg_key_exchange_port`/`wg_tcp_comms_port`；SliverConfigGen 生成 `SLIVER_WG_KEY_EXCHANGE_PORT`/`SLIVER_WG_TCP_COMMS_PORT`（缺省/0 → 1337/8888）；config.h 两个 accessor；`sliver_wg_parse_key_exchange()`（对齐 Go `doKeyExchange` 校验）；`tests/unit/test_wg.c`（ctest `wg_bootstrap`，12 断言通过） |
| 验证 | WSL gate-ON ctest 21 项 20 通过（旧 `config_self_check` 不计）；MinGW/MSVC gate ON/OFF 构建通过 |
| 下一阶段 | B：Noise_IK 发起方 + UDP（mbedTLS：X25519/ChaCha20Poly1305/BLAKE2s），对 wireguard-go 桩做握手/传输对拍；C：极简 IPv4/TCP 客户端 + 帧管道上线；D：wg RPC handlers + 控制台验收 |
| 阶段 A 验收（14:33） | **PASS**：test_wg.exe 12 条 ok；WSL ctest wg_bootstrap Passed；server 重建后 generate-cpp 的 config.json 出现 `wg_key_exchange_port=1337` / `wg_tcp_comms_port=8888`（纯 mtls 生成时 3 个 WG secrets 为空属预期）；FUNCTIONAL_DISH.exe 上线 ping→Pong；`104 §59.4` |

---

## 107. WireGuard 传输 阶段 B：Noise_IK 发起方 + 传输加密（2026-12-19，已实现，待验收）

| 项 | 内容 |
|---|---|
| 内容 | `include/sliver/wg_noise.h` + `src/transport/wg_noise.c`（Noise_IK 发起方：`session_init` / `handshake_initiate` 148B（ephemeral + 加密静态公钥 + 加密 TAI64N + KDF + MAC1）/ `handshake_consume_response` 92B（空包认证 + KDF2 派生 send/recv key）/ `transport_seal`·`open`（type4、16B 头、16 字节对齐、ChaCha20-Poly1305、nonce=0∥counter LE、keepalive））；`src/crypto/blake2s.c`（BLAKE2s-256 RFC 7693 + key，mbedTLS 未带）；复用 `sliver_chachapoly_seal/open`、`sliver_x25519_shared`、`sliver_random_bytes` |
| 测试（子模块 `190ad07`） | `tests/unit/test_wg_noise.c`（ctest `wg_noise`，17 条已知答案断言：向量用 Go 参考程序按 wireguard-go `noise-protocol.go` 同步骤 + Go x/crypto（blake2s/chacha20poly1305/curve25519）生成）全部通过；WSL ctest 22 项 21 通过（旧 `config_self_check` 不计）；MinGW/MSVC gate ON/OFF 构建通过；Windows `test_wg_noise.exe` 通过 |
| 未做 | UDP socket 收发、IPv4/TCP 栈、`MUX/1`+yamux+签名字帧上线（阶段 C）；cookie reply/MAC2、replay window/rekey 计时器（最小实现以后补）；wg RPC handlers（阶段 D） |
| 验收 | `104 §60`（Windows `test_wg_noise.exe`、WSL `ctest -R wg_noise -V`、回归） |
| 验收结果（PASS） | Windows `test_wg_noise.exe` 17 条 ok；WSL `ctest -R wg_noise -V` 1/1 Passed；`104 §60.4` |

---

## 108. WireGuard 传输 阶段 C-1：UDP 设备 + 握手/传输收发（2026-12-19，已实现，待验收）

| 项 | 内容 |
|---|---|
| 实现（`c68807f`） | `include/sliver/wg_device.h` + `src/transport/wg_device.c`：UDP socket（`sliver_udp_open`/`sliver_socket_send/recv`/`sliver_socket_set_recv_timeout`）、64-hex 密钥 → 会话、`handshake`（initiation/response/密钥派生，重试与超时）、`send`/`poll`（type4 传输包到 IPv4 缓冲区）、keepalive（空包） |
| 测试/桩 | `tests/wgstub/main.go`（Go responder，x/crypto 原语，echo 明文）；`tests/unit/test_wg_device.c`（无参数 SKIP；有端口时握手+发送+回显+keepalive）；`tests/wgstub/run_wg_device_test.sh`。WSL 实测 5/5、Windows 回环 5/5；WSL ctest 23 项 22 通过（旧 `config_self_check`）；MinGW/MSVC gate ON/OFF 构建 |
| 备注 | Windows 上独立测试程序需 `sliver_plat_init()`（WSAStartup），已在 test 中调用 |
| 下一件 | C-2：极简 IPv4/TCP 客户端栈 + key-exchange bootstrap + `MUX/1`/yamux/签名字帧 + `wg://` 上线（`sessions` → `Transport=wg`） |
| 验收结果（PASS） | Windows 回环 5/5（initiator index 784291987，echo 16B counter 0 + keepalive counter 1）；WSL 实时 UDP 5/5；ctest 23 项 22 通过（旧 `config_self_check` 不计）；`104 §61.4` |

---

## 109. WireGuard 传输 阶段 C-2：极简 IPv4/TCP 客户端 + key-exchange bootstrap + `wg://` 通道（2026-12-19，已实现，待验收）

| 项 | 内容 |
|---|---|
| 实现（`b331d64`） | `wg_tcp.c`（极简 TCP 客户端：带 MSS 的 SYN/SYN-ACK/ACK、按序数据、累计 ACK、校验和、256 KiB 发送缓冲 + go-back-N 重传、64 KiB 接收缓冲、乱序丢弃 + dup ACK、FIN/RST）；`channel_mtls.c` 抽出共享 `sliver_channel_stream_from_transport`；`channel_wg.c` 的 `sliver_channel_wg_dial`：静态密钥隧道 → 隧道内 TCP 100.64.0.1:1337 读 key exchange → 会话密钥重建 → 隧道内 TCP 100.64.0.1:8888 → `sliver_transport_t` → `"MUX/1"`/yamux/签名字帧 |
| 验证状态 | WSL ctest 23 项 22 通过（旧 `config_self_check`）；MinGW/MSVC gate ON/OFF 构建通过；**端到端（server `wg` listener + VM）待用户验收** |
| 验收 | `104 §62`（`wg` listener → `generate-cpp --wg 192.168.109.1:53 …` → VM 上线 `Transport=wg` → `ping`/`whoami`，Windows + Linux） |
| 已知限制 | 无 SACK/窗口缩放/时间戳；乱序丢弃靠对端重传；无 cookie reply/MAC2；无 key rekey 计时器；stage D 的 wg-* RPC handlers 未做 |

---

## 110. wg:// 首测失败定位：响应 Empty 字段偏移 + TCP 入站方向（2026-12-19，修复中）

| 项 | 内容 |
|---|---|
| 现象 | `generate-cpp --wg 192.168.109.1:51820` 生成的 Windows 植入体运行后 `sessions` 无会话；server 日志无 key-exchange 连接 |
| 根因 1 | `MessageResponse` 的空块在偏移 **44..60**（type4+sender4+receiver4+ephemeral32），旧代码/向量/桩按 60..76（MAC1）处理 → 真实 server 响应 AEAD 验证失败；已修 `wg_noise.c` + 重新生成向量（`c60aeae`） |
| 根因 2 | `wg_tcp.c` 入站 IPv4 判断反过来（src 应为 remote_ip）；已修 |
| 验证 | 诊断 harness `test_wg_bootstrap`（不进 ctest）：修复后对真实 server 握手通过（收到 92B 响应、consume rc=0、`STEP1 handshake OK`）；随后 server 不再回应新 initiation，需重启 WG listener 复测 STEP1..4 |
| 待做 | 重启 `wg -l 51820` 后跑 harness → 通过后重新 generate-cpp 并上线（Transport=wg）→ 记录 PASS |

---

## 111. wg:// 服务端 Windows bind：WinRing 接收协程被 WSAECONNRESET 杀死（2026-12-19，修复）

| 项 | 内容 |
|---|---|
| 现象 | 首次握手/隧道内 key-exchange 成功（`Accepted connection to wg key exchange listener`、`Successfully generated and applied new wg peer`）后，server 对后续所有 handshake initiation 静默不响应（`sessions` 无 Transport=wg 会话）。 |
| 根因（verbose 日志证据） | `Failed to receive v4 packet: An existing connection was forcibly closed by the remote host.` → `Routine: receive incoming v4 - stopped`。Windows 默认 `conn.NewDefaultBind()` 为 WinRing bind；短命 bootstrap UDP socket 关闭后 server 再发包 → ICMP port unreachable → recv 返回 WSAECONNRESET → wireguard-go 接收协程把非临时错误当致命错误退出，v4 接收永久停止。 |
| 修复 | `server/c2/wireguard_bind_windows.go`（`//go:build windows`）→ `conn.NewStdNetBind()`（arm64 早已如此，现扩到全部 Windows）；`wireguard_bind_default.go` 改 `//go:build !windows`；移除 arm64 专用文件并改测试为 `wireguard_bind_windows_test.go`；wg 设备日志默认 silent，`SLIVER_WG_VERBOSE` 开启 verbose。新 binary `sliver-server-wgfix.exe`。 |
| 复测 | 用 `sliver-server-wgfix.exe` 起 `wg -l 51820` → `test_wg_bootstrap.exe …` 期望 STEP1..4 全过 → 重新 `generate-cpp --wg 192.168.109.1:51820 …` 上线观察 `sessions` Transport=wg |

---

## 112. wg bootstrap harness 全流程通过 + wg_tcp 锁粒度（2026-12-19，子模块 `0cc36ec`）

| 项 | 内容 |
|---|---|
| 结论 | server 换 `conn.NewStdNetBind()`（`41c504b9`）后，`test_wg_bootstrap` 对真实 server（`wg -l 51820`）全流程通过：STEP1 handshake OK / STEP2 tcp connect + 140B key exchange + parse → 100.64.0.7 / STEP3 session handshake OK / STEP4 tcp connect + MUX/1 write OK / harness done |
| 顺带修复 | `wg_tcp` 的 read/write 在等待时长时间持有状态锁（读等待 30 s 不释放），会饿死 yamux 的读/写线程；改为 20–50 ms 分片轮询，片间释放锁并 sleep 5–10 ms |
| 验证 | WSL ctest 23 项 22 通过（旧 `config_self_check`）；MinGW 构建 OK；harness 对真实 server 全流程通过 |
| 下一步 | `generate-cpp --wg 192.168.109.1:51820 …`（submodule `0cc36ec`）VM 上线，`sessions` 期望 `Transport=wg`，`ping` → Pong |

---

## 113. wg:// 植入体首条 Envelope 写入即崩溃：tcp->dev 悬垂栈指针（2026-12-25，子模块 `b22a831`）

| 项 | 内容 |
|---|---|
| 现象 | Windows `COHERENT_EGG`、Linux `TALL_ACCOUNT`（0cc36ec）在 `session: handshake ok (WireGuard / Noise_IK/ChaCha20-Poly1305)` 之后立刻崩溃/segfault；server 打 `yamux: keepalive failed: i/o deadline reached` |
| 复现 | WSL 同配置 Debug 构建（`-DIMPLANT_STRIP=OFF`）跑 `INTENSE_SITUATION` 配置，gdb：`sliver_socket_send(s=0xc4)` ← `sliver_wg_device_send` ← `tcp_send_seg` ← `tcp_flush` ← `sliver_wg_tcp_write` ← `wg_tr_write` ← `sliver_frame_write` ← `mtls_send` ← `send_envelope` ← `sliver_session_run` |
| 根因 | `sliver_channel_wg_dial` 用栈上 `dev` 调 `sliver_wg_tcp_connect(&dev,…)`，`tcp->dev` 保存了 `&dev`；函数返回后该栈帧失效（堆上另有 `st->dev` 副本）→ 首条 Envelope 写入时 `sliver_wg_device_send` 拿到垃圾 sock |
| 修复 | 新增 `sliver_wg_tcp_set_device()`；dial 中 `st->dev = dev; st->tcp = tcp;` 后 `sliver_wg_tcp_set_device(tcp, &st->dev)` |
| 验证 | 修复后 WSL 运行：`session: registered as INTENSE_SITUATION (linux/amd64, pid 2628)`、`heartbeat every 120000 ms`；server：`Accepted incoming connection: 100.64.0.22:20660`、`Session c5871cad-… is from a new host`。WSL ctest 21/21，MinGW 构建 OK，`wg_noise`/`test_wg_bootstrap` 通过 |
| 待验收 | 用 `b22a831` 重生成 Windows/Linux 植入体，`sessions` 看 `Transport=wg`，`ping`/`whoami` |

---

## 114–124. WireGuard 阶段 C-2/D 收口补记（2026-12-25，合并记录）

> 说明：这些条目在 2026-12-25 逐条追加时，脚本的“已存在”守卫写在追加之后，导致没有落盘；此处按
> `104`/`114` 的对应章节补记，编号保持一致。

| 序号 | 内容 | 结果 |
|---|---|---|
| #114 | wg:// 传输（阶段 A/B/C）真机验收 PASS（`104 §62.8`） | Windows `FAT_CD` / Linux `MISLEADING_PINECONE`：`Transport=wg`、`info`/`ping`/`whoami` |
| #115 | wg 会话空闲约 30 s 后 `yamux: keepalive failed`（`104 §62.9`） | 根因：`sliver_wg_tcp_read` 空闲 30 s 后返回 -1（yamux 视为致命；应 -2）；修复 `feba58f` |
| #116 | wg 空闲 ~3 分钟后 Lost session：缺 WireGuard rekey（`104 §62.10`） | 根因 RejectAfterTime=180 s；实现 rekey（100 s 触发、2 s 重试、旧密钥 15 s 宽限）`35cab28` |
| #117 | wg rekey 后仍掉线：缺握手确认 keepalive（`104 §62.11`） | 消费响应后发空 transport 包（promote next→current）`b6d229d` |
| #118 | 阶段 D-1 wg-portfwd 实现（`104 §63`） | `wg_fwd`（listener/被动 TCP/中继）、消息 74/75/78、dispatch；`0211c80` |
| #119 | wg 会话 kill 后 server 报 yamux keepalive failed（`104 §63.6`） | kill 退出前在隧道 TCP 发 FIN（`sliver_wg_tcp_shutdown` + `sliver_channel_shutdown_transport`）`974dcfa` |
| #120 | wg-portfwd curl 超时：server WG netstack 未开启 NIC forwarding（`104 §63.8`） | gVisor 默认丢弃非本地目的包 → `SetNICForwarding`；主库 `93ca59d7`、新 server `sliver-server-wgfwd.exe` |
| #121 | wg-portfwd Linux 会话 GET 后超时（`104 §63.9`） | Kali 8080 未监听 + 中继失败未发 RST；`6e4770e` |
| #122 | 阶段 D-1 wg-portfwd 双端验收 PASS（`104 §63.10`） | Windows `100.64.0.72` / Linux `100.64.0.74`：`curl` HTTP 200 |
| #123 | 阶段 D-2 wg-socks 实现（`104 §64`） | SOCKS5 服务端 + 消息 76/77/79 + dispatch；`49a7829` |
| #124 | 阶段 D-2 wg-socks 双端验收 PASS + WG 全阶段收口（`104 §64.6`） | Windows `100.64.0.76` / Linux `100.64.0.78`：`curl --socks5` → `SOCKS5 request granted` + 200 |

---

## 125. W2 客户端 P3 小项 + `-Beacon` 夹具对齐（2026-12-25）

| 项 | 内容 |
|---|---|
| P-B1 | `upload.go`：单发/目录上传 RPC 由 `context.Background()` → `signal.NotifyContext`（原来该路径 Ctrl+C 不可中断）；chunk 路径中断文案、beacon 等待被 Ctrl+C 打断报 Interrupted；`upload.go` |
| P-B2 | `upload`/`download --dry-run`：只打印分片计划（chunk 规则、切片数/末片、single/chunked、resume 起点、target/transport），不发 RPC；`dryrun.go`（新）、`commands.go` |
| P-B3 | `transfers` SPEED 改滚动窗口（30 s、≥2 样本）；完成时回总体平均；`client/console/transfers.go`、`client/command/filesystem/transfers.go` |
| P-B4 | `-Beacon` 夹具：同一 yamux 会话多次 check-in；回复改为服务端 `sess.Open()` 新 stream 写回（与真实服务端 `SendEnvelope`→`session.Open()` 对齐）；修复验证参数；子模块 `tests/mtls-testserver/main.go` |
| 门禁 | gofmt 无改动；`go vet ./client/...` 0；client/server build 0；mtls-testserver build 0；WSL ctest 21/21；本机 `inject-config-selftest.ps1 -Beacon` PASS |
| 待验收 | 用户真机：dry-run、上传 Ctrl+C、beacon speed（`104 §67`） |

**W2 验收状态（2026-12-25 16:35）**：P-B1 PASS（用户：Ctrl+C 中断 + `--resume` 续传完成）、P-B3 PASS（用户）、P-B4 PASS（用户复跑 harness）；
P-B2 未通过是因为用户控制台进程为 15:07 启动的旧 `sliver-server-wgfwd`（早于 16:13 新构建）；新 exe 已含 `--dry-run` 串，待重启新 exe 后复测。

**W2 收口（2026-12-25 16:42）**：P-B1/P-B3/P-B4 已 PASS；P-B2 用 16:13 新 `sliver-server-wgfwd.exe` 重启后复测通过（dry-run 输出计划、无 RPC：`32 MiB/default → 13 slices`、`-c 1 MiB → 400 slices`、`-c 0 → single request`、`download` chunk `190 MiB default for mtls`）。**W2 全部 PASS**（`104 §67.6`）。

---

## 126. W3 · WG 硬化实现（2026-12-25，子模块 `5a917fc`）

| 项 | 内容 |
|---|---|
| P-C1 | XChaCha20-Poly1305（HChaCha20）；cookie/MAC2（initiation 写 MAC2；type 3 cookie reply 解密并重发）；`crypto.h/crypto_mbedtls.c`、`wg_noise.h/c`、`wg_device.c` |
| P-C2 | 2048 包重放窗口（`transport_open` 先查后记，换钥重置）；`wg_noise.c`、`wg_device.c` |
| P-C3 | wg_tcp 乱序接收缓存 8 段 + dup ACK；window scale/SACK/时间戳评估后不做（理由见 `104 §68.5`）；`wg_tcp.c` |
| P-C4 | wg-socks 失败应答先 flush 0x05 再 FIN（不再 RST 抢先）；`wg_fwd.c` |
| 测试 | `test_wg_noise`：MAC2 向量（6565f211…）、cookie reply 向量（XChaCha20-Poly1305）、篡改拒绝、重放（乱序/重复/超窗/2100 连续）；`wgstub -cookie` 模式 + `run_wg_device_cookie_test.sh` |
| 门禁 | WSL ctest 21/21；`run_wg_device_test.sh` PASS；`run_wg_device_cookie_test.sh` PASS（cookie reply → MAC2 → handshake response）；MinGW/MSVC 构建 OK |
| 待验收 | 用户真机 wg 基线回归（`104 §68.3`） |

**W3 收口（2026-12-25 17:08）**：真机双端回归 PASS（Windows `IMPOSSIBLE_HOBBY` 100.64.0.81 / Linux `RIGHT_MIDWIFE` 100.64.0.82）：wg 上线+ping、跨 rekey 存活、`wg-portfwd`（curl 200）、`wg-socks`（`SOCKS5 request granted` + 200）全部正常。W3 四项（P-C1/P-C2/P-C3/P-C4）**全部 PASS**（`104 §68.7`）。

---

## 127. Backlog P-D1：wasm memfs 真正层级目录 + P-D3 关闭（2026-12-25，子模块 `2c0d292`）

| 项 | 内容 |
|---|---|
| P-D1 | `ext_run.c` 真层级 memfs：路径规范化（`..`→ENOTCAPABLE）、父目录校验、`O_DIRECTORY` 打开目录 fd（`EXT_FD_DIR`）、`fd_readdir` 只列直接子项、目录 `fd_seek` 仅 0、`unlink` 同一解析器 |
| 测试 | 新 fixture `wasi-memfs.wasm`（`gen_wasi_memfs.py`）+ `test_ext.c` 7 条断言；`ext_runner` 增第 6 个参数 |
| 门禁 | WASM_EXT=ON ctest **23/23**（`ext_runner: all checks passed`）；默认 ctest 21/21；MinGW/MSVC 构建 OK |
| P-D3 | 已核对：cppbuild 所有目标传 `-DSLIVER_ENABLE_WASM_EXT=ON`，CMakeLists MSVC/POSIX 都编译 wasm3+ext_run，Linux zig wasm 已 PASS（`104 §56.6.2`）→ **关闭** |
| 待验收 | 用户真机 wasm/extensions 回归（`104 §69.3`） |

**P-D1 收口（2026-12-25 17:40）**：双端真机验收 PASS（Windows `BIZARRE_WHALE` / Linux `SHORT_GEOGRAPHY`）：wasm hello / wasm -f cat / extensions install·rm·load→hello / ping·whoami·ls / `wasm wasi-memfs.wasm → Executed … successfully`（原始 dirent 输出正常、无 `exec-wasm:` 错误）。P-D3 已关闭。`104 §69.7`。
