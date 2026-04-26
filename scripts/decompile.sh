#!/usr/bin/env bash
# scripts/decompile.sh — decompile the vendored Mojang server jar with
# Mojang Mappings applied, into tmp/decompiled/<version>.
#
# Output is GITIGNORED — it is a developer reference only and must
# never be committed. GoBlock's policy: decompiled Mojang code may be
# READ for reference but never copied verbatim.
#
# Run from the repo root after `go run ./tools/vendor-mojang`.

set -euo pipefail

VERSION="${VERSION:-1.21}"
VINEFLOWER_VERSION="${VINEFLOWER_VERSION:-1.10.1}"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
JAR="$ROOT/data/jars/server-$VERSION.jar"
MAP="$ROOT/data/mappings/server-$VERSION.txt"
OUT="$ROOT/tmp/decompiled/$VERSION"
VF_JAR="$ROOT/scripts/vineflower-$VINEFLOWER_VERSION.jar"
VF_URL="https://github.com/Vineflower/vineflower/releases/download/$VINEFLOWER_VERSION/vineflower-$VINEFLOWER_VERSION.jar"

if [ ! -f "$JAR" ]; then
  echo "Missing $JAR — run 'go run ./tools/vendor-mojang' first." >&2
  exit 1
fi
if [ ! -f "$MAP" ]; then
  echo "Missing $MAP — run 'go run ./tools/vendor-mojang' first." >&2
  exit 1
fi

if [ ! -f "$VF_JAR" ]; then
  echo "Downloading Vineflower $VINEFLOWER_VERSION → $VF_JAR"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$VF_URL" -o "$VF_JAR"
  elif command -v wget >/dev/null 2>&1; then
    wget -q "$VF_URL" -O "$VF_JAR"
  else
    echo "Need curl or wget to download Vineflower." >&2
    exit 1
  fi
fi

# 1.18+ ships as a "bundler" jar — the actual server code is at
# META-INF/versions/<version>/server-<version>.jar. Extract it first.
WORK="$(mktemp -d -t goblock-decompile-XXXXXX)"
trap 'rm -rf "$WORK"' EXIT

echo "Extracting bundler contents → $WORK"
( cd "$WORK" && jar xf "$JAR" )

INNER="$(find "$WORK/META-INF/versions" -name "server-*.jar" -type f 2>/dev/null | head -n1 || true)"
if [ -z "$INNER" ]; then
  echo "Bundler layout not found — decompiling outer jar directly."
  INNER="$JAR"
else
  echo "Inner server jar: $INNER"
fi

rm -rf "$OUT"
mkdir -p "$OUT"

echo "Running Vineflower with Mojang mappings (this takes several minutes)…"
java -jar "$VF_JAR" \
  --mapping-file="$MAP" \
  --decompile-inner=true \
  --remove-bridge=true \
  --remove-synthetic=true \
  "$INNER" \
  "$OUT"

echo
echo "Done. Decompiled sources: $OUT"
echo "Reminder: this output is a READ-ONLY reference. Do not copy code verbatim into the repo."
