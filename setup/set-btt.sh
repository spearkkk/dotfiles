#!/usr/bin/env bash

set -euo pipefail

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "[ERROR] This script supports macOS only." >&2
  exit 1
fi

BTT_APP="/Applications/BetterTouchTool.app"
BTT_DOMAIN="com.hegenberg.BetterTouchTool"

if [[ ! -d "$BTT_APP" ]]; then
  echo "[INFO] BetterTouchTool is not installed; skipping."
  exit 0
fi

# BTT rewrites its preferences on quit, so stop it before writing.
btt_was_running=0
if pgrep -x BetterTouchTool >/dev/null; then
  btt_was_running=1
  osascript -e 'quit app "BetterTouchTool"'
  while pgrep -x BetterTouchTool >/dev/null; do sleep 0.2; done
fi

# Do not upload screenshots to Imgur.
defaults write "$BTT_DOMAIN" BTTIMGURDefault -bool false
defaults write "$BTT_DOMAIN" BTTCopyImgurURLToClipboard -bool false
defaults write "$BTT_DOMAIN" BTTScreenshotOpenImgurInBrowser -bool false

if [[ "$btt_was_running" -eq 1 ]]; then
  open -g -a BetterTouchTool
fi

echo "[ OK ] BetterTouchTool defaults applied."
