#!/usr/bin/env bash
set -euo pipefail

usage() {
  echo "Usage: RUN_ID=<run-id> TMPDIR=<run-directory> [SMOKE_CUPS_TRANSPORT=tcp|socket] $0 <cups-image> <web-image> <lite-image>" >&2
  exit 2
}
[[ $# == 3 && ${RUN_ID:-} =~ ^[a-z0-9-]+$ && -d ${TMPDIR:-} ]] || usage
export CUPS_IMAGE=$1 WEB_IMAGE=$2 WEB_LITE_IMAGE=$3

transport=${SMOKE_CUPS_TRANSPORT:-tcp}
case "$transport" in
  tcp) deployment=docker-compose.split.yml ;;
  socket) deployment=docker-compose.socket.yml ;;
  *) usage ;;
esac

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
fixtures="$(cd "$root" && go list -f '{{.Dir}}' github.com/hanxi/docconvert)/testdata"
work=$(mktemp -d "$TMPDIR/split-smoke.XXXXXX")
project="codex-tmp-$RUN_ID-$transport"
compose=(docker compose --project-name "$project" --env-file /dev/null -f "$root/$deployment" -f "$work/smoke.yml")
cleanup() {
  local status=$?
  trap - EXIT
  if (( status != 0 )); then
    "${compose[@]}" logs --tail=60 >&2 || true
  fi
  "${compose[@]}" down --volumes --remove-orphans || status=1
  rm -r -- "$work"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

cat > "$work/smoke.yml" <<EOF
x-run-labels: &run-labels
  com.openai.codex.managed: "true"
  com.openai.codex.run: "$RUN_ID"
services:
  cups:
    labels: *run-labels
  web:
    labels: *run-labels
    ports: !override
      - "127.0.0.1::8080"
networks:
  default:
    labels: *run-labels
volumes:
  cups-agent:
    labels: *run-labels
  web-scans:
    labels: *run-labels
  cups-settings:
    labels: *run-labels
  cups-spool:
    labels: *run-labels
  cups-drivers:
    labels: *run-labels
  web-data:
    labels: *run-labels
  web-uploads:
    labels: *run-labels
EOF

if [[ $transport == socket ]]; then
  # Keep the shared socket volume from the default deployment and isolate hardware and network access.
  cat > "$work/socket.yml" <<EOF
services:
  cups:
    network_mode: !reset null
    privileged: false
    security_opt: !reset []
    device_cgroup_rules: !reset []
    volumes: !override
      - cups-agent:/run/cups-agent
      - cups-settings:/etc/cups
      - cups-drivers:/opt/cups-drivers/data
      - cups-spool:/var/spool/cups
      - cups-run:/run/cups
  web:
    volumes: !override
      - cups-agent:/run/cups-agent:ro
      - web-scans:/scans
      - web-data:/data
      - web-uploads:/uploads
      - cups-run:/run/cups:ro
volumes:
  cups-run:
    labels:
      com.openai.codex.managed: "true"
      com.openai.codex.run: "$RUN_ID"
EOF
  compose+=(-f "$work/socket.yml")
fi

request=(curl --silent --show-error --fail-with-body --max-time 30)
auth=()
verify_runtime() {
  if [[ $2 == web-lite ]]; then
    # scratch has no shell. Check that the embedded Lite program starts.
    "${compose[@]}" exec -T web /cups-web -h 2>&1 | grep 'Usage of /cups-web' >/dev/null
    return
  fi
  "${compose[@]}" exec -T "$1" sh -es -- "$2" <<'SH'
absent_command() {
  if command -v "$1" >/dev/null; then
    printf 'Unexpected runtime executable %s\n' "$1" >&2
    exit 1
  fi
}
absent_command libreoffice
absent_command soffice
absent_command java
test ! -e /ofd-converter.jar
if [ "$1" = cups ]; then
  command -v cupsd >/dev/null
  command -v gs >/dev/null
  test ! -e /cups-web
else
  absent_command cupsd
  absent_command gs
  test -x /cups-web
fi
SH
  printf 'Verified runtime dependencies for %s.\n' "$2"
}

connect_web() {
  local headers session csrf content_type
  base="http://$("${compose[@]}" port web 8080)"
  "${request[@]}" --retry 12 --retry-connrefused --retry-delay 1 "$base/api/version" | jq -e '.version | length > 0' >/dev/null
  headers=$("${request[@]}" --dump-header - --output /dev/null \
    --header 'Content-Type: application/json' --data '{"username":"admin","password":"admin"}' "$base/api/login")
  session=$(sed -nE 's/^set-cookie: (session=[^;]+);.*/\1/ip' <<< "$headers")
  csrf=$(sed -nE 's/^set-cookie: csrf_token=([^;]+);.*/\1/ip' <<< "$headers")
  [[ -n $session && -n $csrf ]]
  auth=(--cookie "$session; csrf_token=$csrf" --header "X-CSRF-Token: $csrf")
  printer=$("${request[@]}" "${auth[@]}" "$base/api/printers" | jq -er '.[] | select(.name == "SmokePDF") | .uri')
  if [[ ${1:-$transport} == socket ]]; then
    [[ $printer == http://localhost:631/printers/SmokePDF ]]
  fi
  local component digest asset
  component=$("${request[@]}" "${auth[@]}" "$base/api/admin/document-component")
  digest=$(jq -er '.sha256 | select(test("^[0-9a-f]{64}$"))' <<< "$component")
  asset="$root/bin/docconvert-$digest.wasm.br"
  test -s "$asset" || { echo "Missing matching WASM component $asset" >&2; return 1; }
  jq -e --arg file "${asset##*/}" '.downloadURL | endswith("/" + $file)' <<< "$component" >/dev/null
  if ! jq -e '.installed' <<< "$component" >/dev/null; then
    [[ $(curl -sS -o /dev/null -w '%{http_code}' "$base/docconvert/docconvert.wasm") == 404 ]]
    "${request[@]}" "${auth[@]}" --header 'Content-Type: application/octet-stream' --data-binary "@$asset" \
      "$base/api/admin/document-component/upload" | jq -e '.installed' >/dev/null
  fi
  "${request[@]}" "${auth[@]}" -X POST "$base/api/document-component/ensure" >/dev/null
  headers=$("${request[@]}" --header 'Accept-Encoding: gzip, br' --dump-header - \
    "$base/docconvert/docconvert.wasm" --output /dev/null)
  grep -Eiq '^content-encoding:[[:space:]]*br[[:space:]]*$' <<< "$headers"
  content_type=$("${request[@]}" --header 'Accept-Encoding: gzip' --write-out '%{content_type}' \
    "$base/docconvert/docconvert.wasm" --output "$work/docconvert.wasm.gz")
  [[ $content_type == application/wasm ]]
  gzip -t "$work/docconvert.wasm.gz"
}

verify_cups_job() {
  local id=${1##*/} spool_file
  [[ $id =~ ^[0-9]+$ ]]
  "${compose[@]}" exec -T cups lpstat -W all -o SmokePDF |
    awk -v job="SmokePDF-$id" '$1 == job {found = 1} END {exit !found}'
  printf -v spool_file '/var/spool/cups/d%05d-001' "$id"
  "${compose[@]}" exec -T -u 0 cups cat "$spool_file" | cmp "$work/prepared.pdf" -
}

submit_pdf() {
  submitted_job=$("${request[@]}" "${auth[@]}" --form "file=@$work/prepared.pdf;type=application/pdf" \
    --form-string "printer=$printer" "$base/api/print" | jq -er 'select(.ok and .pages > 0) | .jobId')
  verify_cups_job "$submitted_job"
}

verify_tcp_to_socket_migration() {
  local original_printer record reprinted_job
  local -a socket_compose=("${compose[@]}")
  cat > "$work/legacy-tcp.yml" <<'YAML'
services:
  web:
    environment:
      CUPS_HOST: cups:631
      CUPS_SOCKET_PATH: ""
YAML
  compose+=(-f "$work/legacy-tcp.yml")
  "${compose[@]}" up --no-deps --wait --wait-timeout 120 --pull never web
  connect_web tcp
  original_printer=$printer
  [[ $original_printer == http://cups:631/printers/SmokePDF ]]
  submit_pdf

  compose=("${socket_compose[@]}")
  "${compose[@]}" up --no-deps --wait --wait-timeout 120 --pull never web
  base="http://$("${compose[@]}" port web 8080)"
  "${request[@]}" --retry 12 --retry-connrefused --retry-delay 1 "${auth[@]}" "$base/api/me" | \
    jq -e '.username == "admin"' >/dev/null
  connect_web socket
  record=$("${request[@]}" "${auth[@]}" "$base/api/print-records" | \
    jq -er --arg printer "$original_printer" --arg job "$submitted_job" \
      '.[] | select(.printerUri == $printer and .jobId == $job) | .id')
  "${request[@]}" "${auth[@]}" "$base/api/print-records/$record/file" | cmp "$work/prepared.pdf" -
  reprinted_job=$("${request[@]}" "${auth[@]}" --header 'Content-Type: application/json' \
    --data "$(jq -cn --arg printer "$original_printer" '{printer: $printer, copies: 1}')" \
    "$base/api/print-records/$record/reprint" | jq -er 'select(.ok) | .jobId')
  [[ $reprinted_job != "$submitted_job" ]]
  verify_cups_job "$reprinted_job"
  echo 'Web preserved and reprinted a TCP print record after switching to the shared CUPS Unix socket.'
}

"${compose[@]}" up --wait --wait-timeout 120 --pull never
verify_runtime cups cups
verify_runtime web web
"${compose[@]}" exec -T cups cupsctl PreserveJobFiles=Yes
export SMOKE_CUPS_CONTAINER
SMOKE_CUPS_CONTAINER=$("${compose[@]}" ps -q cups)
[[ -n $SMOKE_CUPS_CONTAINER ]]
model=$("${compose[@]}" exec -T cups lpinfo -m |
  awk 'tolower($1) ~ /cups-pdf/ && !model {model=$1} END {if (!model) exit 1; print model}')
"${compose[@]}" exec -T cups lpadmin -p SmokePDF -E -v cups-pdf:/ -m "$model"
source="$fixtures/office/plain-text.txt"
connect_web
"${request[@]}" "$base/api/auth/config" | jq -e '.capabilities | .scanning and .driverManagement'
"${request[@]}" "${auth[@]}" "$base/api/admin/drivers" | jq -e '.smb and (.currentArch | length > 0)'
"${request[@]}" "${auth[@]}" --form "file=@$source" "$base/api/convert" --output "$work/prepared.pdf"
[[ $(head -c 5 "$work/prepared.pdf") == '%PDF-' ]]
submit_pdf
echo "Web converted a document and CUPS received the exact PDF over $transport."

if [[ $transport == socket ]]; then
  verify_tcp_to_socket_migration
fi

if [[ -n ${SMOKE_PLAYWRIGHT:-} ]]; then
  node "$root/scripts/release/smoke-browser.mjs" "$base" web "$fixtures"
fi

compose+=(-f "$root/docker-compose.web.lite.yml")
"${compose[@]}" up --wait --wait-timeout 120 --pull never
verify_runtime web web-lite
connect_web
status=$(curl --silent --show-error --max-time 30 --output "$work/rejected.json" --write-out '%{http_code}' \
  "${auth[@]}" --form "file=@$source" --form-string "printer=$printer" "$base/api/print")
[[ $status == 415 ]]
jq -e '.error | contains("prepared PDF")' "$work/rejected.json" >/dev/null
submit_pdf
echo "Web Lite rejected the source document and CUPS received the exact prepared PDF over $transport."

if [[ -n ${SMOKE_PLAYWRIGHT:-} ]]; then
  node "$root/scripts/release/smoke-browser.mjs" "$base" lite "$fixtures"
fi
