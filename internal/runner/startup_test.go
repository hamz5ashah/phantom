package runner

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackendIsolation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Phantom Test")
	if err := os.MkdirAll(filepath.Join(dir, "vulkan"), 0755); err != nil {
		t.Fatal(err)
	}
	name := "libggml-vulkan.so"
	if isWindows {
		name = "ggml-vulkan.dll"
	}
	plugin := filepath.Join(dir, "vulkan", name)
	if err := os.WriteFile(plugin, nil, 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GGML_BACKEND_PATH", "from-parent")
	for _, cpu := range []bool{false, true} {
		cmd := exec.Command(filepath.Join(dir, "llama-server"))
		configureBackend(cmd, cpu)
		if cmd.Dir != dir {
			t.Fatalf("unexpected working directory %q", cmd.Dir)
		}
		var paths []string
		for _, kv := range cmd.Environ() {
			if strings.HasPrefix(kv, "GGML_BACKEND_PATH=") {
				paths = append(paths, strings.TrimPrefix(kv, "GGML_BACKEND_PATH="))
			}
		}
		if cpu && len(paths) != 0 || !cpu && (len(paths) != 1 || paths[0] != plugin) {
			t.Fatalf("cpu=%v, backend paths %v", cpu, paths)
		}
	}
}

func TestStartupCapture(t *testing.T) {
	s := new(startupLog)
	for _, n := range []int{3, logLimit * 2, 100, logLimit - 1} {
		if got, err := s.Write([]byte(strings.Repeat("a", n))); err != nil || got != n {
			t.Fatal(got, err)
		}
	}
	s.Write([]byte("end"))
	if tail := s.finish(); len(tail) != logLimit || !strings.HasSuffix(tail, "end") {
		t.Fatal("missing end of startup log")
	}
	s.Write([]byte("chat"))
	if s.finish() != "" {
		t.Fatal("captured output after startup")
	}
}

func TestLoadDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		log, want string
		retry     bool
	}{
		{"VK_ERROR_OUT_OF_DEVICE_MEMORY", "graphics", true},
		{"failed to allocate buffer", "memory", true},
		{"unknown model architecture: private-data", "architecture", false},
		{"tensor 'output.weight' data is not within the file bounds, model is corrupted or incomplete", "weights", false},
		{"failed to open split 2", "single-file", false},
		{"unrecognized error private-data", "exit code 7", true},
	} {
		e := diagnose(tc.log, 7)
		if e.retry != tc.retry || !strings.Contains(e.Error(), tc.want) || strings.Contains(e.Error(), "private-data") {
			t.Errorf("%q -> %v, retry %t", tc.log, e, e.retry)
		}
	}
}

func TestCanceledBeforeStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := Runner{Binary: "should-not-run"}
	if _, _, err := r.Acquire(ctx, Model{Name: "demo"}, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
