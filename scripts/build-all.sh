#!/usr/bin/env bash
# Cross-compile latex-host-tui for all supported targets and pack archives.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

APP="${APP:-latex-host-tui}"
DIST="${DIST:-dist}"
VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
COMMIT_SHA="${COMMIT_SHA:-${GITHUB_SHA:-}}"
if [[ -z "$COMMIT_SHA" ]]; then
  COMMIT_SHA="$(git rev-parse HEAD 2>/dev/null || echo unknown)"
fi
SHORT_SHA="${COMMIT_SHA:0:7}"
LDFLAGS="${LDFLAGS:--s -w -X main.version=${VERSION}}"

mkdir -p "$DIST"

targets=(
  "linux amd64"
  "linux arm64"
  "darwin amd64"
  "darwin arm64"
  "windows amd64"
)

# pack binary → archive in DIST. Windows → .zip; others → .tar.gz.
# Leaves the raw binary in place; archive sits beside it.
pack() {
  local goos="$1"
  local binary="$2" # path relative to DIST or absolute under DIST
  local base
  base="$(basename "$binary")"
  local dir
  dir="$(cd "$(dirname "$binary")" && pwd)"

  if [[ "$goos" == "windows" ]]; then
    local archive="${dir}/${base%.exe}.zip"
    rm -f "$archive"
    (
      cd "$dir"
      if command -v zip >/dev/null 2>&1; then
        zip -q -9 "$(basename "$archive")" "$base"
      else
        python3 - "$base" "$(basename "$archive")" <<'PY'
import sys, zipfile
name, out = sys.argv[1], sys.argv[2]
with zipfile.ZipFile(out, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=9) as zf:
    zf.write(name, arcname=name)
PY
      fi
    )
    echo "    packed ${archive}"
  else
    local archive="${dir}/${base}.tar.gz"
    rm -f "$archive"
    (
      cd "$dir"
      tar -czf "$(basename "$archive")" "$base"
    )
    echo "    packed ${archive}"
  fi
}

echo "==> tidy"
GOTOOLCHAIN="${GOTOOLCHAIN:-auto}" go mod tidy

failed=0
for entry in "${targets[@]}"; do
  read -r goos goarch <<<"$entry"
  ext=""
  if [[ "$goos" == "windows" ]]; then
    ext=".exe"
  fi
  out="${DIST}/${APP}-${goos}-${goarch}-${SHORT_SHA}${ext}"
  echo "==> ${goos}/${goarch} → ${out}"
  if ! CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" GOTOOLCHAIN="${GOTOOLCHAIN:-auto}" \
    go build -ldflags "$LDFLAGS" -o "$out" .; then
    echo "!! failed: ${goos}/${goarch}" >&2
    failed=1
    continue
  fi
  pack "$goos" "$out"
done

if [[ "${SKIP_HOST:-}" != "1" ]]; then
  host_os="$(go env GOOS)"
  echo "==> host (${host_os}/$(go env GOARCH)) → ${DIST}/${APP}-${SHORT_SHA}"
  GOTOOLCHAIN="${GOTOOLCHAIN:-auto}" go build -ldflags "$LDFLAGS" -o "${DIST}/${APP}-${SHORT_SHA}" .
  pack "$host_os" "${DIST}/${APP}-${SHORT_SHA}"
fi

echo
echo "Archives:"
ls -lh "${DIST}"/*.{tar.gz,zip} 2>/dev/null || true
echo
echo "Binaries:"
ls -lh "${DIST}/${APP}"* 2>/dev/null | grep -vE '\.(tar\.gz|zip)$' || true

if [[ "$failed" -ne 0 ]]; then
  echo "One or more targets failed." >&2
  exit 1
fi

echo "All targets OK (version ${VERSION}, commit ${SHORT_SHA})."
