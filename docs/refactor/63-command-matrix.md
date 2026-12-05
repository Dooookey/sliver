# 63 · 命令矩阵（v0.28 W0）

> 由 `implant-cpp/tests/scripts/inventory.py` 生成，**不要手工编辑**。
> 重新生成：`cd implant-cpp && python3 tests/scripts/inventory.py`

## 0. 规模

| 项 | 数值 |
|---|---|
| `dispatch.c` 总行数 | **2985**（非空 2784） |
| 派发路由条目 | 83 |
| 被路由到的 handler | 68 |
| 文件内定义的 handler | 69 |
| 有命令名标签的类型 | 20 |
| 客户端 cobra 命令/子命令 | 39 |

> 行数取 **总行数**。`Measure-Object -Line` 只数非空行（曾因此把 2985 报成 2784），
> 统计行数一律用 `wc -l` 或按 `\n` 切分。

## 1. RPC 面（类型 → 命令名 → handler）

| 命令名 | 请求类型 | 响应类型 | handler | handler 行数 | 解析字段号 |
|---|---|---|---|---|---|
| `（无标签）` | PING | PING | `handle_ping_impl` | **154** | — |
| `（无标签）` | LS_REQ | LS | `sliver_rpc_handle_ls` | **62** | — |
| `（无标签）` | PWD_REQ | PWD | `sliver_rpc_handle_pwd` | **10** | — |
| `（无标签）` | CD_REQ | PWD | `sliver_rpc_handle_cd` | **20** | — |
| `（无标签）` | RM_REQ | RM | `sliver_rpc_handle_rm` | **15** | — |
| `（无标签）` | MKDIR_REQ | MKDIR | `sliver_rpc_handle_mkdir` | **15** | — |
| `（无标签）` | PS_REQ | PS | `sliver_rpc_handle_ps` | **32** | — |
| `（无标签）` | TERMINATE_REQ | TERMINATE | `sliver_rpc_handle_terminate` | **16** | — |
| `（无标签）` | ENV_REQ | ENV | `sliver_rpc_handle_env` | **27** | — |
| `（无标签）` | DOWNLOAD_REQ | DOWNLOAD | `sliver_rpc_handle_download` | **64** | — |
| `（无标签）` | UPLOAD_REQ | UPLOAD | `sliver_rpc_handle_upload` | **131** | — |
| `（无标签）` | EXECUTE_REQ | EXECUTE_REQ | `sliver_rpc_handle_execute_async_entry` | **10** | — |
| `（无标签）` | SHELL_REQ | SHELL | `sliver_rpc_handle_shell` | — | — |
| `（无标签）` | TUNNEL_DATA | 0 | `sliver_rpc_handle_tunnel_data` | — | — |
| `（无标签）` | TUNNEL_CLOSE | 0 | `sliver_rpc_handle_tunnel_close` | — | — |
| `（无标签）` | SHELL_RESIZE_REQ | 0 | `sliver_rpc_handle_shell_resize` | — | — |
| `（无标签）` | PORTFWD_REQ | PORTFWD | `sliver_rpc_handle_portfwd` | — | — |
| `screenshot` | SCREENSHOT_REQ | SCREENSHOT | `handle_screenshot` | **16** | — |
| `spawn-dll` | SPAWN_DLL_REQ | SPAWN_DLL | `handle_spawn_dll` | **26** | — |
| `getprivs` | GETPRIVS_REQ | GETPRIVS_REQ | `handle_getprivs` | **20** | — |
| `（无标签）` | IFCONFIG_REQ | IFCONFIG | `handle_ifconfig` | **21** | — |
| `（无标签）` | NETSTAT_REQ | NETSTAT | `handle_netstat` | **11** | — |
| `mount` | MOUNT_REQ | MOUNT | `handle_mount` | **16** | — |
| `（无标签）` | EXECUTE_CHILDREN_REQ | EXECUTE_CHILDREN_REQ | `handle_execute_children` | **17** | — |
| `（无标签）` | GREP_REQ | GREP_REQ | `handle_grep_v2` | **37** | — |
| `make-token` | MAKE_TOKEN_REQ | MAKE_TOKEN | `handle_make_token` | **23** | — |
| `（无标签）` | RUNAS_REQ | RUNAS | `handle_runas` | **31** | — |
| `（无标签）` | TASK_REQ | TASK_REQ | `handle_task` | **161** | 1,2,3,4 |
| `（无标签）` | INVOKE_EXECUTE_ASSEMBLY_REQ | EXECUTE_ASSEMBLY | `handle_execute_assembly` | **69** | 1 |
| `（无标签）` | SIDELOAD_REQ | SIDELOAD | `handle_sideload` | **89** | 1,4 |
| `（无标签）` | INVOKE_MIGRATE_REQ | INVOKE_MIGRATE_REQ | `handle_migrate` | **166** | 1,2 |
| `（无标签）` | REGISTER_EXTENSION_REQ | REGISTER_EXTENSION_REQ | `handle_register_extension` | **73** | 1,2 |
| `（无标签）` | LIST_EXTENSIONS_REQ | LIST_EXTENSIONS_REQ | `handle_list_extensions` | **35** | — |
| `（无标签）` | CALL_EXTENSION_REQ | CALL_EXTENSION_REQ | `handle_call_extension` | **143** | 1,3,4,5,6,7 |
| `（无标签）` | SSH_COMMAND_REQ | SSH_COMMAND_REQ | `handle_ssh_command` | **320** | 3,6 |
| `getsystem` | INVOKE_GETSYSTEM_REQ | GETSYSTEM | `handle_getsystem` | **79** | — |
| `registry read-hive` | REGISTRY_READ_HIVE_REQ | REGISTRY_READ_HIVE_REQ | `handle_reg_read_hive` | **29** | — |
| `services` | SERVICES_REQ | SERVICES_REQ | `handle_services` | **16** | — |
| `services info` | SERVICE_DETAIL_REQ | SERVICE_DETAIL_REQ | `handle_service_detail` | **15** | — |
| `（无标签）` | SET_ENV_REQ | SET_ENV | `handle_setenv` | **14** | — |
| `（无标签）` | UNSET_ENV_REQ | UNSET_ENV | `handle_unsetenv` | **26** | — |
| `services stop` | STOP_SERVICE_REQ | STOP_SERVICE | `handle_service_stop` | **17** | — |
| `services remove` | REMOVE_SERVICE_REQ | REMOVE_SERVICE | `handle_service_remove` | **85** | — |
| `（无标签）` | KILL_SESSION_REQ | 0 | `handle_kill_session` | **17** | — |
| `（无标签）` | EXECUTE_WINDOWS_REQ | EXECUTE_WINDOWS | `handle_execute_windows_async_entry` | **29** | — |
| `（无标签）` | CHOWN_REQ | CHOWN | `handle_chown` | **26** | — |
| `（无标签）` | MEMFILES_LIST_REQ | LS | `handle_memfiles_unsupported` | **17** | — |
| `（无标签）` | MEMFILES_ADD_REQ | MEMFILES_ADD | `handle_memfiles_unsupported` | **17** | — |
| `（无标签）` | MEMFILES_RM_REQ | MEMFILES_RM | `handle_memfiles_unsupported` | **17** | — |
| `（无标签）` | PROCESS_DUMP_REQ | PROCESS_DUMP | `handle_procdump` | **19** | — |
| `（无标签）` | RECONFIGURE_REQ | RECONFIGURE | `handle_reconfigure` | **27** | — |
| `services start` | START_SERVICE_BY_NAME_REQ | START_SERVICE_BY_NAME_REQ | `handle_service_start` | **12** | — |
| `rev2self` | REV_TO_SELF_REQ | REV_TO_SELF | `handle_rev2self` | **42** | 1,2,3,4 |
| `（无标签）` | IMPERSONATE_REQ | IMPERSONATE | `handle_impersonate` | **18** | — |
| `（无标签）` | START_SERVICE_REQ | START_SERVICE | `handle_start_service` | **68** | 6,7 |
| `（无标签）` | KILL_SESSION_REQ | 0 | `handle_kill_session_posix` | **15** | — |
| `（无标签）` | SET_ENV_REQ | SET_ENV | `handle_setenv_posix` | **15** | — |
| `（无标签）` | UNSET_ENV_REQ | UNSET_ENV | `handle_unsetenv_posix` | **13** | — |
| `（无标签）` | MEMFILES_LIST_REQ | LS | `handle_memfiles_unsupported_posix` | **39** | 1 |
| `（无标签）` | MEMFILES_ADD_REQ | MEMFILES_ADD | `handle_memfiles_unsupported_posix` | **39** | 1 |
| `（无标签）` | MEMFILES_RM_REQ | MEMFILES_RM | `handle_memfiles_unsupported_posix` | **39** | 1 |
| `registry read` | REGISTRY_READ_REQ | REGISTRY_READ_REQ | `handle_reg_read` | **23** | — |
| `registry write` | REGISTRY_WRITE_REQ | REGISTRY_WRITE_REQ | `handle_reg_write` | **15** | — |
| `registry create-key` | REGISTRY_CREATE_KEY_REQ | REGISTRY_CREATE_KEY_REQ | `handle_reg_create` | **14** | — |
| `registry subkeys` | REGISTRY_SUBKEYS_LIST_REQ | REGISTRY_SUBKEYS_LIST_REQ | `handle_reg_subkeys` | **18** | — |
| `registry values` | REGISTRY_LIST_VALUES_REQ | REGISTRY_LIST_VALUES_REQ | `handle_reg_values` | **21** | — |
| `registry delete-key` | REGISTRY_DELETE_KEY_REQ | REGISTRY_DELETE_KEY_REQ | `handle_reg_delete` | **14** | — |
| `（无标签）` | CP_REQ | CP | `handle_cp_async` | **5** | — |
| `（无标签）` | MV_REQ | MV | `handle_mv_async` | **5** | — |
| `（无标签）` | CHMOD_REQ | CHMOD | `handle_chmod_async` | **5** | — |
| `（无标签）` | CHTIMES_REQ | CHTIMES | `handle_chtimes_async` | **7** | — |
| `whoami` | CURRENT_TOKEN_OWNER_REQ | CURRENT_TOKEN_OWNER | `sliver_rpc_handle_token_owner` | **29** | — |

