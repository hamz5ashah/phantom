# Third-party notices

## llama.cpp

Windows and Linux packages include the CPU and Vulkan runtime from
https://github.com/ggml-org/llama.cpp/releases/tag/b13171.
The original license files are retained in the runtime directory.

    MIT License

    Copyright (c) 2023-2026 The ggml authors

    Permission is hereby granted, free of charge, to any person obtaining a copy
    of this software and associated documentation files (the "Software"), to deal
    in the Software without restriction, including without limitation the rights
    to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
    copies of the Software, and to permit persons to whom the Software is
    furnished to do so, subject to the following conditions:

    The above copyright notice and this permission notice shall be included in all
    copies or substantial portions of the Software.

    THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
    IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
    FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
    AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
    LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
    OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
    SOFTWARE.

## Models

Windows and Linux include Qwen3 0.6B by the Qwen team, distributed as
Q4_K_M GGUF from https://ollama.com/library/qwen3:0.6b. The Apache 2.0
license accompanies the model in starter/LICENSE-Qwen3.txt.
Windows packages also include Microsoft Visual C++ runtime components.

Models downloaded from the Ollama library or Hugging Face are made by their
authors and come with their own licenses (for example Llama, Gemma, Qwen,
Mistral). Check a model's license before using it commercially.

## API compatibility

Phantom implements an HTTP API compatible with Ollama's so existing apps work
with it. Phantom is not affiliated with or endorsed by Ollama.
