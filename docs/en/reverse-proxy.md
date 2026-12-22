# Reverse proxies and HTTPS

Use a dedicated hostname and proxy the root path, including `/api` and `/assets`, to Web. Subpaths such as `/cups/` are unsupported. For a proxy on the same host, bind the Web port in Compose to `127.0.0.1:1180:8080`. CUPS uses host networking, so restrict port `631` separately.

## Nginx

Use this block in an HTTPS virtual host that receives client requests directly. Login rate limiting reads the first `X-Forwarded-For` address. Have the trusted proxy set it and restrict direct backend access.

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

## Troubleshooting

- **403** — Check logs for `cross_origin_blocked`. The server checks `X-Forwarded-Host` as a fallback only if `Sec-Fetch-Site` is absent. Verify the browser URL against the forwarded host and scheme. For intentional cross-origin requests, list full origins in `TRUSTED_ORIGINS`, separated by commas.
- **Login loop** — Check `X-Forwarded-Proto`. `COOKIE_SECURE=auto` sets the `Secure` cookie flag based on TLS or the forwarded scheme. `true` always sets it and `false` always omits it.
- **413 or timeout** — Adjust request size and read timeout for the files and processing time involved.
