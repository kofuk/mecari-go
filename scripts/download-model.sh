#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
asset=mecari_readings.bin.xz
checksum=2f7ab8d895cc6bf65ac4885303ee4cee5c815306b47f6cbbb361aee460cbe6ca
mkdir -p "$root/cmd/mecari/assets"
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
curl -fL "https://github.com/google/mecari/releases/download/models-20261212/$asset" -o "$tmp"
printf '%s  %s\n' "$checksum" "$tmp" | sha256sum --check
cp "$tmp" "$root/cmd/mecari/assets/$asset"
