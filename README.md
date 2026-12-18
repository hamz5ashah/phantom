# Phantom

Run open AI models on your own computer. Phantom downloads models from the
**Ollama library** or **Hugging Face**, runs them with llama.cpp on your CPU or
GPU, and serves an **Ollama-compatible API**, so apps built for Ollama
(including Ghost) work with it unchanged. It also speaks the OpenAI API.

## Install

Windows and Linux packages include the llama.cpp engine with CPU and Vulkan support and Qwen3 0.6B
(Q4_K_M, about 523 MB for the model). Once installed, the first chat works
offline. Phantom uses CPU when no compatible Vulkan device is available.
Windows and Linux builds have no engine downloader. The legacy setup command
reports the local engine path. Only optional models require a download. Web search needs internet
and is off by default for new profiles.

Choose a package from [Releases](../../releases) that mentions the bundled engine.

- **Windows 10/11 x64** — run `Phantom-Setup-<version>.exe` and launch Phantom
  from Start. The installer is unsigned. Windows x64 and ARM64 portable ZIPs
  also include `phantom-desktop.exe`. Extract the whole folder before launching.
- **Linux** — on Ubuntu 22.04+ or Debian 12+, install the matching amd64 or
  arm64 package with `sudo apt install ./phantom_<version>_<arch>.deb` and
  launch Phantom from the applications menu. For the portable tarball,
  extract the entire folder and run `./phantom ui` inside it.
- **macOS** — the standalone CLI still uses online setup.

The desktop view uses your installed browser. **Chat** uses the local model.
Switch to **Agent** for workspace tools. Small models can struggle with
multi-step tasks. Review proposed edits before approving them.

## Chat controls

Select **New chat** in the sidebar or **+** in the header. Starting a new
chat during a reply stops generation and keeps the partial reply in history.
Use the pencil beside a chat to rename it. **Edit** below a sent message lets
you send a revised prompt in a new chat with earlier messages and attachments.
The original remains in history. Editing an Agent request does not undo prior
file changes. The new request runs in the currently selected mode and model.

## Model loading

On Windows and Linux, Phantom lets the engine fit layers to available GPU
memory. If startup fails, it can retry the same model once on CPU without
initializing Vulkan. Known file and architecture errors skip the retry.
Use **Settings → Use CPU only** to skip GPU startup for Chat and Agent.
The setting takes effect on your next message. You can turn it off to try
acceleration again. **Monitor** shows **CPU only** for forced CPU runs and
automatic retries. When upgrading a portable copy, extract it into a fresh
folder so older GPU libraries do not remain in the runtime directory.

In **Settings → Model performance**, set CPU threads or GPU layers for the
selected model. Empty fields use the engine defaults. Start with Auto and
compare the same long reply after changing one setting. CPU-only mode takes
priority. More threads can slow generation. The settings apply on the next
message and may reload the model.

## Performance monitor

Use **Monitor** in the top right to show or hide the compact panel. It remembers
your preference. Input and output totals follow the current or most recent
reply in the open chat. Input includes context, and agent runs include the
model calls made at each step. Speed measures generated tokens per second after the first token. Model load
time and prompt evaluation are excluded. The last reading remains visible
after a reply ends. When available, the model line shows the CPU threads
and the size of weights placed on the GPU. GPU memory for computation and
context is excluded. A GPU label can also mean partial offload.

On Windows and Linux, CPU, RAM and GPU usage are system-wide. The panel
samples about every two seconds while visible. Windows uses the busiest
reported GPU engine. Linux reads GPU busy counters exposed by the driver or
uses an existing NVIDIA driver utility. Missing readings show **N/A**.
No extra downloads are needed. The hardware endpoint is disabled on LAN
servers.

## Choose a model

Open **Models** and click a row to use that model. You can also switch in the
message box without losing the conversation. The selection persists in the
current browser profile. Each reply shows which model produced it.

- Use **Download** to add a model from Ollama or Hugging Face.
- Use **Import GGUF** to copy a trusted, single-file GGUF model from your
  computer. Allow disk space for a copy. The original stays in place.
- Use the refresh button to see models added in another app. Phantom reads
  local Ollama manifests without changing them. A custom `PHANTOM_MODELS`
  path limits discovery to that directory and the included starter model.

## Quick start

```bash
phantom run qwen3:0.6b
```

