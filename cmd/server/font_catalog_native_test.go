//go:build !web_lite

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

// newFontCatalogs only exists in the native build, so the substitute
// resolution test lives here instead of in font_catalog_test.go.
func TestInstalledSubstituteStandsInForCommercialFamily(t *testing.T) {
	uploads := t.TempDir()
	if data := newFontCatalogs(uploads, nil).resolver()("宋体", "Regular"); data != nil {
		t.Fatal("no substitute is installed yet")
	}
	entry, ok := catalogEntry("lxgw-wenkai")
	if !ok {
		t.Fatal("catalog entry missing")
	}
	if err := os.WriteFile(filepath.Join(uploads, entry.FileName), goregular.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	if data := newFontCatalogs(uploads, nil).resolver()("宋体", "Regular"); !bytes.Equal(data, goregular.TTF) {
		t.Fatalf("installed substitute = %d bytes, want the catalog face", len(data))
	}
	if data := newFontCatalogs(uploads, nil).resolver()("Times New Roman", "Regular"); data != nil {
		t.Fatal("families without a catalog substitute must stay unresolved")
	}
}
