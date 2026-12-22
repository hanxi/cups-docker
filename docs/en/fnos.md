# Install on fnOS

Install the FPKs you need manually in fnOS App Center. Packages come in two forms: an **all-in-one package (AIO)** and **split packages (Web + CUPS)**. All work offline without Docker. The AIO package bundles Web, CUPS, bundled drivers, USB printing, and scanning. Split packages are for reusing an existing CUPS server or starting, stopping, and upgrading Web and CUPS separately. Install one form per device.

| Architecture | All-in-one (AIO) | Web app | CUPS print service |
| --- | --- | --- | --- |
| 64-bit Intel or AMD | `cups-web-fnos-aio-amd64.fpk` | `cups-web-fnos-web-amd64.fpk` | `cups-web-fnos-cups-amd64.fpk` |
| ARM64 | `cups-web-fnos-aio-arm64.fpk` | `cups-web-fnos-web-arm64.fpk` | `cups-web-fnos-cups-arm64.fpk` |

## Install and upgrade

1. Download the FPKs for your architecture from [GitHub Releases](https://github.com/hanxi/cups-web/releases). Use the accompanying `cups-web-fnos-checksums.txt` to verify their SHA-256 checksums.
2. **The AIO package is recommended**: in **App Center → Manual Install**, select `cups-web-fnos-aio-<arch>.fpk`, then set the `admin` password, Web port (default `1180`), and whether to enable **LAN IPP and AirPrint**. After installation, open CUPS Web from the fnOS desktop for document processing, preview, printing, scheduled jobs, print queues, bundled drivers, USB printing, and scanning. AIO uses the PPD drivers bundled in the package and also accepts custom PPD uploads on the Drivers page.
3. To use split packages:
   - If you already have CUPS, install only the Web FPK and supply the server's TCP address or an absolute Unix socket path on the NAS. The Web app account needs permission to access the socket.
   - To run CUPS on fnOS, install and start the CUPS FPK in **App Center → Manual Install**, then install the Web FPK. CUPS listens on `127.0.0.1:631` by default. Enter `localhost:631` as the CUPS address in the Web wizard. If port 631 is occupied, use the existing CUPS service or choose another port for the new CUPS service and enter the same port in Web.
   - Set the `admin` password and Web port (default `1181`) when installing the Web FPK. The two packages store their data separately.
4. Upgrade with a newer FPK of the same type and architecture (AIO to AIO, Web to Web, CUPS to CUPS). Back up the app's `var` directory before uninstalling.

AIO's **LAN IPP and AirPrint** option is off by default; enabling it makes CUPS listen on TCP `631`. If `631` is already used by another service, the app reports a warning and keeps local Web printing available while LAN sharing stays off. The split Web page currently has no local driver management or scanning entry; use the AIO package when you need local driver management or scanning.

## Manage print queues and LAN sharing

Connect to fnOS over SSH as an administrator and enter the packaged CUPS environment. The path below uses the CUPS FPK's `tmp` directory; for the AIO package, replace `cups-web-cups` with `cups-web-aio`. Adjust the volume number in the path.

```bash
sudo -i
read -r pid _ < /vol1/@apptemp/cups-web-cups/service/pid
nsenter --target "$pid" --mount --root --wd -- /bin/bash
export PATH=/usr/sbin:/usr/bin:/sbin:/bin CUPS_SERVER=/run/cups/cups.sock
lpinfo -v
lpinfo -m
lpstat -p
```

Choose the device URI and matching model from `lpinfo` output, then create a queue with `lpadmin -p <queue> -E -v <device-URI> -m <model>`. IPP Everywhere printers can use `-m everywhere`.

Enable **LAN IPP and AirPrint** in the AIO or CUPS FPK app settings, then run `lpadmin -p <queue> -o printer-is-shared=true` inside the package to share a queue. New queues are not shared by default. Other devices can add the queue through `ipp://<NAS-address>:<IPP-port>/printers/<queue>`; the split CUPS package uses the IPP port chosen during installation, and AIO uses `631`. AirPrint also requires LAN UDP 5353 multicast; CUPS reuses fnOS's existing Avahi when available. If discovery fails, connect directly through the IPP address.

## Migrate from the old integrated fnOS package

The old integrated package and the AIO package share the same app ID (`cups-web-aio`) and `var` data layout, so existing users can upgrade in place by installing the new AIO FPK; the database, uploads, scans, and CUPS queue configuration are preserved. Stop the app and back up `var` before upgrading, then verify queue names and history afterwards.

Switching between AIO and split packages changes the app ID. Stop and back up the current app, install the new package(s), then stop them. To migrate to split packages, restore the old package's `database`, `uploads`, `scans`, and `home` into the Web package's `var` using the new Web package account's UID/GID, and restore `cups` and `ppds` into the CUPS package's `var` with their original permissions; do not migrate pending spool files. Start CUPS first, then Web, and verify queue names and history. When using custom ports, check queues referenced by scheduled jobs and print presets. Do not run the AIO and split packages at the same time, since they would compete for ports such as `631`.

## Build and verify

The build host needs Docker Buildx, Python 3, ImageMagick, and curl. The commands below build the three packages for amd64 from the Dockerfile targets `aio-runtime`, `cups-runtime`, and `web-runtime`. For ARM64, change `linux/amd64`, `--arch amd64`, and the architecture in the file names to `arm64`. The build script verifies a pinned `fnpack` binary. Reserve enough space for runtime extraction during installation.

```bash
for variant in aio cups web; do
  docker buildx build --platform linux/amd64 --target "${variant}-runtime" \
    --build-arg VERSION=v0.2.34 --output "type=tar,dest=/path/to/work/${variant}.tar" .
  python3 integrations/fnos/build.py --variant "$variant" --arch amd64 --version 0.2.34 \
    --runtime "/path/to/work/${variant}.tar" --output bin/fnos
  python3 integrations/fnos/smoke.py "bin/fnos/cups-web-fnos-${variant}-amd64.fpk" \
    --variant "$variant" --arch amd64 --version 0.2.34
done
```

The AIO package uses `aio-runtime` and contains the pure-Go Web service, CUPS printing stack, bundled PPD drivers, scanning tools, and SMB backend, without LibreOffice, Java, or the OFD JAR. The Web FPK uses pure Go document processing and contains no CUPS, LibreOffice, Java, OFD JAR, or Ghostscript. The CUPS FPK retains Ghostscript for print filters that require it.

`smoke.py` checks the runtime archive and lifecycle scripts, and runs the packaged configuration validation hook directly, covering the default port, invalid ports, AIO sharing validation, and Web Unix Socket configuration. The release workflow also runs `--check-upgrade` as root: it first verifies that a corrupted archive fails without leaving a ready marker, then retries with the packaged archive and confirms that test data under the Web database or CUPS queue configuration path is preserved. Locally, run the same check with `sudo` on Linux matching the FPK architecture.

Test on both fnOS architectures running version 1.2.1200 or later. Cover offline installation, start/stop and upgrade of the AIO and split packages, printing from Web, USB printers, LAN IPP, AirPrint, A4 paper, and scanning with AIO.

The current build uses `fnpack build --nosign`. The packaging tool marks its output as a local debugging package. SHA-256 verifies file integrity. Confirm installation and signature requirements on the target fnOS version before release.
