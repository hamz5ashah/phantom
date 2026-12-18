## Chats and model performance

- Start a new chat from the header or sidebar, even during a reply.
- Click **Edit** below your message to send a revision in a new conversation. Earlier messages and attachments carry over. The original conversation stays in history.
- Rename a recent chat with the pencil beside its title.
- See where the model runs in **Monitor**. The last reply’s generation speed stays visible while the hardware meters continue updating.
- Adjust CPU threads and GPU layers per model in **Settings → Model performance**. Leave either field blank for Auto. If GPU loading fails, Phantom can retry on CPU.

## Windows and Linux

Phantom includes llama.cpp with CPU and Vulkan support, its runtime libraries and Qwen3 0.6B. The first chat works offline. Only additional models need a download.

- **Windows x64** — run the Phantom Setup EXE. For a portable installation, extract the full Windows ZIP and open `phantom-desktop.exe`.
- **Linux** — install the matching DEB or extract the full tarball and run `./phantom ui`.
- **ARM64** — use the Windows ARM64 ZIP or Linux ARM64 package. These builds have not been tested on physical ARM64 devices.

Close any earlier Phantom server before upgrading. Extract portable packages into a fresh folder. An existing system browser displays the desktop interface. Windows builds are unsigned.

The standalone macOS command-line builds still use online setup. SHA256SUMS.txt lists checksums for every package.
