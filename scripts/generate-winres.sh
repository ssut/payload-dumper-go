#!/usr/bin/env bash
# Regenerate rsrc_windows_amd64.syso for the given release version.
# Usage: scripts/generate-winres.sh <version>   (e.g. 2.1.3 or v2.1.3)
set -euo pipefail

VERSION="${1#v}"
IFS='.' read -r MAJOR MINOR PATCH BUILD <<< "${VERSION%%[-+]*}"
MAJOR="${MAJOR:-0}"
MINOR="${MINOR:-0}"
PATCH="${PATCH:-0}"
BUILD="${BUILD:-0}"

WINDRES="${WINDRES:-}"
if [ -z "$WINDRES" ]; then
  for cand in x86_64-w64-mingw32-windres llvm-windres windres; do
    if command -v "$cand" >/dev/null 2>&1; then
      WINDRES="$cand"
      break
    fi
  done
fi
if [ -z "$WINDRES" ]; then
  echo "generate-winres: windres not found, keeping checked-in .syso" >&2
  exit 0
fi

cd "$(dirname "$0")/.."
TMP_RC="winres/.version-gen.rc"
trap 'rm -f "$TMP_RC"' EXIT

cat > "$TMP_RC" <<EOF
#define PDG_VER_MAJOR $MAJOR
#define PDG_VER_MINOR $MINOR
#define PDG_VER_PATCH $PATCH
#define PDG_VER_BUILD $BUILD
#define PDG_VERSION_STR "$VERSION"
#include "version.rc"
EOF

"$WINDRES" -O coff -I winres -o rsrc_windows_amd64.syso "$TMP_RC"
