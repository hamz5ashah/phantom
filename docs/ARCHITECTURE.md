# Phantom architecture and roadmap

## Principle: one brain, many thin clients

All intelligence lives in the Go server. Every interface is a thin client of the same HTTP API, so a feature built once shows up everywhere.

```
            CLI                Web UI / desktop window        VS Code extension        Ollama apps
      phantom agent ...        phantom ui [--app]             sidebar webview          (unchanged)
             \                        |                             |                      /
              +-----------------------+-------- HTTP --------------+---------------------+
                                                |
                 +------------------------------+--------------------------------+
                 | phantom serve                                                  |
                 |  /api/*  Ollama-compatible      /v1/*  OpenAI-compatible       |
                 |  /api/agent (NDJSON events)     /api/agent/approve  /api/skills|
                 |  /ui     (embedded web UI)      guard: origin + Host checks    |
                 |                                                                |
                 |  internal/agent   loop, tools, skills, approvals               |
                 |    tools: list_dir read_file search_files write_file edit_file |
                 |           run_command(opt-in) web_search fetch_url use_skill   |
                 |           delegate (explore / plan / general sub-agents)       |
                 |    sandbox: every path confined to the workspace folder        |
                 |  internal/runner  llama-server per model (GPU offload)         |
                 |  internal/store   ~/.ollama/models reused, or ~/.phantom       |
                 |  internal/registry  Ollama library + hf.co, resumable, sha256  |
                 +----------------------------------------------------------------+
```

Why this shape:
- **Agent in the server, not the client.** The CLI, browser, desktop window and VS Code then behave identically, and the file sandbox and approval rules are enforced in one place.
- **Tool calls go through the model's own chat template** (`--jinja`), so any GGUF model with tool support works, including existing Ollama models.
- **The UI is one embedded HTML file.** No Node toolchain to ship; the desktop window and the VS Code sidebar both just show it.
- **Safety defaults:** the agent only touches the workspace folder, asks before every write or command, shell is off unless enabled, web fetches refuse private addresses, and browsers from other sites are refused by the origin check.

## What exists now

| Requirement | Status |
|---|---|
| Claude-style chat UI | Done: `phantom ui`, `/ui` |
| Agent that reads/edits files | Done: workspace-confined tools with approval |
| Skills | Done: `SKILL.md` folders (10 built-in, `~/.phantom/skills`, `<workspace>/.phantom/skills`), loaded on demand; on/off for all skills and for each one |
| Sub-agents | Done: `delegate` tool with `explore` and `plan` (read-only) and `general`; one level deep, own fresh context; on/off switch |
| Custom instructions | Done: UI setting, `~/.phantom/instructions.md`, `<workspace>/PHANTOM.md` |
| Web search | Done: DuckDuckGo HTML, or your SearXNG via `PHANTOM_SEARXNG`; on/off in the chat box |
| Multi-step agent | Done: loop with step limit and stop button |
| CLI mode | Done: `phantom run`, `phantom agent` |
| GUI mode | Browser window or app-style window (`phantom ui --app`, needs Chrome/Edge/Chromium) |
| Installers | Windows `Phantom-Setup.exe` (Inno Setup, built in CI) and Linux `.deb`; a windowed launcher (`phantom-desktop.exe`, no console). Not code-signed |
| Windows + Linux | Cross-compiles and tests run on Linux; Windows needs a real-machine pass |
| Ollama models | Reuses `~/.ollama/models` (and `OLLAMA_MODELS`); a few newest Ollama-engine models may not load, use the `hf.co/...` GGUF |
| VS Code extension | First version in `vscode/` (hosts the UI, "Ask about selection") |

## Roadmap (in order)

1. **Verify on real machines.** Windows 10/11 and Ubuntu: `phantom setup`, `phantom run`, `phantom agent`, `phantom ui --app`. Fix path and process issues (llama-server child cleanup on Windows).
2. **Attachments that can be edited.** Upload files in the UI into a per-chat scratch workspace (`~/.phantom/sessions/<id>`), let the agent edit them, offer download links. Today you attach text for reading, or point the UI at a folder for editing.
3. **Native window.** The installers exist; the window is still an Edge/Chrome app window. Wrap the UI in Wails (WebView2 on Windows, WebKitGTK on Linux) for a tray icon, start on login and a Quit command. Also: embed version info and the icon in the `.exe` files, and sign them.
4. **Better agent.** Plan/todo tool, read-only "plan mode", diff preview in the approval card, context compaction for long runs, per-tool allow-lists, MCP client so users can plug in existing tool servers.
5. **VS Code, round two.** Register Phantom as a language-model provider (`vscode.lm`) so Copilot-style features can use local models; inline-edit and diff view for agent changes; `phantom.executable` auto-detection.
6. **`phantom doctor`.** Report GPU backend, free RAM, which installed Ollama models are loadable, and why not.
7. **Android (optional).** Practical path today: run the `linux/arm64` build in Termux and open `/ui` in the phone browser. A native app (Kotlin shell around the same UI and a bundled llama.cpp) is a larger project; do it last.

