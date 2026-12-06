# 67 · 参数矩阵：proto 字段 vs implant 实际读取（v0.28 W2）

> 由 `implant-cpp/tests/scripts/param_matrix.py` 生成，不要手工编辑。

> `9=Request` 是共享信封字段（pid/trace 元数据），植入体执行命令不需要它，故不计入缺口。

> 命令行的 flag **不是**契约：`ls --recursive` 之类由客户端处理，不落到 wire 上。
> 这里比对的是 RPC 的字段。

## 0. 概览

| 项 | 数值 |
|---|---|
| 路由到的请求类型 | 57 |
| 字段全部读取 | 57 |
| **存在未读字段** | **0** |

## 1. 未读字段（W2 的缺口清单）

- 无：每个路由到的请求，其 proto 字段都被 handler 读取

## 1b. 由 worker / 其他编译单元解析（非缺口）

| 请求 | handler | 说明 |
|---|---|---|
| `CHMOD` | `handle_chmod_async` | 把 req 交给 worker/其他单元解析，字段在那里读取 |
| `CHTIMES` | `handle_chtimes_async` | 把 req 交给 worker/其他单元解析，字段在那里读取 |
| `CP` | `handle_cp_async` | 把 req 交给 worker/其他单元解析，字段在那里读取 |
| `EXECUTE` | `sliver_rpc_handle_execute_async_entry` | 把 req 交给 worker/其他单元解析，字段在那里读取 |
| `EXECUTE_WINDOWS` | `handle_execute_windows_async_entry` | 把 req 交给 worker/其他单元解析，字段在那里读取 |
| `MV` | `handle_mv_async` | 把 req 交给 worker/其他单元解析，字段在那里读取 |

## 1c. 无需读取（已确认）

| 请求 | 字段 | 理由 |
|---|---|---|
| `SERVICES` | 1=Hostname | Hostname addresses another machine; this implant is single-host |
| `START_SERVICE` | 4=Hostname | Hostname addresses another machine; this implant is single-host |
| `UPLOAD` | 2=Encoder | Encoder is applied by the client; the implant writes the bytes it is given |

## 2. 已对齐

