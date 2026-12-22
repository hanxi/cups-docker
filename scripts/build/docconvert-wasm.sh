#!/usr/bin/env bash
set -euo pipefail

output=${1:?Usage: bash scripts/build/docconvert-wasm.sh OUTPUT_DIR}
module_dir=$(go list -f '{{.Dir}}' github.com/hanxi/docconvert)
docx_module_dir=$(go list -f '{{.Dir}}' github.com/hanxi/docx2pdf-go)
mkdir -p "$output"

GOOS=js GOARCH=wasm bash scripts/build/compact-go.sh build -tags minimal_fonts -trimpath -buildvcs=false -ldflags='-s -w -buildid=' \
  -o "$output/docconvert.wasm" github.com/hanxi/docconvert/cmd/wasm
go run ./scripts/build/wasm-pack "$output" "${WASM_OUTPUT_DIR:-bin}"
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$output/"
cp cmd/server/assets/fonts/NotoSansSC.ttf cmd/server/assets/fonts/NotoSansSC-OFL.txt "$output/"
cp "$docx_module_dir/LICENSE" "$output/LICENSE-docx2pdf-go.txt"
# Older pinned converters still require the full browser font set.
if [[ -f "$module_dir/office_fonts_minimal.go" ]]; then
  rm -f "$output/DejaVuSans.ttf" "$output/docx-fonts/NotoSansSC/Bold.ttf.gz"
  rm -f "$output"/docx-fonts/{Carlito,Caladea}/{Regular,Bold,Italic,BoldItalic}.ttf
else
  symbol_font_dir=$(go list -f '{{.Dir}}' github.com/go-fonts/dejavu/dejavusans)
  cp "$symbol_font_dir/DejaVuSans.ttf" "$output/"
  cp -R "$module_dir/assets/docx-fonts" "$output/"
fi

licenses=(
  LICENSE-Adobe-CMap.txt LICENSE-ARPL-UKai.txt LICENSE-DejaVu.txt
  LICENSE-Go-fonts.txt LICENSE-Liberation-Go.txt LICENSE-Liberation-OFL.txt
  LICENSE-gofpdf.txt LICENSE-gpdf.txt LICENSE-fuzzy-dirstat LICENSE-inquire.txt
  LICENSE-PDF-Workbench LICENSE-pptx-ts.txt
  assets/NotoSansGothic-OFL.txt assets/Domitian-OFL.txt
  assets/Heros-GFL.txt assets/CJKFallback-OFL.txt
)
cp "${licenses[@]/#/$module_dir/}" "$output/"
