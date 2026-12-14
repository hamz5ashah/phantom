"""Stage a self-contained CPU runtime and starter model beside Phantom."""
from pathlib import Path
import hashlib
import json
import shutil
import subprocess
import sys
import tarfile
import zipfile

ENGINES = {
    "linux-amd64": ("ubuntu-x64.tar.gz", "9dfd06783e12d2d03db426fa77497f380acea847b8b3ce1c24b9d6b11b401e9b"),
    "linux-arm64": ("ubuntu-arm64.tar.gz", "3e4742f96a224d3e28f5eddb9e35dbe69927e63f9abde50fd42231038c4e237d"),
    "windows-amd64": ("win-cpu-x64.zip", "5d91f747a77f5418ba825ec7f6b7a51c31fdbada720a51ad6ba3c3982525fbef"),
    "windows-arm64": ("win-cpu-arm64.zip", "ce9979d10ef19cda45ffcec16fe32ccb390ab25b3316ddf2ccf4246cbbd12c98"),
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


def stage(target):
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
    stage(sys.argv[1])
