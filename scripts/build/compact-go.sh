#!/usr/bin/env bash
# Prepare private copies of the two pinned modules. Never edit GOMODCACHE,
# the repository's module files or the developer's workspace.
set -euo pipefail
tmp_root=${TMPDIR:-"$PWD/tmp"}
mkdir -p "$tmp_root"
work=$(mktemp -d "$tmp_root/cups-web-build.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
host_os=$(go env GOHOSTOS)
host_arch=$(go env GOHOSTARCH)
workspace=$(go env GOWORK)
# Leave local replacements and newer upstream versions unchanged.
module='{{if not .Module.Replace}}{{.Module.Version}}{{end}}|{{.Module.Dir}}'
pdf=$(go list -f "$module" github.com/F31/go-pdf)
ofd=$(go list -f "$module" github.com/zc310/ofd/pkg/reader)
GOOS="$host_os" GOARCH="$host_arch" go run ./scripts/build/compact "$work" "$pdf" "$ofd" "$workspace"
GOWORK="$work/go.work" go "$@"
