#!/bin/bash
# build.sh — cross-platform release build for hydro-cli
#
# Produces fully static binaries (CGO disabled) under:
#   dist/<GOOS>_<GOARCH>/hydro-cli[.exe]
#
# The build version is derived from git and embedded into the binary via
# -ldflags "-X main.version=...". Run `hydro-cli --version` to inspect it.
set -euo pipefail

export CGO_ENABLED=0
export GO111MODULE=on

APP_NAME="hydro-cli"

# Derive a version string from git; fall back to "dev" outside a repo or
# when git is unavailable.
if VERSION="$(git describe --tags --always --dirty 2>/dev/null)" && [ -n "$VERSION" ]; then
  :
else
  VERSION="dev"
fi

# Reproducible, stripped binaries with the version embedded.
LDFLAGS="-s -w -X main.version=${VERSION}"

# Target platforms. Override by exporting HYDRO_BUILD_PLATFORMS as a
# space-separated list, e.g. "linux/amd64 darwin/arm64".
if [ -n "${HYDRO_BUILD_PLATFORMS:-}" ]; then
  read -ra PLATFORMS <<< "$HYDRO_BUILD_PLATFORMS"
else
  PLATFORMS=(
    "windows/amd64"
    "linux/amd64"
    "darwin/amd64"
    "darwin/arm64"
  )
fi

echo "🚀 Building ${APP_NAME} (version: ${VERSION})"

failed=0
for PLATFORM in "${PLATFORMS[@]}"; do
  GOOS="${PLATFORM%/*}"
  GOARCH="${PLATFORM#*/}"

  OUT_DIR="dist/${GOOS}_${GOARCH}"
  mkdir -p "$OUT_DIR"

  OUTPUT="${OUT_DIR}/${APP_NAME}"
  if [ "$GOOS" = "windows" ]; then
    OUTPUT="${OUTPUT}.exe"
  fi

  echo "  → ${GOOS}/${GOARCH}"
  if ! GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath -ldflags "$LDFLAGS" -o "$OUTPUT" main.go; then
    echo "  ❌ failed: ${GOOS}/${GOARCH}"
    failed=1
    continue
  fi
  echo "  ✅ ${OUTPUT}"
done

if [ "$failed" -ne 0 ]; then
  echo "❌ Some platforms failed to build."
  exit 1
fi

echo "🎉 Build complete. Artifacts in dist/<os>_<arch>/"
