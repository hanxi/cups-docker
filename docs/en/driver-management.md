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
