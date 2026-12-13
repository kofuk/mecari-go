// SPDX-License-Identifier: Apache-2.0
package mecari

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// The model is embedded only in test binaries and the example CLI.
//
//go:embed cmd/mecari/assets/mecari_readings.bin.xz
var testModel []byte

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

func TestModelReaderErrors(t *testing.T) {
	readErr := errors.New("test read failure")
	if _, err := New(context.Background(), failingReader{readErr}); !errors.Is(err, readErr) {
		t.Fatalf("read error was not preserved: %v", err)
	}
	for _, reader := range []io.Reader{nil, strings.NewReader("")} {
		if _, err := New(context.Background(), reader); err == nil {
			t.Fatal("missing model accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := New(ctx, failingReader{readErr}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled initialization: %v", err)
	}
}

func TestEmbeddedAnalyzer(t *testing.T) {
	ctx := context.Background()
	a, err := New(ctx, bytes.NewReader(testModel))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close(ctx) })
	data, err := os.ReadFile("testdata/reference.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Input  string `json:"input"`
		Result Result `json:"result"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, testCase := range cases {
		text := testCase.Input
		t.Run(text, func(t *testing.T) {
			result, err := a.Analyze(ctx, text)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(result, &testCase.Result) {
				t.Fatalf("result differs from the unmodified upstream core: got %+v, want %+v", result, testCase.Result)
			}
			var reconstructed strings.Builder
			var reading strings.Builder
			for _, token := range result.Tokens {
				if token.Begin > token.End || int(token.End) > len(text) {
					t.Fatalf("invalid offsets: %+v", token)
				}
				if text[token.Begin:token.End] != token.Surface {
					t.Fatalf("surface does not match input: %+v", token)
				}
				reconstructed.WriteString(token.LeadingWhitespace)
				reconstructed.WriteString(token.Surface)
				for _, part := range token.Parts {
					reading.WriteString(part.Pronunciation)
				}
			}
			reconstructed.WriteString(result.TrailingWhitespace)
			if reconstructed.String() != text {
				t.Fatalf("reconstructed %q, want %q", reconstructed.String(), text)
			}
			if text == "東京" && reading.String() != "とうきょう" {
				t.Fatalf("reading = %q", reading.String())
			}
			if result.HasPitchAccent {
				t.Fatal("readings model unexpectedly has pitch accent")
			}
		})
	}
	if _, err := a.invoke(ctx, "mecari_load", []byte("invalid model")); err == nil {
		t.Fatal("invalid model accepted")
	}
	if _, err := a.Analyze(ctx, string([]byte{0xff})); err == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
	if _, err := a.Analyze(ctx, strings.Repeat("a", (1<<20)+1)); err == nil {
		t.Fatal("oversized input accepted")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := a.Analyze(cancelled, "東京"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled request: %v", err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := a.Analyze(ctx, "東京"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if err := a.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Analyze(ctx, "東京"); !errors.Is(err, ErrClosed) {
		t.Fatalf("closed request: %v", err)
	}
}

func BenchmarkAnalyze(b *testing.B) {
	ctx := context.Background()
	a, err := New(ctx, bytes.NewReader(testModel))
	if err != nil {
		b.Fatal(err)
	}
	defer a.Close(ctx)
	b.ResetTimer()
	for b.Loop() {
		if _, err := a.Analyze(ctx, "今日はいい天気です。"); err != nil {
			b.Fatal(err)
		}
	}
}
