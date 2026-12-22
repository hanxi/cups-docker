# 反向代理与 HTTPS

使用独立域名，把根路径（包括 `/api` 和 `/assets`）转发到 Web。前端不支持 `/cups/` 等子路径。同机反代时，可将默认 Compose 的 Web 端口映射改为 `127.0.0.1:1180:8080`。CUPS 使用宿主网络，单独限制 `631` 的访问。

## Nginx

以下示例用于直接接收客户端请求的 HTTPS 虚拟主机。登录限流读取 `X-Forwarded-For` 的第一项，应由可信代理写入客户端地址并限制后端直连。

```nginx
location / {
    proxy_pass http://127.0.0.1:1180;
    proxy_set_header Host $http_host;
    proxy_set_header X-Forwarded-Host $http_host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-For $remote_addr;
    client_max_body_size 200m;
    proxy_read_timeout 300s;
}
```

## Caddy

```caddyfile
print.example.com {
    reverse_proxy 127.0.0.1:1180
}
```

## 常见问题

- **403** 查看日志中的 `cross_origin_blocked`。仅当缺少 `Sec-Fetch-Site` 时，服务端才用 `X-Forwarded-Host` 补充匹配。先核对浏览器地址与代理转发的域名和协议。确需跨源时，在 `TRUSTED_ORIGINS` 中列出完整来源，多个值用逗号分隔。
- **登录后立即掉线** 检查 `X-Forwarded-Proto`。`COOKIE_SECURE=auto` 根据 TLS 或转发协议设置 Cookie 的 `Secure` 属性。`true` 始终设置，`false` 始终关闭。
- **413 或超时** 按上传大小和转换耗时调整请求体限制与读取超时。
