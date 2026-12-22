# FAQ

## No printers in Web

Check that the printer is added and shared in CUPS. For the default deployment, inspect the services, queues and logs.

```sh
docker compose ps
docker compose exec cups lpstat -t
docker compose logs --tail=100
```

For external CUPS, check the [TCP address or socket mount](quick-start.md). [Install drivers](driver-management.md) on the CUPS server.

## Job submitted but nothing prints

Submission confirms that CUPS accepted the job. Check the queue and printer for paused jobs, paper or ink alerts before resubmitting. In the default deployment, `docker compose exec cups lpstat -o` lists pending jobs. For split deployments, include the same `-f` file you used at startup.

## Paper or resolution options are missing

Select the correct queue and click **Refresh options**. **Resolution (dpi)** can show quality names instead of numbers. If choices are still missing, check the [queue driver and reported capabilities](printer-options.md).

## Missing Windows shared printer button

Check administrator access, matching AIO or split images and CUPS Agent availability. Run `docker compose exec cups test -x /usr/lib/cups/backend/smb` to check the backend. With external CUPS or Lite, configure the print server directly. See [Windows shared printers](windows-shared-printer.md).

## USB or AirPrint discovery fails

Use the default Compose file. Check the `/dev/bus/usb` and `/run/udev` mounts. AirPrint requires LAN multicast. Check CUPS logs for Avahi or D-Bus errors and leave the host D-Bus socket unmounted.

## Conversion errors or missing fonts

Check the [browser conversion component](pdf-pipeline.md) in administration. For offline installation, upload the original `.wasm.br` file. Install missing fonts or approve substitutes and review the layout.

If the component is unavailable, the full version asks before uploading the original for server conversion. In Lite, export to PDF locally and print that file.

## A scheduled photo queue paused

Compare the submitted count with CUPS jobs and printed sheets before resuming. **Print next batch** runs the next batch and advances the queue. See [scheduling and copies](usage.md).

## Scanner missing or only one page saved

AIO and paired split deployments use CUPS Agent. Run `docker compose exec cups scanimage -L` to check device discovery. The full binary can use local SANE. Standalone Web images and Lite omit scanning.

For flatbeds, enable [manual confirmation](usage.md) before scanning. For a feeder, select PDF. If **Pages** appears, change the default of 1 to the number of sheets loaded. Otherwise check the source and backend support for multipage PDF.

## Sign-in fails

By default, port 631 uses the CUPS account (`print` and the password set in `.env`). Port 1180 uses the Web account. Sign in with `admin` / `admin` on first use and change the password immediately. For 403 responses, login loops or failed uploads behind a proxy, see [reverse proxy troubleshooting](reverse-proxy.md). Deleting the database erases accounts, settings and history.
