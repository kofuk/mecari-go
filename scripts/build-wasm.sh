#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
work=${MECARI_BUILD_DIR:-"$root/.build"}
revision=b4318e17e7324275c690480b051b66405d36da92
mkdir -p "$work"
work=$(cd "$work" && pwd)
source_dir="$work/mecari"
if [[ ! -d "$source_dir/.git" ]]; then
  git init "$source_dir"
  git -C "$source_dir" remote add origin https://github.com/google/mecari.git
  git -C "$source_dir" fetch --depth 1 origin "$revision"
  git -C "$source_dir" checkout --detach FETCH_HEAD
fi
if [[ $(git -C "$source_dir" rev-parse HEAD) != "$revision" ]]; then
  echo "Unexpected upstream revision in $source_dir" >&2
  exit 1
fi
mkdir -p "$source_dir/go_bridge"
cp "$root/wasm/BUILD" "$root/wasm/bridge.cc" "$source_dir/go_bridge/"
if ! git -C "$source_dir" apply --reverse --check "$root/wasm/no-diagnostics.patch" 2>/dev/null; then
  git -C "$source_dir" apply --check "$root/wasm/no-diagnostics.patch"
  git -C "$source_dir" apply "$root/wasm/no-diagnostics.patch"
fi

startup=("--output_user_root=$work/bazel-cache")
if [[ -n ${BAZEL_JAVA_HOME:-} ]]; then
  startup+=("--server_javabase=$BAZEL_JAVA_HOME")
fi
host_flags=(--host_cxxopt=-stdlib=libc++ --host_linkopt=-stdlib=libc++)
if [[ ${MECARI_HOST_STDLIB:-libc++} == libstdc++ ]]; then
  # This opt-in affects native build tools only, not the WASM standard library.
  host_flags=(--host_copt=-DGLOOP_I_ACKNOWLEDGE_THAT_GLOOP_DOES_NOT_SUPPORT_LIBSTDCXX=1)
fi
cd "$source_dir"
export CC=${CC:-clang} CXX=${CXX:-clang++}
"${BAZEL:-bazel}" "${startup[@]}" build --config=opt "${host_flags[@]}" \
  --per_file_copt='external/.*marisa.*@-sDISABLE_EXCEPTION_CATCHING=1' \
  //go_bridge:mecari
gzip -n -9 -c bazel-bin/go_bridge/mecari/bridge.wasm > "$root/internal/assets/mecari.wasm.gz"
external=$("${BAZEL:-bazel}" "${startup[@]}" info output_base)/external
python3 "$root/scripts/collect-licenses.py" "$source_dir" "$external" "$root"
cd "$root"
sha256sum internal/assets/mecari.wasm.gz cmd/mecari/assets/mecari_readings.bin.xz > internal/assets/SHA256SUMS
