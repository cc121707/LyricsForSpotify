#!/usr/bin/env bash
# Build LyricsForSpotify-Setup.exe and the release zip from Linux.
# Usage: scripts/build.sh 5.3.2   (needs Go and llvm-rc / llvm-cvtres)
set -euo pipefail
V="${1:?version, e.g. 5.3.2}"
[[ "$V" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "version must be X.Y.Z" >&2; exit 1; }
cd "$(dirname "$0")/.."
RC="${V//./,},0"
RC_TOOL=$(command -v llvm-rc || ls /usr/bin/llvm-rc-* | head -1)
CVT_TOOL=$(command -v llvm-cvtres || ls /usr/bin/llvm-cvtres-* | head -1)

# Windows resources (icon, manifest, version info) stamped with this version
mkdir -p build
for n in app setup; do
  sed -E "s/[0-9]+,[0-9]+,[0-9]+,[0-9]+/$RC/g; s/\"[0-9]+\.[0-9]+\.[0-9]+\"/\"$V\"/g" "brand/$n.rc" > "brand/$n.build.rc"
  "$RC_TOOL" /C 65001 /FO "build/$n.res" "brand/$n.build.rc"
  "$CVT_TOOL" /MACHINE:X64 /OUT:"build/$n.syso" "build/$n.res" > /dev/null
  rm "brand/$n.build.rc"
done
cp build/app.syso rsrc_windows_amd64.syso
cp build/setup.syso setup/rsrc_windows_amd64.syso

export CGO_ENABLED=0 GOOS=windows GOARCH=amd64 GOFLAGS=-mod=mod
TAGS="desktop,production"
go build -tags "$TAGS" -ldflags "-H windowsgui -s -w -X main.appVersion=$V" -o setup/LyricsForSpotify.exe .
(cd setup && go build -tags "$TAGS" -ldflags "-H windowsgui -s -w -X main.version=$V" -o ../build/LyricsForSpotify-Setup.exe .)

# Release zip: installer + user docs only
rm -rf build/zip && mkdir -p build/zip
cp build/LyricsForSpotify-Setup.exe 使用說明.txt build/zip/
cp setup/terms.txt build/zip/使用條款與隱私聲明.txt
(cd build/zip && zip -qr "../LyricsForSpotify-v$V-Setup.zip" .)
echo "built build/LyricsForSpotify-v$V-Setup.zip"
