# v0.23.1 发行说明（补丁版）

只做一件事：**把 v0.23.0 里"验证过但没进门禁"的两条补齐**。功能代码零改动。

## 相对 v0.23.0 的改动

| 提交 | 内容 |
|---|---|
| `3b859f6c` (sliver) | `wasmabi/wasi_hello_test.go`：用 **wazero**（Go 植入体的底层运行时）跑 `wasi-hello.wasm`，断言 `stdout == "hello\n"`、退出码 0 —— 与 C 侧 `test_ext.c` 的两条断言逐字对应 |
| `ca88b869` (sliver) | `server/generate/goimplant_templates_test.go`：只生成**一个** mTLS/windows/amd64 会话式植入体（~37 s），验证 `implant/sliver` 的**模板渲染 + 编译**；带 `sliver_generate` 标签，与仓库既有生成测试一致 |
| `86a406d` (implant-cpp) | `check-all` 新增 `wasm ABI cross-runtime (wazero reference)` |
| `7def556` (implant-cpp) | `check-all` 新增 `Go implant templates (generate)` |

## 为什么值得单独发一个版本号

v0.23.0 的核心承诺是"wasm 扩展真的能跑"。当时**三件事只有两件在门禁里**：

```
C 侧执行（wasm3 + 自写 WASI 垫片）  → v0.23.0 已在门禁
双端 ABI 一致（wazero 参照）        → v0.23.0 只有测试文件，没进流水线
Go 模板渲染 + 编译                  → v0.23.0 完全没有
```

一个"只在临时构建里验证过"的能力，下一次重构就会悄悄坏掉。这个补丁版把它们**钉进 `check-all`**。

## 门禁（20 步）

```
ok: ctest
ok: inject-config-selftest
ok: http-stub-selftest
ok: dns-stub-selftest
ok: dns upstream missing-range repair
ok: dns block retry (drop 3)
ok: wasm extension runner (gated build)
ok: wasm ABI cross-runtime (wazero reference)
ok: Go implant templates (generate)
ok: size gate
ok: http-stub -Malformed ×7（bad-chunked / bad-status / short-body / garbage / huge-header / near-limit / over-limit）
ok: posix ctest (wsl)
ok: asan ctest (wsl)
ok: posix -Werror build (wsl)
```

**CHECK-ALL PASSED**。

## 两条环境教训（本次踩出来的）

1. **"执行被拒绝"先怀疑杀软，再怀疑代码**：`go run`、`go build` 产物、`generate.test.exe`
   都出现过"文件存在但无法启动"。关掉火绒后 `TestGoImplantTemplatesRender` 一次通过。
2. **`git checkout <sha>` 会让 HEAD 变成 detached**，之后所有提交都不在分支上。
   本次因此丢过一次门禁步骤（已在 `reflog` 里定位并恢复）。**每次 commit 都要看输出里有没有 `[detached HEAD`。**

## 升级提示

- 无 API / 协议 / 配置变更；
- 仅新增两条测试与两个门禁步骤；默认产物体积不变（720,384 / 722,944）。
