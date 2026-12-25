# Printer drivers

In AIO and split deployments, manage drivers in the Web admin interface or the CUPS container. For external CUPS, install drivers on the print server. Try driverless printing first for IPP Everywhere devices.

In AIO and split deployments, administrators can use **Administration → Drivers → Add Windows shared printer** to test SMB access, select a driver and add a queue. See the [Windows printer tutorial](windows-shared-printer.md).

## Install and remove

List available drivers and replace `canon-ufr2` with the matching name. After installation, add a queue in CUPS and print a test page.

```sh
docker compose exec cups driver-list
docker compose exec cups driver-install canon-ufr2
docker compose exec cups driver-list --installed
```

Check that no queue needs the driver before running `docker compose exec cups driver-remove canon-ufr2`.

## Persistence

The default deployment mounts `.drivers` at `/opt/cups-drivers/data`. Keep this directory and `.etc` when recreating containers. On startup, `restore-drivers` restores each driver in order.

1. Install archived `.deb` files from `packages/` with `dpkg -i` according to `packages.txt`.
2. Restore compiled files, firmware, PPDs and symlinks from `manifest.txt`.

## Web administration

AIO includes CUPS Agent. Split Compose sets `CUPS_AGENT=1` on both services. Update both images and the Compose file together. Web checks administrator access and forwards driver requests to the CUPS container over `/run/cups-agent/agent.sock`. Keep the volume private to these services. Socket access allows root package installation. For external CUPS, leave the agent disabled and install drivers on the print server.

Administrators can upload `.ppd` or `.deb` files within a 64 MiB request limit. Install packages only from trusted sources because `.deb` scripts run during installation.

Installation, removal and automatic setup share one asynchronous task slot. Check the live log and wait for completion before submitting another task. Automatic setup requires a matching PPD or `everywhere`.

## Driver script requirements

- Detect the architecture with `dpkg --print-architecture`. Return `0` on success and `3` for unsupported architectures.
- Enforce allowed paths and package ownership during installation, removal and restore. Protect image-supplied CUPS files and preserve symlinks.
- Register one `EXIT` cleanup per build script. `capture-debs` and `restore-drivers` log failures and return `0` so package installation and CUPS startup can proceed.
- A driver may ship an optional removal hook at `scripts/driver/remove-<name>.sh`. `driver-remove` runs it after purging packages and deleting the paths in `manifest.txt`; a failing hook is only logged and never fails the removal.

## Driver downloads and verification

Scripts that fetch assets from GitHub (the driver install scripts `scripts/driver/install-*.sh`, plus `scripts/build/install-cups.sh` which compiles CUPS during the image build) source `scripts/driver/github-download.sh` and call `github_download <url> <destination> <sha256>` instead of a bare `curl` / `wget`:

- Candidates are tried in the order `GITHUB_PROXY` → `ghproxy.net` → `gh-proxy.com` → GitHub upstream, one attempt each; a slow or failing address hands over to the next. Vendor CDNs (Canon UFR II, the foo2zjs firmware mirrors) never get a mirror prefix.
- **The SHA-256 is mandatory**: mirrors are not our infrastructure, and the downloaded files are installed with `dpkg -i` or compiled with `gcc` and then run as root. A mismatch moves on to the next address, and when every candidate fails the script exits non-zero without leaving a partial file.
- Bumping a driver version means updating the SHA-256 constants in the script's configuration block, otherwise installation fails outright. Third-party sources (`Canon-LBP2900B`, `foo2zjs`) are pinned to a commit so an upstream branch moving cannot invalidate the hash.
- `GITHUB_PROXY` looks like `https://mirror.example.com` (placed in front of the original address); `off` / `direct` / `none` uses GitHub upstream only. In container deployments put it in `.env` and `driver-install` passes it through to the install scripts. For the image build pass `docker build --build-arg GITHUB_PROXY=https://mirror.example.com`; without it the built-in public mirrors are used.

## Kyocera ECOSYS M1025d: `kyocera-m1025d`

`kyocera-m1025d` installs both printing and scanning for USB-attached Kyocera GDI multifunction devices (ECOSYS M1025d, FS-1025MFP GDI series, USB ID `0482:06ce`). amd64 only.

```sh
docker compose exec cups driver-install kyocera-m1025d
docker compose exec cups lpinfo -m | grep -i kyocera   # printing PPD
docker compose exec cups scanimage -L                  # scanner
```

What gets installed:

- Printing: `Kyocera_FS-1025MFPGDI.ppd` into `/usr/share/cups/model/Kyocera/` and the `rastertokpsl` filter into `/usr/lib/cups/filter/` (the PPD's `*cupsFilter` names that absolute path).
- Scanning: the official Kyocera SANE package, which provides `kyocera.conf`, `libkm*`, the udev permission rule and the private libraries under `/usr/local/kyocera/scanner`.

The script repacks the official deb before installing it, for two reasons:

- The `libsane-kyocera.so.1.3.1` shipped in the package segfaults (`scanimage -L`, rc=139) as soon as the device is attached; only a different build of the same version works. The script replaces the backend in both `/usr/lib/sane` and the multiarch directory.
- The official postinst edits `/etc/sane.d/dll.conf` directly, but that file belongs to the image package `libsane-common`, so it never enters the driver snapshot and the scanner disappears after the container is recreated. The script ships `/etc/sane.d/dll.d/kyocera` inside the package instead and strips the `dll.conf` lines from the postinst.

Known limitations, all inherited from the vendor artefacts:

- `scanimage -A` crashes the backend, so cups-web cannot probe scan options.
- The backend rejects `--source`; the source comes from its default (these models have a flatbed only).
- Only 200/300/400/600 dpi are supported; 150 is rounded to 200.
- `cupstestppd` reports 8 `*UIConstraints` that reference an `*InputSlot` option the PPD does not define. CUPS ignores invalid constraints at runtime and printing is unaffected; the MIT terms in the PPD header forbid altering its contents, so they are left as is.

Persistence is hybrid: the SANE package uses package-level archiving (`/etc/sane.d` and `/usr/local/kyocera` are outside the file-level whitelist), while the PPD and filter use the file-level snapshot. The official postinst also writes a batch of libraries into the multiarch directory that dpkg does not own; the `remove-kyocera-m1025d.sh` hook cleans them up on removal.
