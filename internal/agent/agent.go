package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/hamz5ashah/phantom/internal/api"
)

// ChatFunc runs one model turn. It streams text and thinking through onDelta
// and returns the finished assistant message (including any tool calls).
type ChatFunc func(ctx context.Context, req *api.ChatRequest, onDelta func(text, thinking string)) (*api.Message, error)

// Event is what a run reports to its client (CLI, web UI, editor extension).
type Event struct {
	Type     string         `json:"type"` // text, thinking, tool_call, tool_result, approval, done, error
	Text     string         `json:"text,omitempty"`
	ID       string         `json:"id,omitempty"`
	Tool     string         `json:"tool,omitempty"`
	Args     map[string]any `json:"args,omitempty"`
	IsError  bool           `json:"is_error,omitempty"`
	Messages []api.Message  `json:"messages,omitempty"`
}

// Config describes one agent run.
type Config struct {
	Model        string
	Workspace    string
	Instructions string // extra standing instructions from the client
	AutoApprove  bool   // run mutating tools without asking
	AllowShell   bool   // offer run_command
	AllowWeb     bool   // offer web_search and fetch_url
	MaxSteps     int
	Options      api.Options

	NoSkills       bool     // do not offer skills at all
	DisabledSkills []string // skills switched off by name
	NoSubagents    bool     // do not offer the delegate tool

	// set only for sub-agents
	readOnly bool
	role     string
	depth    int

	Chat ChatFunc
	// Approve is asked before each mutating tool call. Required unless AutoApprove.
	Approve func(ctx context.Context, ev Event) (bool, error)
	Emit    func(Event)
}

const basePrompt = `You are Phantom, a helpful assistant running on the user's own computer. You can work with files in the workspace folder and, when the tools are available, search the web.

How to work:
- Look before you change anything: list_dir, search_files and read_file first.
- Make the smallest change that does the job. Prefer edit_file over rewriting a whole file.
- After a change, say briefly what you did. Never claim to have changed a file unless a tool call succeeded.
- If a tool returns an error, read it and try a different approach instead of repeating the same call.
- When the user's request matches a skill, call use_skill with its name and follow the instructions it returns.
- For a big, self-contained investigation or plan, call delegate so the work happens in a fresh context, then use its report.
- Answer directly when no tool is needed.`

// Run executes the agent loop for history (which ends with the user's new
// message) and returns the updated history without the system prompt.
func Run(ctx context.Context, cfg Config, history []api.Message) ([]api.Message, error) {
	if cfg.Chat == nil {
		return history, errors.New("agent: no model connection")
	}
	emit := cfg.Emit
	if emit == nil {
		emit = func(Event) {}
	}
	ws, err := NewWorkspace(cfg.Workspace)
	if err != nil {
		return history, err
	}
	var skills []Skill
	if !cfg.NoSkills {
		skills = enabledSkills(LoadSkills(ws.Root), cfg.DisabledSkills)
	}
	tools := fileTools(ws, cfg.AllowShell)
	if cfg.AllowWeb {
		tools = append(tools, webTools()...)
	}
	if cfg.readOnly {
		tools = readOnlyTools(tools)
	}
	if len(skills) > 0 {
		tools = append(tools, skillTool(skills))
	}
	if !cfg.NoSubagents && cfg.depth == 0 {
		tools = append(tools, delegateTool(cfg))
	}
	byName := map[string]Tool{}
	var specs []map[string]any
	for _, t := range tools {
		byName[t.Name] = t
		specs = append(specs, t.spec())
	}
	specJSON, _ := json.Marshal(specs)
	system := systemPrompt(cfg, ws, skills)

	max := cfg.MaxSteps
	if max <= 0 {
		max = 12
	}
	msgs := append([]api.Message{}, history...)
	for step := 0; step < max; step++ {
		stream := true
		req := &api.ChatRequest{
			Model:    cfg.Model,
			Messages: append([]api.Message{{Role: "system", Content: system}}, msgs...),
			Tools:    specJSON,
			Stream:   &stream,
			Options:  cfg.Options,
		}
		reply, err := cfg.Chat(ctx, req, func(text, thinking string) {
			if thinking != "" {
				emit(Event{Type: "thinking", Text: thinking})
			}
			if text != "" {
				emit(Event{Type: "text", Text: text})
			}
		})
		if err != nil {
			return msgs, err
		}
		reply.Role = "assistant"
		reply.Thinking = "" // keep the context small
		msgs = append(msgs, *reply)
		if len(reply.ToolCalls) == 0 {
			return msgs, nil
		}
		for _, tc := range reply.ToolCalls {
			name, args := tc.Function.Name, tc.Function.Arguments
			if args == nil {
				args = map[string]any{}
			}
			id := newID()
			emit(Event{Type: "tool_call", ID: id, Tool: name, Args: args})
			result, isErr := callTool(ctx, cfg, byName, name, args, id)
			emit(Event{Type: "tool_result", ID: id, Tool: name, Text: clip(result), IsError: isErr})
			msgs = append(msgs, api.Message{Role: "tool", ToolName: name, Content: result})
		}
		if ctx.Err() != nil {
			return msgs, ctx.Err()
		}
	}
	return msgs, fmt.Errorf("stopped after %d steps without finishing; send a message to continue", max)
}

