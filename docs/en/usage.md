# Printing and scanning

## Print selected pages

1. Choose a printer and upload a PDF, image, Office file, OFD document or text file. For your [first print](quick-start.md), try a one-page PDF.
2. Check page breaks, fonts and images in the preview. Leave **Page range** blank for all pages or enter `1-3,5` for the first three pages and page 5.
3. Set paper, scaling, copies and duplex, then print. Review [driver options](printer-options.md) after switching printers. If nothing prints, [check the queue](faq.md).

## Print on both sides manually

Test with four pages and mark the feed direction. Print **Odd pages** (1, 3), turn the sheets over and reload them. If page 3 feeds first, choose **Even pages (reverse order)** for pages 4, 2. If page 1 feeds first, choose **Even pages**. Both passes automatically use single-sided output.

## Save settings and reprint

- Save the current settings under **Presets**. Select the preset next time and check its values. Guests cannot save personal presets. Site defaults fill in the web form only. Specify a preset separately in [API requests](print-preset-api.md).
- In print history, choose a job whose file is still available and reprint it. You can arrange several photos per sheet. The full version keeps originals for layout changes on reprint. Lite stores the finished PDF.

## Schedule prints (full version)

Create a schedule for one file or a photo queue. Set the time in the server’s time zone. Missed runs are skipped. History shows times in the browser’s time zone.

Add up to 100 JPG, PNG or GIF images. Drag to reorder, then choose daily, weekly or monthly printing. Setting **Photos per run** to 3 and copies to 2 submits three jobs for six copies in total. A looping queue wraps to the first photo. Create a new schedule to change photos or their order.

## Scan a multipage PDF

Select a device, resolution and PDF output. For a single image, choose PNG or JPEG.

- **Flatbed** — Select **Confirm each page manually (change paper)** and start scanning. Use **Rescan this page** if needed. Change sheets and select **Next page**. After the last sheet, select **Finish & merge**.
- **Document feeder (ADF)** — Select the feeder if a source menu appears. If **Pages** appears, enter the number of sheets loaded (1–50). Native PDF backends control feeding directly. Check the downloaded page count.

Download the file from scan history. See the [FAQ](faq.md) for missing devices or incomplete scans.

## Administration

Administrators manage users, fonts, print history and retention (`0` keeps records indefinitely). [Upload preprocessing](upload-preprocess.md) runs only on explicit request.
