## Model loading

Phantom lets llama.cpp fit model layers to the available graphics memory. If the engine exits during startup, Phantom can retry the same model once on CPU without loading the Vulkan driver. Your model selection and existing downloads stay in place.

Choose **Settings → Use CPU only** to skip GPU startup for Chat and Agent. **Monitor** shows **CPU only** when this setting or the automatic retry is active. If a model still fails to load, Phantom reports recognized memory, file or compatibility problems and shows an exit code for unexpected failures.

## Windows and Linux

Phantom includes llama.cpp with CPU and Vulkan support, its runtime libraries and Qwen3 0.6B. The first chat works offline. Only additional models need a download.

- **Windows x64** — run the Phantom Setup EXE. For a portable installation, extract the full Windows ZIP and open `phantom-desktop.exe`.
- **Linux** — install the matching DEB or extract the full tarball and run `./phantom ui`.
- **ARM64** — use the Windows ARM64 ZIP or Linux ARM64 package. These builds have not been tested on physical ARM64 devices.

Close any earlier Phantom server before upgrading. Extract portable packages into a fresh folder. An existing system browser displays the desktop interface. Windows builds are unsigned.

The standalone macOS command-line builds still use online setup. SHA256SUMS.txt lists checksums for every package.
