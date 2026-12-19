#!/bin/sh
# Export the default appearance for Electron development and pre-Xcode 26 builds.
set -eu
cd "$(dirname "$0")/../../.."
ictool="$(xcode-select -p)/../Applications/Icon Composer.app/Contents/Executables/ictool"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp icon/curated-mark.png icon/curated.icon/Assets/curated-mark.png
# Icon Composer exports the masked face without the system's 100 px margin.
"$ictool" icon/curated.icon --export-image --platform macOS --rendition Default \
  --width 824 --height 824 --scale 1 --output-file "$work/face.png"
sips -p 1024 1024 "$work/face.png" --out public/Curated-desktop-icon-macos.png
