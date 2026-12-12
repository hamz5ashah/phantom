package agent

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/hamz5ashah/phantom/internal/api"
)

func call(name string, args map[string]any) api.ToolCall {
	var tc api.ToolCall
	tc.Function.Name, tc.Function.Arguments = name, args
	return tc
}

// scripted returns a ChatFunc that plays the given assistant replies in order.
func scripted(replies ...api.Message) ChatFunc {
	i := 0
	return func(_ context.Context, _ *api.ChatRequest, onDelta func(string, string)) (*api.Message, error) {
		r := replies[i]
		i++
		if r.Content != "" {
			onDelta(r.Content, "")
		}
		return &r, nil
	}
}

func TestWorkspaceConfinement(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	ws, err := NewWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"../x", "a/../../x", outside, filepath.Join(outside, "f.txt")} {
		if _, err := ws.Resolve(p); err == nil {
			t.Errorf("Resolve(%q) should be rejected", p)
		}
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
			t.Fatal(err)
		}
		if _, err := ws.Resolve("link/secret.txt"); err == nil {
			t.Error("symlink escape should be rejected")
		}
	}
	if p, err := ws.Resolve("new/dir/file.txt"); err != nil || !strings.HasPrefix(p, ws.Root) {
		t.Errorf("new nested path should resolve inside the workspace, got %q, %v", p, err)
	}
}

func TestEditAndReadTools(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "a.txt"), []byte("hello world\nhello again\n"), 0o644)
	ws, _ := NewWorkspace(root)
	tools := map[string]Tool{}
	for _, tl := range fileTools(ws, false) {
		tools[tl.Name] = tl
	}
	if _, ok := tools["run_command"]; ok {
		t.Fatal("run_command must be off by default")
	}
	ctx := context.Background()
	if _, err := tools["edit_file"].Run(ctx, map[string]any{"path": "a.txt", "old_text": "hello", "new_text": "bye"}); err == nil {
		t.Error("ambiguous edit should fail")
	}
	if _, err := tools["edit_file"].Run(ctx, map[string]any{"path": "a.txt", "old_text": "hello world", "new_text": "bye world"}); err != nil {
		t.Fatal(err)
	}
	out, err := tools["read_file"].Run(ctx, map[string]any{"path": "a.txt"})
	if err != nil || !strings.Contains(out, "1\tbye world") {
		t.Errorf("read_file = %q, %v", out, err)
	}
	out, _ = tools["search_files"].Run(ctx, map[string]any{"pattern": "again"})
	if !strings.Contains(out, "a.txt:2:") {
		t.Errorf("search_files = %q", out)
	}
}

func TestRunApprovalFlow(t *testing.T) {
	for _, tc := range []struct {
		name    string
		auto    bool
		approve bool
		written bool
	}{{"approved", false, true, true}, {"denied", false, false, false}, {"auto", true, false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			asked := 0
			var events []Event
			cfg := Config{
				Model: "m", Workspace: root, AutoApprove: tc.auto,
				Chat: scripted(
					api.Message{ToolCalls: []api.ToolCall{call("write_file", map[string]any{"path": "out.txt", "content": "hi"})}},
					api.Message{Content: "done"},
				),
				Approve: func(_ context.Context, ev Event) (bool, error) { asked++; return tc.approve, nil },
				Emit:    func(e Event) { events = append(events, e) },
			}
			msgs, err := Run(context.Background(), cfg, []api.Message{{Role: "user", Content: "write it"}})
			if err != nil {
				t.Fatal(err)
			}
			_, statErr := os.Stat(filepath.Join(root, "out.txt"))
			if (statErr == nil) != tc.written {
				t.Errorf("file written = %v, want %v", statErr == nil, tc.written)
			}
			if tc.auto && asked != 0 {
				t.Error("auto mode must not ask")
			}
			if !tc.auto && asked != 1 {
				t.Errorf("asked %d times, want 1", asked)
			}
			if last := msgs[len(msgs)-1]; last.Content != "done" {
				t.Errorf("last message = %+v", last)
			}
		})
	}
}

func TestRunStepLimitAndUnknownTool(t *testing.T) {
	loop := make([]api.Message, 5)
	for i := range loop {
		loop[i] = api.Message{ToolCalls: []api.ToolCall{call("nope", nil)}}
	}
	cfg := Config{Model: "m", Workspace: t.TempDir(), MaxSteps: 3, Chat: scripted(loop...)}
	msgs, err := Run(context.Background(), cfg, []api.Message{{Role: "user", Content: "x"}})
	if err == nil || !strings.Contains(err.Error(), "stopped after 3 steps") {
		t.Fatalf("err = %v", err)
	}
	if got := msgs[2]; got.Role != "tool" || !strings.Contains(got.Content, "unknown tool") {
		t.Errorf("tool message = %+v", got)
	}
}

func TestSkills(t *testing.T) {
	skills := t.TempDir()
	t.Setenv("PHANTOM_SKILLS", skills)
	os.MkdirAll(filepath.Join(skills, "greet"), 0o755)
	os.WriteFile(filepath.Join(skills, "greet", "SKILL.md"), []byte("---\nname: greet\ndescription: Say hello nicely.\n---\n# Greet\nSay hello.\n"), 0o644)
	var got *Skill
	for _, s := range LoadSkills("") {
		if s.Name == "greet" {
			s := s
			got = &s
		}
	}
	if got == nil || got.Description != "Say hello nicely." || !strings.HasPrefix(got.Body, "# Greet") || got.Source != "user" {
		t.Fatalf("greet skill = %+v", got)
	}
	names := ""
	for _, s := range LoadSkills("") {
		names += s.Name + " "
	}
	if !strings.Contains(names, "code-review") {
		t.Errorf("built-in skills missing: %s", names)
	}
}

func TestBlockedIPs(t *testing.T) {
	for ip, want := range map[string]bool{"127.0.0.1": true, "10.1.2.3": true, "192.168.0.9": true, "169.254.169.254": true, "::1": true, "8.8.8.8": false, "1.1.1.1": false} {
		if got := blockedIP(net.ParseIP(ip)); got != want {
			t.Errorf("blockedIP(%s) = %v", ip, got)
		}
	}
	if _, err := fetchURL(context.Background(), "http://127.0.0.1:1/"); err == nil {
		t.Error("fetching loopback must fail")
	}
}

func TestHTMLToText(t *testing.T) {
	got := htmlToText(`<html><style>x{}</style><h1>Title</h1><p>Hello &amp; <b>world</b></p><script>evil()</script></html>`)
	if got != "Title\nHello & world" {
		t.Errorf("htmlToText = %q", got)
	}
}
