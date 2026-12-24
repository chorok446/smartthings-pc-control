#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
mode="${1:-run}"
case "$mode" in
  run|--build-only|--verify|--debug|--logs|--telemetry) ;;
  *) echo "usage: $0 [--build-only|--verify|--debug|--logs|--telemetry]" >&2; exit 2 ;;
esac

app="$PWD/dist/SmartThings PC Control.app"
bin="$app/Contents/MacOS"
resources="$app/Contents/Resources"
scratch="$PWD/dist/swift-build"
icons="$PWD/dist/AppIcon.iconset"
if [[ "$mode" != --build-only ]]; then
  # Only stop our own development build.
  pkill -f "^$bin/PCControl( |$)" 2>/dev/null || true
fi

command -v go >/dev/null || { echo "Go 1.26.5+ is required (go.mod)." >&2; exit 1; }
mkdir -p "$bin" "$resources" "$icons"
swift build --package-path packaging/macos --scratch-path "$scratch" -c release
cp "$scratch/release/PCControl" "$bin/"
cp packaging/macos/Info.plist "$app/Contents/"
cp -R packaging/macos/Resources/*.lproj "$resources/"
version="$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist")"
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.Version=$version" -o "$bin/stpc-agent" ./cmd/macos
for size in 16 32 128 256 512; do
  for scale in 1 2; do
    pixels=$((size * scale))
    name="icon_${size}x${size}"
    if [[ "$scale" == 2 ]]; then name="${name}@2x"; fi
    src="assets/logo/png/logo-$pixels.png"
    if [[ -f "$src" ]]; then
      cp "$src" "$icons/$name.png"
    else
      sips -z "$pixels" "$pixels" assets/logo/png/logo-256.png --out "$icons/$name.png" >/dev/null
    fi
  done
done
iconutil -c icns "$icons" -o "$resources/AppIcon.icns"
# Ad-hoc by default. A fixed certificate keeps macOS permissions across updates.
identity="${STPC_SIGN_IDENTITY:--}"
codesign --force --sign "$identity" "$bin/stpc-agent"
codesign --force --sign "$identity" "$app"
codesign --verify --deep --strict "$app"
echo "$app"
case "$mode" in
  --build-only) exit 0 ;;
  --debug) exec lldb -- "$bin/PCControl" ;;
esac
/usr/bin/open -n "$app"
case "$mode" in
  --verify) sleep 2; pgrep -f "^$bin/PCControl( |$)" ;;
  --logs) /usr/bin/log stream --info --style compact --predicate 'process == "PCControl" OR process == "stpc-agent"' ;;
  --telemetry) /usr/bin/log stream --info --style compact --predicate 'subsystem == "io.github.protomothis.smartthings-pc-control.macos"' ;;
esac
