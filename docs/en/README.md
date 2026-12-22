# Documentation index

[简体中文](../README.md) · English

This directory covers deployment, printing, maintenance, and development.

| Document | Contents |
| --- | --- |
| [Install on fnOS](fnos.md) | Package selection, native installation, LAN IPP, and AirPrint |
| [Architecture](architecture.md) | Technology choices and external dependencies |
| [PDF pipeline](pdf-pipeline.md) | Go PDF repair and scaling, vector and searchable-text preservation, font substitution, and timeouts |
| [Driver management](driver-management.md) | Driver persistence, CUPS runtime cleanup, package uploads, printer discovery, and asynchronous jobs |
| [Container startup](container-startup.md) | Standalone CUPS startup, configuration migration, queue defaults, and driver restore |
| [Docker build](docker-build.md) | CUPS, Web, and Web Lite targets, image dependencies, multi-architecture builds, Compose settings, and CI |
| [Reverse proxy](reverse-proxy.md) | Origins, cookies, proxy configuration, and troubleshooting |
| [OIDC](oidc.md) | OIDC single sign-on: environment variables, local sign-in mode (`OIDC_LOCAL_LOGIN`) and security notes |
| [Passkey](passkey.md) | Passkey sign-in: prerequisites, environment variables, discoverable credentials and lockout protection |
| [Development conventions](conventions.md) | Common development tasks, testing, and repository conventions |
| [Printer options](printer-options.md) | Paper, media, quality, borderless printing, and photo schedules |
| [Print preset API](print-preset-api.md) | Printing by preset name, authentication, overrides, printer selection, and curl examples |
| [Upload preprocessing](upload-preprocess.md) | Opt-in single-script hook: configuration, request parameters, how the script runs, status values, preview consistency, and large-file timeouts |
| [Upload preprocessing example](upload-preprocess-example.py) | Ready-to-use single-file hook example: pikepdf detection, no JPEG re-encoding, same-directory atomic replace, idempotency |
| [Windows printer sharing](windows-shared-printer.md) | Windows SMB sharing, credentials, Docker bridge networking, and verification |
| [Screenshots](screenshots/README.md) | All pages at desktop, tablet, and phone sizes |
| [Changelog](../../CHANGELOG.en.md) | Changes and commits for each stable version |
