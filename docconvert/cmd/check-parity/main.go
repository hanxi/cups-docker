// check-parity compares native conversion with the production WASM worker and optional reference PDFs.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	pdf "github.com/F31/go-pdf"
	"github.com/hanxi/cups-web/docconvert"
)

//go:embed worker.cjs
var workerHarness string

func main() {
	var opts options
	flag.StringVar(&opts.worker, "worker", "../frontend/public/docconvert-worker.js", "production worker script")
	flag.StringVar(&opts.assets, "assets", "../frontend/public/docconvert", "directory with the WASM, runtime and Noto Sans SC assets")
	flag.StringVar(&opts.referenceDir, "reference-dir", "", "compare against reference PDFs named <source filename>.pdf")
	flag.BoolVar(&opts.requireReferenceMatch, "require-reference-match", false, "fail if a reference differs in page count, size, text or rendered pixels")
	flag.StringVar(&opts.renderDir, "render-dir", "", "save 72 DPI PNGs for reference and Go pages in this directory")
	flag.StringVar(&opts.watermark, "watermark-text", "", "apply this text to each PDF input before comparison")
	flag.StringVar(&opts.pdfPrepare, "pdf-prepare", "", "apply repair, repair-fonts, or image preparation to PDF inputs")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: check-parity [flags] document...")
		flag.PrintDefaults()
		os.Exit(2)
	}
	if err := check(opts, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type options struct {
	worker, assets, referenceDir, renderDir, watermark string
	pdfPrepare                                         string
	requireReferenceMatch                              bool
}

func check(opts options, paths []string) error {
	switch opts.pdfPrepare {
	case "", "repair", "repair-fonts", "image":
	default:
		return fmt.Errorf("unknown PDF preparation mode %q", opts.pdfPrepare)
	}
	if opts.pdfPrepare != "" && opts.watermark != "" {
		return fmt.Errorf("-pdf-prepare and -watermark-text are mutually exclusive")
	}
	if opts.requireReferenceMatch && opts.referenceDir == "" {
		return fmt.Errorf("-require-reference-match requires -reference-dir")
	}
	if opts.renderDir != "" {
		if opts.referenceDir == "" {
			return fmt.Errorf("-render-dir requires -reference-dir")
		}
		if err := os.MkdirAll(opts.renderDir, 0700); err != nil {
			return fmt.Errorf("create render directory: %w", err)
		}
	}
	fontPath := filepath.Join(opts.assets, "NotoSansSC.ttf")
	font, err := os.ReadFile(fontPath)
	if err != nil {
		return fmt.Errorf("read packaged font: %w", err)
	}
	converter := docconvert.NewOfficeConverter(font, fontPath)
	failures := 0
	for _, path := range paths {
		if err := checkDocument(converter, font, opts, path); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)
			failures++
		}
	}
	if failures != 0 {
		return fmt.Errorf("%d of %d documents failed verification", failures, len(paths))
	}
	return nil
}

