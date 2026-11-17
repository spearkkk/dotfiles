#!/usr/bin/env bash

set -euo pipefail

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "[ERROR] This script supports macOS only." >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
WALLPAPER="$SCRIPT_DIR/../share/wallpaper.png"

if [[ -f "$WALLPAPER" ]]; then
  osascript - "$WALLPAPER" <<'APPLESCRIPT'
on run argv
  tell application "System Events" to set picture of every desktop to POSIX file (item 1 of argv)
end run
APPLESCRIPT
else
  echo "[WARN] Wallpaper not found: $WALLPAPER" >&2
fi

# Global UI: allow dragging windows by holding modifier keys.
defaults write -g NSWindowShouldDragOnGesture -bool true
# Global UI: make window resizing animations nearly instant.
defaults write -g NSWindowResizeTime -float 0.001
# Global UI: disable automatic window animations.
defaults write -g NSAutomaticWindowAnimationsEnabled -bool false
# Global UI: show tooltips immediately.
defaults write -g NSInitialToolTipDelay -integer 0

# Keyboard: use the fastest key repeat rate.
defaults write -g KeyRepeat -int 1
# Keyboard: reduce the delay before key repeat starts.
defaults write -g InitialKeyRepeat -int 15
# Keyboard: use key repeat instead of press-and-hold accent picker.
defaults write NSGlobalDomain ApplePressAndHoldEnabled -bool false

# Text input: disable automatic spelling correction.
defaults write -g NSAutomaticSpellingCorrectionEnabled -bool false
# Text input: disable automatic capitalization.
defaults write -g NSAutomaticCapitalizationEnabled -bool false
# Text input: disable smart quote substitution.
defaults write -g NSAutomaticQuoteSubstitutionEnabled -bool false

# Dialogs: expand save panels by default.
defaults write NSGlobalDomain NSNavPanelExpandedStateForSaveMode -bool true
# Dialogs: expand newer save panels by default.
defaults write NSGlobalDomain NSNavPanelExpandedStateForSaveMode2 -bool true
# Dialogs: expand print panels by default.
defaults write NSGlobalDomain PMPrintingExpandedStateForPrint -bool true
# Dialogs: expand newer print panels by default.
defaults write NSGlobalDomain PMPrintingExpandedStateForPrint2 -bool true
# Documents: save new documents to local disk instead of iCloud by default.
defaults write NSGlobalDomain NSDocumentSaveNewDocumentsToCloud -bool false

# Finder/global: always show file extensions.
defaults write NSGlobalDomain AppleShowAllExtensions -bool true

# Dock: enable auto-hide.
defaults write com.apple.dock autohide -bool true
# Dock: remove the delay before showing the Dock.
defaults write com.apple.dock autohide-delay -float 0
# Dock: speed up the auto-hide animation.
defaults write com.apple.dock autohide-time-modifier -float 0.2
# Dock: disable app launch animations.
defaults write com.apple.dock launchanim -bool false
# Dock: hide recent applications.
defaults write com.apple.dock show-recents -bool false

# Finder: disable Finder window animations.
defaults write com.apple.finder DisableAllAnimations -bool true
# Finder: show the path bar.
defaults write com.apple.finder ShowPathbar -bool true
# Finder: show the status bar.
defaults write com.apple.finder ShowStatusBar -bool true
# Finder: use list view by default.
defaults write com.apple.finder FXPreferredViewStyle -string "Nlsv"
# Finder: show hidden files.
defaults write com.apple.finder AppleShowAllFiles -bool true
# Finder: show folders first when sorting by name.
defaults write com.apple.finder _FXSortFoldersFirst -bool true
# Finder: disable warning before changing a file extension.
defaults write com.apple.finder FXEnableExtensionChangeWarning -bool false

# Desktop Services: avoid writing .DS_Store files on network volumes.
defaults write com.apple.desktopservices DSDontWriteNetworkStores -bool true
# Desktop Services: avoid writing .DS_Store files on USB volumes.
defaults write com.apple.desktopservices DSDontWriteUSBStores -bool true

# Screenshots: save screenshots as PNG.
defaults write com.apple.screencapture type -string "png"

# Time Machine: do not prompt to use new disks for backup.
defaults write com.apple.TimeMachine DoNotOfferNewDisksForBackup -bool true

# Spaces: use one shared Space across displays.
defaults write com.apple.spaces spans-displays -bool true
# Crash Reporter: disable crash report dialogs.
defaults write com.apple.CrashReporter DialogType none

# Power: do not dim the display or throttle on battery.
sudo pmset -b lessbright 0
sudo pmset -b lowpowermode 0

# Restart affected services so most settings apply immediately.
killall Dock >/dev/null 2>&1 || true
killall Finder >/dev/null 2>&1 || true
killall SystemUIServer >/dev/null 2>&1 || true

echo "[DONE] Applied macOS defaults."
echo "[NEXT] Log out and log back in for disabling 'Displays have separate Spaces' to take effect."
