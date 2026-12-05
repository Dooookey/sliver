# v0.23.0 发行说明

主题：**让门禁说真话，并把 wasm 扩展真正跑起来**。v0.22 补齐了 RPC 面，但留下三笔账：
唯一没做的"真能力"（wasm 运行时）、门禁的偶发失败、体积一路提到 1 MB。这一版三笔都清了
（其中一笔是**收紧**而不是继续放宽）。

分支：`feat/implant-capabilities`（自 `v0.22.0` 起）。

## 1. 门禁稳定性（B1/B2/B3）

| 项 | 结果 |
|---|---|
| **B1 失败转储** | `check-all` 每步失败时把最近 30 分钟的 stub/implant 日志复制到 `build/fail-<step>/` 并写 `FAILED.txt`（step/exit/time/files）。用 `-MaxBytes 1000` 制造真实失败验证：`artifacts: ...\build\fail-size-gate (12 file(s))` |
| **B2 flake 定位** | `dns-stub-selftest` **单跑 20 次 0 失败**——flake 在单跑条件下不可复现。那次真实失败发生在整套门禁里（步骤相邻），最可能成因是**步骤之间的端口/进程残留** |
| **B3 端口等待** | `Assert-PortFree` 从"只打 WARN"改成"最多等 5 秒"（250 ms 轮询），等到打印 `port N/udp freed after X ms`，真等不到才 WARN 并继续 |

B2 的结论要按字面读：20 次全绿**只证明不是必然失败**，不证明没有竞态；B1 的转储是下次红时的兜底。

## 2. wasm 扩展（A1/A2/A3）

### A1 · ABI 清单：扩展是**纯 WASI**，不是自定义宿主函数

依据 `implant/sliver/extension/wasm.go`：只实例化 `wasi_snapshot_preview1`，执行即 `_start`，
argv 为 `["wasi"] + args`，stdio 接管道，memfs 作 preopen，**非零退出码是正常结果**。
因此 `CallExtensionReq.Export` 在 WASI 模型下**没有对应物**。详见 `51-wasm-abi.md`。

### A2 · vendor wasm3（v0.5.0，MIT）

只 vendor `source/` 的**核心解释器**（29 文件 / 328 KB）。排除项与理由写在
`third_party/wasm3/VENDOR.md`：上游的 `m3_api_wasi.c` 依赖 POSIX 头并写**真实 fd**，
而植入体要把输出收进 RPC 回复。

> 下载教训：`Invoke-WebRequest` 拉 codeload 归档两次**零产出**；`git clone --depth 1` 一次成功。

### A3 · WASI 垫片 + 真实执行

```
captured 6 byte(s), exit 0
ok   the module wrote exactly 6 bytes
ok   the output is "hello\n"
ok   proc_exit(0) was recorded
```

- `src/ext/ext_run.c`：解析 → 链接 WASI（`args_sizes_get`/`args_get`/`environ_*`/`fd_write`/`proc_exit`）→ `_start` → 捕获输出；
- `tests/fixtures/wasi-hello.wasm`：**177 字节**手写模块（`tests/fixtures/gen_wasi_hello.py` 可复现）；
- ctest `ext_runner` 断言输出逐字节等于 `hello\n` 且退出码 0；
- **已进门禁**：`check-all` 新增 `wasm extension runner (gated build)`——用
  `-DSLIVER_ENABLE_WASM_EXT=ON` 单独构建并跑该测试（默认构建从不编译它，不进门禁就会悄悄坏掉）。

## 3. 体积（C）：测量后**收紧**

| 项 | 数值 |
|---|---|
| 默认构建 | 720,384 / 722,944 |
| **默认预算** | **760,000**（从 1,000,000 收紧，余量 ≈ 37 KB） |
| **wasm 构建** | **812,544 / 815,616**（+92 KB） |
| 重型预算 | 900,000（余量 ≈ 84 KB） |

为什么不能再裁（都有证据）：

- mbedTLS 的 `sliver_mbedtls_config.h` **已经裁到激进程度**（TLS1.2/DTLS/块密码/CBC-CFB-OFB/PKCS7-12-5/X.509 写/PEM 写/自测/错误串/FS_IO/NET_C/DEBUG_C 全去）；
- 唯一大块是曲线表（`ecp_curves.obj` 127 KB），但 `server/certs/certs.go` 显示证书可能是
  **P-256 / P-384 / P-521 / RSA** —— 裁曲线会让一部分部署直接连不上；
- 编码器裁剪只对"钉死编码器"的构建有效（默认 `AUTO` 需全保留）。

obj 体积 top 5：`psa_crypto` 149.9 KB、`ecp_curves` 127 KB、`monocypher` 122.5 KB、
`dispatch` 111.4 KB、`proto` 83.1 KB（前三项由 TLS 1.3 的 PSA 依赖决定）。

## 4. 门禁与数据

| 项目 | 结果 |
|---|---|
| `check-all.ps1` **18 步** | **PASSED**（含新的 wasm 构建步骤） |
| Windows / POSIX / ASan `ctest` | 14/14 · 14/14 · 14/14 |
| wasm 门开构建 `ext_runner` | **Passed**（真实执行 fixture 模块） |
| POSIX `-Werror` | 通过 |

## 5. 明确未完成

| 项 | 说明 |
|---|---|
| 进程内 CLR（W6b） | 需要 `ICorRuntimeHost` 的 COM vtable 手写声明；进程外路径已覆盖常见场景，收益最低 |
| `dns-stub` 竞态根因 | 20 次单跑未复现；有 B1 转储兜底 |
| wasm 扩展的服务端 ABI 双端比对 | 目前只验证"C 侧能跑通 WASI 模块"，未与服务端 `extension_test.go` 做逐字节比对 |
| 计划任务 `/RU SYSTEM` | 需要管理员 |

## 6. 升级提示

- 默认构建**不含** wasm 运行时，体积 720,384 / 722,944；
- 需要扩展能力时用 `-DSLIVER_ENABLE_WASM_EXT=ON` 构建（812,544 / 815,616，落在 900,000 重型预算内）；
- 扩展只有 `_start` 入口：`CallExtensionReq.Export` 与 BOF 相关字段在 WASI 模型下不适用。
