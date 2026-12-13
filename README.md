# mecari-go

A proof of concept for calling [google/mecari](https://github.com/google/mecari)
from Go using [wazero](https://github.com/tetratelabs/wazero).

The library embeds only the vendored WASM module (gzip-compressed) and ICU data.
Models are supplied through an `io.Reader`; no default model is linked into
applications importing this package. The example CLI in `cmd/mecari` embeds the
readings model and passes a `bytes.Reader` to the library.

Consumers do not need CGO, a C++ compiler, or network access at runtime. Models
can come from a file, the application's own `go:embed`, or another reader. C++ and
Emscripten are needed only to rebuild the WASM asset.

## Usage

```go
model, err := os.Open("mecari_readings.bin.xz")
if err != nil {
    return err
}
defer model.Close()

ctx := context.Background()
analyzer, err := mecari.New(ctx, model)
if err != nil {
    return err
}
defer analyzer.Close(ctx)

result, err := analyzer.Analyze(ctx, "東京")
if err != nil {
    return err
}
for _, token := range result.Tokens {
    for _, part := range token.Parts {
        fmt.Println(token.Surface, part.Pronunciation) // Output: 東京 とうきょう
    }
}
```

Import the package as `github.com/kofuk/mecari-go`. `New` accepts uncompressed
`.bin` or XZ-compressed `.bin.xz` models, reads them completely with a 256 MiB
input limit, and does not close or retain the reader. If a reader can block, its
owner must arrange cancellation of that read. The WASM decoder also limits
decompressed model data to 256 MiB.

For application-owned embedded models, pass `bytes.NewReader(modelBytes)`. See
[`cmd/mecari/main.go`](cmd/mecari/main.go) for that pattern, or
[`examples/filemodel`](examples/filemodel) for a CLI with no embedded model.

```sh
CGO_ENABLED=0 go run ./cmd/mecari '今日はいい天気です。'
CGO_ENABLED=0 go run ./examples/filemodel /path/to/mecari_prons_pitch.bin.xz '東京は晴れです。'
CGO_ENABLED=0 go test ./...
CGO_ENABLED=0 go test -run '^$' -bench BenchmarkAnalyze -benchmem
```

Reuse an analyzer: initialization compiles WASM and decompresses the model.
Concurrent calls on one analyzer are serialized. Each additional analyzer owns
another WASM memory and model. `Close` releases those resources.
Cancellation during guest execution closes that instance; create a new analyzer
before using it again. The PoC limits guest memory to 1 GiB and input to 1 MiB.

`Token.Begin` and `Token.End` are UTF-8 byte offsets into the original input.
Tokens preserve the original surface; normalization is exposed separately.
`LeadingWhitespace` and `TrailingWhitespace` preserve whitespace around tokens.
Readings are hiragana and may include upstream special pronunciation markers.
The CLI's readings model does not predict pitch accents; supply a `*_pitch`
model to enable them. Mecari is not a
part-of-speech morphological analyzer.

## Embedded assets

- Mecari source: `b4318e17e7324275c690480b051b66405d36da92`.
- CLI model (not embedded by the library): `cmd/mecari/assets/mecari_readings.bin.xz`.
- Model release: `models-20261212`, `mecari_readings.bin.xz` (about 14.3 MiB).
- Model SHA-256: `2f7ab8d895cc6bf65ac4885303ee4cee5c815306b47f6cbbb361aee460cbe6ca`.
- WASM bridge: [`wasm/bridge.cc`](wasm/bridge.cc), a small C ABI over the upstream
  web demo core. No JavaScript or Embind runtime is used.
- Artifact checksums: [`internal/assets/SHA256SUMS`](internal/assets/SHA256SUMS).

The guest imports only WASI Preview 1 functions and the Emscripten memory-growth
notification supplied by wazero. JavaScript-based exception catching is disabled
for marisa-trie; exceptional failures there abort guest execution instead of
being recovered through JavaScript. Normal Mecari status errors are returned to Go.

The bridge passes pointer/length pairs through WASM linear memory and returns
JSON copied into Go-owned memory. The guest owns the engine and output buffer.
The model loader validates the FlatBuffer and copies it into aligned storage.
The CLI's model expands to 17,265,192 bytes (about 16.5 MiB).
Compressed size is not a prediction of peak RAM usage: decompression, the aligned
copy, ICU initialization, and the runtime require additional memory.

## Rebuilding

Use Linux with Bazel 9.3.3, Clang 22 or newer, libc++ 22 or newer, Git, curl,
Python 3, gzip, and `sha256sum`. Bazel downloads the pinned Emscripten SDK (7.0.5) and
upstream dependencies. A system `emcc` is not used. Allow several minutes and
several gigabytes for the initial build.

```sh
./scripts/download-model.sh
./scripts/build-wasm.sh
CGO_ENABLED=0 go test ./...
sha256sum --check internal/assets/SHA256SUMS
```

`MECARI_BUILD_DIR` changes the build/cache directory (default: `.build`).
`BAZEL_JAVA_HOME` optionally selects a Java runtime for Bazel.
`CC`, `CXX`, and `BAZEL` select build tools.

For hosts without libc++, `MECARI_HOST_STDLIB=libstdc++` opts into Gloop's
unsupported-libstdc++ switch for native build tools only. The WASM module still
uses Emscripten's libc++.

The build script copies the local bridge into an isolated upstream checkout and
applies [`wasm/no-diagnostics.patch`](wasm/no-diagnostics.patch) to disable lattice
diagnostics and visualization JSON. The original sources remain pinned to the
revision above; the patch is kept separately for review. Source and SDK versions are
pinned, but bit-for-bit reproducibility across host toolchains is not promised.

## Validation

The following checks passed with CGO disabled:

- Integration tests passed with a reader of the CLI model: Japanese readings, numeric
  normalization, foreign text, supplementary characters, byte offsets, whitespace,
  JSON escaping, reader errors, invalid input/model rejection, concurrent calls,
  and lifecycle.
- The embedded-model CLI ran outside the repository without external models or network access.
- The file-reader example loaded both an uncompressed readings model and
  `mecari_prons_pitch.bin.xz` from release `models-20261212`; the latter produced
  spoken pronunciations and pitch-accent metadata. This additional model is not
  vendored in the repository.
- Windows/amd64 and macOS/arm64 cross-builds succeeded; execution on those
  platforms has not been tested.
- Eleven reference cases match the original upstream core before the diagnostics
  patch; see [testdata](testdata).

## Binary size

The WASM artifact is committed as `internal/assets/mecari.wasm.gz` and decompressed
with Go's standard library at initialization. The build uses `-O2 -g0`, removes
unused diagnostics, and produces gzip with no filename or timestamp (`gzip -n`).
The CLI model stays byte-for-byte identical to the upstream release.

The optimized WASM is 3,686,822 bytes before gzip and 1,538,122 bytes afterward.
`-Oz` was also evaluated, but increased the compressed payload, so it was not
retained. The unchanged compressed model contributes 14.30 MiB to the example CLI only.
Applications using their own reader do not include that payload; the Go module
download still contains the CLI asset. No executable packer or external runtime is needed.

To build a smaller distribution binary without debug symbol tables:

```sh
CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o mecari ./cmd/mecari
CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o filemodel ./examples/filemodel
```

## PoC limitations

The public API is experimental. Only the example CLI bundles a model; library
users select a compatible model through the reader. Fine-grained kanji alignment
is not exposed. The patched core skips debug lattices and visualization JSON;
those are not part of this API.
A native-versus-WASM differential corpus test has not been run. Production
workloads need application-specific latency and memory measurements. Likely next
optimizations are caching compiled modules and avoiding WASM-side XZ decompression.

## License

Apache-2.0; see [LICENSE](LICENSE). The CLI model is also distributed by
Google under Apache-2.0. Embedded WASM dependencies retain their own licenses;
see [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES) and [third_party/licenses](third_party/licenses).
Preserve the applicable notices when redistributing the embedded assets or
binaries containing them. This project is not an official Google product.
