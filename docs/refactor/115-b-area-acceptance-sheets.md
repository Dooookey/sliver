# 115 - B 区命令验收单（仅 harness 过 → 真机补验收）

> 2026-12-15。配套 `114`（B 区清单）。这些命令**实现已存在、本机 harness 有断言**（`P2 … ok`），
> 但 `104` 中没有用户真机验收记录。每条按"前置 / 命令 / 期望 / 错误用例 / 判定"给出；
> 语法以客户端 `--help` 为准（下表已按 `client/command/**` 的 Use/Args 核对）。
> 统一前置：Windows 10 VM + Release 植入体（session 或 beacon；标注 session-only 的除外），
> 除非注明，命令后 `whoami`/`ls` 仍正常（会话回归）。

## 1. services（Windows 专属；客户端只有 list / info / start / stop）

> 客户端没有 `services rm` 子命令（`remove-service` 只在 harness 的 RPC 断言里）。`services start` 走
> `StartServiceByName`。

| # | 命令 | 期望 |
|---|---|---|
| 1 | `services` | 列出服务（名称/显示名/状态），非空 |
| 2 | `services info <已存在服务名>`（如 `Spooler`） | 显示该服务详情，名称与查询名一致 |
| 3 | `services start <已存在服务名>` | 成功或明确权限错误（含服务名） |
| 4 | `services stop <已存在服务名>` | 成功或明确权限错误 |
| 5 | `services start <不存在服务>` | 失败且文案含服务名与 win32 码（如 1060） |

**错误用例**：`services info <不存在服务>` 必须报错而不是空列表。
**判定**：4 条均可解释（成功或明确拒绝）→ PASS。

## 2. mount

| 命令 | 期望 |
|---|---|
| `mount` | 列出挂载点（含系统盘/根分区），每条有挂载点与总空间 > 0（Windows 至少 C:） |

## 3. memfiles（3 条：list / add / rm）

> 客户端 `memfiles add` **不带参数**：在目标上新建 memfd 并返回描述符；`memfiles rm <fd>` 删除。

| # | 命令 | 期望 |
|---|---|---|
| 1 | `memfiles` | 列出当前 memfiles（可为空） |
| 2 | `memfiles add` | 返回 `New memfile descriptor: <N>`；再 `memfiles` 能看到该 fd |
| 3 | `memfiles rm <N>` | 成功；`memfiles` 中不再出现该 fd |

**已知限制**：Linux memfd 未实现（记 NOTE，不算失败）。

## 4. procdump

| 命令 | 期望 |
|---|---|
| `procdump -p <pid> -s C:/Users/Dokey/Desktop/pd.bin`（或 `-n <进程名>`） | 生成转储文件（文件存在、大小 > 0） |

**错误用例**：`procdump -p 999999` → 明确失败（不崩溃）。

## 5. spawndll / sideload / execute-assembly（C 植入体为"拒绝路径"实现）

| 命令 | 期望 |
|---|---|
| `spawndll <dll> <pid>` | 明确拒绝（说明不支持/平台限制），不崩溃、会话不掉 |
| `sideload <dll> <entry> <pid>` | 同上 |
| `execute-assembly <exe> [args]` | 同上（无 in-proc CLR） |

**判定**：拒绝文案清晰、不挂起 → PASS（与 Go 植入体的差异记录在 `97`/`103`）。

## 6. migrate

| 命令 | 期望 |
|---|---|
| `migrate -p <pid>`（参数以 `--help` 为准） | 明确拒绝或"stub"提示，不崩溃；会话仍可用 |

## 7. terminate / children / tasks

| # | 命令 | 期望 |
|---|---|---|
| 1 | `terminate <一个刚启动的测试 pid>` | 成功，进程消失（`ps` 不可见） |
| 2 | `terminate 999999` | 明确失败（ghost pid） |
| 3 | `execute --background <命令>` 后 `children` | 列出后台子进程（若实现支持） |
| 4 | `tasks` | 列出当前/最近任务；`tasks fetch <id>` 取内容；`tasks cancel <id>` 生效（beacon） |

## 8. extensions（wasm 门控）

| 命令 | 期望 |
|---|---|
| `extensions` | 列出扩展（可为空）；不崩溃 |
| `extensions load <本地 .wasm 目录/文件>` | 成功或明确 wasm 不支持拒绝 |

## 9. ssh

| 命令 | 期望 |
|---|---|
| `ssh -p 22 -i <key或密码> <user>@<host> <命令>`（参数以 `--help` 为准） | 有 SSH 服务时执行并回显；无则明确连接失败，不挂起 |

## 10. runas

| 命令 | 期望 |
|---|---|
| `runas -u <user> -p <pass> -d <domain> -e <exe> -a <args>`（参数以 `--help` 为准） | 凭据正确时成功；错误凭据明确失败（含 win32 码） |

## 11. portfwd（仅 dial）

| 命令 | 期望 |
|---|---|
| `portfwd add -l 127.0.0.1:<本地端口> -r 127.0.0.1:<目标端口>`（以 `--help` 为准） | 本地访问 forward 端口能连到目标（仅 session；beacon 不支持） |
| 目标端口未监听 | 明确拒绝（`P2 PORTFWD-DIAL ok` 的拒绝路径） |

## 12. grep

| 命令 | 期望 |
|---|---|
| `grep "<pattern>" <远端文件>` | 匹配行输出；无匹配不报错 |
| `grep "<pattern>" <远端目录>`（递归） | 已知部分支持（`103`）；记录实际行为，不崩溃 |
| 不存在的文件 | 明确报错 |

## 判定与记录

- 每组按上表执行，通过/拒绝/已知限制分别记 `PASS` / `NOTE`；
- 任何崩溃、挂起、会话掉线 = 缺陷 → 按 `97` 记；
- 全部跑完后把结果回填到本文件，并在 `114` B 区标注"已验收"。
