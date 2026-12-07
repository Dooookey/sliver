# 86 · 实测反馈修复 v0.30.11（Debug 版 SIGILL）

> 反馈：`generate-cpp --os linux --arch amd64 --build-type=debug` 产出的植入体在 WSL 里一运行就
> `Illegal instruction`；同时控制台里 `toolchain : zig (...) 鈥? automatic` 出现乱码。

---

## 1. SIGILL 的根因（已定位到指令与函数）

复现后 gdb 给出的栈是关键：

```
Program received signal SIGILL, Illegal instruction.
0x10a9ad9 in fe_mul (h=..., f=..., g=...) at third_party/ed25519/fe.c:721
#1 ge_p1p1_to_p3   #2 ge_scalarmult_base
#3 ed25519_create_keypair   #4 sliver_ed25519_public_from_seed
#5 sliver_frame_signer_init #6 sliver_channel_mtls_dial
```

崩溃指令是 `ud1`——编译器插入的 **trap**，不是业务代码。反汇编显示它是一个"移位后越界就 trap"的守卫：

```
shr $0x26,%rax ; cmp $0x0,%rax ; sete ; jne ok ; ud1
```

**这是 UBSan（trap 模式）的 shift 检查。** 而 `fe.c` 里没有 sanitizer 开关，
说明它来自 **zig 在非优化模式（Debug）下对 C 默认开启 UBSan**。

实测证据（同一编译器、同一源文件，只改标志）：

| 编译标志 | `fe.c.o` 大小 | trap 指令数 |
|---|---|---|
| `-g` | 154,648 | **1,747** |
| `-g -fno-sanitize=undefined` | 65,904 | **0** |
| `-O2 -DNDEBUG`（Release） | 85,384 | 0 |

**为什么正好在 ed25519 里炸**：参考实现 ref10 大量使用**负数左移**（如 `h1 -= carry1 << 25`），
这在 C99/C11 里是**未定义行为**。Release 不做检查所以没事，Debug 被插桩后就 trap。

**修复**：zig 工具链固定加 `-fno-sanitize=undefined`。

```cmake
set(_sliver_zig_sanitize_flags "-fno-sanitize=undefined")
set(_sliver_zig_target_flags "-target ${_sliver_zig_triple} ${_sliver_zig_sanitize_flags}")
```

选这个而不是改 ref10：那是经过验证的参考实现，其写法早于 C99；为修构建去重写它不属于本分支范围。

**验证**：重建 Debug 产物后

```
--- 12s timeout ---
exit=124
VERDICT: still running when the timeout fired (no crash)
[info ] starting from injected config: 172.30.224.1:8888
[error] session: tls: cannot parse CA certificate    ← 占位证书，属预期
[info ] reconnect in 60000 ms (consecutive failures 1/1000)
```

从"一启动就 SIGILL"变成"正常进入重连循环"。

---

## 2. 连带发现的两个 Debug 缺陷（已修）

| 缺陷 | 证据 | 修复 |
|---|---|---|
| **Debug 产物被剥符号** | 你的 2.4 MiB 产物 `file` 显示 `stripped`，SIGILL 只能给出地址 | `--build-type=debug` 时传 `-DIMPLANT_STRIP=OFF`；产物变成 `with debug_info, not stripped` |
| **Debug 撞发布尺寸上限** | 不剥符号后 5,705,824 字节 > 5 MiB 上限，构建被拒 | Debug 上限 32 MiB，发布仍 5 MiB；错误信息标明是哪个上限 |

第一条尤其关键：没有符号，上面那次定位只能看到 `0x10a9ad9 in ?? ()`。

---

## 3. 乱码的根因（比显示问题更糟）

`鈥?` 不是终端显示问题——**源码里存的就是这串字节**。当初写入这行控制台文案时经过了 GBK 代码页，
em dash 被转成了 `鈥?`，客户端只是如实打印。

修复：该行改为纯 ASCII（`-` 代替 `—`，`..` 代替 `…`），并检查文件内不再有非 ASCII 字节。
控制台输出统一 ASCII 的理由：这类终端常见代码页 936，非 ASCII 字符没有任何收益。

---

## 4. 版本影响

| 产物 | 之前 | 现在 |
|---|---|---|
| `--build-type=debug`（linux/zig） | 一运行就 SIGILL | 正常运行（带调试信息，约 5.7 MB） |
| `--build-type=release` | 正常 | 不变 |
| 控制台工具链行 | `鈥? automatic` | `- automatic` |

Debug 构建耗时约 2 分钟（`configure 56s · build 69s`），属预期：`-g` 让每个编译单元都变大。

---

## 5. 遗留

- `-fno-sanitize=undefined` 只加在 **zig 通道**；native gcc/clang 的 Debug 构建未观察到同类 trap，
  但它们用的是同一份 ref10 代码，若将来开启 sanitizer 需同样处理；
- 诊断用的 `diag_debug_build_test.go` 保留，需显式 `SLIVER_CPP_DEBUG_LINUX_DIAG=1` 才运行。
