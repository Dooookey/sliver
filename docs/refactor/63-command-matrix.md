# 63 · 命令矩阵（v0.28 W0）

> 由 `implant-cpp/tests/scripts/inventory.py` 生成，**不要手工编辑**。
> 重新生成：`cd implant-cpp && python3 tests/scripts/inventory.py`

## 0. 规模

| 项 | 数值 |
|---|---|
| `dispatch.c` 总行数 | **1889**（非空 1742） |
| 派发路由条目 | 77 |
| 被路由到的 handler | 64 |
| 文件内定义的 handler | 38 |
| 有命令名标签的类型 | 0 |
| 客户端 cobra 命令/子命令 | 39 |

> 行数取 **总行数**。`Measure-Object -Line` 只数非空行（曾因此把 2985 报成 2784），
> 统计行数一律用 `wc -l` 或按 `\n` 切分。

## 1. RPC 面（类型 → 命令名 → handler）

| 命令名 | 请求类型 | 响应类型 | handler | handler 行数 | 解析字段号 |
|---|---|---|---|---|---|
| `（无标签）` | EXECUTE_WINDOWS_REQ | EXECUTE_WINDOWS | `handle_execute_windows_async_entry` | — | — |
| `（无标签）` | CHOWN_REQ | CHOWN | `handle_chown` | — | — |
| `（无标签）` | KILL_SESSION_REQ | 0 | `handle_kill_session` | — | — |
| `（无标签）` | MEMFILES_LIST_REQ | LS | `handle_memfiles_unsupported` | — | — |
| `（无标签）` | MEMFILES_ADD_REQ | MEMFILES_ADD | `handle_memfiles_unsupported` | — | — |
| `（无标签）` | MEMFILES_RM_REQ | MEMFILES_RM | `handle_memfiles_unsupported` | — | — |
| `（无标签）` | SET_ENV_REQ | SET_ENV | `handle_setenv` | — | — |
| `（无标签）` | UNSET_ENV_REQ | UNSET_ENV | `handle_unsetenv` | — | — |
| `（无标签）` | PING | PING | `handle_ping_impl` | **111** | — |
| `（无标签）` | LS_REQ | LS | `sliver_rpc_handle_ls` | **62** | — |
| `（无标签）` | PWD_REQ | PWD | `sliver_rpc_handle_pwd` | **10** | — |
| `（无标签）` | CD_REQ | PWD | `sliver_rpc_handle_cd` | **20** | — |
| `（无标签）` | RM_REQ | RM | `sliver_rpc_handle_rm` | **15** | — |
| `（无标签）` | MKDIR_REQ | MKDIR | `sliver_rpc_handle_mkdir` | **15** | — |
| `（无标签）` | PS_REQ | PS | `sliver_rpc_handle_ps` | **32** | — |
| `（无标签）` | TERMINATE_REQ | TERMINATE | `sliver_rpc_handle_terminate` | **16** | — |
| `（无标签）` | ENV_REQ | ENV | `sliver_rpc_handle_env` | **27** | — |
| `（无标签）` | DOWNLOAD_REQ | DOWNLOAD | `sliver_rpc_handle_download` | **64** | — |
| `（无标签）` | UPLOAD_REQ | UPLOAD | `sliver_rpc_handle_upload` | **140** | — |
| `（无标签）` | EXECUTE_REQ | EXECUTE_REQ | `sliver_rpc_handle_execute_async_entry` | **10** | — |
| `（无标签）` | SHELL_REQ | SHELL | `sliver_rpc_handle_shell` | — | — |
| `（无标签）` | TUNNEL_DATA | 0 | `sliver_rpc_handle_tunnel_data` | — | — |
| `（无标签）` | TUNNEL_CLOSE | 0 | `sliver_rpc_handle_tunnel_close` | — | — |
| `（无标签）` | SHELL_RESIZE_REQ | 0 | `sliver_rpc_handle_shell_resize` | — | — |
| `（无标签）` | PORTFWD_REQ | PORTFWD | `sliver_rpc_handle_portfwd` | — | — |
| `（无标签）` | SCREENSHOT_REQ | SCREENSHOT | `handle_screenshot` | **18** | — |
| `（无标签）` | SPAWN_DLL_REQ | SPAWN_DLL | `handle_spawn_dll` | **17** | — |
| `（无标签）` | GETPRIVS_REQ | GETPRIVS_REQ | `handle_getprivs` | — | — |
| `（无标签）` | IFCONFIG_REQ | IFCONFIG | `handle_ifconfig` | **21** | — |
| `（无标签）` | NETSTAT_REQ | NETSTAT | `handle_netstat` | **11** | — |
| `（无标签）` | MOUNT_REQ | MOUNT | `handle_mount` | **16** | — |
| `（无标签）` | EXECUTE_CHILDREN_REQ | EXECUTE_CHILDREN_REQ | `handle_execute_children` | **90** | — |
| `（无标签）` | GREP_REQ | GREP_REQ | `handle_grep_v2` | **37** | — |
| `（无标签）` | MAKE_TOKEN_REQ | MAKE_TOKEN | `handle_make_token` | — | — |
| `（无标签）` | RUNAS_REQ | RUNAS | `handle_runas` | **31** | — |
| `（无标签）` | TASK_REQ | TASK_REQ | `handle_task` | **92** | 1,2,3,4 |
| `（无标签）` | INVOKE_EXECUTE_ASSEMBLY_REQ | EXECUTE_ASSEMBLY | `handle_execute_assembly` | **69** | 1 |
| `（无标签）` | SIDELOAD_REQ | SIDELOAD | `handle_sideload` | **89** | 1,4 |
| `（无标签）` | INVOKE_MIGRATE_REQ | INVOKE_MIGRATE_REQ | `handle_migrate` | **65** | 1,2 |
| `（无标签）` | REGISTER_EXTENSION_REQ | REGISTER_EXTENSION_REQ | `handle_register_extension` | — | — |
| `（无标签）` | LIST_EXTENSIONS_REQ | LIST_EXTENSIONS_REQ | `handle_list_extensions` | — | — |
| `（无标签）` | CALL_EXTENSION_REQ | CALL_EXTENSION_REQ | `handle_call_extension` | — | — |
| `（无标签）` | SSH_COMMAND_REQ | SSH_COMMAND_REQ | `handle_ssh_command` | **311** | 3,6 |
| `（无标签）` | INVOKE_GETSYSTEM_REQ | GETSYSTEM | `handle_getsystem` | — | — |
| `（无标签）` | REGISTRY_READ_HIVE_REQ | REGISTRY_READ_HIVE_REQ | `handle_reg_read_hive` | **29** | — |
| `（无标签）` | SERVICES_REQ | SERVICES_REQ | `handle_services` | — | — |
| `（无标签）` | SERVICE_DETAIL_REQ | SERVICE_DETAIL_REQ | `handle_service_detail` | — | — |
| `（无标签）` | STOP_SERVICE_REQ | STOP_SERVICE | `handle_service_stop` | — | — |
| `（无标签）` | REMOVE_SERVICE_REQ | REMOVE_SERVICE | `handle_service_remove` | — | — |
| `（无标签）` | PROCESS_DUMP_REQ | PROCESS_DUMP | `handle_procdump` | — | — |
| `（无标签）` | RECONFIGURE_REQ | RECONFIGURE | `handle_reconfigure` | — | — |
| `（无标签）` | START_SERVICE_BY_NAME_REQ | START_SERVICE_BY_NAME_REQ | `handle_service_start` | — | — |
| `（无标签）` | REV_TO_SELF_REQ | REV_TO_SELF | `handle_rev2self` | — | — |
| `（无标签）` | IMPERSONATE_REQ | IMPERSONATE | `handle_impersonate` | — | — |
| `（无标签）` | START_SERVICE_REQ | START_SERVICE | `handle_start_service` | **113** | 6,7 |
| `（无标签）` | REGISTRY_READ_REQ | REGISTRY_READ_REQ | `handle_reg_read` | — | — |
| `（无标签）` | REGISTRY_WRITE_REQ | REGISTRY_WRITE_REQ | `handle_reg_write` | — | — |
| `（无标签）` | REGISTRY_CREATE_KEY_REQ | REGISTRY_CREATE_KEY_REQ | `handle_reg_create` | — | — |
| `（无标签）` | REGISTRY_SUBKEYS_LIST_REQ | REGISTRY_SUBKEYS_LIST_REQ | `handle_reg_subkeys` | — | — |
| `（无标签）` | REGISTRY_LIST_VALUES_REQ | REGISTRY_LIST_VALUES_REQ | `handle_reg_values` | — | — |
| `（无标签）` | REGISTRY_DELETE_KEY_REQ | REGISTRY_DELETE_KEY_REQ | `handle_reg_delete` | — | — |
| `（无标签）` | CP_REQ | CP | `handle_cp_async` | **5** | — |
| `（无标签）` | MV_REQ | MV | `handle_mv_async` | **5** | — |
| `（无标签）` | CHMOD_REQ | CHMOD | `handle_chmod_async` | **5** | — |
| `（无标签）` | CHTIMES_REQ | CHTIMES | `handle_chtimes_async` | **7** | — |
| `（无标签）` | CURRENT_TOKEN_OWNER_REQ | CURRENT_TOKEN_OWNER | `sliver_rpc_handle_token_owner` | **29** | — |

