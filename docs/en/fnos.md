# Install on fnOS

Install the FPKs you need manually in fnOS App Center. Each package installs, starts, stops, and upgrades independently. Both work offline without Docker.

| Architecture | Web application | CUPS print server |
| --- | --- | --- |
| 64-bit Intel or AMD | `cups-web-fnos-web-amd64.fpk` | `cups-web-fnos-cups-amd64.fpk` |
| ARM64 | `cups-web-fnos-web-arm64.fpk` | `cups-web-fnos-cups-arm64.fpk` |

## Install and upgrade

1. Download the FPKs for your architecture from [GitHub Releases](https://github.com/hanxi/cups-web/releases). Use the accompanying `cups-web-fnos-checksums.txt` to verify their SHA-256 checksums.
2. If you already have CUPS, install the Web FPK and supply the server's TCP address or an absolute Unix socket path on the NAS. The Web app account needs permission to access the socket.
3. To run CUPS on fnOS, install and start the CUPS FPK in **App Center → Manual Install**, then install the Web FPK. CUPS listens on `127.0.0.1:631` by default. Enter `localhost:631` as the CUPS address in the Web wizard. If port 631 is occupied, use the existing CUPS service or choose another port for the new CUPS service and enter the same port in Web.
4. Set the `admin` password and Web port (default `1181`) when installing the Web FPK. Open CUPS Web from the fnOS desktop. The packages store their data separately. Upgrade with a newer FPK of the same type and architecture. Back up the app's `var` directory before uninstalling.

The Web package handles document processing, preview, printing, and scheduled jobs. The CUPS package provides queues, bundled drivers, and USB printing. Local driver management and scanning are currently unavailable from the split Web interface.

## Manage print queues and LAN sharing

Connect to fnOS over SSH as an administrator and enter the packaged CUPS environment. Adjust the volume number in the path to the CUPS package's `tmp` directory.

```bash
sudo -i
read -r pid _ < /vol1/@apptemp/cups-web-cups/service/pid
nsenter --target "$pid" --mount --root --wd -- /bin/bash
export PATH=/usr/sbin:/usr/bin:/sbin:/bin CUPS_SERVER=/run/cups/cups.sock
lpinfo -v
lpinfo -m
lpstat -p
```

Select the device URI and model from the `lpinfo` results. Create the queue with `lpadmin -p <queue> -E -v <deviceURI> -m <model>`. For a printer that supports IPP Everywhere, use `-m everywhere`.

Enable **LAN IPP and AirPrint** in the CUPS package settings. Then run `lpadmin -p <queue> -o printer-is-shared=true` in the CUPS environment for each queue you want to share. New queues are private by default. Other devices can add a shared queue at `ipp://<NAS address>:<IPP port>/printers/<queue>`. AirPrint discovery also uses UDP 5353 multicast on the LAN. CUPS reuses the NAS Avahi service when available. If discovery fails, connect using the IPP address.

## Migrate from the old integrated fnOS package

The old integrated package and the two new packages have separate app IDs. Stop the old app and back up its `var` directory first. The Web FPK retains the existing Web app ID, so current Web users can upgrade in place.

To migrate the integrated installation, initialize both new packages and then stop them. Restore `database`, `uploads`, `scans`, and `home` to the Web package's `var` directory and apply the new Web app account's UID and GID. Restore `cups` and `ppds` to the CUPS package's `var` directory with their original permissions. Omit queued job spool files. Start CUPS first, then Web, and check your queue names and print history. If you use a custom port, check the queues referenced by scheduled jobs and print presets.

## Build and verify

The build machine needs Docker Buildx, Python 3, ImageMagick, and curl. These commands build both amd64 packages using the `cups-runtime` and `web-runtime` Dockerfile stages. For ARM64, change `linux/amd64`, `--arch amd64`, and the filename architecture to `arm64`. The packaging script verifies a pinned version of `fnpack`. Allow enough free disk space to unpack the runtime at install time.

```bash
for variant in cups web; do
  docker buildx build --platform linux/amd64 --target "${variant}-runtime" \
    --build-arg VERSION=v0.2.34 --output "type=tar,dest=/path/to/work/${variant}.tar" .
  python3 integrations/fnos/build.py --variant "$variant" --arch amd64 --version 0.2.34 \
    --runtime "/path/to/work/${variant}.tar" --output bin/fnos
  python3 integrations/fnos/smoke.py "bin/fnos/cups-web-fnos-${variant}-amd64.fpk" \
    --variant "$variant" --arch amd64 --version 0.2.34
done
```

The Web FPK uses pure Go document processing and contains no LibreOffice, Java, OFD JAR, or Ghostscript. Browser WASM handles document preview and print PDFs first; Go on the server handles API requests and scheduled jobs. The CUPS FPK retains Ghostscript for print filters that require it.

`smoke.py` checks the runtime archive and lifecycle scripts and runs the packaged configuration validation hook with default ports, invalid ports, and Web Unix socket settings. The release workflow also runs `--check-upgrade` as root. It verifies that a damaged archive fails without leaving a readiness marker, then retries using the actual packaged archive and checks that test data at the Web database or CUPS queue configuration path survives. To run this check locally, use `sudo` with the same option on Linux matching the package architecture.

Test on both fnOS architectures running version 1.2.1200 or later. Cover offline installation, separate start, stop and upgrade, printing from Web, USB printers, LAN IPP, AirPrint and A4 paper.

The current build uses `fnpack build --nosign`. The packaging tool marks its output as a local debugging package. SHA-256 verifies file integrity. Confirm installation and signature requirements on the target fnOS version before release.
