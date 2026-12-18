package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Reproduce the desktop flow with a selected, imported GGUF and record every
// engine launch, including launches that exit before serving /health.
func TestModelStartup(t *testing.T) {
	for _, tc := range []struct {
		name, failure, launches, message string
		cpu, both                        bool
	}{
		{"auto fit", "", "auto", "", false, false},
		{"Vulkan failure", "VK_ERROR_OUT_OF_DEVICE_MEMORY", "auto cpu", "", false, false},
		{"early crash", "unexpected exit", "auto cpu", "", false, false},
		{"explicit CPU", "unexpected exit", "cpu", "", true, false},
		{"insufficient memory", "failed to allocate buffer", "auto cpu", "CPU retry both failed", false, true},
		{"unsupported GGUF", "unknown model architecture", "auto", "architecture", false, false},
		{"no repeated CPU retry", "out of memory", "cpu", "memory", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hs, s := newTestServer(t)
			path := filepath.Join(t.TempDir(), "starts")
			t.Setenv("FAKE_STARTS", path)
			t.Setenv("FAKE_EXIT", tc.failure)
			t.Setenv("GGML_BACKEND_PATH", "from-parent")
			if tc.both {
				t.Setenv("FAKE_EXIT_CPU", "1")
			}
			gguf := make([]byte, 100)
			copy(gguf, "GGUF")
			gguf[4], gguf[8], gguf[16] = 3, 1, 1
			resp, err := http.Post(hs.URL+"/api/import?name=example.Q4_K_M.gguf", "application/octet-stream", bytes.NewReader(gguf))
			if err != nil {
				t.Fatal(err)
			}
			var imported struct{ Model string }
			err = json.NewDecoder(resp.Body).Decode(&imported)
			resp.Body.Close()
			if err != nil || imported.Model == "" {
				t.Fatal("import failed", err)
			}
			model, err := s.Store.Get(imported.Model)
			if err != nil {
				t.Fatal(err)
			}
			weights, err := s.Store.WeightsPath(model)
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				resp = postJSON(t, hs.URL+"/api/chat", map[string]any{
					"model": imported.Model, "monitor": true,
					"options":  map[string]bool{"cpu_only": tc.cpu},
					"messages": []map[string]string{{"role": "user", "content": "hello"}},
				})
				body, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil || strings.Contains(string(body), weights) {
					t.Fatal("invalid response", err)
				}
				if tc.message != "" {
					if resp.StatusCode != 500 || !strings.Contains(string(body), tc.message) || len(s.Runner.Running()) != 0 {
						t.Fatalf("unexpected load error: %s", body)
					}
					break
				}
				events := lines(t, bytes.NewReader(body))
				if resp.StatusCode != 200 || len(events) == 0 || events[len(events)-1]["done"] != true {
					t.Fatalf("no reply: %s", body)
				}
				reported, _ := events[len(events)-1]["cpu_only"].(bool)
				if reported != strings.HasSuffix(tc.launches, "cpu") {
					t.Fatal("monitor did not reflect the active mode")
				}
				loaded := s.Runner.Running()
				if len(loaded) != 1 || loaded[0].CPUOnly != strings.HasSuffix(tc.launches, "cpu") {
					t.Fatalf("wrong loaded model: %+v", loaded)
				}
			}
			var want string
			for _, mode := range strings.Fields(tc.launches) {
				want += mode + " 1 " + weights + "\n"
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != want {
				t.Fatalf("starts %q, want %q (%v)", got, want, err)
			}
		})
	}
}

func TestPerformanceOptions(t *testing.T) {
	hs, s := newTestServer(t)
	name, err := s.saveImport("test", strings.NewReader("fake weights"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		cpu, monitor bool
		want         string
	}{{false, true, "GPU · 253 MiB · 1 thread"}, {false, false, ""}, {true, true, "CPU only"}} {
		res := postJSON(t, hs.URL+"/api/chat", map[string]any{
			"model": name, "monitor": tc.monitor, "stream": false,
			"options":  map[string]any{"num_thread": 1, "gpu_layers": 2, "cpu_only": tc.cpu},
			"messages": []map[string]string{{"role": "user", "content": "hello"}},
		})
		var item struct{ Execution string }
		err := json.NewDecoder(res.Body).Decode(&item)
		res.Body.Close()
		if err != nil || res.StatusCode != 200 || item.Execution != tc.want {
			t.Fatalf("%+v: %v %v %v", tc, item, err, res.Status)
		}
		loaded := s.Runner.Running()
		if len(loaded) != 1 || loaded[0].CPUOnly != tc.cpu || loaded[0].Model.Threads != 1 {
			t.Fatal(loaded)
		}
	}
}
