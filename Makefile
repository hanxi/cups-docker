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

.PHONY: all lite frontend build build-lite clean docker-build docker-build-aio docker-build-web docker-build-cups docker-build-web-lite docconvert-wasm test-docconvert test-docconvert-parity test-office-print
all: frontend build
lite: frontend build-lite

frontend: docconvert-wasm
	@echo "Building frontend (expects Bun)..."
	cd $(FRONTEND_DIR) && bun install || true
	cd $(FRONTEND_DIR) && (bunx vite build || bun run build) && bun scripts/package-document-assets.js

build:
	@echo "Building Go binary (version=$(VERSION))..."
	bash scripts/build/compact-go.sh build -tags minimal_fonts -ldflags='$(LDFLAGS)' -o $(BINARY) ./cmd/server

build-lite:
	go build -trimpath -tags web_lite -ldflags='$(LDFLAGS)' -o $(BINARY)-lite ./cmd/server

clean:
	rm -f $(BINARY) $(BINARY)-lite

docker-build: docker-build-aio

docker-build-aio:
	docker build --target aio-runtime --build-arg VERSION=$(VERSION) --build-arg BUILD_COMMIT=$(BUILD_COMMIT) -t cups-web:aio .

docker-build-web:
	docker build --target web-runtime --build-arg VERSION=$(VERSION) --build-arg BUILD_COMMIT=$(BUILD_COMMIT) -t cups-web:web .


docker-build-cups:
	docker build --target cups-runtime -t cups-web:cups .

docconvert-wasm:
	bash scripts/build/docconvert-wasm.sh $(FRONTEND_DIR)/public/docconvert

docker-build-web-lite:
	docker build --target web-lite-runtime --build-arg VERSION=$(VERSION) --build-arg BUILD_COMMIT=$(BUILD_COMMIT) -t cups-web:web-lite .

test-docconvert:
	bash scripts/build/compact-go.sh test github.com/F31/go-pdf/internal/font github.com/hanxi/docconvert/...

test-office-print:
	CUPS_WEB_TEST_OFFICE_CORPUS=1 bash scripts/build/compact-go.sh test -tags minimal_fonts -count=1 -v -run '^TestNativeDocumentsThroughConvertAPIAndScheduledPrinting$$' ./cmd/server

DOCCONVERT_PARITY := bash scripts/build/compact-go.sh run -tags minimal_fonts github.com/hanxi/docconvert/cmd/check-parity -worker $(FRONTEND_DIR)/public/docconvert-worker.js -assets $(FRONTEND_DIR)/public/docconvert

test-docconvert-parity: docconvert-wasm
	fixtures="$$(go list -f '{{.Dir}}' github.com/hanxi/docconvert)/testdata" && \
		$(DOCCONVERT_PARITY) \
		"$$fixtures"/legacy/*.doc "$$fixtures"/legacy/*.xls "$$fixtures"/legacy/*.ppt \
		"$$fixtures"/office/*.docx "$$fixtures"/office/*.xlsx "$$fixtures"/office/*.pptx \
		"$$fixtures"/office/*.ofd "$$fixtures"/office/plain-text.txt
	$(DOCCONVERT_PARITY) -watermark-text '内部资料' test/page.pdf
	$(DOCCONVERT_PARITY) -pdf-prepare repair test/page.pdf
	$(DOCCONVERT_PARITY) -pdf-prepare image test/page.pdf
