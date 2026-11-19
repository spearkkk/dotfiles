#!/usr/bin/env bash
set -euo pipefail

install=0
case "${1:-}" in
  "") ;;
  --install) install=1 ;;
  *) echo "usage: bash setup/build-tap-tmux.sh [--install]" >&2; exit 2 ;;
esac
if [[ $# -gt 1 ]]; then
  echo "usage: bash setup/build-tap-tmux.sh [--install]" >&2
  exit 2
fi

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
install_temp=""
trap 'rm -rf "$stage"; if [[ -n "$install_temp" ]]; then rm -f "$install_temp"; fi' EXIT
go build -trimpath -o "$stage/tap-tmux" .
cp workflow/info.plist README.md "$stage/"
cp workflow/icon.png "$stage/"
cp -R workflow/icons "$stage/icons"
/usr/bin/plutil -lint "$stage/info.plist"
/usr/bin/ditto -c -k "$stage" "$dist/tap-tmux.alfredworkflow"
cp "$stage/tap-tmux" "$dist/tap-tmux"
echo "[DONE] $dist/tap-tmux.alfredworkflow"

if [[ "$install" -eq 1 ]]; then
  # Alfred's sync directory is authoritative. Updating the inactive default
  # preferences directory can succeed while leaving the running workflow stale.
  sync_folder="$(/usr/bin/defaults read com.runningwithcrayons.Alfred-Preferences syncfolder 2>/dev/null || true)"
  if [[ -n "$sync_folder" ]]; then
    case "$sync_folder" in
      '~') sync_folder="$HOME" ;;
      '~/'*) sync_folder="$HOME/${sync_folder#\~/}" ;;
    esac
    if [[ "$sync_folder" != /* ]]; then
      echo "[ERROR] Alfred syncfolder must be an absolute path: $sync_folder" >&2
      exit 1
    fi
    workflows_dir="$sync_folder/Alfred.alfredpreferences/workflows"
  else
    workflows_dir="$HOME/Library/Application Support/Alfred/Alfred.alfredpreferences/workflows"
  fi
  matches=()
  for plist in "$workflows_dir"/*/info.plist; do
    [[ -f "$plist" ]] || continue
    bundle_id="$(/usr/bin/plutil -extract bundleid raw -o - "$plist" 2>/dev/null || true)"
    if [[ "$bundle_id" == dev.spearkkk.tap-tmux ]]; then
      matches+=("$(dirname "$plist")")
    fi
  done
  if [[ ${#matches[@]} -ne 1 ]]; then
    echo "[ERROR] Expected one tap-tmux workflow in active preferences: $workflows_dir" >&2
    echo "Import $dist/tap-tmux.alfredworkflow in Alfred first, or resolve duplicate installations." >&2
    exit 1
  fi
  installed="${matches[0]}"
  install_temp="$(mktemp "$installed/.tap-tmux-update.XXXXXX")"
  cp "$stage/tap-tmux" "$install_temp"
  chmod 755 "$install_temp"
  mv -f "$install_temp" "$installed/tap-tmux"
  install_temp=""
  cp "$stage/README.md" "$stage/icon.png" "$installed/"
  mkdir -p "$installed/icons"
  cp -R "$stage/icons/." "$installed/icons/"
  version="$(/usr/bin/plutil -extract version raw -o - "$stage/info.plist")"
  /usr/bin/plutil -replace version -string "$version" "$installed/info.plist"
  echo "[DONE] Updated active Alfred workflow to $version: $installed"
fi