## 2. 最大的 handler（拆分目标）

| handler | 起始行 | 行数 |
|---|---|---|
| `handle_ssh_command` | 1469 | 311 |
| `sliver_rpc_handle_upload` | 340 | 140 |
| `handle_start_service` | 1010 | 113 |
| `handle_ping_impl` | 1780 | 111 |
| `handle_task` | 1154 | 92 |
| `handle_execute_children` | 837 | 90 |
| `handle_sideload` | 1315 | 89 |
| `handle_chtimes_entry` | 670 | 72 |
| `handle_execute_assembly` | 1246 | 69 |
| `handle_migrate` | 1404 | 65 |
| `sliver_rpc_handle_download` | 276 | 64 |
| `sliver_rpc_handle_ls` | 79 | 62 |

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

## 4. 命令域 → 用到的 RPC → C 路由

| 域 | 该域的命令 | 域内用到的 sliverpb 请求 | 已路由 | 未实现 |
|---|---|---|---|---|
| ai | — | — | — | — |
| aka | `aka`, `create`, `delete` | — | — | — |
| alias | — | `EXECUTE_ASSEMBLY_REQ`, `INVOKE_SPAWN_DLL_REQ`, `SIDELOAD_REQ` | 1 | `EXECUTE_ASSEMBLY_REQ`≈`INVOKE_EXECUTE_ASSEMBLY_REQ`（命名不同）；`INVOKE_SPAWN_DLL_REQ`≈`SPAWN_DLL_REQ`（命名不同） |
| armory | — | — | — | — |
| backdoor | — | — | — | — |
| beacons | — | — | — | — |
| builders | — | — | — | — |
| c2profiles | — | — | — | — |
| certificates | `authorities` | — | — | — |
| clean | `clean` | `KILL_REQ` | 0 | `KILL_REQ`≈`KILL_SESSION_REQ`（命名不同） |
| command | — | — | — | — |
| completers | — | — | — | — |
| cppgen | — | — | — | — |
| crack | `crack-test`, `job`, `jobs`, `pause`, `resume`, `test`, `top` | — | — | — |
| creds | — | — | — | — |
| cursed | — | `EXECUTE_REQ`, `LS_REQ`, `PS_REQ`, `TERMINATE_REQ` | 4 | 0 |
| dllhijack | — | — | — | — |
| docs | — | — | — | — |
| edit | — | `DOWNLOAD_REQ`, `UPLOAD_REQ` | 2 | 0 |
| environment | — | `ENV_REQ`, `SET_ENV_REQ`, `UNSET_ENV_REQ` | 3 | 0 |
| exec | — | `EXECUTE_ASSEMBLY_REQ`, `EXECUTE_CHILDREN_REQ`, `EXECUTE_REQ`, `EXECUTE_WINDOWS_REQ`, `INVOKE_SPAWN_DLL_REQ`, `REMOVE_SERVICE_REQ`, `SERVICE_INFO_REQ`, `SHELL_REQ`, `SHELL_RESIZE_REQ`, `SIDELOAD_REQ`, `SSH_COMMAND_REQ`, `START_SERVICE_REQ`, `TASK_REQ`, `TUNNEL_REQ`, `UPLOAD_REQ` | 11 | `EXECUTE_ASSEMBLY_REQ`≈`INVOKE_EXECUTE_ASSEMBLY_REQ`（命名不同）；`INVOKE_SPAWN_DLL_REQ`≈`SPAWN_DLL_REQ`（命名不同）；`TUNNEL_REQ`≈`TUNNEL_DATA`（命名不同）；**`SERVICE_INFO_REQ`** 未实现 |
| exit | `exit` | — | — | — |
| extensions | `test` | `CALL_EXTENSION_REQ`, `LIST_EXTENSIONS_REQ`, `REGISTER_EXTENSION_REQ` | 3 | 0 |
| filesystem | — | `CD_REQ`, `CHMOD_REQ`, `CHOWN_REQ`, `CHTIMES_REQ`, `CP_REQ`, `DOWNLOAD_REQ`, `GREP_REQ`, `LS_REQ`, `MEMFILES_ADD_REQ`, `MEMFILES_LIST_REQ`, `MEMFILES_RM_REQ`, `MKDIR_REQ`, `MOUNT_REQ`, `MV_REQ`, `PWD_REQ`, `RM_REQ`, `UPLOAD_REQ` | 17 | 0 |
| flags | — | — | — | — |
| generate | `sliver`, `test` | — | — | — |
| hashcatdisplay | — | — | — | — |
| help | — | — | — | — |
| hexedit | — | `DOWNLOAD_REQ`, `UPLOAD_REQ` | 2 | 0 |
| hosts | — | — | — | — |
| info | — | `CURRENT_TOKEN_OWNER_REQ`, `PING_REQ` | 1 | `PING_REQ`≈`PING`（命名不同） |
| jobs | — | — | — | — |
| kill | — | `KILL_REQ` | 0 | `KILL_REQ`≈`KILL_SESSION_REQ`（命名不同） |
| licenses | — | — | — | — |
| loot | — | `DOWNLOAD_REQ` | 1 | 0 |
| mcp | `console` | — | — | — |
| monitor | `start`, `stop` | — | — | — |
| network | — | `IFCONFIG_REQ`, `NETSTAT_REQ` | 2 | 0 |
| operators | — | — | — | — |
| opfor | `check`, `help`, `implant`, `list`, `load`, `opfor`, `run`, `scriptalias`, `unload` | `BOF_OUTPUT_REQ`, `CALL_EXTENSION_REQ` | 1 | **`BOF_OUTPUT_REQ`** 未实现 |
| pivots | — | `PIVOT_LISTENERS_REQ`, `PIVOT_START_LISTENER_REQ`, `PIVOT_STOP_LISTENER_REQ` | 0 | **`PIVOT_LISTENERS_REQ`** 未实现, **`PIVOT_START_LISTENER_REQ`** 未实现, **`PIVOT_STOP_LISTENER_REQ`** 未实现 |
| portfwd | — | — | — | — |
| privilege | — | `GET_PRIVS_REQ`, `IMPERSONATE_REQ`, `MAKE_TOKEN_REQ`, `REV_TO_SELF_REQ`, `RUN_AS_REQ` | 3 | `GET_PRIVS_REQ`≈`GETPRIVS_REQ`（命名不同）；`RUN_AS_REQ`≈`RUNAS_REQ`（命名不同） |
| processes | — | `PROCESS_DUMP_REQ`, `PS_REQ`, `SERVICES_REQ`, `SERVICE_DETAIL_REQ`, `SERVICE_INFO_REQ`, `START_SERVICE_BY_NAME_REQ`, `STOP_SERVICE_REQ`, `TERMINATE_REQ` | 7 | **`SERVICE_INFO_REQ`** 未实现 |
| reaction | — | — | — | — |
| reconfig | — | `RECONFIGURE_REQ` | 1 | 0 |
| registry | — | `REGISTRY_CREATE_KEY_REQ`, `REGISTRY_DELETE_KEY_REQ`, `REGISTRY_LIST_VALUES_REQ`, `REGISTRY_READ_HIVE_REQ`, `REGISTRY_READ_REQ`, `REGISTRY_SUB_KEY_LIST_REQ`, `REGISTRY_WRITE_REQ` | 6 | **`REGISTRY_SUB_KEY_LIST_REQ`** 未实现 |
| rportfwd | — | `RPORT_FWD_LISTENERS_REQ`, `RPORT_FWD_START_LISTENER_REQ`, `RPORT_FWD_STOP_LISTENER_REQ` | 0 | **`RPORT_FWD_LISTENERS_REQ`** 未实现, **`RPORT_FWD_START_LISTENER_REQ`** 未实现, **`RPORT_FWD_STOP_LISTENER_REQ`** 未实现 |
| screenshot | — | `SCREENSHOT_REQ` | 1 | 0 |
| serverctx | `server`, `switch` | — | — | — |
| sessions | — | `CLOSE_SESSION_REQ`, `OPEN_SESSION_REQ` | 0 | **`CLOSE_SESSION_REQ`** 未实现, **`OPEN_SESSION_REQ`** 未实现 |
| settings | `always-overflow`, `autoadult`, `beacon-autoresults`, `console-logs`, `small-terminal`, `user-connect` | — | — | — |
| shell | `attach` | `SHELL_REQ`, `SHELL_RESIZE_REQ`, `TERMINATE_REQ`, `TUNNEL_REQ` | 3 | `TUNNEL_REQ`≈`TUNNEL_DATA`（命名不同） |
| shellcode-encoders | `encode` | — | — | — |
| shikata-ga-nai | — | — | — | — |
| socks | — | `SOCKS_REQ` | 0 | **`SOCKS_REQ`** 未实现 |
| targettable | — | — | — | — |
| taskmany | — | — | — | — |
| tasks | — | `CALL_EXTENSION_REQ`, `CHMOD_REQ`, `CHOWN_REQ`, `CHTIMES_REQ`, `CURRENT_TOKEN_OWNER_REQ`, `DOWNLOAD_REQ`, `ENVELOPE_REQ`, `ENV_INFO_REQ`, `EXECUTE_ASSEMBLY_REQ`, `EXECUTE_CHILDREN_REQ`, `EXECUTE_REQ`, `GET_PRIVS_REQ`, `GET_SYSTEM_REQ`, `IFCONFIG_REQ`, `IMPERSONATE_REQ`, `LS_REQ`, `MAKE_TOKEN_REQ`, `MEMFILES_ADD_REQ`, `MEMFILES_RM_REQ`, `MKDIR_REQ`, `MV_REQ`, `NETSTAT_REQ`, `PROCESS_DUMP_REQ`, `PS_REQ`, `PWD_REQ`, `REGISTRY_CREATE_KEY_REQ`, `REGISTRY_DELETE_KEY_REQ`, `REGISTRY_LIST_VALUES_REQ`, `REGISTRY_READ_REQ`, `REGISTRY_SUB_KEY_LIST_REQ`, `REGISTRY_VALUES_LIST_REQ`, `REGISTRY_WRITE_REQ`, `RM_REQ`, `RUN_AS_REQ`, `SCREENSHOT_REQ`, `SET_ENV_REQ`, `SIDELOAD_REQ`, `SPAWN_DLL_REQ`, `SSH_COMMAND_REQ`, `TASK_REQ`, `TERMINATE_REQ`, `UNSET_ENV_REQ`, `UPLOAD_REQ` | 35 | `EXECUTE_ASSEMBLY_REQ`≈`INVOKE_EXECUTE_ASSEMBLY_REQ`（命名不同）；`GET_PRIVS_REQ`≈`GETPRIVS_REQ`（命名不同）；`GET_SYSTEM_REQ`≈`INVOKE_GETSYSTEM_REQ`（命名不同）；`RUN_AS_REQ`≈`RUNAS_REQ`（命名不同）；**`ENVELOPE_REQ`** 未实现, **`ENV_INFO_REQ`** 未实现, **`REGISTRY_SUB_KEY_LIST_REQ`** 未实现, **`REGISTRY_VALUES_LIST_REQ`** 未实现 |
| top | — | — | — | — |
| update | — | — | — | — |
| use | — | — | — | — |
| wasm | — | `EXEC_WASM_EXTENSION_REQ`, `LIST_WASM_EXTENSIONS_REQ`, `REGISTER_WASM_EXTENSION_REQ`, `TUNNEL_REQ` | 0 | `TUNNEL_REQ`≈`TUNNEL_DATA`（命名不同）；**`EXEC_WASM_EXTENSION_REQ`** 未实现, **`LIST_WASM_EXTENSIONS_REQ`** 未实现, **`REGISTER_WASM_EXTENSION_REQ`** 未实现 |
| websites | `show` | — | — | — |
| wireguard | — | `WGTCP_FORWARDERS_REQ`, `WG_PORT_FORWARD_START_REQ`, `WG_PORT_FORWARD_STOP_REQ`, `WG_SOCKS_SERVERS_REQ`, `WG_SOCKS_START_REQ`, `WG_SOCKS_STOP_REQ` | 0 | **`WGTCP_FORWARDERS_REQ`** 未实现, **`WG_PORT_FORWARD_START_REQ`** 未实现, **`WG_PORT_FORWARD_STOP_REQ`** 未实现, **`WG_SOCKS_SERVERS_REQ`** 未实现, **`WG_SOCKS_START_REQ`** 未实现, **`WG_SOCKS_STOP_REQ`** 未实现 |

