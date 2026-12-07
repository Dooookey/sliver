# 90 · 发行说明 v0.31.1（找不到 implant-cpp 源码）

> 现场反馈（Linux 服务端）：
> ```
> [!] rpc error: code = Internal desc = cppbuild: implant-cpp source dir not found: implant-cpp (set SLIVER_CPP_SRC)
> ```
> 源码树放在 `~/sliver-implants/sliver-implant-cpp`，服务端从别的目录启动。

---

## 1. 为什么会这样

原来的查找只看四个位置，全部与"当前目录/可执行文件位置"有关：

```
<cwd>/implant-cpp
<cwd>/../implant-cpp
<exe dir>/implant-cpp
<exe dir>/../implant-cpp
```

都不是时，它就返回字面量 `implant-cpp`，`validate()` 一查不存在，抛出一句
`implant-cpp source dir not found: implant-cpp`——**既不说找了哪里，也不说该放哪**。
服务端装在别处、源码解在 `~/sliver-implants/`，这个组合完全落在搜索范围之外。

---

## 2. 改了三处

### ① 扩大搜索路径

在原有四个候选之后追加：

| 候选 | 理由 |
|---|---|
| `~/sliver-implants/implant-cpp` | 常见的手工安装位置 |
| `~/sliver-implants/sliver-implant-cpp` | **本次现场的实际布局** |
| `~/sliver-implant-cpp` | 直接解在主目录 |
| `~/.sliver/implant-cpp` | 跟着 sliver 的状态目录放 |
| `~/sliver-implants/*`（扫一层） | 目录名不可预测时（如 `implant-cpp-0.31.0`）仍能找到 |
| `/usr/local/share/sliver/implant-cpp`、`/opt/sliver/implant-cpp` | 系统级安装 |

判定标准仍是"目录里有 `CMakeLists.txt`"，避免把同名空目录当成源码树。

### ② 报错要说清楚

现在会列出**每一个尝试过的绝对路径**，并给出三种修法：

```
cppbuild: implant-cpp source dir not found: /home/u/implant-cpp
  (from SLIVER_CPP_SRC or --cpp-src)
  searched:
    /home/u/work/implant-cpp
    /home/u/implant-cpp
    /home/u/sliver-implants/implant-cpp
    /home/u/sliver-implants/sliver-implant-cpp
    ...
  fix: set SLIVER_CPP_SRC=/path/to/implant-cpp, pass --cpp-src, or place the tree in one of the paths above
```

### ③ 新增 `--cpp-src`（每请求生效，不必重启服务端）

```
generate-cpp --mtls 172.30.231.143:8888 --os windows --arch amd64 --debug \
             --cpp-src ~/sliver-implants/sliver-implant-cpp
```

实现：proto `GenerateReq` 加 `string CppSource = 10`（追加字段，向后兼容），RPC 把它填进
`cppbuild.Options.SourceDir`；客户端加同名 flag。

---

## 3. 现在怎么解决你手头这个问题

**立刻可用（不用重编服务端）**——启动服务端前导出环境变量：

```bash
export SLIVER_CPP_SRC="$HOME/sliver-implants/sliver-implant-cpp"
./sliver-server
```

**升级后**（拉取本版本并重编服务端）：上面那个位置会被自动找到，也可以显式指定：

```
generate-cpp ... --cpp-src ~/sliver-implants/sliver-implant-cpp
```

---

## 4. 验证

新增三个测试（`server/cppbuild/source_dir_test.go`）：

| 测试 | 断言 |
|---|---|
| `TestResolveSourceDirFindsSliverImplantsLayout` | `~/sliver-implants/sliver-implant-cpp` 能被发现 |
| `TestResolveSourceDirScansUnknownNamesUnderSliverImplants` | 名字不可预测（`implant-cpp-0.31.0`）也能发现 |
| `TestValidateReportsEverySearchedPath` | 报错包含 `searched:`、环境变量名、`--cpp-src`，且列出该候选路径 |

三个测试通过；`go build` 两侧通过。

---

## 5. 遗留

- Linux 主机首次构建还需要 `cmake`、`ninja`、`gcc`/`clang`；缺哪个由 `--doctor` 报告并给出安装指引；
- 源码树若是**子模块**（`sliver/implant-cpp`）而服务端从仓库根启动，原有四个候选已覆盖，无需配置。
