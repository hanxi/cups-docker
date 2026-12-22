#!/usr/bin/env bash
# Keep the per-service overrides and pin every image in the release to one version.
set -euo pipefail
if [[ $# != 2 || ! $1 =~ ^(dev|v[0-9A-Za-z._-]+)$ ]]; then
  echo "Usage: $0 <dev|vX.Y.Z> <output-directory>" >&2
  exit 2
fi
tag=$1
output=$2
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
mkdir -p "$output"
if [[ "$output" -ef "$root" ]]; then
  echo "Use a separate output directory" >&2
  exit 2
fi
for file in "$root"/docker-compose*.yml; do
  # The image workflow builds Web Lite only on development branches.
  if [[ $tag != dev && ${file##*/} == docker-compose.web.lite.yml ]]; then
    continue
  fi
  sed "s/CUPS_WEB_TAG:-dev/CUPS_WEB_TAG:-$tag/g" "$file" > "$output/${file##*/}"
done
