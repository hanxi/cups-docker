# CUPS container startup and recovery

`entrypoint.sh` restores [drivers](driver-management.md), creates the administrator if missing and initializes `/etc/cups`. Empty volumes receive defaults from `/etc/cups-bak`. Existing configurations keep their settings and receive missing `ssl/` and `ReadyPaperSizes` entries.

After starting D-Bus, Avahi and ipp-usb, the script runs `cupsd -f` as the main process. The default Compose deployment waits for `lpstat -r` on the shared socket to confirm scheduler readiness before starting Web.

## AirPrint paper sizes

`media-ready` lists sizes supported by both `ReadyPaperSizes` and the PPD. The fallback is `A4,A3,A5,A6,EnvDL`. If A4 is missing on a phone, check both lists. Changing the queue default alone leaves the list unchanged.

## HP LaserJet firmware

Some HP LaserJet printers, including the 1020, require firmware after every power cycle. The monitor checks USB devices every 15 seconds and uploads firmware only to matching models with a verified device ID and no loaded firmware.

```sh
docker compose exec cups driver-install foo2zjs-firmware
docker compose exec cups tail -n 50 /var/log/cups/hp-firmware.log
```

If printing still fails after restart, inspect `/lib/firmware/hp/`, USB mounts and driver restore logs.
