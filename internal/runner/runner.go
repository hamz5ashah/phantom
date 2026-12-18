// Package runner starts and stops llama.cpp's llama-server, one process per
// loaded model, and unloads idle models.
package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"
)

// Model describes what to load.
type Model struct {
	Name      string
	Weights   string // GGUF file
	Projector string // optional mmproj file for vision models
	Ctx       int    // context length (0 = default)
	Threads   int
	GPULayers int
	CPUOnly   bool   // explicitly disable GPU acceleration
	Embedding bool   // serve embeddings instead of chat
	Pooling   string // embedding pooling override ("mean"); empty = the model's own
}

func (m Model) key() string {
	if m.Embedding {
		return m.Name + "#embed"
	}
	return m.Name
}

// Loaded is a running llama-server for one model.
type Loaded struct {
	Model     Model
	Execution string // model allocation and CPU thread summary
	CPUOnly   bool   // also true after automatic fallback
	URL       string // http://127.0.0.1:<port>
	ExpiresAt time.Time
	cmd       *exec.Cmd
	exited    chan struct{}
	busy      int
}

// Runner manages loaded models.
type Runner struct {
	// Binary is the llama-server executable.
	Binary string
	// MaxLoaded is how many models stay in memory at once (default 1).
	MaxLoaded int
	// DefaultKeepAlive is how long an idle model stays loaded (default 5m).
	DefaultKeepAlive time.Duration
	// ExtraArgs are appended to every llama-server command line.
	ExtraArgs []string
	// Log receives llama-server output (default: discarded).
	Log io.Writer

	mu     sync.Mutex
	loaded map[string]*Loaded
}

// DefaultCtx is the context length when a request does not set num_ctx.
const DefaultCtx = 4096

// Acquire returns a running server for the model, loading it if needed.
// Call the returned release func when the request is finished; keepAlive < 0
// keeps the model loaded until the server stops, 0 unloads it right after.
func (r *Runner) Acquire(ctx context.Context, m Model, keepAlive *time.Duration) (*Loaded, func(), error) {
	if m.Threads < 0 || m.Threads > 128 || m.GPULayers < 0 || m.GPULayers > 256 {
		return nil, nil, errors.New("Choose up to 128 CPU threads and 256 GPU layers, or leave them on Auto.")
	}
	m.Threads = min(m.Threads, runtime.NumCPU())
	if m.CPUOnly {
		m.GPULayers = 0
	}
	if m.Ctx <= 0 {
		m.Ctx = DefaultCtx
	}
	r.mu.Lock()
	if r.loaded == nil {
		r.loaded = map[string]*Loaded{}
	}
	l := r.loaded[m.key()]
	if l != nil && (l.Model != m || l.dead()) {
		if l.busy > 0 && !l.dead() {
			r.mu.Unlock()
			return nil, nil, errors.New("This model is busy. Wait for the current reply before changing load settings.")
		}
		r.stopLocked(l)
		l = nil
	}
	if l == nil {
		r.evictLocked()
		var err error
		if l, err = r.start(ctx, m); err != nil {
			r.mu.Unlock()
			return nil, nil, err
		}
		r.loaded[m.key()] = l
	}
	l.busy++
	r.mu.Unlock()

	release := func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		l.busy--
		ka := r.keepAlive()
		if keepAlive != nil {
			ka = *keepAlive
		}
		switch {
		case ka < 0:
			l.ExpiresAt = time.Time{}
		case ka == 0 && l.busy == 0:
			r.stopLocked(l)
		default:
			l.ExpiresAt = time.Now().Add(ka)
			time.AfterFunc(ka, r.reap)
		}
	}
	return l, release, nil
}

func (r *Runner) keepAlive() time.Duration {
	if r.DefaultKeepAlive != 0 {
		return r.DefaultKeepAlive
	}
	return 5 * time.Minute
}

// evictLocked makes room for one more model.
func (r *Runner) evictLocked() {
	max := r.MaxLoaded
	if max <= 0 {
		max = 1
	}
	for len(r.loaded) >= max {
		var victim *Loaded
		for _, l := range r.loaded {
			if l.busy == 0 && (victim == nil || l.ExpiresAt.Before(victim.ExpiresAt)) {
				victim = l
			}
		}
		if victim == nil {
			return // all busy; run alongside them
		}
		r.stopLocked(victim)
	}
}

func (r *Runner) reap() {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	for _, l := range r.loaded {
		if l.busy == 0 && !l.ExpiresAt.IsZero() && now.After(l.ExpiresAt) {
			r.stopLocked(l)
		}
	}
}

// Running lists loaded models.
func (r *Runner) Running() []Loaded {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Loaded, 0, len(r.loaded))
	for _, l := range r.loaded {
		out = append(out, Loaded{Model: l.Model, Execution: l.Execution, CPUOnly: l.CPUOnly, URL: l.URL, ExpiresAt: l.ExpiresAt})
	}
	return out
}

// Unload stops a model if it is loaded.
func (r *Runner) Unload(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range r.loaded {
		if l.Model.Name == name {
			r.stopLocked(l)
		}
	}
}

// StopAll stops every llama-server.
func (r *Runner) StopAll() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range r.loaded {
		r.stopLocked(l)
	}
}

