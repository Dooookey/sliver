# 93 · 发行说明 v0.31.4（GCC 14 拒绝隐式函数声明）

> 现场错误（Linux 服务端 → windows/amd64 MinGW，`--http`）：
> ```
> FAILED: [code=1] CMakeFiles/sliver_core.dir/src/transport/channel_http.c.obj
> /home/dokey/.../src/transport/channel_http.c:805:12: warning: implicit declaration of function
>   'http_session_send_inner'; did you mean 'http_session_send_cb'? [-Wimplicit-function-declaration]
> ```

---

## 1. 根因：我的代码里有隐式声明

`channel_http.c` 里 `http_session_send_cb`（第 798 行）调用了 `http_session_send_inner`，
而后者**定义在第 812 行**，中间没有前置声明。

| 编译器 | 行为 |
|---|---|
| GCC ≤ 13 | 只给警告，构建继续 → 我这边一直是绿的 |
| **GCC 14+** | 把隐式函数声明（以及不兼容指针类型）**默认当错误** → 构建失败 |

你的 MinGW 是 14+，我本机是 `13-win32`——所以同一份源码你失败、我通过。
这类"只在新编译器上炸"的问题必须靠**在旧编译器上也当错误**来提前发现。

## 2. 两处修复

### ① 补上前置声明

```c
/* Declared here because http_session_send_cb calls it before its definition. GCC 14 and newer make an implicit
 * function declaration an error rather than a warning ... */
static int http_session_send_inner(sliver_channel_t *c, const void *envelope, size_t len);
```

### ② 让旧编译器也拒绝同类问题

`SliverWarnings.cmake` 对所有非 MSVC 目标**无条件**加上：

```cmake
-Werror=implicit-function-declaration -Werror=incompatible-pointer-types
```

不再依赖编译器默认值。刻意**没有**打开全局 `-Werror`：那会顺带触发一批既有警告
（`-Wpedantic` 的函数指针转换、`format-truncation`、未用变量等），与本次问题无关，会淹没真正的原因。

## 3. 验证（两向都做了）

| 检查 | 结果 |
|---|---|
| 删掉前置声明 + 新标志，单独编译该文件 | **exit=1**，`error: implicit declaration of function 'http_session_send_inner' [-Werror=implicit-function-declaration]` |
| 加上前置声明 + 新标志 | **exit=0** |
| `gcc-x64` / `musl-x64` / `mingw-x64` 三个通道重建 | 全部 PASS（1,723,528 / 673,216 / 1,618,432 字节） |

也就是说：**旧编译器现在也能抓住这个缺陷**，不会等到新编译器上才暴露。

## 4. 你现在怎么做

```bash
cd /path/to/sliver && git pull
git submodule update --init --recursive
go build -tags "go_sqlite,server" -o sliver-server ./server
```

然后重新生成即可。

## 5. 仍然要提醒

`--http` 在 C 运行时里**没有实现**（缺编码器与会话加密层），控制台每次都会警告：

```
⚠️  HTTP(S) C2 is not implemented yet ... Use --mtls.
```

即使编译通过，HTTP 植入体上线也会被真实监听器回 404。验证 Windows 植入体请用 `--mtls`。

## 6. 这次暴露的流程缺口

同一个"只在新编译器上失败"的类别里还有两项已顺手收紧（`incompatible-pointer-types`）。
后续若要更严格，可以评估把 `-Werror` 全开并清掉那批既有警告——那是一件独立工作，
不适合塞在修编译错误的补丁里。
