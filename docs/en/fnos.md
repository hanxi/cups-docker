# Install on fnOS

Install the FPK manually in the fnOS App Center. The package includes CUPS Web, LibreOffice, Java and the OFD converter, Ghostscript, and printing fonts. The NAS can install these dependencies offline without Docker.

| Device architecture | AIO with bundled CUPS | Web with an existing CUPS server |
| --- | --- | --- |
| 64-bit Intel or AMD | `cups-web-fnos-aio-amd64.fpk` | `cups-web-fnos-web-amd64.fpk` |
| ARM64 | `cups-web-fnos-aio-arm64.fpk` | `cups-web-fnos-web-arm64.fpk` |

## Install and upgrade

1. Download the matching FPK from [GitHub Releases](https://github.com/hanxi/cups-web/releases). Use the release's `cups-web-fnos-checksums.txt` to verify its SHA-256.
2. Open App Center → Manual Install, select a volume, and set the `admin` password and Web port. The AIO default is `1180` and the Web default is `1181`. For Web, also enter the existing CUPS hostname and port or the absolute path to a Unix socket on the NAS. The application user needs permission to access that socket.
3. Open the app from the fnOS desktop. In AIO, the Drivers page can discover printers, select a bundled driver, upload a PPD, and create a queue. Custom PPDs use filters available in the package.
4. To upgrade, install a newer FPK of the same variant and architecture. Settings, the database, uploads, custom fonts, and AIO queues are stored in the application data directory. Before uninstalling or switching variants, stop the app and back up its fnOS `var` directory. AIO and Web keep separate data.

## LAN IPP and AirPrint

1. Enable **LAN IPP and AirPrint** during AIO installation or later in fnOS App Settings.
2. In CUPS Web, open **Drivers → LAN IPP and AirPrint** and enable sharing for each queue you want to publish. New queues start with sharing disabled.
3. A computer on the same subnet can add `ipp://<NAS address>:631/printers/<queue name>`. On an iPhone or iPad, select the advertised queue in the system print dialog. For the Web variant, the external CUPS server manages sharing.

Direct IPP uses TCP 631. AirPrint discovery also requires LAN multicast on UDP 5353. If another print service occupies TCP 631, printing from the AIO Web interface remains available. If discovery is unavailable, use the IPP URL directly and check the app status, subnet connectivity, and the router's multicast settings. AIO uses the existing fnOS Avahi service when available.

## Build and verification

The build machine exports the existing Dockerfile runtime stage with Docker Buildx. On the NAS, App Center launches the bundled programs directly in a private mount namespace and runtime directory. Use a Linux builder matching the target architecture, or configure cross-architecture support in Buildx. The build also needs Python 3, ImageMagick, and curl. For example, build AIO for amd64 as follows.

```bash
docker buildx build --platform linux/amd64 --target runtime \
  --build-arg VERSION=v0.2.34 --output type=tar,dest=/path/to/work/runtime.tar .
python3 integrations/fnos/build.py --variant aio --arch amd64 --version 0.2.34 \
  --runtime /path/to/work/runtime.tar --output bin/fnos
python3 integrations/fnos/smoke.py bin/fnos/cups-web-fnos-aio-amd64.fpk \
  --variant aio --arch amd64 --version 0.2.34
```

For Web, use `--target web-runtime` and `--variant web`. For ARM64, use `linux/arm64` and `--arch arm64`. The build preserves the Debian package inventory and downloads and verifies a pinned `fnpack` by default. Allow space for both the compressed runtime retained in the FPK and its extracted files.

Before release, verify offline installation, service control, upgrades, printing, and scanning on both architectures with fnOS 1.2.1200 or later. Test direct IPP from a computer and AirPrint and A4 selection from an iPhone.