## Security notes
- `PHANTOM_ORIGINS="*"` lets any website drive the agent. Do not set it.
- With `--auto` plus `--shell`, the model can run commands with no prompt. Use only in a disposable folder or VM.
- Web pages the agent reads can contain instructions aimed at the model (prompt injection). Keep approvals on when browsing and editing in the same chat.

---

## Prompts for other assistants

These are written to work with any strong coding model. I could not verify a model called "Gemini Hydrogen 4"; if it exists, the prompts below are model-agnostic. Attach or paste the repo with each. Items 1 and 3 are good to hand off because they need a real Windows/Android toolchain that was not available when this was built.

### Prompt A: Desktop app with Wails (roadmap step 3)

> You are working in the Go repository "phantom" (a local LLM runtime). Read `docs/ARCHITECTURE.md`, `main.go`, `internal/server/server.go` and `internal/server/ui/index.html` first.
>
> Goal: ship a native desktop app for Windows and Linux using Wails v2 that wraps the existing embedded web UI. Requirements:
> 1. Add a `desktop/` Go module (or build tag) that starts `server.Server` in-process on a random free loopback port, then opens a Wails window pointing at `http://127.0.0.1:<port>/ui`. Do not duplicate any UI code.
> 2. Reuse the setup in `main.go` `newServer()`; move it into a shared internal package so the CLI and desktop app call the same constructor.
> 3. If llama.cpp is missing, show a first-run screen with progress using `internal/setup`, then continue.
> 4. System tray (show/hide/quit), single-instance lock, graceful `Runner.StopAll()` on exit.
> 5. GitHub Actions: build `.exe` (NSIS installer) on windows-latest and `.deb` plus AppImage on ubuntu-latest, attached to the existing `v*` release workflow.
> 6. Do not weaken `Server.guard` (origin and Host checks). The window's origin must work through the existing same-origin rule.
>
> Deliver: the code, the workflow changes, and a short test plan. Run `go vet ./... && go test ./...` and keep it passing.

### Prompt B: Editable attachments (roadmap step 2)

> In the Go repo "phantom", add per-chat scratch workspaces. Read `internal/agent/workspace.go`, `internal/server/agent.go`, `internal/server/ui/index.html`.
>
> 1. `POST /api/sessions` creates `~/.phantom/sessions/<id>` and returns the id. `PUT /api/sessions/{id}/files/{name}` uploads (limit 25 MB, reject names with path separators or `..`). `GET /api/sessions/{id}/files/{name}` downloads. `GET /api/sessions/{id}/files` lists.
> 2. `/api/agent` accepts `session` instead of `workspace` and uses the session folder.
> 3. UI: the Attach button uploads files into the current chat's session (any file type), lists them in the thread, and shows a Download link on files the agent changed (compare mtimes before/after each run).
> 4. Tests for the path-safety rules and the endpoints in `internal/server`. Keep `Workspace.Resolve` confinement intact.
> 5. Sessions older than 30 days are deleted at server start.

### Prompt C: Android via Termux, then native (roadmap step 7)

> In the Go repo "phantom", first write `docs/ANDROID.md`: exact Termux steps to build or install the `linux/arm64` binary, run `phantom setup` (or build llama.cpp with `pkg install` toolchain, since prebuilt Vulkan builds may not exist for Android), pull a small model (qwen3:0.6b to 1.7b), run `phantom serve`, and open `http://127.0.0.1:11435/ui` in the phone browser. Include RAM guidance and a battery warning.
>
> Then, as a separate proposal (no code yet), compare: (a) a Kotlin WebView app bundling llama.cpp via JNI and the existing UI, versus (b) a Termux-only approach. Recommend one with the main risks.
> Constraint: do not change the server's API or security checks.
