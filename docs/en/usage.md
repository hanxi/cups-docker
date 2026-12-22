# Printing and scanning

## Print a file

1. Select a printer and upload a PDF, image, Office file, OFD document or text. The browser prepares one PDF for preview and printing.
2. Check pagination, fonts and image placement. Choose paper, pages, copies and duplex settings from the queue’s [print options](printer-options.md).
3. Submit the job. Save frequent settings as a preset for the browser or [API](print-preset-api.md).

## Photos and schedules

Arrange multiple photos per sheet. The full version keeps originals for layout changes on reprint. Lite stores the finished PDF.

The full version supports scheduling. If a photo queue pauses, check which jobs reached the printer before resuming to avoid duplicates.

## Scanning

AIO and paired split deployments use SANE through Agent. Check devices with `docker compose exec cups scanimage -L`. Standalone Web images and Lite omit scanning. The full binary can use local SANE directly. Choose a device, resolution and format. Confirm each flatbed page and download the PDF or images.

## Administration

Administrators manage users, fonts, print history and retention (`0` keeps records indefinitely). [Upload preprocessing](upload-preprocess.md) runs only on explicit request.
