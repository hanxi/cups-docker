package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestOfficeConversionDoesNotDependOnExternalPrograms(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	input := filepath.Join(t.TempDir(), "broken.docx")
	if err := os.WriteFile(input, []byte("not a document"), 0600); err != nil {
		t.Fatal(err)
	}
	path, cleanup, err := convertOfficeToPDF(context.Background(), input, "broken.docx")
	if err == nil || path != "" || cleanup != nil {
		t.Fatalf("conversion returned path %q, cleanup=%t, err=%v; want a Go parser error without output", path, cleanup != nil, err)
	}
}

func TestOFDConversionDoesNotDependOnExternalPrograms(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	input := filepath.Join(t.TempDir(), "broken.ofd")
	if err := os.WriteFile(input, []byte("not an OFD"), 0600); err != nil {
		t.Fatal(err)
	}
	path, cleanup, err := convertOFDToPDF(context.Background(), input)
	if err == nil || path != "" || cleanup != nil {
		t.Fatalf("conversion returned path %q, cleanup=%t, err=%v; want a Go parser error without output", path, cleanup != nil, err)
	}
}