> 粒度说明：命令在 `commands.go` 里**声明**、在别的文件里**实现**，且多个命令共用 helper。
> 用正则做（命令 -> RPC）会得到看起来确定、实际错误的边，所以这里只按**域**归属。
> W2 在逐条实现并验收时再细化到命令级。
## 5. 候选缺口（自动判定，必须人工确认）

- `exec` 域需要 `SLIVER_MSG_SERVICE_INFO_REQ`，C 侧没有对应 handler
- `opfor` 域需要 `SLIVER_MSG_BOF_OUTPUT_REQ`，C 侧没有对应 handler
- `pivots` 域需要 `SLIVER_MSG_PIVOT_LISTENERS_REQ`，C 侧没有对应 handler
- `pivots` 域需要 `SLIVER_MSG_PIVOT_START_LISTENER_REQ`，C 侧没有对应 handler
- `pivots` 域需要 `SLIVER_MSG_PIVOT_STOP_LISTENER_REQ`，C 侧没有对应 handler
- `processes` 域需要 `SLIVER_MSG_SERVICE_INFO_REQ`，C 侧没有对应 handler
- `registry` 域需要 `SLIVER_MSG_REGISTRY_SUB_KEY_LIST_REQ`，C 侧没有对应 handler
- `rportfwd` 域需要 `SLIVER_MSG_RPORT_FWD_LISTENERS_REQ`，C 侧没有对应 handler
- `rportfwd` 域需要 `SLIVER_MSG_RPORT_FWD_START_LISTENER_REQ`，C 侧没有对应 handler
- `rportfwd` 域需要 `SLIVER_MSG_RPORT_FWD_STOP_LISTENER_REQ`，C 侧没有对应 handler
- `sessions` 域需要 `SLIVER_MSG_CLOSE_SESSION_REQ`，C 侧没有对应 handler
- `sessions` 域需要 `SLIVER_MSG_OPEN_SESSION_REQ`，C 侧没有对应 handler
- `socks` 域需要 `SLIVER_MSG_SOCKS_REQ`，C 侧没有对应 handler
- `tasks` 域需要 `SLIVER_MSG_ENVELOPE_REQ`，C 侧没有对应 handler
- `tasks` 域需要 `SLIVER_MSG_ENV_INFO_REQ`，C 侧没有对应 handler
- `tasks` 域需要 `SLIVER_MSG_REGISTRY_SUB_KEY_LIST_REQ`，C 侧没有对应 handler
- `tasks` 域需要 `SLIVER_MSG_REGISTRY_VALUES_LIST_REQ`，C 侧没有对应 handler
- `wasm` 域需要 `SLIVER_MSG_EXEC_WASM_EXTENSION_REQ`，C 侧没有对应 handler
- `wasm` 域需要 `SLIVER_MSG_LIST_WASM_EXTENSIONS_REQ`，C 侧没有对应 handler
- `wasm` 域需要 `SLIVER_MSG_REGISTER_WASM_EXTENSION_REQ`，C 侧没有对应 handler
- `wireguard` 域需要 `SLIVER_MSG_WGTCP_FORWARDERS_REQ`，C 侧没有对应 handler
- `wireguard` 域需要 `SLIVER_MSG_WG_PORT_FORWARD_START_REQ`，C 侧没有对应 handler
- `wireguard` 域需要 `SLIVER_MSG_WG_PORT_FORWARD_STOP_REQ`，C 侧没有对应 handler
- `wireguard` 域需要 `SLIVER_MSG_WG_SOCKS_SERVERS_REQ`，C 侧没有对应 handler
- `wireguard` 域需要 `SLIVER_MSG_WG_SOCKS_START_REQ`，C 侧没有对应 handler
- `wireguard` 域需要 `SLIVER_MSG_WG_SOCKS_STOP_REQ`，C 侧没有对应 handler

