// SPDX-License-Identifier: Apache-2.0

// Package mecari provides Japanese pronunciation and pitch-accent prediction
// using an embedded WebAssembly build of google/mecari and a caller-supplied
// model. It does not require CGO or network access.
package mecari

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"unicode/utf8"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/emscripten"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

//go:embed internal/assets/mecari.wasm.gz
var compressedWasm []byte

const maxModelBytes = 256 << 20

// ErrClosed indicates that an analyzer has been closed.
var ErrClosed = errors.New("mecari: analyzer is closed")

// Analyzer owns a WASM instance and its model. Calls are serialized.
// An Analyzer must not be copied after first use. Use New to construct one.
type Analyzer struct {
	mu      sync.Mutex
	runtime wazero.Runtime
	module  api.Module
}

// Result contains normalized text and tokens mapped to the original input.
type Result struct {
	NormalizedText     string  `json:"normalized_text"`
	HasPitchAccent     bool    `json:"has_pitch_accent"`
	Tokens             []Token `json:"tokens"`
	TrailingWhitespace string  `json:"trailing_whitespace"`
}

// Token is a short-unit word or a verbalized expression.
// Begin and End are UTF-8 byte offsets into the original input, with End exclusive.
type Token struct {
	Surface           string              `json:"surface"`
	NormalizedSurface string              `json:"normalized_surface"`
	LeadingWhitespace string              `json:"leading_whitespace"`
	Begin             uint32              `json:"begin"`
	End               uint32              `json:"end"`
	Parts             []PronunciationPart `json:"parts"`
}

// PronunciationPart contains a reading and optional upstream accent metadata.
// Pitch accent is available only when the supplied model supports it.
type PronunciationPart struct {
	Pronunciation string `json:"pronunciation"`
	HasAccent     bool   `json:"has_accent"`
	PhraseStart   bool   `json:"phrase_start"`
	AccentType    uint8  `json:"accent_type"`
}

// New reads a Mecari model from model, which may contain an uncompressed .bin
// or XZ-compressed .bin.xz file. It reads at most 256 MiB plus one byte to detect
// oversized input. It does not close model or retain it after returning.
// The caller is responsible for interrupting a blocked model.Read if necessary.
// Reuse the analyzer: initialization compiles WASM and loads the model.
func New(ctx context.Context, model io.Reader) (*Analyzer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if model == nil {
		return nil, errors.New("mecari: model reader is nil")
	}
	modelBytes, err := io.ReadAll(io.LimitReader(model, maxModelBytes+1))
	if err != nil {
		return nil, fmt.Errorf("mecari: read model: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(modelBytes) == 0 {
		return nil, errors.New("mecari: model is empty")
	}
	if len(modelBytes) > maxModelBytes {
		return nil, errors.New("mecari: model exceeds 256 MiB")
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressedWasm))
	if err != nil {
		return nil, fmt.Errorf("mecari: open embedded WASM: %w", err)
	}
	wasmBytes, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil {
		return nil, fmt.Errorf("mecari: decompress embedded WASM: %w", err)
	}
	r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithCloseOnContextDone(true).WithMemoryLimitPages(16384))
	a := &Analyzer{runtime: r}
	success := false
	defer func() {
		if !success {
			_ = r.Close(context.Background())
		}
	}()
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, r); err != nil {
		return nil, fmt.Errorf("mecari: instantiate WASI: %w", err)
	}
	compiled, err := r.CompileModule(ctx, wasmBytes)
	if err != nil {
		return nil, fmt.Errorf("mecari: compile: %w", err)
	}
	if _, err := emscripten.InstantiateForModule(ctx, r, compiled); err != nil {
		return nil, fmt.Errorf("mecari: instantiate Emscripten helpers: %w", err)
	}
	a.module, err = r.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().WithStartFunctions("_initialize"))
	if err != nil {
		return nil, fmt.Errorf("mecari: instantiate: %w", err)
	}
	for _, name := range []string{"mecari_alloc", "mecari_free", "mecari_load", "mecari_analyze", "mecari_output_ptr", "mecari_output_len"} {
		if a.module.ExportedFunction(name) == nil {
			return nil, fmt.Errorf("mecari: missing export %s", name)
		}
	}
	if _, err := a.invoke(ctx, "mecari_load", modelBytes); err != nil {
		return nil, err
	}
	success = true
	return a, nil
}

// Analyze predicts readings for valid UTF-8 text. Cancellation during WASM
// execution closes the instance; construct a new Analyzer to continue afterward.
func (a *Analyzer) Analyze(ctx context.Context, text string) (*Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !utf8.ValidString(text) {
		return nil, errors.New("mecari: input is not valid UTF-8")
	}
	if len(text) > 1<<20 {
		return nil, errors.New("mecari: input exceeds the PoC limit of 1 MiB")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a.module == nil || a.module.IsClosed() {
		return nil, ErrClosed
	}
	data, err := a.invoke(ctx, "mecari_analyze", []byte(text))
	if err != nil {
		return nil, err
	}
	var result Result
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("mecari: decode result: %w", err)
	}
	return &result, nil
}

// Close releases the WASM instance and model. It is safe to call repeatedly.
func (a *Analyzer) Close(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.runtime == nil {
		return nil
	}
	err := a.runtime.Close(ctx)
	a.runtime = nil
	a.module = nil
	return err
}

func (a *Analyzer) call(ctx context.Context, name string, args ...uint64) (uint32, error) {
	values, err := a.module.ExportedFunction(name).Call(ctx, args...)
	if err != nil {
		return 0, fmt.Errorf("mecari: %s: %w", name, err)
	}
	if len(values) == 0 {
		return 0, nil
	}
	return uint32(values[0]), nil
}

func (a *Analyzer) invoke(ctx context.Context, name string, input []byte) ([]byte, error) {
	ptr, err := a.call(ctx, "mecari_alloc", uint64(len(input)))
	if err != nil {
		return nil, err
	}
	if ptr == 0 {
		return nil, errors.New("mecari: allocation failed")
	}
	// A cancelled execution destroys the instance, so no guest free is needed then.
	defer func() {
		if !a.module.IsClosed() {
			_, _ = a.call(context.Background(), "mecari_free", uint64(ptr))
		}
	}()
	if !a.module.Memory().Write(ptr, input) {
		return nil, errors.New("mecari: input is outside WASM memory")
	}
	status, err := a.call(ctx, name, uint64(ptr), uint64(len(input)))
	if err != nil {
		return nil, err
	}
	outPtr, err := a.call(ctx, "mecari_output_ptr")
	if err != nil {
		return nil, err
	}
	outLen, err := a.call(ctx, "mecari_output_len")
	if err != nil {
		return nil, err
	}
	data, ok := a.module.Memory().Read(outPtr, outLen)
	if !ok {
		return nil, errors.New("mecari: output is outside WASM memory")
	}
	if status != 0 {
		return nil, fmt.Errorf("mecari: %s: %s", name, data)
	}
	// Copy before another guest call can grow memory or replace the output buffer.
	return append([]byte(nil), data...), nil
}
