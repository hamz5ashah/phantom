## Windows and Linux

Phantom now includes llama.cpp with CPU and Vulkan support, its runtime libraries and Qwen3 0.6B. The first chat works offline. Only additional models need a download.

- **Windows x64** — run the Phantom Setup EXE. For a portable installation, extract the full Windows ZIP and open `phantom-desktop.exe`.
- **Linux** — install the matching DEB or extract the full tarball and run `./phantom ui`.
- **ARM64** — use the Windows ARM64 ZIP or Linux ARM64 package. These builds have not been tested on physical ARM64 devices.

Close any earlier Phantom server before upgrading. An existing system browser displays the desktop interface. Windows builds are unsigned.

## Model selection and chat

Choose an installed model from the new chat screen, the Models panel or the message box. Phantom remembers your selection and labels each reply with its model. Import a local GGUF file directly or use models already in your Ollama library. Chat history is searchable, and Chat and Agent have separate controls.

The standalone macOS command-line builds still use online setup. SHA256SUMS.txt lists checksums for every package.
