## Performance monitor

Open **Monitor** in the top right to see token counts, generation speed and live CPU, RAM and GPU usage without leaving Chat or Agent. The compact panel remembers whether you left it open. Hardware polling pauses when you hide it or switch tabs.

Token counts apply to the current or latest reply, including all model steps in Agent mode. Hardware readings cover the entire machine. Unsupported counters show **N/A**. No monitoring software needs to be installed.

## Windows and Linux

Phantom now includes llama.cpp with CPU and Vulkan support, its runtime libraries and Qwen3 0.6B. The first chat works offline. Only additional models need a download.

- **Windows x64** — run the Phantom Setup EXE. For a portable installation, extract the full Windows ZIP and open `phantom-desktop.exe`.
- **Linux** — install the matching DEB or extract the full tarball and run `./phantom ui`.
- **ARM64** — use the Windows ARM64 ZIP or Linux ARM64 package. These builds have not been tested on physical ARM64 devices.

Close any earlier Phantom server before upgrading. An existing system browser displays the desktop interface. Windows builds are unsigned.

The standalone macOS command-line builds still use online setup. SHA256SUMS.txt lists checksums for every package.
