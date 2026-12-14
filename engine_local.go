//go:build !darwin

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/hamz5ashah/phantom/internal/runner"
)

// Desktop packages never install an engine at run time. Older launchers may
// still pass a backend to setup. The package contains both CPU and Vulkan.
func enginePath(backend string) (string, error) {
	if backend != "" && backend != "cpu" && backend != "vulkan" {
		return "", fmt.Errorf("the desktop package supports CPU and Vulkan, not %q", backend)
	}
	dir := os.Getenv("PHANTOM_RUNTIME")
	if dir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, ".phantom", "runtime")
		}
	}
	bin := runner.FindBinary(dir)
	if fi, err := os.Stat(bin); err != nil || !fi.Mode().IsRegular() {
		return "", fmt.Errorf("Phantom's engine is missing. Repair the installation or extract the complete archive, including the runtime folder")
	}
	return bin, nil
}
