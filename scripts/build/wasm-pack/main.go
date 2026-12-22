// Command wasm-pack generates the same content-addressed component for CLI,
// Docker and release builds, independent of the frontend JavaScript runtime.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/andybalholm/brotli"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: wasm-pack <assets> <output>")
	}
	src, out := os.Args[1], os.Args[2]
	in, err := os.Open(filepath.Join(src, "docconvert.wasm"))
	check(err)
	defer in.Close()
	check(os.MkdirAll(out, 0755))
	file, err := os.CreateTemp(out, "wasm-*.tmp")
	check(err)
	hash := sha256.New()
	w := brotli.NewWriterLevel(io.MultiWriter(file, hash), 9)
	_, err = io.Copy(w, in)
	check(err)
	check(w.Close())
	info, err := file.Stat()
	check(err)
	check(file.Close())
	digest := fmt.Sprintf("%x", hash.Sum(nil))
	name := filepath.Join(out, "docconvert-"+digest+".wasm.br")
	check(os.Chmod(file.Name(), 0644))
	check(os.Rename(file.Name(), name))
	manifest, err := json.Marshal(map[string]any{"sha256": digest, "size": info.Size()})
	check(err)
	check(os.WriteFile(filepath.Join(src, "wasm.json"), manifest, 0644))
	fmt.Println("WASM component:", name)
}
