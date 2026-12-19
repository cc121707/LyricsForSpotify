#!/usr/bin/env bash
# CI: build the APK with the fixed key and publish it to the android-test pre-release.
# Env: GH_TOKEN, APK_KEY_PASS (GitHub secret), GITHUB_RUN_NUMBER, GITHUB_SHA, RUNNER_TEMP.
set -euo pipefail
cd "$(dirname "$0")/.."
V=$(tr -d ' \r\n' < VERSION)
N="${GITHUB_RUN_NUMBER:-1}"
if [ -n "${APK_KEY_PASS:-}" ]; then
  openssl enc -d -aes-256-cbc -pbkdf2 -iter 200000 -in android/release.jks.enc -out "$RUNNER_TEMP/release.jks" -pass env:APK_KEY_PASS
  export APK_KEYSTORE="$RUNNER_TEMP/release.jks"
else
  echo "::warning::APK_KEY_PASS secret not set: APK is debug-signed and won't install over other builds"
fi
bash scripts/build-apk.sh "$V" "$N"

TAG=android-test
F="LyricsForSpotify-v$V-b$N.apk"
gh release view "$TAG" >/dev/null 2>&1 || gh release create "$TAG" --prerelease --target "$GITHUB_SHA" \
  --title "Android 測試版" --notes "手機與電視的測試版 APK。最新版固定下載網址：LyricsForSpotify-android.apk"
cp "build/$F" build/LyricsForSpotify-android.apk
gh release upload "$TAG" "build/$F" build/LyricsForSpotify-android.apk --clobber
# keep only the newest numbered build (the app looks for LyricsForSpotify-v*-bN.apk)
gh release view "$TAG" --json assets -q '.assets[].name' | grep -E '^LyricsForSpotify-v.*\.apk$' | grep -vx "$F" |
  while read -r a; do gh release delete-asset "$TAG" "$a" -y; done