```bash
phantom serve                         # start the API on http://127.0.0.1:11435
phantom pull gemma3:4b                # Ollama library model
phantom pull hf.co/bartowski/Llama-3.2-3B-Instruct-GGUF:Q4_K_M   # any Hugging Face GGUF
phantom list                          # downloaded models
phantom ps                            # loaded models
phantom rm gemma3:4b
phantom setup                         # show the installed engine path
```

> **Model support:** any GGUF model llama.cpp supports works, and most Ollama
> library models are standard GGUF files. A few of Ollama's newest models are
> packaged for Ollama's own engine and may not load; use the Hugging Face GGUF of
> the same model instead (`hf.co/...`).

## Chat UI, agent and skills

```bash
phantom ui                 # chat window in your browser (or: phantom ui --app)
phantom agent qwen3:4b -d ~/project "add a README section about setup"
```

The agent can read and edit files in one **workspace folder**, search the web and use **skills**,
and asks before every edit. Custom instructions go in the UI settings, `~/.phantom/instructions.md`,
or a `PHANTOM.md` in the workspace. A skill is a folder with a `SKILL.md`
(`name` and `description` front matter, then instructions) in `~/.phantom/skills` or
`<workspace>/.phantom/skills`. Web search, skills (all, or each one) and sub-agents can be switched on and off from the chat box and
Settings, or on the command line with `--no-web`, `--no-skills` and `--no-agents`.
Skill folders written for Claude (`SKILL.md` with `name` and `description`) also work if copied in;
ones that rely on scripts need `--shell`. A VS Code extension lives in `vscode/`.
See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## API

Ollama-compatible (`/api/...`): `chat`, `generate`, `embed`, `embeddings`, `pull`,
`tags`, `show`, `ps`, `delete`, `version`, with streaming, thinking, tool calls, images
(vision models), JSON output and `keep_alive`.

OpenAI-compatible (`/v1/...`): `chat/completions`, `completions`, `embeddings`,
`models`.

```bash
curl http://127.0.0.1:11435/api/chat -d '{
  "model": "qwen3:0.6b",
  "messages": [{"role": "user", "content": "Hello!"}]
}'
```

To point an Ollama app at Phantom, set its Ollama address to
`http://127.0.0.1:11435`, or run Phantom on Ollama's port with
`PHANTOM_HOST=127.0.0.1:11434`.

## Settings

| Variable | Default | Meaning |
|---|---|---|
| `PHANTOM_HOST` | `127.0.0.1:11435` | Address to listen on / connect to |
| `PHANTOM_MODELS` | `~/.phantom/models` | Where models are stored (models downloaded with Ollama are reused) |
| `PHANTOM_KEEP_ALIVE` | `5m` | How long an idle model stays in memory |
| `PHANTOM_MAX_LOADED` | `1` | Models kept in memory at once |
| `PHANTOM_LLAMA_SERVER` | | Use your own `llama-server` build |
| `PHANTOM_ORIGINS` | | Extra browser origins allowed to call the API (comma-separated, `*` for all). Local apps are always allowed |
| `PHANTOM_DEBUG` | | Show llama.cpp's output |

## How it works

- `internal/registry`: downloads models from Ollama-compatible registries
  (`registry.ollama.ai`, `hf.co`), resumable, with sha256 checks.
- `internal/store`: keeps models on disk (`blobs/` + `manifests/`).
- `internal/runner`: starts one `llama-server` per loaded model with the GGUF's
  own chat template, supports GPU offload with a custom engine, and unloads idle models.
- `internal/server`: the HTTP API; translates Ollama requests to llama.cpp.
- `internal/setup`: online setup for the standalone macOS CLI only.

## Building

```bash
go test ./...
# Linux x64 example. Packaging requires Python 3.12+, curl and network access.
python3 packaging/bundle.py linux-amd64
go build -o dist/linux-amd64/phantom .
dist/linux-amd64/phantom ui
```

The package builder verifies the engine, weights, model config and license
against pinned SHA-256 checksums. Keep the runtime and starter directories
beside the executable. Set `PHANTOM_LLAMA_SERVER` to override the engine.

A change to `VERSION` merged into main publishes the matching GitHub release
after the test and package jobs pass. Update `packaging/RELEASE.md` before
bumping the version. Version tags and manual workflow builds are also supported.

## License

Copyright (c) 2026 Syed Hamza Ali Shah. All rights reserved. Proprietary software, see [LICENSE](LICENSE).
Contact: syedhamzaalishah31324@gmail.com. llama.cpp and the models keep their own
licenses, see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
