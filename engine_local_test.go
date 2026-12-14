//go:build !darwin

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetupNeverDownloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local engine")
	t.Setenv("PHANTOM_LLAMA_SERVER", path)
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	if doSetup(nil) == nil {
		t.Fatal("missing runtime accepted")
	}
	if err := os.WriteFile(path, []byte("local"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{nil, {"--backend", "vulkan"}, {"--backend=cpu"}} {
		if err := doSetup(args); err != nil {
			t.Fatal(err)
		}
	}
	if err := doSetup([]string{"--backend", "unknown"}); err == nil {
		t.Fatal("unexpected backend")
	}
}
