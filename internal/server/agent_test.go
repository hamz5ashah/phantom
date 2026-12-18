package server

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestAgentEndpoint(t *testing.T) {
	hs, srv := newTestServer(t)
	pull := postJSON(t, hs.URL+"/api/pull", map[string]any{"model": "qwen3:0.6b"})
	io.Copy(io.Discard, pull.Body) // wait for the download to finish
	pull.Body.Close()

	resp := postJSON(t, hs.URL+"/api/agent", map[string]any{
		"model":     "qwen3:0.6b",
		"workspace": t.TempDir(),
		"max_steps": 2,
		"monitor":   true,
		"options":   map[string]bool{"cpu_only": true},
		"messages":  []map[string]any{{"role": "user", "content": "hi"}},
	})
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("status %d: %s", resp.StatusCode, b)
	}
	var text strings.Builder
	var calls, results int
	var final, usage map[string]any
	for _, ev := range lines(t, resp.Body) {
		switch ev["type"] {
		case "usage":
			usage = ev
		case "text":
			text.WriteString(ev["text"].(string))
		case "tool_call":
			calls++
			if ev["tool"] != "get_weather" {
				t.Errorf("tool = %v", ev["tool"])
			}
		case "tool_result":
			results++
			if ev["is_error"] != true || !strings.Contains(ev["text"].(string), "unknown tool") {
				t.Errorf("tool_result = %v", ev)
			}
		case "error", "done":
			final = ev
		}
	}
	if running := srv.Runner.Running(); len(running) != 1 || !running[0].Model.CPUOnly {
		t.Fatal("agent ignored CPU-only setting")
	}
	if !strings.Contains(text.String(), "echo: ") {
		t.Errorf("streamed text = %q", text.String())
	}
	if usage["cpu_only"] != true || usage["prompt_eval_count"] != float64(14) || usage["eval_count"] != float64(6) || usage["steps"] != float64(2) {
		t.Errorf("agent usage: %v", usage)
	}
	if calls != 2 || results != 2 {
		t.Errorf("calls=%d results=%d, want 2 and 2 (one per step)", calls, results)
	}
	if final == nil || final["type"] != "error" || !strings.Contains(final["text"].(string), "stopped after 2 steps") {
		t.Errorf("final event = %v", final)
	}
	if msgs, _ := final["messages"].([]any); len(msgs) != 5 { // user + (assistant, tool) x2
		t.Errorf("history length = %d, want 5", len(msgs))
	}
}

func TestAgentValidationAndMisc(t *testing.T) {
	hs, _ := newTestServer(t)
	if r := postJSON(t, hs.URL+"/api/agent", map[string]any{"model": "x"}); r.StatusCode != 400 {
		t.Errorf("missing messages: %d", r.StatusCode)
	}
	r := postJSON(t, hs.URL+"/api/agent", map[string]any{"model": "x", "workspace": "/definitely/not/here", "messages": []map[string]any{{"role": "user", "content": "hi"}}})
	if r.StatusCode != 400 {
		t.Errorf("bad workspace: %d", r.StatusCode)
	}
	if r := postJSON(t, hs.URL+"/api/agent/approve", map[string]any{"id": "nope", "allow": true}); r.StatusCode != 404 {
		t.Errorf("unknown approval: %d", r.StatusCode)
	}
	resp, err := http.Get(hs.URL + "/ui")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(b), "Phantom") || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Errorf("ui: %d, csp=%q", resp.StatusCode, resp.Header.Get("Content-Security-Policy"))
	}
	resp, _ = http.Get(hs.URL + "/api/skills")
	b, _ = io.ReadAll(resp.Body)
	if !strings.Contains(string(b), "code-review") {
		t.Errorf("skills = %s", b)
	}
	// The UI's own origin must be accepted, a foreign one refused.
	req, _ := http.NewRequest("GET", hs.URL+"/api/tags", nil)
	req.Header.Set("Origin", hs.URL)
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 200 {
		t.Errorf("same-origin: %d", resp.StatusCode)
	}
	req.Header.Set("Origin", "https://evil.example")
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 403 {
		t.Errorf("foreign origin: %d", resp.StatusCode)
	}
}
