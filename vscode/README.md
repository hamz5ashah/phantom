# Phantom for VS Code

Chat with your local models, and let the Phantom agent read and edit files in the open folder, from the VS Code sidebar.

1. Install Phantom and pull a model: `phantom pull qwen3:4b`
2. Run **Phantom: Start Server** (or `phantom serve` in a terminal).
3. Open the Phantom icon in the activity bar.

The agent works inside the folder you have open and asks before every edit (change this in the chat's Settings). Select code, right-click, **Phantom: Ask About Selection** to send it with its file and line numbers.

## Run it from source
Open the `vscode` folder in VS Code and press F5. No build step.

## Package it
`npx @vscode/vsce package` produces a `.vsix` you can install with *Extensions: Install from VSIX*.

---
Copyright (c) 2026 Syed Hamza Ali Shah. All rights reserved. Proprietary software; see LICENSE. Contact: syedhamzaalishah31324@gmail.com
