#!/usr/bin/env bash
# Build the Android APK (phone + TV). Usage: scripts/build-apk.sh 5.5.0 [build-number]
# Needs Go, the Android SDK (ANDROID_HOME), the NDK (ANDROID_NDK_HOME, for 32-bit ARM) and Gradle.
set -euo pipefail
V="${1:?version, e.g. 5.5.0}"
[[ "$V" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "version must be X.Y.Z" >&2; exit 1; }
N="${2:-${GITHUB_RUN_NUMBER:-1}}"   # the in-app updater compares this
cd "$(dirname "$0")/.."

# Go backend: same proxies as the desktop app, plus the frontend
cp ne.go qq.go cover.go android/server/
rm -rf android/server/frontend && cp -r frontend android/server/
LIBS=android/app/src/main/jniLibs
mkdir -p "$LIBS/arm64-v8a" "$LIBS/armeabi-v7a"
LDF="-s -w -X main.appVersion=$V"
CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -ldflags "$LDF" -o "$LIBS/arm64-v8a/libserver.so" ./android/server
NDK="${ANDROID_NDK_HOME:-${ANDROID_NDK_LATEST_HOME:-}}"
[ -n "$NDK" ] || NDK=$(ls -d "${ANDROID_HOME:-$ANDROID_SDK_ROOT}"/ndk/* | sort -V | tail -1)
CC="$NDK/toolchains/llvm/prebuilt/linux-x86_64/bin/armv7a-linux-androideabi21-clang"
CGO_ENABLED=1 CC="$CC" GOOS=android GOARCH=arm GOARM=7 go build -ldflags "$LDF" -o "$LIBS/armeabi-v7a/libserver.so" ./android/server

gradle -p android --no-daemon assembleRelease -PappVersion="$V" -PbuildNumber="$N"
mkdir -p build
cp android/app/build/outputs/apk/release/app-release.apk "build/LyricsForSpotify-v$V-b$N.apk"
echo "built build/LyricsForSpotify-v$V-b$N.apk"
