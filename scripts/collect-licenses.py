#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Collect upstream notices from the pinned Bazel build dependencies."""
from pathlib import Path
import shutil
import sys

source, external, root = map(Path, sys.argv[1:])
destination = root / "third_party" / "licenses"
destination.mkdir(parents=True, exist_ok=True)
files = {
    "mecari": source / "LICENSE",
    "abseil": external / "abseil-cpp+/LICENSE",
    "gloop": external / "gloop+/LICENSE",
    "tcmalloc": external / "tcmalloc+/LICENSE",
    "subako-nlp": external / "subako_nlp+/LICENSE",
    "flatbuffers": external / "flatbuffers+/LICENSE",
    "icu": external / "icu+/LICENSE",
    "libunibreak": external / "libunibreak+/LICENCE",
    "marisa-trie": external / "marisa-trie+/COPYING.md",
    "xxhash": external / "xxhash+/LICENSE",
    "xz": external / "xz+/COPYING",
    "re2": external / "re2+/LICENSE",
    "protobuf": external / "protobuf+/LICENSE",
    "googleapis": external / "googleapis+/LICENSE",
    "grpc": external / "grpc+/LICENSE",
    "utf8-range": external / "protobuf+/third_party/utf8_range/LICENSE",
    "zlib": external / "zlib+/LICENSE",
    "boringssl": external / "boringssl+/LICENSE",
}
emscripten = external / "emsdk++emscripten_deps+emscripten_bin_linux/emscripten"
files["emscripten"] = emscripten / "LICENSE"
for name in ["libcxx", "libcxxabi", "libunwind", "compiler-rt", "llvm-libc"]:
    files[name] = emscripten / "system/lib" / name / "LICENSE.TXT"
files["musl"] = emscripten / "system/lib/libc/musl/COPYRIGHT"
for name, path in files.items():
    shutil.copyfile(path, destination / (name + ".txt"))
