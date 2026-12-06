# 69 · 命令平台覆盖审计（v0.29 W0）

> 由 `implant-cpp/tests/scripts/platform_coverage.py` 生成，不要手工编辑。

> 判定基于代码事实：handler 是否明确拒绝、它调用的平台 API 在两侧是真实实现还是桩、harness 是否有对应断言。

## 0. 概览

| 项 | 数值 |
|---|---|
| 路由总数 | 63 |
| 双平台实现 | 41 |
| 明确拒绝 | 11 |
| **需补** | **1** |
| 待复核 | 0 |
| **缺 harness 断言** | **48** |

## 1. 需补清单（W4 的输入）

| 请求 | handler | 结论 | win | posix | 平台 API | 断言 |
|---|---|---|---|---|---|---|
| `SCREENSHOT` | `handle_screenshot` | **需补（桩实现）** | impl | stub | sliver_screenshot_capture | **否** |

## 2. 缺少 harness 断言（W5 的输入）

| 请求 | handler | 结论 |
|---|---|---|
| `EXECUTE_WINDOWS` | `handle_execute_windows_async_entry` | 双平台实现 |
| `KILL_SESSION` | `handle_kill_session` | 双平台实现 |
| `MEMFILES_LIST` | `handle_memfiles_unsupported` | refuse（明确拒绝） |
| `MEMFILES_ADD` | `handle_memfiles_unsupported` | refuse（明确拒绝） |
| `MEMFILES_RM` | `handle_memfiles_unsupported` | refuse（明确拒绝） |
| `LS` | `sliver_rpc_handle_ls` | 双平台实现 |
| `PWD` | `sliver_rpc_handle_pwd` | 双平台实现 |
| `RM` | `sliver_rpc_handle_rm` | 双平台实现 |
| `MKDIR` | `sliver_rpc_handle_mkdir` | 双平台实现 |
| `PS` | `sliver_rpc_handle_ps` | 双平台实现 |
| `TERMINATE` | `sliver_rpc_handle_terminate` | 双平台实现 |
| `DOWNLOAD` | `sliver_rpc_handle_download` | 双平台实现 |
| `UPLOAD` | `sliver_rpc_handle_upload` | 委托（worker/其他单元） |
| `EXECUTE` | `sliver_rpc_handle_execute_async_entry` | 委托（worker/其他单元） |
| `SHELL` | `sliver_rpc_handle_shell` | 双平台实现 |
| `SHELL_RESIZE` | `sliver_rpc_handle_shell_resize` | 共享逻辑（无平台差异） |
| `PORTFWD` | `sliver_rpc_handle_portfwd` | 双平台实现 |
| `SCREENSHOT` | `handle_screenshot` | **需补（桩实现）** |
| `GETPRIVS` | `handle_getprivs` | 双平台实现 |
| `IFCONFIG` | `handle_ifconfig` | 双平台实现 |
| `NETSTAT` | `handle_netstat` | 双平台实现 |
| `MOUNT` | `handle_mount` | 双平台实现 |
| `EXECUTE_CHILDREN` | `handle_execute_children` | 双平台实现 |
| `GREP` | `handle_grep_v2` | 委托（worker/其他单元） |
| `MAKE_TOKEN` | `handle_make_token` | 双平台实现 |
| `INVOKE_EXECUTE_ASSEMBLY` | `handle_execute_assembly` | refuse（明确拒绝） |
| `INVOKE_MIGRATE` | `handle_migrate` | refuse（明确拒绝） |
| `REGISTER_EXTENSION` | `handle_register_extension` | refuse（明确拒绝） |
| `LIST_EXTENSIONS` | `handle_list_extensions` | 共享逻辑（无平台差异） |
| `INVOKE_GETSYSTEM` | `handle_getsystem` | 双平台实现 |
| `REGISTRY_READ_HIVE` | `handle_reg_read_hive` | 双平台实现 |
| `SERVICES` | `handle_services` | 双平台实现 |
| `STOP_SERVICE` | `handle_service_stop` | refuse（明确拒绝） |
| `REMOVE_SERVICE` | `handle_service_remove` | 双平台实现 |
| `PROCESS_DUMP` | `handle_procdump` | 双平台实现 |
| `RECONFIGURE` | `handle_reconfigure` | 委托（worker/其他单元） |
| `REV_TO_SELF` | `handle_rev2self` | 双平台实现 |
| `REGISTRY_READ` | `handle_reg_read` | 双平台实现 |
| `REGISTRY_WRITE` | `handle_reg_write` | 双平台实现 |
| `REGISTRY_CREATE_KEY` | `handle_reg_create` | 双平台实现 |
| `REGISTRY_SUBKEYS_LIST` | `handle_reg_subkeys` | 双平台实现 |
| `REGISTRY_LIST_VALUES` | `handle_reg_values` | 双平台实现 |
| `REGISTRY_DELETE_KEY` | `handle_reg_delete` | 双平台实现 |
| `CP` | `handle_cp_async` | 委托（worker/其他单元） |
| `MV` | `handle_mv_async` | 委托（worker/其他单元） |
| `CHMOD` | `handle_chmod_async` | 委托（worker/其他单元） |
| `CHTIMES` | `handle_chtimes_async` | 委托（worker/其他单元） |
| `CURRENT_TOKEN_OWNER` | `sliver_rpc_handle_token_owner` | 双平台实现 |