func checkDocument(converter *docconvert.OfficeConverter, font []byte, opts options, path string) error {
	format := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	switch format {
	case "doc", "docx", "xls", "xlsx", "ppt", "pptx", "ofd", "txt":
	case "pdf":
		if opts.watermark == "" && opts.pdfPrepare == "" {
			return fmt.Errorf("PDF input requires -watermark-text or -pdf-prepare")
		}
	default:
		return fmt.Errorf("unsupported input format %q", format)
	}
	source, err := os.Open(path)
	if err != nil {
		return err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 64<<20 {
		return fmt.Errorf("input must be a regular file between 1 byte and 64 MiB")
	}
	var native bytes.Buffer
	var warnings []docconvert.OfficeWarning
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	switch format {
	case "ofd":
		_, err = docconvert.ConvertOFDWithFallbackFont(ctx, source, info.Size(), &native, font)
	case "txt":
		err = docconvert.ConvertTextPDF(ctx, source, &native, font, 210, 297)
	case "pdf":
		switch opts.pdfPrepare {
		case "repair":
			err = docconvert.RepairPDF(ctx, source, &native)
		case "repair-fonts":
			err = docconvert.RepairPDFWithFontFallback(ctx, source, info.Size(), &native, font)
		case "image":
			_, err = docconvert.RasterizePDF(ctx, source, info.Size(), &native)
		default:
			err = docconvert.WatermarkPDF(ctx, source, &native, opts.watermark, font)
		}
	default:
		warnings, err = converter.ConvertNamed(ctx, source, info.Size(), &native, format, filepath.Base(path))
	}
	cancel()
	if err != nil {
		return fmt.Errorf("native conversion: %w", err)
	}

	var renders string
	if opts.renderDir != "" {
		renders, err = os.MkdirTemp(opts.renderDir, filepath.Base(path)+"-")
		if err != nil {
			return fmt.Errorf("create document render directory: %w", err)
		}
	}
	rendersComplete := false
	defer func() {
		if renders != "" && !rendersComplete {
			_ = os.RemoveAll(renders)
		}
	}()
	ctx, cancel = context.WithTimeout(context.Background(), time.Minute)
	pages, err := describePDF(ctx, bytes.NewReader(native.Bytes()), int64(native.Len()), pagePNGWriter(renders, "go"))
	cancel()
	if err != nil {
		return fmt.Errorf("native PDF: %w", err)
	}
	var reference referenceComparison
	if opts.referenceDir != "" {
		ctx, cancel = context.WithTimeout(context.Background(), time.Minute)
		reference, err = checkReference(ctx, os.Stdout, opts.referenceDir, path, pages, pagePNGWriter(renders, "reference"))
		cancel()
		if err != nil {
			return err
		}
	}
	if renders != "" {
		rendersComplete = true
		fmt.Printf("page images: %q\n", renders)
	}

	ctx, cancel = context.WithTimeout(context.Background(), time.Minute)
	var stderr bytes.Buffer
	command := exec.CommandContext(ctx, "node", "-e", workerHarness, "--", opts.worker, opts.assets, path, format, opts.watermark, opts.pdfPrepare)
	command.Stderr = &stderr
	browser, err := command.Output()
	deadline := ctx.Err()
	cancel()
	if err != nil {
		if deadline != nil {
			return fmt.Errorf("WASM worker: %w", deadline)
		}
		return fmt.Errorf("WASM worker (native warnings %v): %w: %s", warnings, err, strings.TrimSpace(stderr.String()))
	}

	ctx, cancel = context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if !bytes.Equal(native.Bytes(), browser) {
		browserPages, err := describePDF(ctx, bytes.NewReader(browser), int64(len(browser)), nil)
		if err != nil {
			return fmt.Errorf("WASM PDF: %w", err)
		}
		if len(pages) != len(browserPages) {
			return fmt.Errorf("page count differs: native %d, WASM %d", len(pages), len(browserPages))
		}
		for i, page := range pages {
			if page != browserPages[i] {
				return fmt.Errorf("page %d differs (size %t, text %t, rendered pixels %t)", i+1,
					page.width != browserPages[i].width || page.height != browserPages[i].height,
					page.text != browserPages[i].text, page.png != browserPages[i].png)
			}
		}
	}
	searchable := 0
	for _, page := range pages {
		if strings.TrimSpace(page.text) != "" {
			searchable++
		}
	}
	fmt.Printf("%s: %d page(s) match, %d with searchable text, native warnings %v\n", path, len(pages), searchable, warnings)
	if opts.requireReferenceMatch && !reference.matches() {
		return fmt.Errorf("reference differs: page count %d -> %d, %d size, %d text, %d render differences",
			reference.pages, reference.nativePages, reference.sizes, reference.texts, reference.renders)
	}
	return nil
}

type pdfPage struct {
	width, height float64
	text          string
	png           [sha256.Size]byte
}

func describePDF(ctx context.Context, reader io.ReaderAt, size int64, savePNG func(int, []byte) error) ([]pdfPage, error) {
	doc, err := pdf.Open(ctx, reader, size)
	if err != nil {
		return nil, err
	}
	defer doc.Close()
	pages := make([]pdfPage, doc.NumPages())
	for i := range pages {
		page, err := doc.Page(i)
		if err != nil {
			return nil, err
		}
		pages[i].width, pages[i].height = page.Size()
		text, err := page.Text(ctx)
		if err != nil {
			return nil, err
		}
		pages[i].text = text.Text
	}
	err = docconvert.RenderPDFPNGPages(ctx, reader, size, len(pages), 72, func(page int, data []byte) error {
		pages[page-1].png = sha256.Sum256(data)
		if savePNG != nil {
			return savePNG(page, data)
		}
		return nil
	})
	return pages, err
}
