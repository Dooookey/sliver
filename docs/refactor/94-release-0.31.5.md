# 94 · 发行说明 v0.31.5（"你改的是哪一棵树？"）

> 现场第二次撞同一行错误：
> ```
> channel_http.c:812:12: error: static declaration of 'http_session_send_inner' follows non-static declaration
> ```

---

## 1. 为什么修了还报同一处

v0.31.4 修的是 **implant-cpp 子模块**里的 `channel_http.c`。但 cppbuild 编译的不是子模块，而是：

```
SLIVER_CPP_SRC = /home/dokey/sliver-implants/sliver-implant-cpp
```

那是**另一份独立 clone**。`git pull` 更新 sliver 仓库只改子模块，**这份副本永远不动**。
于是服务端用的是旧源码，报错一模一样。

这不是"补丁没生效"，是**服务端没说清自己在用哪棵树**——这属于产品缺陷，不只是操作失误。

---

## 2. 本版把"用了哪棵树"变成可见信息

构建成功时控制台多一行：

```
[*]   toolchain : x86_64-w64-mingw32-gcc (...)
[*]   source    : /home/dokey/sliver-implants/sliver-implant-cpp @ 23ea0dc
```

- `source` 是服务端**实际读取**的目录（解析后的绝对路径）；
- `@` 后面是它的 git 短提交；不是 git 检出（例如解压的发行包）时显示 `not a git checkout`。

实现：`Generate` 响应新增 `SourceDir` / `SourceCommit`（字段 12、13，追加式，向后兼容）。

### 一处必须加固的细节

`sourceCommit` 不能直接 `git -C <dir> rev-parse HEAD`：git 会**向上**找到父仓库。
指向某个仓库内部的子目录时，它会报出那个父仓库的提交——比不报更糟。
现在先比对 `--show-toplevel` 与实际目录（含符号链接解析），不是仓库根就返回空。
这个缺陷是被 `TestSourceCommitIsQuietOutsideGit` 抓出来的：测试用的临时目录恰好落在仓库内。

---

## 3. 你现在怎么解决

```bash
cd ~/sliver-implants/sliver-implant-cpp
git fetch origin
git checkout feat/build-pipeline
git pull
git log --oneline -1        # 应包含 23ea0dc（隐式声明修复）
```

如果这份副本是解压的发行包（不是 clone），重新解压最新版即可。

然后重新生成。升级到本版后，控制台会直接告诉你用的是哪个提交——不必再猜。

---

## 4. 验证

| 测试 | 断言 | 结果 |
|---|---|---|
| `TestSourceCommitReadsAGitCheckout` | 真实 git 仓库返回 8 位短哈希 | 通过 |
| `TestSourceCommitIsQuietOutsideGit` | 普通目录/空路径返回空；**仓库内子目录不被误认** | 通过 |
| `TestResolveSourceDir*` / `TestValidateReportsEverySearchedPath` | 仍通过 | 通过 |

---

## 5. 教训

同一行错误被报告两次，两次都不该由人来发现：

1. 第一次：**编译器比我严** → 已用 `-Werror=implicit-function-declaration` 把严格性搬进本机 CI；
2. 第二次：**构建用的树不是我以为的那棵** → 本版用 `source` 行把它变成构建输出的一部分（与之前的 `toolchain` 行同一思路）。

共同点：**不要让"实际用了什么"只存在于人的记忆里**。

---

## 6. 追加（同一版本内）：失败信息也带 source 行

成功时的 source : ... @ ... 已上线，但**失败时仍然只有日志路径**——而这正是需要它的时刻。
现已补上：

```
cppbuild: build stage failed after 5.6s
cppbuild: cmake --build: exit status 1

first error in the log:
  channel_http.c:812:12: error: static declaration of 'http_session_send_inner' follows non-static declaration

source    : /home/dokey/sliver-implants/sliver-implant-cpp @ 23ea0dc
where to look:
  build tree: ...
```

同一个提交里两次报同一处错误的情形，会因为这一行而只需一轮。