## 2. 最大的 handler（拆分目标）

| handler | 起始行 | 行数 |
|---|---|---|
| `handle_ssh_command` | 2513 | 320 |
| `handle_migrate` | 2096 | 166 |
| `handle_task` | 1777 | 161 |
| `handle_ping_impl` | 2833 | 154 |
| `handle_call_extension` | 2370 | 143 |
| `sliver_rpc_handle_upload` | 336 | 131 |
| `handle_sideload` | 2007 | 89 |
| `handle_service_remove` | 1037 | 85 |
| `handle_getsystem` | 1349 | 79 |
| `handle_register_extension` | 2262 | 73 |
| `handle_chtimes_entry` | 657 | 72 |
| `handle_execute_assembly` | 1938 | 69 |

## 3. 客户端命令（含子命令）

| 域 | 命令 | `Use` 原文 | 暴露参数 | 定义文件 |
|---|---|---|---|---|
| aka | `aka` | `aka` | — | `client/command/aka/commands.go` |
| aka | `create` | `create <alias> <command> [args...]` | — | `client/command/aka/commands.go` |
| aka | `delete` | `delete <alias>` | — | `client/command/aka/commands.go` |
| certificates | `authorities` | `authorities` | — | `client/command/certificates/commands.go` |
| clean | `clean` | `clean` | — | `client/command/clean/clean.go` |
| crack | `crack-test` | `crack-test` | `--timeout` | `client/command/crack/crack-dispatch_test.go` |
| crack | `job` | `job [id]` | `--timeout`, `--watch`, `--poll-interval`, `--name` | `client/command/crack/commands.go` |
| crack | `jobs` | `jobs` | `--timeout`, `--poll-interval`, `--watch`, `--name` | `client/command/crack/commands.go` |
| crack | `pause` | `pause [id]` | `--name` | `client/command/crack/commands.go` |
| crack | `resume` | `resume [id]` | `--name` | `client/command/crack/commands.go` |
| crack | `test` | `test` | — | `client/command/crack/crack-dispatch_test.go` |
| crack | `top` | `top` | `--poll-interval`, `--timeout`, `--watch`, `--name` | `client/command/crack/commands.go` |
| exit | `exit` | `exit` | — | `client/command/exit/exit.go` |
| extensions | `test` | `test` | — | `client/command/extensions/install_test.go` |
| generate | `sliver` | `sliver` | — | `client/command/generate/canaries_test.go` |
| generate | `test` | `test` | — | `client/command/generate/spoof_metadata_flag_test.go` |
| mcp | `console` | `console` | `--transport`, `--url`, `--auth-token` | `client/command/mcp/commands.go` |
| monitor | `start` | `start` | — | `client/command/monitor/commands.go` |
| monitor | `stop` | `stop` | — | `client/command/monitor/commands.go` |
| opfor | `check` | `check <script.cna>` | — | `client/command/opfor/commands.go` |
| opfor | `help` | `help <alias>` | — | `client/command/opfor/commands.go` |
| opfor | `implant` | `implant` | `--old-session`, `--go` | `client/command/opfor/manager_test.go` |
| opfor | `list` | `list` | — | `client/command/opfor/commands.go` |
| opfor | `load` | `load <script.cna>` | — | `client/command/opfor/commands.go` |
| opfor | `opfor` | `opfor` | `--beacon-1`, `--go` | `client/command/opfor/manager_test.go` |
| opfor | `run` | `run <script.cna> [arguments...]` | — | `client/command/opfor/commands.go` |
| opfor | `scriptalias` | `scriptalias` | `--old-session`, `--go` | `client/command/opfor/manager_test.go` |
| opfor | `unload` | `unload <script.cna>` | — | `client/command/opfor/commands.go` |
| serverctx | `server` | `server` | — | `client/command/serverctx/commands_client.go` |
| serverctx | `switch` | `switch` | — | `client/command/serverctx/commands_client.go` |
| settings | `always-overflow` | `always-overflow` | — | `client/command/settings/commands.go` |
| settings | `autoadult` | `autoadult` | — | `client/command/settings/commands.go` |
| settings | `beacon-autoresults` | `beacon-autoresults` | — | `client/command/settings/commands.go` |
| settings | `console-logs` | `console-logs` | — | `client/command/settings/commands.go` |
| settings | `small-terminal` | `small-terminal` | — | `client/command/settings/commands.go` |
| settings | `user-connect` | `user-connect` | — | `client/command/settings/commands.go` |
| shell | `attach` | `attach <id>` | `--timeout`, `--force` | `client/command/shell/commands.go` |
| shellcode-encoders | `encode` | `encode <shellcode file>...` | `--encoder`, `--arch`, `--iterations`, `--bad-chars`, `--output`, `--timeout` | `client/command/shellcode-encoders/commands.go` |
| websites | `show` | `show [name]` | `--recursive`, `--website`, `--web-path`, `--content-type`, `--content` | `client/command/websites/commands.go` |

