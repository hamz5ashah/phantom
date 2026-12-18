"""Stage a self-contained CPU + Vulkan runtime and starter model beside Phantom."""
from pathlib import Path
import hashlib
import json
import shutil
import subprocess
import sys
import tarfile
import zipfile

ENGINES = {
    "linux-amd64": ("ubuntu-vulkan-x64.tar.gz", "40233e459624654c2d05cc4e43df51c3072be4ac255e3d83e69380fe1a2708b0"),
    "linux-arm64": ("ubuntu-vulkan-arm64.tar.gz", "ca976ee4314b0555021d4592864b46f0529731bb13defbcd88d3b035d03c139f"),
    "windows-amd64": ("win-vulkan-x64.zip", "71436f810fce3195ce5f90603184cc14da31f5401c60d1624ef8c723ff74a0cd"),
    "windows-arm64": ("win-vulkan-arm64.zip", "4c2ad3b5f810514ab27c8ff7de22aa9d43df7abda6717867481056d79605c225"),
}
CACHE = Path("dist/cache")
CACHE.mkdir(parents=True, exist_ok=True)


def fetch(url, name, checksum):
    path = CACHE / name
    if not path.exists():
        subprocess.run(["curl", "-fsSL", "--retry", "4", "-o", str(path), url], check=True)
    with path.open("rb") as f:
        if hashlib.file_digest(f, "sha256").hexdigest() != checksum:
            path.unlink()
            raise ValueError(f"Checksum mismatch for {name}")
    return path


def stage_runtime(target):
    suffix, digest = ENGINES[target]
    root = Path("dist") / target
    runtime = root / "runtime"
    archive = "llama-b13171-bin-" + suffix
    path = fetch("https://github.com/ggml-org/llama.cpp/releases/download/b13171/" + archive,
                 archive, digest)
    if runtime.exists():
        shutil.rmtree(runtime)
    runtime.mkdir(parents=True)
    if archive.endswith(".zip"):
        with zipfile.ZipFile(path) as z:
            z.extractall(runtime)
        server = "llama-server.exe"
    else:
        with tarfile.open(path) as tar:
            tar.extractall(runtime, filter="data")
        server = "llama-server"
    binary, = runtime.rglob(server)
    if binary.parent != runtime:
        folder = binary.parent
        for item in folder.iterdir():
            item.rename(runtime / item.name)
        folder.rmdir()
    for item in runtime.iterdir():
        if not item.is_file() or item.name == server:
            continue
        if item.suffix == ".exe" or (not item.suffix and item.name.startswith(("llama", "ggml-"))):
            item.unlink()

    # Keep the plugin out of ggml's auto-discovery path. Phantom loads it
    # explicitly on the first attempt and can restart without driver probing.
    for pattern in ("*ggml-vulkan.*", "*ggml-cpu*"):
        if not any(runtime.glob(pattern)):
            raise RuntimeError(f"Missing backend {pattern} for {target}")
    plugin = runtime / ("ggml-vulkan.dll" if target.startswith("windows") else "libggml-vulkan.so")
    (runtime / "vulkan").mkdir()
    plugin.rename(runtime / "vulkan" / plugin.name)


def stage(target):
    stage_runtime(target)
    root = Path("dist") / target
    starter = root / "starter"
    blobs = starter / "blobs"
    blobs.mkdir(parents=True, exist_ok=True)

    def blob(checksum, media):
        url = "https://registry.ollama.ai/v2/library/qwen3/blobs/sha256:" + checksum
        src = fetch(url, checksum, checksum)
        dest = starter / "LICENSE-Qwen3.txt" if media == "license" else blobs / ("sha256-" + checksum)
        shutil.copyfile(src, dest)
        return dict(mediaType=media, digest="sha256:" + checksum, size=src.stat().st_size)

    weights = blob("7f4030143c1c477224c5434f8272c662a8b042079a0a584f0a27a1684fe2e1fa",
                   "application/vnd.ollama.image.model")
    config = blob("b0830f4ff6a0220cfd995455206353b0ed23c0aee865218b154b7a75087b4e55",
                  "application/vnd.docker.container.image.v1+json")
    blob("d18a5cc71b84bc4af394a31116bd3932b42241de70c77d2b76d69a314ec8aa12", "license")
    manifest = starter / "manifests/registry.ollama.ai/library/qwen3/0.6b"
    manifest.parent.mkdir(parents=True, exist_ok=True)
    manifest.write_text(json.dumps(dict(schemaVersion=2, config=config, layers=[weights])))
    for notice in ["LICENSE", "THIRD_PARTY_NOTICES.md"]:
        shutil.copyfile(notice, root / notice)


if __name__ == "__main__":
    if sys.argv[2:] == ["--runtime-only"]:
        stage_runtime(sys.argv[1])
    else:
        stage(sys.argv[1])