func (r *Runner) stopLocked(l *Loaded) {
	if r.loaded[l.Model.key()] == l {
		delete(r.loaded, l.Model.key())
	}
	if l.cmd.Process != nil && !l.dead() {
		_ = l.cmd.Process.Kill()
		select {
		case <-l.exited:
		case <-time.After(5 * time.Second):
		}
	}
}

func (l *Loaded) dead() bool {
	select {
	case <-l.exited:
		return true
	default:
		return false
	}
}

func (r *Runner) start(ctx context.Context, m Model) (*Loaded, error) {
	if r.Binary == "" {
		return nil, errors.New("Phantom runtime is missing. Repair the installation")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l, err := r.launch(ctx, m, m.CPUOnly)
	var failure *loadFailure
	if m.CPUOnly || !errors.As(err, &failure) || !failure.retry {
		return l, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.Log != nil {
		fmt.Fprintln(r.Log, "Phantom: retrying the same model on CPU.")
	}
	l, err = r.launch(ctx, m, true)
	if err != nil && ctx.Err() == nil {
		return nil, fmt.Errorf("Automatic loading and the CPU retry both failed. %w", err)
	}
	return l, err
}

func (r *Runner) launch(ctx context.Context, m Model, cpu bool) (*Loaded, error) {
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	// The packaged server runs from the runtime directory.
	weights, err := filepath.Abs(m.Weights)
	if err != nil {
		return nil, err
	}
	args := []string{
		"--model", weights,
		"--host", "127.0.0.1",
		"--port", strconv.Itoa(port),
		"--ctx-size", strconv.Itoa(m.Ctx),
		// Use the chat template inside the GGUF file (tool calls, thinking).
		"--jinja",
	}
	// One chat slot keeps the requested context together. Leave layer
	// placement unset so llama.cpp can fit it to available VRAM.
	if !m.Embedding {
		args = append(args, "--parallel", "1")
	}
	if m.Projector != "" && !m.Embedding {
		proj, err := filepath.Abs(m.Projector)
		if err != nil {
			return nil, err
		}
		args = append(args, "--mmproj", proj)
		if cpu {
			args = append(args, "--no-mmproj-offload")
		}
	}
	if m.Embedding {
		args = append(args, "--embeddings")
		if m.Pooling != "" {
			args = append(args, "--pooling", m.Pooling)
		}
	}
	if m.Threads > 0 {
		args = append(args, "--threads", strconv.Itoa(m.Threads))
	}
	if !cpu && m.GPULayers > 0 {
		args = append(args, "--n-gpu-layers", strconv.Itoa(m.GPULayers))
	}
	args = append(args, r.ExtraArgs...)
	if cpu {
		args = append(args, "--device", "none", "--n-gpu-layers", "0")
		if !m.Embedding {
			args = append(args, "--ubatch-size", "128")
		}
	}
	cmd := exec.Command(r.Binary, args...)
	configureBackend(cmd, cpu)
	if cmd.Dir != "" {
		// The packaged engine lists real tensor allocations at this log level.
		cmd.Args = append(cmd.Args, "--verbosity", "4")
	}
	hideWindow(cmd)
	startup := &startupLog{}
	var logw io.Writer = startup
	if r.Log != nil {
		logw = io.MultiWriter(startup, r.Log)
	}
	cmd.Stdout, cmd.Stderr = logw, logw
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("could not start llama-server: %w", err)
	}
	l := &Loaded{Model: m, CPUOnly: cpu, URL: fmt.Sprintf("http://127.0.0.1:%d", port), cmd: cmd, exited: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(l.exited) }()

	if err := waitHealthy(ctx, l); err != nil {
		_ = cmd.Process.Kill()
		<-l.exited
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, errStartupExit) {
			return nil, diagnose(startup.finish(), cmd.ProcessState.ExitCode())
		}
		return nil, err
	}
	l.Execution = executionSummary(startup.finish(), cpu)
	return l, nil
}

var errStartupExit = errors.New("engine exited during startup")

// waitHealthy polls /health until the model is loaded (llama-server answers
// 503 while loading).
func waitHealthy(ctx context.Context, l *Loaded) error {
	deadline := time.Now().Add(10 * time.Minute)
	client := &http.Client{Timeout: 2 * time.Second}
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-l.exited:
			return errStartupExit
		case <-time.After(200 * time.Millisecond):
		}
		resp, err := client.Get(l.URL + "/health")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
	}
	return fmt.Errorf("timed out loading %s", l.Model.Name)
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// FindBinary prefers explicit overrides, then the packaged engine, legacy
// installations in the user profile, and finally PATH.
func FindBinary(runtimeDir string) string {
	name := "llama-server"
	if isWindows {
		name += ".exe"
	}
	if p := os.Getenv("PHANTOM_LLAMA_SERVER"); p != "" {
		return p
	}
	candidates := []string{}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, joinDir(exe, filepath.Join("runtime", name)), joinDir(exe, name))
	}
	if runtimeDir != "" && os.Getenv("PHANTOM_RUNTIME") != "" {
		candidates = append([]string{filepath.Join(runtimeDir, name)}, candidates...)
	} else if runtimeDir != "" {
		candidates = append(candidates, filepath.Join(runtimeDir, name))
	}
	for _, c := range candidates {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return ""
}