## 4. 未解析项

- `sliver_rpc_execute_async`（37 行，第 467 行起）没有被 `g_handlers[]` 路由：确认它是否由别的 handler 间接调用
- `handle_cp_entry`（26 行，第 543 行起）没有被 `g_handlers[]` 路由：确认它是否由别的 handler 间接调用
- `handle_mv_entry`（25 行，第 569 行起）没有被 `g_handlers[]` 路由：确认它是否由别的 handler 间接调用
- `handle_chmod_entry`（20 行，第 594 行起）没有被 `g_handlers[]` 路由：确认它是否由别的 handler 间接调用
- `handle_chtimes_entry`（72 行，第 657 行起）没有被 `g_handlers[]` 路由：确认它是否由别的 handler 间接调用
- `start_file_job`（28 行，第 729 行起）没有被 `g_handlers[]` 路由：确认它是否由别的 handler 间接调用
- 路由指向 `sliver_rpc_handle_shell`，但文件里没有匹配签名的定义
- 路由指向 `sliver_rpc_handle_tunnel_data`，但文件里没有匹配签名的定义
- 路由指向 `sliver_rpc_handle_tunnel_close`，但文件里没有匹配签名的定义
- 路由指向 `sliver_rpc_handle_shell_resize`，但文件里没有匹配签名的定义
- 路由指向 `sliver_rpc_handle_portfwd`，但文件里没有匹配签名的定义
- SLIVER_MSG_PING 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_LS_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_PWD_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_CD_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_RM_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_MKDIR_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_PS_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_TERMINATE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_ENV_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_DOWNLOAD_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_UPLOAD_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_EXECUTE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_SHELL_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_TUNNEL_DATA 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_TUNNEL_CLOSE 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_SHELL_RESIZE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_PORTFWD_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_IFCONFIG_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_NETSTAT_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_EXECUTE_CHILDREN_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_GREP_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_RUNAS_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_TASK_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_INVOKE_EXECUTE_ASSEMBLY_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_SIDELOAD_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_INVOKE_MIGRATE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_REGISTER_EXTENSION_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_LIST_EXTENSIONS_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_CALL_EXTENSION_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_SSH_COMMAND_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_SET_ENV_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_UNSET_ENV_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_KILL_SESSION_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_EXECUTE_WINDOWS_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_CHOWN_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_MEMFILES_LIST_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_MEMFILES_ADD_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_MEMFILES_RM_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_PROCESS_DUMP_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_RECONFIGURE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_IMPERSONATE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_START_SERVICE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_KILL_SESSION_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_SET_ENV_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_UNSET_ENV_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_IMPERSONATE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_START_SERVICE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_RUNAS_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_TASK_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_INVOKE_EXECUTE_ASSEMBLY_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_SIDELOAD_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_INVOKE_MIGRATE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_REGISTER_EXTENSION_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_LIST_EXTENSIONS_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_CALL_EXTENSION_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_SSH_COMMAND_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_MEMFILES_LIST_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_MEMFILES_ADD_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_MEMFILES_RM_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_CP_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_MV_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_CHMOD_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_CHTIMES_REQ 没有命令名标签（`g_commands` 表缺项）

## 5. W2 要填的列

本文件只记录**事实**。W2 时对每条命令补：
`参数覆盖状态（完整/部分/未实现）` + `缺口`，并在 `66-command-verification.md` 里
给出**测试命令与预期输出**，供逐条验收。
