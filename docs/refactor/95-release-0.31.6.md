# 95 · 发行说明 v0.31.6（同一类缺陷的根：CI 从不编译这些文件）

> 第三次收到同一类错误，这次在另一处：
> ```
> http_session.c:969: error: implicit declaration of function 'session_flush_locked'
> http_session.c:975: error: static declaration of 'session_flush_locked' follows non-static declaration
> ```

---

## 1. 为什么修了两处还会冒出第三处

前两次是**逐点修**（`channel_http.c`、`http_session.c`），但我漏掉了更根本的问题：

> **这些文件我的构建根本没编译过。**

`http_session.c`、`channel_dns.c`、`channel_wg.c` 只有在 config JSON 的 `features.http/dns/wg = true` 时才进入
`SLIVER_CORE_SOURCES`；本机所有默认构建（门禁、通道矩阵）都是 **mtls only**。
编译器不会对没交给它的编译单元报错——它压根没看见。

更糟的是，我之前为了"本地复现"传了 `-DSLIVER_ENABLE_HTTP=ON`，那个变量**根本没被读取**，
所以我的"HTTP 构建通过"是假象：那次构建里 HTTP 代码被移除了。

---

## 2. 用扫描器找出全部同类问题，一次修完

新增 `tests/scripts/check-forward-decls.py`：不依赖编译器，直接读源码判断
"静态函数在**任何声明之前**被调用"。扫描 92 个文件，找到 **5 处**：

| 文件 | 函数 | 调用行 | 定义行 | 真伪 |
|---|---|---|---|---|
| `src/modes/portfwd.c` | `forward_thread` | 80 | 172 | 真 |
| `src/transport/channel_dns.c` | `dns_recv_inner` | 768 | 775 | 真 |
| `src/transport/channel_dns.c` | `dns_send_inner` | 1049 | 1056 | 真 |
| `src/transport/http_session.c` | `session_flush_locked` | 969 | 975 | 真 |
| `src/ext/ext_run.c` | `ext_fd` | 64 | 102 | **假阳性** |

第一版扫描器只跳过 `#` 预处理行，**没有跳过注释**。`ext_run.c:64` 那处是注释里的
`/* ... ext_fd() treats kind 0 as "slot unused". */`，被当成了调用。

后果不只是噪音：我照它加了一行原型，而那时 `ext_fd_t` **还没定义**，
MSVC 报 `error C2143: 语法错误: 缺少"{"（在"*"的前面）`，把两个 wasm 步骤弄红了。
改正两处：

1. 扫描器先剥离 `/* */` 与 `//` 注释；
2. 撤掉 `ext_run.c` 里那条多余原型（它本来就不需要）。

修完再扫：`ok: 92 file(s) scanned, no call before declaration`。

## 3. 顺手抓到第二个真实缺陷：DNS 解析器签名不匹配

用"全功能配置"真正编译 DNS 代码时：

```
channel_dns.c:1195:42: error: passing argument 1 of 'sliver_dns_system_resolvers'
  from incompatible pointer type [-Werror=incompatible-pointer-types]
```

`resolver_host` 是 `char[N][128]`，而 `sliver_dns_system_resolvers` 声明为 `char out[][64]`。
把 128 步长的数组当 64 步长用是**未定义行为**（写偏移错位），不是无害警告。
已把 API 统一到 `128`（声明 + posix 实现 + win32 实现的 `InetNtopA(..., 128)`）。

## 4. 三道防线，防止第四次

| 防线 | 作用 |
|---|---|
| `check-forward-decls.py` 进门禁 | 编译器无关，秒级，扫描全部 92 个 C 文件 |
| `-Werror=implicit-function-declaration -Werror=incompatible-pointer-types` | GCC 13 也按 GCC 14 的标准判定 |
| MSVC `/we4013` | MSVC 侧把"假定返回 int 的未定义函数"同样升级为错误 |
| `verify-all-transports.sh` + `TestHTTPTransportCompiles` | **真正编译** http/dns/wg 站点，不再只编 mtls |

## 5. 验证

| 检查 | 结果 |
|---|---|
| 扫描器（修后） | `ok: 92 file(s) scanned, no call before declaration` |
| 全功能 GCC 构建（mtls+http+dns+wg+pivot） | **成功**，1,659,904 字节 |
| 四个传输站点确认参与编译 | `http_session / channel_http / channel_dns / channel_wg` 全部 `compiled: yes` |
| `TestHTTPTransportCompiles`（MSVC 真实构建） | **PASS**（50.8s） |
| 门禁 | 新增一步 `forward declarations (implicit decls)` |

## 6. 你现在怎么做

```bash
cd ~/sliver-implants/sliver-implant-cpp
git fetch origin && git checkout feat/build-pipeline && git pull
```

确认 5 处声明都在（任一为空即为旧代码）：

```bash
python3 tests/scripts/check-forward-decls.py
# 期望：ok: 92 file(s) scanned, no call before declaration
```

## 7. 教训（这次是最重要的一条）

前两次我都"修了那一处"，但**没有问"为什么我没发现"**。
真正的缺陷不是某个函数少一行声明，而是**我们的构建从不编译那些文件**。
补上"编译它们"和"静态扫描"之后，这类问题才不会再以现场报错的形式出现。