func callTool(ctx context.Context, cfg Config, tools map[string]Tool, name string, args map[string]any, id string) (string, bool) {
	t, ok := tools[name]
	if !ok {
		return "error: unknown tool " + name, true
	}
	if t.Mutating && !cfg.AutoApprove {
		if cfg.Approve == nil {
			return "error: this action needs approval and no approver is available", true
		}
		allowed, err := cfg.Approve(ctx, Event{Type: "approval", ID: id, Tool: name, Args: args})
		if err != nil {
			return "error: " + err.Error(), true
		}
		if !allowed {
			return "The user declined this action. Do not retry it; ask what they would like instead.", true
		}
	}
	out, err := t.Run(ctx, args)
	if err != nil {
		return "error: " + err.Error(), true
	}
	return out, false
}

func skillTool(skills []Skill) Tool {
	return Tool{
		Name: "use_skill", Description: "Load the instructions of a skill (a reusable workflow) by name.",
		Props:    map[string]any{"name": prop("string", "Skill name from the skills list")},
		Required: []string{"name"},
		Run: func(_ context.Context, a map[string]any) (string, error) {
			for _, s := range skills {
				if s.Name == strArg(a, "name") {
					out := s.Body
					if s.Dir != "" {
						out += "\n\n(Skill folder: " + s.Dir + ")"
					}
					return out, nil
				}
			}
			return "", fmt.Errorf("no skill named %q", strArg(a, "name"))
		},
	}
}

func systemPrompt(cfg Config, ws *Workspace, skills []Skill) string {
	var sb strings.Builder
	sb.WriteString(basePrompt)
	fmt.Fprintf(&sb, "\n\nWorkspace folder: %s\nPaths you pass to tools are relative to it. You cannot access files outside it.", ws.Root)
	if len(skills) > 0 {
		sb.WriteString("\n\nAvailable skills (load one with use_skill):")
		for _, s := range skills {
			fmt.Fprintf(&sb, "\n- %s: %s", s.Name, s.Description)
		}
	}
	if in := LoadInstructions(ws.Root); in != "" {
		sb.WriteString("\n\nThe user's standing instructions:\n" + in)
	}
	if cfg.Instructions != "" {
		sb.WriteString("\n\nCustom instructions for this chat:\n" + cfg.Instructions)
	}
	if cfg.role != "" {
		sb.WriteString("\n\n" + cfg.role)
	}
	return sb.String()
}

func clip(s string) string {
	if len(s) > 4000 {
		return s[:4000] + "\n... (clipped in display; the model saw the full result)"
	}
	return s
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
