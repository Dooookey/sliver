# 92 · 发行说明 v0.31.3（构建失败要能读懂）

> 现场反馈（Linux 服务端、`--http`、windows/amd64）：
> ```
> [!] rpc error: code = Internal desc = cppbuild: build stage failed after 5.74s
> %!w(*fmt.wrapError=&{cppbuild: cmake --build: exit status 1
> ...
> ninja: build stopped: subcommand failed. 0x95284c283c0})
> ```

---

## 1. 两个问题，都在"报告"这一侧

### ① 我把 `%w` 用错了地方

`buildFailure` 里用 `fmt.Sprintf` 拼消息时写了 `%w`。`%w` 只属于 `fmt.Errorf`，在 `Sprintf` 里会原样吐出
`%!w(*fmt.wrapError=&{...})`——把你的错误信息变成了一坨结构体转储。

已改为 `%v` 并把错误放在第一行；新增测试 `TestBuildFailureDoesNotLeakFormatVerbs` 专门守这条：
**消息里不允许出现 `%!`**。

### ② 真正的编译错误被日志尾巴盖住了

你看到的尾部全是**成功**的编译行（165、166、167、168…），因为 ninja 并行编译，
失败之后别的任务还在继续输出。错误本身在日志更早的位置。

现在失败信息会先从日志里**提取第一条真实错误**（含 6 行上下文），再给日志尾巴：

```
cppbuild: build stage failed after 5.74s
cppbuild: cmake --build: exit status 1

first error in the log:
  /src/transport/http.c:212:9: error: 'ssize_t' undeclared (first use in this function)
    212 |   ssize_t n = read(fd, buf, len);
        |   ^~~~~~~

where to look:
  build tree: ...
  log       : ...
```

匹配的模式：`error:`、`fatal error`、`cmake error`、`FAILED:`、`undefined reference`、`No such file or directory`。

---

## 2. 关于这次的构建失败本身

我在本机（同一份源码、同一套 Linux MinGW）**没能复现**：

| 试过的配置 | 结果 |
|---|---|
| MinGW + HTTP + MTLS，Release | 构建成功，1,618,432 字节 |
| 同上 + `IMPLANT_DEBUG_LOG=ON`（对应你的 `--debug`） | 构建成功，1,772,544 字节 |

你的构建是 **190 步**，我的是 **188 步**——说明两边配置不完全相同（或 MinGW 版本差异导致编译单元数量不同）。
所以**下一步需要那条 error 行**：升级到本版后重新生成，错误信息会直接把 `error:` 那几行打出来；
或者手动看：

```bash
grep -nE "error:|fatal error|undefined reference" \
  /home/dokey/sliver-implants/builds/windows-amd64-mingw-*/logs/build.log | head
```

---

## 3. 提醒：`--http` 目前不能用

控制台已经警告过：

```
⚠️  HTTP(S) C2 is not implemented yet in the C runtime (no encoder/session-cipher layer):
    the implant will be answered with 404 by a real listener. Use --mtls.
```

C 运行时没有 HTTP 编码器/会话加密层。即使编译通过，植入体上线也会被真实监听器回 404。
要验证 Windows 植入体，请用 `--mtls`。

---

## 4. 验证

| 测试 | 断言 | 结果 |
|---|---|---|
| `TestFirstErrorExcerptFindsTheRealError` | 从一堆成功行中找出 `error:`，带上下文、不超过 9 行 | 通过 |
| `TestBuildFailureDoesNotLeakFormatVerbs` | 消息无 `%!`，保留原始错误，附日志摘录 | 通过 |
| `TestBuildFailureNamesSkippedTools` | 仍列出被跳过的 Windows 工具 | 通过 |
| `TestBuildFailureWithoutRejectionsStaysQuiet` | 无跳过项时不打印空段落 | 通过 |

完整包测试：go test ./server/cppbuild/ → **ok（442s）**。