## 3. 全量明细

| 请求 | handler | 结论 | win | posix | 平台 API（前 3） | 断言 |
|---|---|---|---|---|---|---|
| `EXECUTE_WINDOWS` | `handle_execute_windows_async_entry` | 双平台实现 | impl | impl | sliver_thread_create, sliver_thread_detach | **否** |
| `CHOWN` | `handle_chown` | refuse（明确拒绝） | impl | impl | sliver_chown | 是 |
| `KILL_SESSION` | `handle_kill_session` | 双平台实现 | impl | impl | sliver_thread_create, sliver_thread_detach | **否** |
| `MEMFILES_LIST` | `handle_memfiles_unsupported` | refuse（明确拒绝） | n/a | n/a | - | **否** |
| `MEMFILES_ADD` | `handle_memfiles_unsupported` | refuse（明确拒绝） | n/a | n/a | - | **否** |
| `MEMFILES_RM` | `handle_memfiles_unsupported` | refuse（明确拒绝） | n/a | n/a | - | **否** |
| `SET_ENV` | `handle_setenv` | 双平台实现 | impl | impl | sliver_env_set | 是 |
| `UNSET_ENV` | `handle_unsetenv` | 双平台实现 | impl | impl | sliver_env_unset | 是 |
| `LS` | `sliver_rpc_handle_ls` | 双平台实现 | impl | impl | sliver_fs_abspath, sliver_fs_exists, sliver_fs_getcwd | **否** |
| `PWD` | `sliver_rpc_handle_pwd` | 双平台实现 | impl | impl | sliver_fs_getcwd | **否** |
| `CD` | `sliver_rpc_handle_cd` | 双平台实现 | impl | impl | sliver_fs_chdir, sliver_fs_getcwd | 是 |
| `RM` | `sliver_rpc_handle_rm` | 双平台实现 | impl | impl | sliver_fs_remove | **否** |
| `MKDIR` | `sliver_rpc_handle_mkdir` | 双平台实现 | impl | impl | sliver_fs_mkdir | **否** |
| `PS` | `sliver_rpc_handle_ps` | 双平台实现 | impl | impl | sliver_proc_free, sliver_proc_list | **否** |
| `TERMINATE` | `sliver_rpc_handle_terminate` | 双平台实现 | impl | impl | sliver_proc_terminate | **否** |
| `ENV` | `sliver_rpc_handle_env` | 双平台实现 | impl | impl | sliver_env_free, sliver_env_list | 是 |
| `DOWNLOAD` | `sliver_rpc_handle_download` | 双平台实现 | impl | impl | sliver_fs_exists, sliver_fs_is_dir | **否** |
| `UPLOAD` | `sliver_rpc_handle_upload` | 委托（worker/其他单元） | n/a | n/a | - | **否** |
| `EXECUTE` | `sliver_rpc_handle_execute_async_entry` | 委托（worker/其他单元） | n/a | n/a | - | **否** |
| `SHELL` | `sliver_rpc_handle_shell` | 双平台实现 | impl | impl | sliver_child_free, sliver_child_last_error, sliver_child_spawn | **否** |
| `SHELL_RESIZE` | `sliver_rpc_handle_shell_resize` | 共享逻辑（无平台差异） | n/a | n/a | - | **否** |
| `PORTFWD` | `sliver_rpc_handle_portfwd` | 双平台实现 | impl | impl | sliver_socket_close, sliver_socket_send, sliver_socket_set_recv_timeout | **否** |
| `SCREENSHOT` | `handle_screenshot` | **需补（桩实现）** | impl | stub | sliver_screenshot_capture | **否** |
| `SPAWN_DLL` | `handle_spawn_dll` | refuse（明确拒绝） | impl | impl | sliver_dll_load, sliver_temp_dir, sliver_temp_write | 是 |
| `GETPRIVS` | `handle_getprivs` | 双平台实现 | impl | impl | sliver_getprivs | **否** |
| `IFCONFIG` | `handle_ifconfig` | 双平台实现 | impl | impl | sliver_net_list | **否** |
| `NETSTAT` | `handle_netstat` | 双平台实现 | impl | impl | sliver_net_sockets | **否** |
| `MOUNT` | `handle_mount` | 双平台实现 | impl | impl | sliver_fs_mounts | **否** |
| `EXECUTE_CHILDREN` | `handle_execute_children` | 双平台实现 | impl | impl | sliver_proc_children | **否** |
| `GREP` | `handle_grep_v2` | 委托（worker/其他单元） | n/a | n/a | - | **否** |
| `MAKE_TOKEN` | `handle_make_token` | 双平台实现 | impl | impl | sliver_make_token, sliver_token_last_error | **否** |
| `RUNAS` | `handle_runas` | 双平台实现 | impl | impl | sliver_run_as | 是 |
| `TASK` | `handle_task` | 双平台实现 | impl | impl | sliver_inject_shellcode | 是 |
| `INVOKE_EXECUTE_ASSEMBLY` | `handle_execute_assembly` | refuse（明确拒绝） | impl | impl | sliver_proc_exec, sliver_shell_host, sliver_temp_write | **否** |
| `SIDELOAD` | `handle_sideload` | refuse（明确拒绝） | impl | impl | sliver_sideload_run, sliver_temp_write | 是 |
| `INVOKE_MIGRATE` | `handle_migrate` | refuse（明确拒绝） | impl | impl | sliver_migrate_inject, sliver_proc_free, sliver_proc_list | **否** |
| `REGISTER_EXTENSION` | `handle_register_extension` | refuse（明确拒绝） | impl | impl | sliver_platform_os_name | **否** |
| `LIST_EXTENSIONS` | `handle_list_extensions` | 共享逻辑（无平台差异） | n/a | n/a | - | **否** |
| `CALL_EXTENSION` | `handle_call_extension` | refuse（明确拒绝） | impl | impl | sliver_ext_files_free, sliver_ext_files_load, sliver_ext_files_persist | 是 |
| `SSH_COMMAND` | `handle_ssh_command` | 双平台实现 | impl | impl | sliver_temp_dir | 是 |
| `INVOKE_GETSYSTEM` | `handle_getsystem` | 双平台实现 | impl | impl | sliver_get_system | **否** |
| `REGISTRY_READ_HIVE` | `handle_reg_read_hive` | 双平台实现 | impl | impl | sliver_reg_read_hive | **否** |
| `SERVICES` | `handle_services` | 双平台实现 | impl | impl | sliver_services_list | **否** |
| `SERVICE_DETAIL` | `handle_service_detail` | 双平台实现 | impl | impl | sliver_service_detail | 是 |
| `STOP_SERVICE` | `handle_service_stop` | refuse（明确拒绝） | impl | impl | sliver_service_stop | **否** |
| `REMOVE_SERVICE` | `handle_service_remove` | 双平台实现 | impl | impl | sliver_service_remove | **否** |
| `PROCESS_DUMP` | `handle_procdump` | 双平台实现 | impl | impl | sliver_process_dump | **否** |
| `RECONFIGURE` | `handle_reconfigure` | 委托（worker/其他单元） | n/a | n/a | - | **否** |
| `START_SERVICE_BY_NAME` | `handle_service_start` | 双平台实现 | impl | impl | sliver_service_start | 是 |
| `REV_TO_SELF` | `handle_rev2self` | 双平台实现 | impl | impl | sliver_revert_to_self | **否** |
| `IMPERSONATE` | `handle_impersonate` | 双平台实现 | impl | impl | sliver_impersonate_cached, sliver_token_last_error | 是 |
| `START_SERVICE` | `handle_start_service` | 双平台实现 | impl | impl | sliver_service_create_start | 是 |
| `REGISTRY_READ` | `handle_reg_read` | 双平台实现 | impl | impl | sliver_reg_read | **否** |
| `REGISTRY_WRITE` | `handle_reg_write` | 双平台实现 | impl | impl | sliver_reg_write | **否** |
| `REGISTRY_CREATE_KEY` | `handle_reg_create` | 双平台实现 | impl | impl | sliver_reg_create | **否** |
| `REGISTRY_SUBKEYS_LIST` | `handle_reg_subkeys` | 双平台实现 | impl | impl | sliver_reg_subkeys | **否** |
| `REGISTRY_LIST_VALUES` | `handle_reg_values` | 双平台实现 | impl | impl | sliver_reg_values | **否** |
| `REGISTRY_DELETE_KEY` | `handle_reg_delete` | 双平台实现 | impl | impl | sliver_reg_delete | **否** |
| `CP` | `handle_cp_async` | 委托（worker/其他单元） | n/a | n/a | - | **否** |
| `MV` | `handle_mv_async` | 委托（worker/其他单元） | n/a | n/a | - | **否** |
| `CHMOD` | `handle_chmod_async` | 委托（worker/其他单元） | n/a | n/a | - | **否** |
| `CHTIMES` | `handle_chtimes_async` | 委托（worker/其他单元） | n/a | n/a | - | **否** |
| `CURRENT_TOKEN_OWNER` | `sliver_rpc_handle_token_owner` | 双平台实现 | impl | impl | sliver_fs_path_looks_mangled, sliver_token_owner, sliver_username | **否** |

