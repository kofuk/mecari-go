// SPDX-License-Identifier: Apache-2.0
// Command filemodel reads a model from disk without embedding any model data.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	mecari "github.com/kofuk/mecari-go"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 3 {
		return fmt.Errorf("usage: filemodel MODEL.bin[.xz] TEXT")
	}
	model, err := os.Open(os.Args[1])
	if err != nil {
		return err
	}
	ctx := context.Background()
	analyzer, err := mecari.New(ctx, model)
	_ = model.Close()
	if err != nil {
		return err
	}
	defer analyzer.Close(ctx)
	result, err := analyzer.Analyze(ctx, strings.Join(os.Args[2:], " "))
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}
