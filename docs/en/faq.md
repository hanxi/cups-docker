# FAQ

## Missing Windows shared printer button

Check administrator access, matching AIO or split images and CUPS Agent availability. Run `docker compose exec cups test -x /usr/lib/cups/backend/smb` to check the backend. With external CUPS or Lite, configure the print server directly. See [Windows shared printers](windows-shared-printer.md).

## No printers in Web

Check that the printer is added and shared in CUPS. For the default deployment, inspect the services, queues and logs.

```sh
docker compose ps
docker compose exec cups lpstat -p
docker compose logs --tail=100
```

For external CUPS, check the [TCP address or socket mount](quick-start.md). [Install drivers](driver-management.md) on the CUPS server.

## USB or AirPrint discovery fails

Use the default Compose file. Check the `/dev/bus/usb` and `/run/udev` mounts. AirPrint requires LAN multicast. Check CUPS logs for Avahi or D-Bus errors and leave the host D-Bus socket unmounted.

## Conversion errors or missing fonts

Check the [browser conversion component](pdf-pipeline.md) in administration. For offline installation, upload the original `.wasm.br` file. Install missing fonts or approve substitutes and review the layout.

## Sign-in fails

CUPS and Web use separate accounts. For 403 responses, login loops or failed uploads behind a proxy, see [reverse proxy troubleshooting](reverse-proxy.md). Deleting the database erases accounts, settings and history.
