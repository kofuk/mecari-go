// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	mecari "github.com/kofuk/mecari-go"
)

//go:embed assets/mecari_readings.bin.xz
var model []byte

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 2 {
		return fmt.Errorf("usage: mecari TEXT")
	}
	ctx := context.Background()
	analyzer, err := mecari.New(ctx, bytes.NewReader(model))
	if err != nil {
		return err
	}
	defer analyzer.Close(ctx)
	result, err := analyzer.Analyze(ctx, strings.Join(os.Args[1:], " "))
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(result)
}
