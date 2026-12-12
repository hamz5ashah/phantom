package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/hamz5ashah/phantom/internal/agent"
	"github.com/hamz5ashah/phantom/internal/api"
)

const agentUsage = `usage: phantom agent MODEL [flags] [PROMPT]

Chat with a model that can read and edit files in a folder, search the web
and use skills. Without PROMPT it opens an interactive session.

  -d, --dir DIR      Workspace folder the agent may use (default: current folder)
      --auto         Do not ask before editing files or running commands
      --shell        Let the agent run shell commands (asks first unless --auto)
      --no-web       Turn off web search
      --no-skills    Turn off skills
      --no-agents    Turn off sub-agents (the delegate tool)
      --steps N      Maximum tool steps per message (default 12)
`

func agentCmd(args []string) error {
	var model, dir, prompt string
	var auto, shell, noWeb, noSkills, noAgents bool
	steps := 0
	var rest []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "-d", "--dir":
			if i++; i >= len(args) {
				return errors.New(agentUsage)
			}
			dir = args[i]
		case "--auto":
			auto = true
		case "--shell":
			shell = true
		case "--no-web":
			noWeb = true
		case "--no-skills":
			noSkills = true
		case "--no-agents":
			noAgents = true
		case "--steps":
			if i++; i >= len(args) {
				return errors.New(agentUsage)
			}
			fmt.Sscan(args[i], &steps)
		case "-h", "--help":
			fmt.Print(agentUsage)
			return nil
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) < 1 {
		return errors.New(agentUsage)
	}
	model, prompt = rest[0], strings.Join(rest[1:], " ")
	if dir == "" {
		dir, _ = os.Getwd()
	}
	dir, _ = filepath.Abs(dir)
	if err := ensureServer(); err != nil {
		return err
	}
	if resp, err := post("/api/show", map[string]string{"model": model}); err != nil {
		if !strings.Contains(err.Error(), "not found") {
			return err
		}
		if err := pullModel(model); err != nil {
			return err
		}
	} else {
		resp.Body.Close()
	}

	in := bufio.NewReader(os.Stdin)
	var history []api.Message
	turn := func(text string) error {
		history = append(history, api.Message{Role: "user", Content: text})
		resp, err := post("/api/agent", map[string]any{
			"model": model, "messages": history, "workspace": dir,
			"auto": auto, "shell": shell, "web": !noWeb, "max_steps": steps,
			"no_skills": noSkills, "no_agents": noAgents,
		})
		if err != nil {
			history = history[:len(history)-1]
			return err
		}
		defer resp.Body.Close()
		dec := json.NewDecoder(resp.Body)
		thinking := false
		for {
			var ev agent.Event
			if err := dec.Decode(&ev); err == io.EOF {
				return nil
			} else if err != nil {
				return err
			}
			if thinking && ev.Type != "thinking" {
				fmt.Print("\x1b[0m\n")
				thinking = false
			}
			switch ev.Type {
			case "thinking":
				if !thinking {
					fmt.Print("\x1b[2m")
					thinking = true
				}
				fmt.Print(ev.Text)
			case "text":
				fmt.Print(ev.Text)
			case "tool_call":
				fmt.Printf("\n\x1b[36m▸ %s\x1b[0m %s\n", ev.Tool, briefArgs(ev.Args))
			case "approval":
				fmt.Printf("\x1b[33m? Allow %s %s [y/N] \x1b[0m", ev.Tool, briefArgs(ev.Args))
				ans, _ := in.ReadString('\n')
				ok := strings.HasPrefix(strings.ToLower(strings.TrimSpace(ans)), "y")
				if r, err := post("/api/agent/approve", map[string]any{"id": ev.ID, "allow": ok}); err == nil {
					r.Body.Close()
				}
			case "tool_result":
				first, _, _ := strings.Cut(strings.TrimSpace(ev.Text), "\n")
				if len(first) > 100 {
					first = first[:100] + "…"
				}
				colour := "2"
				if ev.IsError {
					colour = "31"
				}
				fmt.Printf("\x1b[%sm  %s\x1b[0m\n", colour, first)
			case "done":
				history = ev.Messages
				fmt.Println()
				return nil
			case "error":
				if len(ev.Messages) > 0 {
					history = ev.Messages
				}
				fmt.Println()
				return errors.New(ev.Text)
			}
		}
	}

	if prompt != "" {
		return turn(prompt)
	}
	fmt.Printf("Phantom agent · %s · workspace %s\nType /exit to quit, /clear to start over.\n", model, dir)
	for {
		fmt.Print("\n> ")
		line, err := in.ReadString('\n')
		line = strings.TrimSpace(line)
		switch line {
		case "":
			if err != nil {
				return nil
			}
			continue
		case "/exit", "/quit":
			return nil
		case "/clear":
			history = nil
			fmt.Println("Cleared.")
			continue
		}
		if e := turn(line); e != nil {
			fmt.Fprintln(os.Stderr, "Error:", e)
		}
		if err != nil {
			return nil
		}
	}
}

func briefArgs(a map[string]any) string {
	var parts []string
	for _, k := range []string{"path", "pattern", "query", "url", "command"} {
		if v, ok := a[k].(string); ok {
			parts = append(parts, v)
		}
	}
	if len(parts) == 0 && len(a) > 0 {
		b, _ := json.Marshal(a)
		return string(b)
	}
	s := strings.Join(parts, " ")
	if len(s) > 120 {
		s = s[:120] + "…"
	}
	return s
}

// uiCmd opens the web UI in a browser (or an app-style window with --app).
func uiCmd(args []string) error {
	appMode := false
	for _, a := range args {
		if a == "--app" {
			appMode = true
		}
	}
	url := baseURL() + "/ui"
	if !reachable() {
		errc := make(chan error, 1)
		go func() { errc <- serve() }()
		// The first start may download llama.cpp, so allow a few minutes.
		for i := 0; i < 3000 && !reachable(); i++ {
			select {
			case err := <-errc:
				return err
			default:
			}
			sleep100()
		}
		fmt.Fprintln(os.Stderr, "Phantom UI at", url, "(Ctrl+C to stop)")
		defer func() { signalWait() }()
	}
	return openUI(url, appMode)
}

func signalWait() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	<-c
}

// openUI opens url. In app mode it prefers a Chromium-based browser's
// chrome-less window, which looks like a desktop app.
func openUI(url string, appMode bool) error {
	if appMode {
		for _, b := range appBrowsers() {
			if p, err := exec.LookPath(b); err == nil {
				if exec.Command(p, "--app="+url).Start() == nil {
					return nil
				}
			}
		}
		fmt.Fprintln(os.Stderr, "No Chromium-based browser found for app mode; opening the default browser.")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		fmt.Println("Open this address in your browser:", url)
	}
	return nil
}

func appBrowsers() []string {
	switch runtime.GOOS {
	case "windows":
		return []string{"msedge", "chrome",
			`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
			`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
			`C:\Program Files\Google\Chrome\Application\chrome.exe`,
			`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
			os.Getenv("LOCALAPPDATA") + `\Google\Chrome\Application\chrome.exe`}
	case "darwin":
		return []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"}
	}
	return []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"}
}
