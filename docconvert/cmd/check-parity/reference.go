package main

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

type referenceComparison struct {
	pages, nativePages, sizes, texts, renders int
}

func (result referenceComparison) matches() bool {
	return result.pages == result.nativePages && result.sizes == 0 && result.texts == 0 && result.renders == 0
}

func checkReference(ctx context.Context, report io.Writer, dir, source string, native []pdfPage, savePNG func(int, []byte) error) (referenceComparison, error) {
	path := filepath.Join(dir, filepath.Base(source)+".pdf")
	file, err := os.Open(path)
	if err != nil {
		return referenceComparison{}, fmt.Errorf("open reference PDF: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return referenceComparison{}, fmt.Errorf("stat reference PDF %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return referenceComparison{}, fmt.Errorf("reference PDF %q must be a regular file", path)
	}
	reference, err := describePDF(ctx, file, info.Size(), savePNG)
	if err != nil {
		return referenceComparison{}, fmt.Errorf("read reference PDF %q: %w", path, err)
	}
	return writeReferenceComparison(report, path, reference, native), nil
}

func pagePNGWriter(dir, variant string) func(int, []byte) error {
	if dir == "" {
		return nil
	}
	return func(page int, data []byte) error {
		path := filepath.Join(dir, fmt.Sprintf("page-%04d-%s.png", page, variant))
		return os.WriteFile(path, data, 0600)
	}
}

func writeReferenceComparison(report io.Writer, path string, reference, native []pdfPage) referenceComparison {
	refText, refSearchable := referenceText(reference)
	nativeText, nativeSearchable := referenceText(native)
	missing, extra := countDifferentCharacters(refText, nativeText)
	fmt.Fprintf(report, "reference %q: pages %d -> %d (searchable %d -> %d); missing visible characters %d, extra %d, same text sequence %t\n",
		path, len(reference), len(native), refSearchable, nativeSearchable, missing, extra, refText == nativeText)
	matched := min(len(reference), len(native))
	result := referenceComparison{pages: len(reference), nativePages: len(native)}
	for i := 0; i < matched; i++ {
		old, next := reference[i], native[i]
		// Independent exporters round page boxes at different precisions.
		const pageSizeTolerance = 0.01 // PDF points
		sameSize := math.Abs(old.width-next.width) <= pageSizeTolerance &&
			math.Abs(old.height-next.height) <= pageSizeTolerance
		sameText := normalizedVisibleText(old.text) == normalizedVisibleText(next.text)
		sameRender := old.png == next.png
		var changes []string
		if !sameSize {
			result.sizes++
			changes = append(changes, fmt.Sprintf("size %.2f x %.2f -> %.2f x %.2f pt", old.width, old.height, next.width, next.height))
		}
		if !sameText {
			result.texts++
			changes = append(changes, "text sequence")
		}
		if !sameRender {
			result.renders++
			changes = append(changes, "72 DPI render")
		}
		if len(changes) > 0 {
			fmt.Fprintf(report, "  page %d differs: %s\n", i+1, strings.Join(changes, ", "))
		}
	}
	fmt.Fprintf(report, "  %d paired pages compared; %d size, %d text, %d render differences\n", matched, result.sizes, result.texts, result.renders)
	return result
}

func normalizedVisibleText(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return -1
		}
		return r
	}, norm.NFKC.String(text))
}

func referenceText(pages []pdfPage) (string, int) {
	var text strings.Builder
	searchable := 0
	for _, page := range pages {
		normalized := normalizedVisibleText(page.text)
		if normalized != "" {
			searchable++
		}
		text.WriteString(normalized)
	}
	return text.String(), searchable
}

// Count characters across all pages, so a pagination change does not look
// like a loss of text. The separate sequence comparisons detect rearrangement.
func countDifferentCharacters(reference, native string) (missing, extra int) {
	counts := make(map[rune]int)
	for _, r := range reference {
		counts[r]++
	}
	for _, r := range native {
		counts[r]--
	}
	for _, count := range counts {
		if count > 0 {
			missing += count
		} else {
			extra -= count
		}
	}
	return missing, extra
}
