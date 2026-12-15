#!/usr/bin/env bash
# Installs the pinned Hugo release to .bin/hugo after verifying its SHA-256.
# To update: change the version and both hashes, taken from the release's
# hugo_<version>_checksums.txt.
set -euo pipefail

version=0.172.3
linux_sha256=b05a8b1bb32e36b4e87e83b9f3ea26ccb1376c52385b9e9b919ddcf4832ad57f
macos_sha256=c6134da911965a3c6dbddb12be0cc49c8ed778a8768744336a7d693d7d15e10b

case "$(uname -s)/$(uname -m)" in
  Linux/x86_64) asset="hugo_${version}_linux-amd64.tar.gz" sha256=$linux_sha256 ;;
  Darwin/*)     asset="hugo_${version}_darwin-universal.pkg" sha256=$macos_sha256 ;;
  *) echo "No pinned Hugo build for $(uname -s)/$(uname -m)" >&2; exit 1 ;;
esac

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' \
  --output "$tmp/$asset" \
  "https://github.com/gohugoio/hugo/releases/download/v${version}/${asset}"

if command -v sha256sum >/dev/null; then
  actual=$(sha256sum "$tmp/$asset")
else
  actual=$(shasum -a 256 "$tmp/$asset")
fi
if [ "${actual%% *}" != "$sha256" ]; then
  echo "Checksum mismatch for $asset: expected $sha256, got ${actual%% *}" >&2
  exit 1
fi

case "$asset" in
  *.tar.gz) mkdir "$tmp/out" && tar -xzf "$tmp/$asset" -C "$tmp/out" hugo ;;
  *.pkg)    pkgutil --expand-full "$tmp/$asset" "$tmp/out" ;;
esac

binary=$(find "$tmp/out" -type f -name hugo | head -n 1)
[ -n "$binary" ] || { echo "No hugo binary in $asset" >&2; exit 1; }
mkdir -p "$root/.bin"
install -m 755 "$binary" "$root/.bin/hugo"
"$root/.bin/hugo" version
