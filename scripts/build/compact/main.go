// Command compact prepares temporary build inputs for native Go and WASM.
// Remove the corresponding adaptation when the pinned upstream includes it.
package main

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/andybalholm/brotli"
	"golang.org/x/mod/modfile"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func read(path string) []byte {
	data, err := os.ReadFile(path)
	check(err)
	return data
}

func write(path string, data []byte) {
	check(os.WriteFile(path, data, 0644))
}

func replace(path, from, to string, count int) {
	src := string(read(path))
	if strings.Count(src, from) != count {
		log.Fatalf("unexpected source in %s, review compact build against upstream", path)
	}
	write(path, []byte(strings.ReplaceAll(src, from, to)))
}

func packCMap(dir string) {
	path := filepath.Join(dir, "internal/font/data/cmap.bin")
	raw := read(path)
	var packed bytes.Buffer
	w := brotli.NewWriterLevel(&packed, 8)
	_, err := w.Write(raw)
	check(err)
	check(w.Close())
	unpacked, err := io.ReadAll(brotli.NewReader(bytes.NewReader(packed.Bytes())))
	check(err)
	if !bytes.Equal(unpacked, raw) {
		log.Fatal("CMap round trip failed")
	}
	// Keep the existing embed path and the upstream parser. Decode only
	// inside the existing sync.Once, then let the temporary bytes go.
	write(path, packed.Bytes())
	src := filepath.Join(dir, "internal/font/predefined.go")
	replace(src, "import (", `import (
	"bytes"
	"github.com/andybalholm/brotli"`, 1)
	replace(src, "predefined, predefinedErr = parsePredefinedCMaps(cmapBinary)", fmt.Sprintf(`buf := bytes.NewBuffer(make([]byte, 0, %d + bytes.MinRead))
		_, predefinedErr = buf.ReadFrom(brotli.NewReader(bytes.NewReader(cmapBinary)))
		if predefinedErr == nil {
			predefined, predefinedErr = parsePredefinedCMaps(buf.Bytes())
		}`, len(raw)), 2)
}

// Relative paths in an existing workspace are relative to its original
// location. Preserve them when moving the workspace to the build directory.
func buildWorkspace(workspace string) *modfile.WorkFile {
	if workspace == "" || workspace == "off" {
		root, err := os.Getwd()
		check(err)
		module, err := modfile.Parse("go.mod", read("go.mod"), nil)
		check(err)
		m := &modfile.WorkFile{Syntax: new(modfile.FileSyntax)}
		check(m.AddGoStmt(module.Go.Version))
		check(m.AddUse(root, ""))
		return m
	}
	m, err := modfile.ParseWork(workspace, read(workspace), nil)
	check(err)
	base := filepath.Dir(workspace)
	for _, u := range m.Use {
		if !filepath.IsAbs(u.Path) {
			u.Syntax.Token[len(u.Syntax.Token)-1] = modfile.AutoQuote(filepath.Join(base, u.Path))
		}
	}
	for _, r := range m.Replace {
		if r.New.Version == "" && !filepath.IsAbs(r.New.Path) {
			check(m.AddReplace(r.Old.Path, r.Old.Version, filepath.Join(base, r.New.Path), ""))
		}
	}
	return m
}

func main() {
	if len(os.Args) != 5 {
		log.Fatal("use scripts/build/compact-go.sh")
	}
	tmp, pdf, ofd, workspace := os.Args[1], os.Args[2], os.Args[3], os.Args[4]
	m := buildWorkspace(workspace)
	for _, dep := range []struct{ module, version, src string }{
		{"github.com/F31/go-pdf", "v0.6.0", pdf},
		{"github.com/zc310/ofd", "v0.2.1", ofd},
	} {
		version, src, ok := strings.Cut(dep.src, "|")
		if !ok || version != dep.version {
			log.Printf("skipping compact build adaptation for %s (expected %s)", dep.module, dep.version)
			continue
		}
		dst := filepath.Join(tmp, filepath.Base(dep.module))
		check(os.CopyFS(dst, os.DirFS(src)))
		if dep.module == "github.com/F31/go-pdf" {
			packCMap(dst)
		} else {
			// Only pageContentSize marshals JSON here, to estimate the cache size.
			replace(filepath.Join(dst, "internal/parser/pages.go"), `"github.com/goccy/go-json/v2"`, `"encoding/json"`, 1)
		}
		check(m.AddReplace(dep.module, dep.version, "./"+filepath.Base(dep.module), ""))
	}
	write(filepath.Join(tmp, "go.work"), modfile.Format(m.Syntax))
	if workspace != "" && workspace != "off" {
		if sums, err := os.ReadFile(workspace + ".sum"); err == nil {
			write(filepath.Join(tmp, "go.work.sum"), sums)
		}
	}
}