> 这里给的是**候选**，不是判定。以下两类会出现在本表里但并非缺口：
> ① 服务端 ↔ 客户端的类型（如 `BOFOutputReq`、`Pivot*`）根本不经过植入体；
> ② 命名差异（`GetPrivsReq` vs `GETPRIVS_REQ`）已用归一化吸收，但仍有残余。
> W2 逐条实现时必须先确认（是否是植入体命令），再决定（实现 / 标注不适用）。
## 6. 未解析项

- `sliver_rpc_execute_async`（37 行，第 480 行起）没有被 `g_handlers[]` 路由：确认它是否由别的 handler 间接调用
- `handle_cp_entry`（26 行，第 556 行起）没有被 `g_handlers[]` 路由：确认它是否由别的 handler 间接调用
- `handle_mv_entry`（25 行，第 582 行起）没有被 `g_handlers[]` 路由：确认它是否由别的 handler 间接调用
- `handle_chmod_entry`（20 行，第 607 行起）没有被 `g_handlers[]` 路由：确认它是否由别的 handler 间接调用
- `handle_chtimes_entry`（72 行，第 670 行起）没有被 `g_handlers[]` 路由：确认它是否由别的 handler 间接调用
- `start_file_job`（28 行，第 742 行起）没有被 `g_handlers[]` 路由：确认它是否由别的 handler 间接调用
- 路由指向 `handle_execute_windows_async_entry`，但文件里没有匹配签名的定义
- 路由指向 `handle_chown`，但文件里没有匹配签名的定义
- 路由指向 `handle_kill_session`，但文件里没有匹配签名的定义
- 路由指向 `handle_memfiles_unsupported`，但文件里没有匹配签名的定义
- 路由指向 `handle_setenv`，但文件里没有匹配签名的定义
- 路由指向 `handle_unsetenv`，但文件里没有匹配签名的定义
- 路由指向 `sliver_rpc_handle_shell`，但文件里没有匹配签名的定义
- 路由指向 `sliver_rpc_handle_tunnel_data`，但文件里没有匹配签名的定义
- 路由指向 `sliver_rpc_handle_tunnel_close`，但文件里没有匹配签名的定义
- 路由指向 `sliver_rpc_handle_shell_resize`，但文件里没有匹配签名的定义
- 路由指向 `sliver_rpc_handle_portfwd`，但文件里没有匹配签名的定义
- 路由指向 `handle_getprivs`，但文件里没有匹配签名的定义
- 路由指向 `handle_make_token`，但文件里没有匹配签名的定义
- 路由指向 `handle_register_extension`，但文件里没有匹配签名的定义
- 路由指向 `handle_list_extensions`，但文件里没有匹配签名的定义
- 路由指向 `handle_call_extension`，但文件里没有匹配签名的定义
- 路由指向 `handle_getsystem`，但文件里没有匹配签名的定义
- 路由指向 `handle_services`，但文件里没有匹配签名的定义
- 路由指向 `handle_service_detail`，但文件里没有匹配签名的定义
- 路由指向 `handle_service_stop`，但文件里没有匹配签名的定义
- 路由指向 `handle_service_remove`，但文件里没有匹配签名的定义
- 路由指向 `handle_procdump`，但文件里没有匹配签名的定义
- 路由指向 `handle_reconfigure`，但文件里没有匹配签名的定义
- 路由指向 `handle_service_start`，但文件里没有匹配签名的定义
- 路由指向 `handle_rev2self`，但文件里没有匹配签名的定义
- 路由指向 `handle_impersonate`，但文件里没有匹配签名的定义
- 路由指向 `handle_reg_read`，但文件里没有匹配签名的定义
- 路由指向 `handle_reg_write`，但文件里没有匹配签名的定义
- 路由指向 `handle_reg_create`，但文件里没有匹配签名的定义
- 路由指向 `handle_reg_subkeys`，但文件里没有匹配签名的定义
- 路由指向 `handle_reg_values`，但文件里没有匹配签名的定义
- 路由指向 `handle_reg_delete`，但文件里没有匹配签名的定义
- SLIVER_MSG_EXECUTE_WINDOWS_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_CHOWN_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_KILL_SESSION_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_MEMFILES_LIST_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_MEMFILES_ADD_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_MEMFILES_RM_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_SET_ENV_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_UNSET_ENV_REQ 没有命令名标签（`g_commands` 表缺项）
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
- SLIVER_MSG_SCREENSHOT_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_SPAWN_DLL_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_GETPRIVS_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_IFCONFIG_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_NETSTAT_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_MOUNT_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_EXECUTE_CHILDREN_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_GREP_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_MAKE_TOKEN_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_RUNAS_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_TASK_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_INVOKE_EXECUTE_ASSEMBLY_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_SIDELOAD_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_INVOKE_MIGRATE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_REGISTER_EXTENSION_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_LIST_EXTENSIONS_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_CALL_EXTENSION_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_SSH_COMMAND_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_INVOKE_GETSYSTEM_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_REGISTRY_READ_HIVE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_SERVICES_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_SERVICE_DETAIL_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_STOP_SERVICE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_REMOVE_SERVICE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_PROCESS_DUMP_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_RECONFIGURE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_START_SERVICE_BY_NAME_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_REV_TO_SELF_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_IMPERSONATE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_START_SERVICE_REQ 没有命令名标签（`g_commands` 表缺项）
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
- SLIVER_MSG_REGISTRY_READ_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_REGISTRY_WRITE_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_REGISTRY_CREATE_KEY_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_REGISTRY_SUBKEYS_LIST_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_REGISTRY_LIST_VALUES_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_REGISTRY_DELETE_KEY_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_CP_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_MV_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_CHMOD_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_CHTIMES_REQ 没有命令名标签（`g_commands` 表缺项）
- SLIVER_MSG_CURRENT_TOKEN_OWNER_REQ 没有命令名标签（`g_commands` 表缺项）

## 7. W2 要填的列

本文件只记录**事实**。W2 时对每条命令补：
`参数覆盖状态（完整/部分/未实现）` + `缺口`，并在 `66-command-verification.md` 里
给出**测试命令与预期输出**，供逐条验收。
