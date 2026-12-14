# Phantom

Run open AI models on your own computer. Phantom downloads models from the
**Ollama library** or **Hugging Face**, runs them with llama.cpp on your CPU or
GPU, and serves an **Ollama-compatible API**, so apps built for Ollama
(including Ghost) work with it unchanged. It also speaks the OpenAI API.

## Install

Windows and Linux packages include the llama.cpp CPU engine and Qwen3 0.6B
(Q4_K_M, about 523 MB for the model). Once installed, the first chat works
offline. Use **Models** for optional larger models. Web search needs internet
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
| `PHANTOM_MODELS` | `~/.ollama/models` if it exists, else `~/.phantom/models` | Where models are stored (models downloaded with Ollama are reused) |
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
- `internal/setup`: downloads the right official llama.cpp build for your PC.

## Building

```bash
go test ./...
# Linux x64 example. Packaging requires Python 3.12+, curl and network access.
python3 packaging/bundle.py linux-amd64
go build -o dist/linux-amd64/phantom .
dist/linux-amd64/phantom ui
```

For optional GPU builds, set `PHANTOM_LLAMA_SERVER` to the custom executable
or set `PHANTOM_RUNTIME` before using `phantom setup --backend vulkan` and
keep it set when starting Phantom. A plain Go build contains only the client
and server. Keep the runtime and starter directories next to the executable.

Releases for Windows, Linux and macOS are built by GitHub Actions when a `v*`
tag is pushed, or from Actions → Build → Run workflow.

## License

Copyright (c) 2026 Syed Hamza Ali Shah. All rights reserved. Proprietary software, see [LICENSE](LICENSE).
Contact: syedhamzaalishah31324@gmail.com. llama.cpp and the models keep their own
licenses, see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
