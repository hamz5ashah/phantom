package main

import (
	"context"
	"fmt"
	"os"

	"github.com/hamz5ashah/phantom/internal/runner"
	"github.com/hamz5ashah/phantom/internal/setup"
)

// The standalone macOS CLI retains its original setup path.
func enginePath(backend string) (string, error) {
	if backend == "" {
		if bin := runner.FindBinary(setup.RuntimeDir()); bin != "" {
			return bin, nil
		}
	}
	return setup.Install(context.Background(), setup.RuntimeDir(), backend, func(s string) { fmt.Fprintln(os.Stderr, s) })
}
