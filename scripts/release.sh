#!/usr/bin/env bash
# Builds and publishes a GitHub release that installed copies offer to update to.
# Usage: scripts/release.sh v1.2.3
set -euo pipefail
cd "$(dirname "$0")/.."
tag="${1:?usage: scripts/release.sh vX.Y.Z}"
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "version must look like v1.2.3" >&2; exit 2; }
[[ -z "$(git status --porcelain)" ]] || { echo "commit your changes first" >&2; exit 1; }
go test $(go list ./... | grep -vE '/(gui|gio-probe)$|/cmd/')   # the window needs X11 libs; it is built in Docker below
VERSION="$tag" scripts/build-linux.sh ./cmd/doom-bridge
cp dist/doom-bridge dist/doom-bridge-linux-amd64
git tag "$tag"
git push origin "$tag"
gh release create "$tag" dist/doom-bridge-linux-amd64 --title "$tag" --generate-notes
