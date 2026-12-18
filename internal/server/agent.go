package server

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hamz5ashah/phantom/internal/agent"
	"github.com/hamz5ashah/phantom/internal/api"
)

//go:embed ui/index.html ui/desktop.css ui/chat.js ui/models.js ui/monitor.js
var desktop embed.FS

func (s *Server) ui(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	// The page talks to this server only.
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data:; frame-ancestors 'self' vscode-webview: vscode-file:")
	b, _ := desktop.ReadFile("ui/index.html")
	w.Write(b)
}

type agentRequest struct {
	Options      api.Options   `json:"options,omitempty"`
	Monitor      bool          `json:"monitor,omitempty"`
	Model        string        `json:"model"`
	Messages     []api.Message `json:"messages"`
	Workspace    string        `json:"workspace"`
	Auto         bool          `json:"auto"`
	Shell        bool          `json:"shell"`
	Web          bool          `json:"web"`
	MaxSteps     int           `json:"max_steps"`
	Instructions string        `json:"instructions"`
	// Switches: everything is on unless turned off.
	NoSkills       bool     `json:"no_skills"`
	DisabledSkills []string `json:"disabled_skills"`
	NoAgents       bool     `json:"no_agents"`
}

// DefaultWorkspace is used when a client names no folder.
func DefaultWorkspace() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".phantom", "workspace")
}

// agentRun streams an agent run as NDJSON agent.Event lines.
func (s *Server) agentRun(w http.ResponseWriter, r *http.Request) {
	var req agentRequest
	if !readJSON(w, r, &req) {
		return
	}
	if req.Model == "" || len(req.Messages) == 0 {
		writeErr(w, http.StatusBadRequest, errors.New("model and messages are required"))
		return
	}
	if req.Workspace == "" {
		req.Workspace = DefaultWorkspace()
		_ = os.MkdirAll(req.Workspace, 0o755)
	}
	if _, err := agent.NewWorkspace(req.Workspace); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	nd := newNDJSON(w)
	// The agent may invoke several sequential model turns, including delegated
	// work. Streaming counts are cumulative within a turn, not deltas.
	total := tokenUsage{Type: "usage"}
	cfg := agent.Config{
		Model: req.Model, Workspace: req.Workspace, Instructions: req.Instructions,
		AutoApprove: req.Auto, AllowShell: req.Shell, AllowWeb: req.Web, MaxSteps: req.MaxSteps,
		NoSkills: req.NoSkills, DisabledSkills: req.DisabledSkills, NoSubagents: req.NoAgents,
		Chat: func(ctx context.Context, turn *api.ChatRequest, delta func(string, string)) (*api.Message, error) {
			turn.Monitor = req.Monitor
			turn.Options.CPUOnly = req.Options.CPUOnly
			turn.Options.Threads = req.Options.Threads
			turn.Options.GPULayers = req.Options.GPULayers
			return s.agentChat(ctx, turn, delta, func(line api.ChatResponse) {
				if !req.Monitor || line.EvalCount == 0 && line.PromptEvalCount == 0 {
					return
				}
				current := total
				current.CPUOnly = line.CPUOnly
				current.Execution = line.Execution
				current.Steps++
				current.Input += line.PromptEvalCount
				current.Output += line.EvalCount
				current.Duration += line.EvalDuration
				if line.Done {
					total = current
				}
				nd.send(current)
			})
		},
		Emit: func(e agent.Event) { nd.send(e) },
		Approve: func(ctx context.Context, ev agent.Event) (bool, error) {
			ch := make(chan bool, 1)
			s.approvals.Store(ev.ID, ch)
			defer s.approvals.Delete(ev.ID)
			nd.send(ev)
			select {
			case ok := <-ch:
				return ok, nil
			case <-ctx.Done():
				return false, ctx.Err()
			case <-time.After(10 * time.Minute):
				return false, errors.New("approval timed out")
			}
		},
	}
	msgs, err := agent.Run(r.Context(), cfg, req.Messages)
	if err != nil {
		nd.send(agent.Event{Type: "error", Text: err.Error(), Messages: msgs})
		return
	}
	nd.send(agent.Event{Type: "done", Messages: msgs})
}

// agentApprove answers a pending approval request.
func (s *Server) agentApprove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID    string `json:"id"`
		Allow bool   `json:"allow"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	v, ok := s.approvals.Load(req.ID)
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("no pending approval with that id"))
		return
	}
	select {
	case v.(chan bool) <- req.Allow:
	default:
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) skills(w http.ResponseWriter, r *http.Request) {
	ws := r.URL.Query().Get("workspace")
	if ws != "" {
		if _, err := agent.NewWorkspace(ws); err != nil {
			ws = ""
		}
	}
	writeJSON(w, map[string]any{"skills": agent.LoadSkills(ws), "dir": agent.SkillsDir()})
}

type tokenUsage struct {
	Execution string `json:"execution,omitempty"`
	CPUOnly   bool   `json:"cpu_only,omitempty"`
	Steps     int    `json:"steps"`
	Type      string `json:"type"`
	Input     int    `json:"prompt_eval_count"`
	Output    int    `json:"eval_count"`
	Duration  int64  `json:"eval_duration"`
}

// agentChat runs one model turn through this server's own /api/chat handler,
// so loading, GPU offload and templates behave exactly as for any client.
func (s *Server) agentChat(ctx context.Context, req *api.ChatRequest, onDelta func(text, thinking string), onUsage func(api.ChatResponse)) (*api.Message, error) {
	body, _ := json.Marshal(req)
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, "/api/chat", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	pr, pw := io.Pipe()
	defer pr.Close()
	go func() {
		s.chat(&pipeWriter{pw: pw, h: http.Header{}}, hr)
		pw.Close()
	}()
	msg := &api.Message{Role: "assistant"}
	var text strings.Builder
	dec := json.NewDecoder(pr)
	for {
		var line struct {
			api.ChatResponse
			Error string `json:"error"`
		}
		if err := dec.Decode(&line); err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		if line.Error != "" {
			return nil, errors.New(line.Error)
		}
		onUsage(line.ChatResponse)
		if m := line.Message; m != nil {
			text.WriteString(m.Content)
			msg.ToolCalls = append(msg.ToolCalls, m.ToolCalls...)
			onDelta(m.Content, m.Thinking)
		}
	}
	msg.Content = text.String()
	return msg, nil
}

// pipeWriter is an http.ResponseWriter that feeds an io.Pipe.
type pipeWriter struct {
	pw *io.PipeWriter
	h  http.Header
}

func (p *pipeWriter) Header() http.Header         { return p.h }
func (p *pipeWriter) Write(b []byte) (int, error) { return p.pw.Write(b) }
func (p *pipeWriter) WriteHeader(int)             {}
func (p *pipeWriter) Flush()                      {}