## 4. 人工复核发现（自动判定看不到的）
| 命令 | 平台 | 问题 | 依据 |
|---|---|---|---|
| `ps` | Windows | **`owner` 与 `cmdline` 从不填充**，`arch` 对所有进程都写成本进程架构 | `src/platform/win32/proc.c` 全文无 `owner`/`cmdline` 字样；只填 pid/ppid/exe/session_id |
| `ps` | POSIX | 需复核 `owner`/`cmdline`/`arch` 是否都填 | 复核 `/proc/<pid>/{status,cmdline}` 读取 |
| `portfwd` | 两端 | **实现存在但无端到端断言**，无法证明真的转发 | `src/modes/portfwd.c` 有 relay 线程与 8 条上限；harness 无对应标记 |
| `netstat` | 两端 | 只取 TCP，UDP 未取 | Windows `GetExtendedTcpTable`、POSIX `/proc/net/tcp{,6}` |
| `screenshot` | POSIX | 平台层是桩（自动判定已标出） | `platform/posix/screenshot.c` |

## 5. 结论
- **功能缺失只有 1 项**（`screenshot` 的 POSIX 桩，且属合理拒绝）。
- **真正的问题是「返回值是否诚实」**：`ps` 在 Windows 上字段不全，`portfwd` 未被验证过。
- 48 条命令没有 harness 断言——这是 W5 的输入，也是「看起来支持、其实没人验证」的根源。

