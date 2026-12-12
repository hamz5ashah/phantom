package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hamz5ashah/phantom/internal/api"
)

// recorder wraps a ChatFunc and records the tool names and system prompt it was offered.
type recorder struct {
	inner  ChatFunc
	tools  [][]string
	system []string
}

func (r *recorder) chat(ctx context.Context, req *api.ChatRequest, d func(string, string)) (*api.Message, error) {
	var specs []struct {
		Function struct{ Name string } `json:"function"`
	}
	_ = json.Unmarshal(req.Tools, &specs)
	var names []string
	for _, s := range specs {
		names = append(names, s.Function.Name)
	}
	r.tools = append(r.tools, names)
	r.system = append(r.system, req.Messages[0].Content)
	return r.inner(ctx, req, d)
}

func has(list []string, n string) bool {
	for _, x := range list {
		if x == n {
			return true
		}
	}
	return false
}

func TestSwitches(t *testing.T) {
	run := func(cfg Config) *recorder {
		rec := &recorder{inner: scripted(api.Message{Content: "ok"})}
		cfg.Model, cfg.Workspace, cfg.Chat = "m", t.TempDir(), rec.chat
		if _, err := Run(context.Background(), cfg, []api.Message{{Role: "user", Content: "hi"}}); err != nil {
			t.Fatal(err)
		}
		return rec
	}
	all := run(Config{AllowWeb: true})
	for _, n := range []string{"read_file", "write_file", "web_search", "use_skill", "delegate"} {
		if !has(all.tools[0], n) {
			t.Errorf("default run is missing tool %s: %v", n, all.tools[0])
		}
	}
	if !strings.Contains(all.system[0], "code-review") {
		t.Error("skills index missing from system prompt")
	}

	off := run(Config{NoSkills: true, NoSubagents: true})
	if has(off.tools[0], "use_skill") || has(off.tools[0], "delegate") || has(off.tools[0], "web_search") {
		t.Errorf("switched-off tools still offered: %v", off.tools[0])
	}
	if strings.Contains(off.system[0], "Available skills") {
		t.Error("skills listed although switched off")
	}

	some := run(Config{DisabledSkills: []string{"code-review"}})
	if strings.Contains(some.system[0], "- code-review:") || !strings.Contains(some.system[0], "- summarize:") {
		t.Error("per-skill switch not respected")
	}
}

func TestDelegateIsReadOnlyAndCannotNest(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "a.txt"), []byte("data"), 0o644)
	// Main agent delegates (explore); the sub-agent tries to write and to delegate, then reports.
	rec := &recorder{inner: scripted(
		api.Message{ToolCalls: []api.ToolCall{call("delegate", map[string]any{"task": "look around", "type": "explore"})}},
		api.Message{ToolCalls: []api.ToolCall{call("write_file", map[string]any{"path": "x.txt", "content": "no"})}},
		api.Message{Content: "found a.txt"},
		api.Message{Content: "all done"},
	)}
	var events []Event
	msgs, err := Run(context.Background(), Config{Model: "m", Workspace: root, AutoApprove: true, Chat: rec.chat,
		Emit: func(e Event) { events = append(events, e) }}, []api.Message{{Role: "user", Content: "go"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "x.txt")); err == nil {
		t.Fatal("an explore sub-agent must not be able to write files")
	}
	sub := rec.tools[1]
	if has(sub, "write_file") || has(sub, "edit_file") || has(sub, "delegate") || !has(sub, "read_file") {
		t.Errorf("sub-agent tools = %v", sub)
	}
	if !strings.Contains(rec.system[1], "explore sub-agent") {
		t.Error("sub-agent role missing from its prompt")
	}
	var sawPrefixed bool
	for _, e := range events {
		if e.Type == "tool_call" && e.Tool == "↳ write_file" {
			sawPrefixed = true
		}
		if e.Type == "text" && e.Text == "found a.txt" {
			t.Error("sub-agent prose leaked into the main reply")
		}
	}
	if !sawPrefixed {
		t.Error("sub-agent tool use should be shown with a prefix")
	}
	// The sub-agent's report reaches the main agent as the delegate result.
	var got string
	for _, m := range msgs {
		if m.Role == "tool" && m.ToolName == "delegate" {
			got = m.Content
		}
	}
	if got != "found a.txt" {
		t.Errorf("delegate result = %q", got)
	}
}
