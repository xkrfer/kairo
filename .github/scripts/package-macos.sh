#!/usr/bin/env bash
set -euo pipefail

app=build/Kairo.app
version=$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist")
tag="v$version"
[[ "$tag" == "${TAG:-$tag}" ]] || { echo "Built $tag but expected $TAG" >&2; exit 1; }
xz --arm64 --lzma2 -c </dev/null >/dev/null || { echo 'DMG packaging requires XZ Utils 5.4 or later' >&2; exit 1; }
mkdir -p build/release
work=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/kairo.XXXXXXXX")
keychain="$work/signing.keychain-db"
cleanup() {
  if [[ -d "$work/mount/" ]]; then
    hdiutil detach "$work/mount" -quiet || true
  fi
  if [[ -f "$keychain" ]]; then
    security delete-keychain "$keychain" || true
  fi
  rm -rf "$work"
}
trap cleanup EXIT

identity=''
if [[ -n "${MACOS_CERTIFICATE:-}" ]]; then
  password=$(openssl rand -base64 24)
  security create-keychain -p "$password" "$keychain"
  security set-keychain-settings -lut 21600 "$keychain"
  security unlock-keychain -p "$password" "$keychain"
  printf '%s' "$MACOS_CERTIFICATE" | base64 -D > "$work/signing.p12"
  security import "$work/signing.p12" -k "$keychain" -P "${MACOS_CERTIFICATE_PASSWORD:-}" -T /usr/bin/codesign
  rm "$work/signing.p12"
  security set-key-partition-list -S apple-tool:,apple: -s -k "$password" "$keychain" >/dev/null
  identity=$(security find-identity -v -p codesigning "$keychain" | awk '/"Developer ID Application:/ {print $2}')
  [[ "$identity" =~ ^[[:xdigit:]]{40}$ ]] || { echo 'Expected one Developer ID Application certificate' >&2; exit 1; }
else
  echo 'No Developer ID certificate configured; retaining the ad-hoc signature.'
fi

notarize=false
if [[ -n "${APPLE_ID:-}${APPLE_TEAM_ID:-}${APPLE_APP_PASSWORD:-}" ]]; then
  [[ -n "$identity" && -n "${APPLE_ID:-}" && -n "${APPLE_TEAM_ID:-}" && -n "${APPLE_APP_PASSWORD:-}" ]] || {
    echo 'Notarization requires a signing certificate and all three Apple credentials.' >&2
    exit 1
  }
  xcrun notarytool store-credentials kairo --keychain "$keychain" --apple-id "$APPLE_ID" \
    --team-id "$APPLE_TEAM_ID" --password "$APPLE_APP_PASSWORD"
  notarize=true
fi

notarize_and_staple() {
  xcrun notarytool submit "$1" --keychain "$keychain" --keychain-profile kairo --wait
  xcrun stapler staple "$2"
  xcrun stapler validate "$2"
}

lib="$app/Contents/Frameworks/libkairo_macos.dylib"
dmg="build/release/Kairo-$tag-macos-arm64.dmg"
for target in "$lib" "$app/Contents/MacOS/Kairo"; do
  [[ $(lipo -archs "$target") == arm64 ]] || { echo "Expected arm64: $target" >&2; exit 1; }
done
if [[ -n "$identity" ]]; then
  codesign --force --timestamp --options runtime --keychain "$keychain" --sign "$identity" "$lib"
  codesign --force --timestamp --options runtime --keychain "$keychain" --sign "$identity" \
    --entitlements packaging/Kairo.entitlements "$app"
  codesign -dv --verbose=2 "$app" 2>&1 | grep '^Authority=Developer ID Application:'
fi
if $notarize; then
  ditto -c -k --keepParent "$app" "$work/Kairo.zip"
  notarize_and_staple "$work/Kairo.zip" "$app"
fi
codesign --verify --deep --strict "$app"
mkdir "$work/image"
ditto "$app" "$work/image/Kairo.app"
ln -s /Applications "$work/image/Applications"
hdiutil create -srcfolder "$work/image" -volname Kairo -format ULMO -fs HFS+ "$work/base.dmg"
python3 packaging/compact_dmg.py "$work/base.dmg" "$work/compact.dmg"
hdiutil verify "$work/compact.dmg"
hdiutil attach -readonly -nobrowse -mountpoint "$work/mount" "$work/compact.dmg"
codesign --verify --deep --strict "$work/mount/Kairo.app"
[[ $(readlink "$work/mount/Applications") == /Applications ]]
diff -qr "$app" "$work/mount/Kairo.app"
hdiutil detach "$work/mount"
mv "$work/compact.dmg" "$dmg"
if [[ -n "$identity" ]]; then
  codesign --timestamp --keychain "$keychain" --sign "$identity" "$dmg"
  codesign --verify --strict "$dmg"
fi
if $notarize; then notarize_and_staple "$dmg" "$dmg"; fi
hdiutil verify "$dmg"
bytes=$(stat -f %z "$dmg")
echo "DMG: $bytes bytes"
# Half of the original release build (14,964,573 bytes on arm64).
[[ $bytes -le 7482286 ]] || { echo 'DMG exceeds the 50% size budget' >&2; exit 1; }

cd build/release
shasum -a 256 "${dmg##*/}" > checksums-macos.txt
shasum -a 256 -c checksums-macos.txt
