#!/usr/bin/env bash
# Wraps dist/doom-bridge (built by scripts/build-linux.sh) into dist/doom-bridge-x86_64.AppImage.
# The AppImage carries the binary, its icon and a desktop entry; it uses the system's X11/GL
# libraries exactly like the plain binary does, so it runs wherever that one runs (SteamOS, ...).
# Usage: scripts/build-appimage.sh      (run build-linux.sh first, with VERSION=... for a release)
#
# Needs appimagetool (https://github.com/AppImage/appimagetool). It is downloaded once from the
# pinned release below into ~/.cache/doom-bridge and its sha256 is checked; set APPIMAGETOOL to
# use a copy you already have.
set -euo pipefail
cd "$(dirname "$0")/.."
tool_version=1.9.1
tool_sha256="${APPIMAGETOOL_SHA256:-ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0}" # appimagetool  x86_64 as downloaded and used for v0.8.3
bin=dist/doom-bridge
out=dist/doom-bridge-x86_64.AppImage
[[ -x "$bin" ]] || { echo "build $bin first (scripts/build-linux.sh)" >&2; exit 1; }

tool="${APPIMAGETOOL:-}"
if [[ -z "$tool" ]]; then
  cache="${XDG_CACHE_HOME:-$HOME/.cache}/doom-bridge"
  tool="$cache/appimagetool-$tool_version-x86_64.AppImage"
  if [[ ! -x "$tool" ]]; then
    mkdir -p "$cache"
    curl -fsSL -o "$tool.part" "https://github.com/AppImage/appimagetool/releases/download/$tool_version/appimagetool-x86_64.AppImage"
    if [[ -n "$tool_sha256" ]]; then
      echo "$tool_sha256  $tool.part" | sha256sum -c - >/dev/null || { rm -f "$tool.part"; echo "appimagetool checksum mismatch" >&2; exit 1; }
    else
      echo "appimagetool downloaded without a pinned checksum: $(sha256sum "$tool.part" | cut -d' ' -f1)" >&2
    fi
    chmod +x "$tool.part" && mv "$tool.part" "$tool"
  fi
fi

rm -rf dist/AppDir && mkdir -p dist/AppDir/usr/bin
cp "$bin" dist/AppDir/usr/bin/doom-bridge
cp packaging/doom-bridge.desktop dist/AppDir/doom-bridge.desktop
cp assets/logo.png dist/AppDir/doom-bridge.png
cp assets/logo.png dist/AppDir/.DirIcon
cat > dist/AppDir/AppRun <<'EOF'
#!/bin/sh
exec "$(dirname "$(readlink -f "$0")")/usr/bin/doom-bridge" "$@"
EOF
chmod +x dist/AppDir/AppRun
# appimagetool is itself an AppImage; extract-and-run avoids needing FUSE.
ARCH=x86_64 APPIMAGE_EXTRACT_AND_RUN=1 "$tool" --no-appstream dist/AppDir "$out"
rm -rf dist/AppDir
chmod +x "$out"
echo "built $out ($(du -h "$out" | cut -f1))"