| 请求 | handler | 字段 |
|---|---|---|
| `CALL_EXTENSION` | `handle_call_extension` | 1=Name, 3=Args, 4=Export, 5=BOFData, 9=Request |
| `CD` | `sliver_rpc_handle_cd` | 1=Path, 9=Request |
| `CHMOD` | `handle_chmod_async` | 1=Path, 2=FileMode, 9=Request |
| `CHOWN` | `handle_chown` | 1=Path, 2=Uid, 3=Gid, 9=Request |
| `CHTIMES` | `handle_chtimes_async` | 1=Path, 9=Request |
| `CP` | `handle_cp_async` | 1=Src, 2=Dst, 9=Request |
| `CURRENT_TOKEN_OWNER` | `sliver_rpc_handle_token_owner` | 9=Request |
| `DOWNLOAD` | `sliver_rpc_handle_download` | 1=Path, 9=Request |
| `ENV` | `sliver_rpc_handle_env` | 1=Name, 9=Request |
| `EXECUTE` | `sliver_rpc_handle_execute_async_entry` | 1=Path, 2=Args, 4=Stdout, 5=Stderr, 7=Env, 9=Request |
| `EXECUTE_CHILDREN` | `handle_execute_children` | 9=Request |
| `EXECUTE_WINDOWS` | `handle_execute_windows_async_entry` | 1=Path, 2=Args, 4=Stdout, 5=Stderr, 9=Request |
| `GREP` | `handle_grep_v2` | 1=SearchPattern, 2=Path, 9=Request |
| `IFCONFIG` | `handle_ifconfig` | 9=Request |
| `IMPERSONATE` | `handle_impersonate` | 1=Username, 9=Request |
| `INVOKE_EXECUTE_ASSEMBLY` | `handle_execute_assembly` | 1=Data, 2=Process, 9=Request, 11=ProcessArgs |
| `INVOKE_MIGRATE` | `handle_migrate` | 2=Data, 3=ProcName, 9=Request |
| `LIST_EXTENSIONS` | `handle_list_extensions` | 9=Request |
| `LS` | `sliver_rpc_handle_ls` | 1=Path, 9=Request |
| `MAKE_TOKEN` | `handle_make_token` | 1=Username, 2=Password, 3=Domain, 9=Request |
| `MEMFILES_ADD` | `handle_memfiles_unsupported` | 9=Request |
| `MEMFILES_LIST` | `handle_memfiles_unsupported` | 9=Request |
| `MEMFILES_RM` | `handle_memfiles_unsupported` | 9=Request |
| `MKDIR` | `sliver_rpc_handle_mkdir` | 1=Path, 9=Request |
| `MOUNT` | `handle_mount` | 9=Request |
| `MV` | `handle_mv_async` | 1=Src, 2=Dst, 9=Request |
| `NETSTAT` | `handle_netstat` | 9=Request |
| `PORTFWD` | `sliver_rpc_handle_portfwd` | 3=Host, 9=Request |
| `PROCESS_DUMP` | `handle_procdump` | 9=Request |
| `PS` | `sliver_rpc_handle_ps` | 9=Request |
| `PWD` | `sliver_rpc_handle_pwd` | 9=Request |
| `RECONFIGURE` | `handle_reconfigure` | 4=C2URI, 9=Request |
| `REGISTER_EXTENSION` | `handle_register_extension` | 1=Name, 2=Data, 3=OS, 4=Init, 9=Request |
| `REGISTRY_CREATE_KEY` | `handle_reg_create` | 1=Hive, 2=Path, 3=Key, 4=Hostname, 9=Request |
| `REGISTRY_DELETE_KEY` | `handle_reg_delete` | 1=Hive, 2=Path, 3=Key, 4=Hostname, 9=Request |
| `REGISTRY_LIST_VALUES` | `handle_reg_values` | 1=Hive, 2=Path, 4=Hostname, 9=Request |
| `REGISTRY_READ` | `handle_reg_read` | 1=Hive, 2=Path, 3=Key, 4=Hostname, 9=Request |
| `REGISTRY_READ_HIVE` | `handle_reg_read_hive` | 1=RootHive, 2=RequestedHive, 9=Request |
| `REGISTRY_WRITE` | `handle_reg_write` | 1=Hive, 2=Path, 3=Key, 4=Hostname, 5=StringValue, 6=ByteValue, 9=Request |
| `REMOVE_SERVICE` | `handle_service_remove` | 1=ServiceInfo, 9=Request |
| `REV_TO_SELF` | `handle_rev2self` | 9=Request |
| `RM` | `sliver_rpc_handle_rm` | 1=Path, 9=Request |
| `SCREENSHOT` | `handle_screenshot` | 9=Request |
| `SERVICES` | `handle_services` | 1=Hostname, 9=Request |
| `SERVICE_DETAIL` | `handle_service_detail` | 1=ServiceInfo, 9=Request |
| `SET_ENV` | `handle_setenv` | 1=Variable, 9=Request |
| `SHELL` | `sliver_rpc_handle_shell` | 1=Path, 9=Request |
| `SHELL_RESIZE` | `sliver_rpc_handle_shell_resize` | 9=Request |
| `SIDELOAD` | `handle_sideload` | 1=Data, 2=ProcessName, 3=Args, 4=EntryPoint, 9=Request, 11=ProcessArgs |
| `SPAWN_DLL` | `handle_spawn_dll` | 1=Data, 2=ProcessName, 4=Args, 9=Request, 11=ProcessArgs |
| `START_SERVICE` | `handle_start_service` | 1=ServiceName, 2=ServiceDescription, 3=BinPath, 4=Hostname, 5=Arguments, 9=Request |
| `START_SERVICE_BY_NAME` | `handle_service_start` | 1=ServiceInfo, 9=Request |
| `STOP_SERVICE` | `handle_service_stop` | 1=ServiceInfo, 9=Request |
| `TASK` | `handle_task` | 1=Encoder, 4=Data, 9=Request |
| `TERMINATE` | `sliver_rpc_handle_terminate` | 9=Request |
| `UNSET_ENV` | `handle_unsetenv` | 1=Name, 9=Request |
| `UPLOAD` | `sliver_rpc_handle_upload` | 1=Path, 2=Encoder, 3=Data, 5=FileName, 9=Request |

