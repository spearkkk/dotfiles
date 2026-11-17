#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source_dir="$script_dir/../share/alfred/tap-tmux"
if [[ "$(uname -s)" != Darwin ]]; then
  echo "[ERROR] tap-tmux packaging requires macOS." >&2
  exit 1
fi
export PATH="/opt/homebrew/bin:/usr/local/bin:$PATH"
cd "$source_dir"
go test ./...
go vet ./...
dist="$source_dir/dist"
mkdir -p "$dist"
stage="$(mktemp -d "$dist/package.XXXXXX")"
trap 'rm -rf "$stage"' EXIT
go build -trimpath -o "$stage/tap-tmux" .
cp workflow/info.plist README.md "$stage/"
cp workflow/icon.png "$stage/"
cp -R workflow/icons "$stage/icons"
/usr/bin/plutil -lint "$stage/info.plist"
/usr/bin/ditto -c -k "$stage" "$dist/tap-tmux.alfredworkflow"
cp "$stage/tap-tmux" "$dist/tap-tmux"
echo "[DONE] $dist/tap-tmux.alfredworkflow"
