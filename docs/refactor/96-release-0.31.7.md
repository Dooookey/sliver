# 96 · 发行说明 v0.31.7（`--lets-encrypt` 与 IP 地址）

> 现场：
> ```
> https --lhost 172.30.231.143 --lport 8443 --lets-encrypt      # jobs 显示已监听
> 植入体：tls: handshake to 172.30.231.143:8443 failed (rc=-0x7780 ())
> 而 https --lport 7443（不带 --lets-encrypt）却能上线
> ```

---

## 1. `-0x7780` 是什么

`MBEDTLS_ERR_SSL_FATAL_ALERT_MESSAGE`（见 `third_party/mbedtls/include/mbedtls/ssl.h`）。

意思是：**服务端发了致命告警并主动断开**。不是我们连不上，也不是超时——是对方拒绝。

## 2. 为什么拒绝

`server/c2/http.go` 里，`--lets-encrypt` 走的是 **ACME 分支**：

```go
if req.ACME {
    req.Domain = filepath.Base(req.Domain)
    acmeManager := certs.GetACMEManager(req.Domain)
    server.HTTPServer.TLSConfig = &tls.Config{
        GetCertificate: acmeManager.GetCertificate,   // 只有 ACME，没有自签兜底
    }
}
```

两个事实叠在一起：

| 事实 | 后果 |
|---|---|
| Let's Encrypt 只为**公共 DNS 名**签发，且需要 80 端口可达 | 私有地址 `172.30.231.143` **永远签不下来** |
| 你这次命令里**没有 `--domain`** | `filepath.Base("")` 得到 `"."`，ACME 去找 `"."` 的证书 |

没有证书 → Go 的 TLS 服务端回 fatal alert → 客户端读到 `-0x7780`。

而 `https --lport 7443`（不带 `--lets-encrypt`）走 `getHTTPSConfig`，用 **sliver 自己生成的自签证书**，
不依赖 ACME，也不需要域名，所以能连上——这就是"7443 可以、8443 不行"的全部原因。

---

## 3. 本版修的两处

### ① 服务端：这种配置不再能悄悄启动

`validateACMEDomain()` 在启动监听器**之前**拒绝：

| 输入 | 结果 |
|---|---|
| 空（没写 `--domain`） | 拒绝，说明 `--lets-encrypt` 需要 `--domain` |
| `172.30.231.143`（IP） | 拒绝，说明 CA 不为 IP 签证书 |
| `localhost` / `*.local` | 拒绝 |
| `implant`（无点） | 拒绝，要求 FQDN |
| `c2.example.com` | 通过 |

错误信息把三条出路都写明：`--domain <公共域名>`、`--cert/--key`、或去掉 `--lets-encrypt`。

### ② 植入体：`-0x7780` 不再是一个空括号

```
tls: handshake failed rc=-0x7780 (A fatal alert was received from the peer):
  the server rejected the handshake. A --lets-encrypt listener only serves a public DNS name
  it can obtain a certificate for, not an IP address; use --mtls, a self-signed https listener,
  or dial the name configured with --domain
```

---

## 4. 你现在怎么用

**要 TLS + IP（内网测试）** → 不要用 `--lets-encrypt`：

```bash
https --lhost 172.30.231.143 --lport 8443
generate-cpp --http https://172.30.231.143:8443 --os windows --arch amd64 --debug
```

自签证书客户端不校验主机名（与 Go 植入体一致），所以能直接用。

**要真证书** → 用你自己的证书：

```bash
https --lhost 0.0.0.0 --lport 8443 --domain c2.example.com --cert /path/fullchain.pem --key /path/privkey.pem
generate-cpp --http https://c2.example.com:8443 ...
```

**要 Let's Encrypt** → 必须有公网域名解析到这台机器，且 **80 端口可达**：

```bash
https --lhost 0.0.0.0 --lport 8443 --domain c2.example.com --lets-encrypt
```

**生产建议**：`--mtls`。这是唯一端到端验证过的传输。

---

## 5. 验证

| 检查 | 结果 |
|---|---|
| `TestValidateACMEDomain` | 6 种应拒绝的输入全部拒绝，2 个合法域名通过 |
| `TestValidateACMEDomainMessageIsActionable` | 消息含 `--domain` / `--cert` / `--lets-encrypt` 三条出路 |
| 全功能 GCC 构建（含 TLS 改动） | 成功，1,660,416 字节 |
| `go build ./server/...` | 通过 |

---

## 6. 遗留

- ACME 的 **80 端口可达性**无法在启动时验证，只能在申请证书时失败——日志会记 `Attempting to fetch let's encrypt certificate for '<domain>'`；
- 客户端目前不会提示"URL 是 https 但该端口只有明文 http 监听器"，这一条仍待做（见上一轮发行说明）。
