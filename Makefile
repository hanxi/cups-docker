FRONTEND_DIR := frontend
BINARY := bin/cups-web

# 版本号来源：
#   1. 外部环境变量 VERSION 显式指定（CI 里从 github.ref_name 注入 tag 名）
#   2. 本地回退到 `git describe --tags --always --dirty`，这样在 dev 分支上也能带出
#      形如 `v1.2.3-4-gabcdef1-dirty` 的调试友好版本
#   3. 再退一步（非 git 仓库 / git 不可用）留空字符串，让 main.Version 保持默认 "dev"
# 取到的值通过 -ldflags "-X main.Version=..." 注入到二进制（见 Issue #26）。
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null)
BUILD_COMMIT ?= $(shell git rev-parse HEAD 2>/dev/null)
LDFLAGS := -s -w -X main.BuildCommit=$(BUILD_COMMIT)
ifneq ($(strip $(VERSION)),)
LDFLAGS += -X main.Version=$(VERSION)
endif

.PHONY: all frontend build clean docker-build docker-build-web docker-build-cups docker-build-web-lite docconvert-wasm test-docconvert test-docconvert-parity
all: frontend build

frontend: docconvert-wasm
	@echo "Building frontend (expects Bun)..."
	cd $(FRONTEND_DIR) && bun install || true
	cd $(FRONTEND_DIR) && (bunx vite build || bun run build) && bun scripts/package-document-assets.js

build:
	@echo "Building Go binary (version=$(VERSION))..."
	go build -ldflags='$(LDFLAGS)' -o $(BINARY) ./cmd/server

clean:
	rm -f $(BINARY)

docker-build: docker-build-web

docker-build-web:
	docker build --target web-runtime --build-arg VERSION=$(VERSION) --build-arg BUILD_COMMIT=$(BUILD_COMMIT) -t cups-web:web .


docker-build-cups:
	docker build --target cups-runtime -t cups-web:cups .

docconvert-wasm:
	mkdir -p frontend/public/docconvert
	cd docconvert && GOOS=js GOARCH=wasm go build -trimpath -ldflags='-s -w' -o ../frontend/public/docconvert/docconvert.wasm ./cmd/wasm
	cp "$$(go env GOROOT)/lib/wasm/wasm_exec.js" frontend/public/docconvert/
	cp "$$(cd docconvert && go list -f '{{.Dir}}' github.com/go-fonts/dejavu/dejavusans)/DejaVuSans.ttf" frontend/public/docconvert/
	cp cmd/server/assets/fonts/NotoSansSC.ttf cmd/server/assets/fonts/NotoSansSC-OFL.txt frontend/public/docconvert/
	cp docconvert/LICENSE-Adobe-CMap.txt docconvert/LICENSE-ARPL-UKai.txt docconvert/LICENSE-DejaVu.txt docconvert/LICENSE-Go-fonts.txt docconvert/LICENSE-Liberation-Go.txt docconvert/LICENSE-Liberation-OFL.txt docconvert/LICENSE-gofpdf.txt docconvert/LICENSE-gpdf.txt docconvert/LICENSE-fuzzy-dirstat docconvert/LICENSE-inquire.txt docconvert/LICENSE-PDF-Workbench docconvert/LICENSE-pptx-ts.txt docconvert/assets/NotoSansGothic-OFL.txt docconvert/assets/Domitian-OFL.txt docconvert/assets/Heros-GFL.txt docconvert/assets/CJKFallback-OFL.txt frontend/public/docconvert/

docker-build-web-lite:
	docker build --target web-lite-runtime --build-arg VERSION=$(VERSION) --build-arg BUILD_COMMIT=$(BUILD_COMMIT) -t cups-web:web-lite .

test-docconvert:
	cd docconvert && go test ./...

DOCCONVERT_PARITY := go run ./cmd/check-parity -worker ../frontend/public/docconvert-worker.js -assets ../frontend/public/docconvert

test-docconvert-parity: docconvert-wasm
	cd docconvert && $(DOCCONVERT_PARITY) \
		testdata/legacy/*.doc testdata/legacy/*.xls testdata/legacy/*.ppt \
		testdata/office/*.docx testdata/office/*.xlsx testdata/office/*.pptx testdata/office/*.ofd testdata/office/plain-text.txt
	cd docconvert && $(DOCCONVERT_PARITY) -watermark-text '内部资料' ../test/page.pdf
	cd docconvert && $(DOCCONVERT_PARITY) -pdf-prepare repair ../test/page.pdf
	cd docconvert && $(DOCCONVERT_PARITY) -pdf-prepare image ../test/page.pdf
