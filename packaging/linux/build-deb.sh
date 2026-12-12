#!/usr/bin/env bash
# Build a .deb: build-deb.sh VERSION ARCH BINARY OUTDIR
#   ARCH is a Debian architecture name (amd64, arm64).
set -euo pipefail
VERSION=$1 ARCH=$2 BIN=$3 OUT=$4
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)
PKG=$(mktemp -d)
trap 'rm -rf "$PKG"' EXIT

install -Dm755 "$BIN" "$PKG/usr/bin/phantom"
install -Dm644 "$HERE/phantom.desktop" "$PKG/usr/share/applications/phantom.desktop"
install -Dm644 "$ROOT/packaging/assets/phantom-256.png" "$PKG/usr/share/icons/hicolor/256x256/apps/phantom.png"
install -Dm644 "$ROOT/LICENSE" "$PKG/usr/share/doc/phantom/copyright"
install -Dm644 "$ROOT/THIRD_PARTY_NOTICES.md" "$PKG/usr/share/doc/phantom/THIRD_PARTY_NOTICES.md"

SIZE=$(du -sk "$PKG/usr" | cut -f1)
mkdir -p "$PKG/DEBIAN"
cat > "$PKG/DEBIAN/control" <<CTL
Package: phantom
Version: $VERSION
Section: utils
Priority: optional
Architecture: $ARCH
Installed-Size: $SIZE
Maintainer: Syed Hamza Ali Shah <syedhamzaalishah31324@gmail.com>
Recommends: xdg-utils, chromium | chromium-browser | google-chrome-stable | microsoft-edge-stable
Description: Local AI assistant
 Phantom runs open AI models on your own computer and gives you a chat
 window, an agent that can work on files, skills and web search, plus an
 Ollama-compatible API. Start it from the application menu or with the
 "phantom ui" command.
 .
 Copyright (c) 2026 Syed Hamza Ali Shah. Proprietary software.
CTL
cat > "$PKG/DEBIAN/postinst" <<'PST'
#!/bin/sh
set -e
command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database -q /usr/share/applications || true
command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t /usr/share/icons/hicolor || true
exit 0
PST
chmod 755 "$PKG/DEBIAN/postinst"

mkdir -p "$OUT"
dpkg-deb --root-owner-group --build "$PKG" "$OUT/phantom_${VERSION}_${ARCH}.deb" >/dev/null
echo "built $OUT/phantom_${VERSION}_${ARCH}.deb"
