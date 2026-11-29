# 36 · 新增一个 RPC handler 的 9 步清单

照着做完，handler 就能进构建、进单测、进 harness，不需要再回头补。
以新增 `MsgNetstatReq`（示意）为例。

## 1. 消息号

`implant-cpp/src/proto/wire.h` 里对照服务端 `protobuf/sliverpb/*.proto` 的字段号，
**不要自己编号**。加完在注释里记一行来源（哪个 proto、哪个 message）。

## 2. 编解码

`implant-cpp/include/sliver/proto.h` 加声明，`src/proto/proto.c` 加实现：

- 解码一律走 `sliver_reader_*`，**不要**手写指针算术；
- 长度字段由 `sliver_reader_bytes` 的剩余长度校验兜底，不要绕过；
- 编码用 `sliver_buf_put_*`；`put_bytes(b, f, NULL, 0)` 表示空字段是合法的，
  `NULL + len != 0` 会被拒绝（这是刻意的）。

## 3. 处理函数

`implant-cpp/src/rpc/dispatch.c`（或按职责放 `shell.c` / `portfwd.c`）：

```c
static int handle_netstat(const sliver_envelope_t *req, sliver_buf_t *out) {
  sliver_netstat_req_t r;
  if (sliver_netstat_req_decode(req->data, req->data_len, &r) != 0) {
    sliver_rpc_set_error("netstat: malformed request");
    return -1;                       /* dispatch 会用 resp_type 回 Response.Err */
  }
  ...
  return sliver_netstat_encode(out, ...);
}
```

约定：

- 失败返回 `-1` 并 `sliver_rpc_set_error(...)`；**不要**自己发帧；
- 需要异步（长命令/阻塞 IO）返回 `-2`，并在 worker 线程里自己发回复——参考
  `execute_windows_worker`；
- 大输出先看 `sliver_rpc_reply_limit()`，超限就回明确错误，不要回半截数据。

## 4. 登记到处理表

`src/rpc/dispatch.c` 的 `g_handlers[]` 加一行 `{REQ, RESP, handler}`：

- **fire-and-forget 行**（`resp_type == 0`）必须同时属于 `test_rpc_table` 的白名单，
  否则测试会红——这是刻意的，避免"有请求、无回复"的行悄悄增加；
- 同一个 `req_type` 出现两次会被 `rpc_table` 的 uniqueness 断言抓到。

## 5. 平台差异

- POSIX 没有的能力**不要**用 `#if _WIN32` 把整行删掉：给一个明确的 `_posix` 桩，
  回"unsupported on this platform"（参考 `handle_memfiles_unsupported_posix`）；
- 新增平台源文件必须在 `src/platform/{win32,posix}/`，文件顶部带平台守卫
  （`#error`），否则两套源码同时进构建会炸。

## 6. 能力位 / 客户端

若客户端要按能力显示，更新 `implant-cpp/src/proto/` 的能力摘要与服务端
`client/command/...` 的打印分支。只加服务端不打印，等于操作员看不到结果。

## 7. 单测

`tests/unit/`：

- 编解码往返（含空字段、最大长度、畸形输入）；
- 处理函数用**构造的 envelope** 直接调（不需要网络），断言 `out` 的内容与错误文本；
- 新测试文件要在 `tests/CMakeLists.txt` 里 `add_executable` + `add_test`，并加入
  `RUNTIME_OUTPUT_DIRECTORY` 的 foreach 列表。

## 8. harness

- 需要"真的走一遍传输"的，加到 `tests/mtls-testserver/main.go` 的 P2 段，
  并打印一行 `P2 <NAME> ok/FAIL`；
- 在 `tests/scripts/inject-config-selftest.ps1` 的 marker 列表里**加上这行**，
  否则 FAIL 只打印不失败（这一条曾经让我们误以为门禁是绿的）。

## 9. 文档与门禁

- `docs/refactor/31-code-audit.md` 记一节：改了什么、怎么验证的、留下什么；
- 本地跑 `tests/scripts/check-all.ps1`；发版前加 `-WithSoak`。

---

## 反例（都是真发生过的）

| 反例 | 后果 |
|---|---|
| 只打印 FAIL 不断言 | harness 常绿，回归无人发现 |
| `resp_type == 0` 的失败回 `UnknownMessageType` | 操作员看到"消息类型未知"，真实原因被藏起来 |
| 异步化后继续用函数内 `static` 缓冲 | 两个并发请求互相覆盖结果 |
| 新增 handler 不跑 `check-all`，只跑 ctest | 主构建与被测配置的源文件集合不同，编译错误漏网 |
