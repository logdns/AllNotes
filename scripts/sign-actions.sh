#!/usr/bin/env bash
# Finish a successful main push on a trusted Mac. No upload, no change to the CI inputs.
set -euo pipefail
export LC_ALL=C
cd "$(dirname "$0")/.."
run=${1:?Expected Checks run ID}
repo=logdns/AllNotes
version=$(awk '/^version: /{print $2}' nsgo.yaml)
commit=$(git rev-parse HEAD)
[[ $run =~ ^[0-9]+$ && $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ && -z $(git status --porcelain) ]]
keys=$(cd "${ALLNOTES_SIGNING_DIR:-$HOME/.config/allnotes-signing}" && pwd -P)
case "$keys/" in "$(pwd -P)/"*) echo 'Use an external signing directory'; exit 1;; esac
export ALLNOTES_SIGNING_DIR="$keys"
api="repos/$repo/actions"
attempt=$(gh api "$api/runs/$run" | jq -er --arg sha "$commit" 'select(.path==".github/workflows/ci.yml" and .event=="push" and .head_branch=="main" and .head_sha==$sha and .conclusion=="success") | .run_attempt')
mkdir -p dist
build=$(mktemp -d "dist/actions-$version-XXXXXX")
input="$build/inputs"
out="$build/upload"
mkdir "$input" "$out" "$build/windows"
gh api "$api/runs/$run/artifacts" | jq -e '[.artifacts[]|select(.name=="signing-inputs" and (.expired|not))] | select(length==1) | .[0]' > "$build/artifact.json"
id=$(jq -er .id "$build/artifact.json")
gh api "$api/artifacts/$id/zip" > "$build/inputs.zip"
[[ "sha256:$(shasum -a 256 "$build/inputs.zip" | cut -d' ' -f1)" == "$(jq -er .digest "$build/artifact.json")" ]]
files=(allnotes-"$version"-{linux-x64.AppImage,linux-x64.deb,linux-x64.pkg.tar.gz})
for f in INPUTS.sha256 SOURCE.txt AllNotes.exe THIRD_PARTY_NOTICES.txt intermediate.apk "${files[@]}"; do
  unzip -p "$build/inputs.zip" "$f" > "$input/$f"
done
(cd "$input" && shasum -a 256 SOURCE.txt AllNotes.exe THIRD_PARTY_NOTICES.txt intermediate.apk "${files[@]}" | cmp - INPUTS.sha256)
grep -Fx "AllNotes $version" "$input/SOURCE.txt"
grep -Fx "commit $commit" "$input/SOURCE.txt"
grep -Fx "actions $run/$attempt" "$input/SOURCE.txt"
for f in "${files[@]}"; do cp "$input/$f" "$out/"; done
# Xcode is required for Apple SDKs. Use this same clean checkout, never a previous build.
go tool nsgo check -target macos_arm64,ios_simulator
go tool nsgo build -target macos_arm64,ios_simulator -output "$build/apple" -open=false -sign - -installers=true
prefix="$build/apple/AllNotes-$version"
codesign --verify --deep --strict "$prefix-macos_arm64/AllNotes.app"
dmg="allnotes-$version-macos-arm64.dmg"
(cd "$build/apple/releases" && shasum -a 256 -c "$dmg.sha256")
cp "$build/apple/releases/$dmg" "$out/"
hdiutil verify "$out/$dmg"
ditto -c -k --keepParent "$prefix-ios_simulator/AllNotes.app" "$out/allnotes-$version-ios-simulator.zip"
unzip -tq "$out/allnotes-$version-ios-simulator.zip"
cp "$input/"{AllNotes.exe,THIRD_PARTY_NOTICES.txt} "$build/windows/"
exe="$build/windows/AllNotes.exe"
setup="$out/allnotes-$version-windows-x64-setup.exe"
portable="$out/allnotes-$version-windows-x64-portable.zip"
bash scripts/sign-windows.sh "$exe"
go tool nsgo package -target windows_x64 -from "$build/windows" -o "$setup"
bash scripts/sign-windows.sh "$setup"
zip -q -j -X "$portable" "$exe" "$build/windows/THIRD_PARTY_NOTICES.txt" LICENSE
unzip -tq "$portable"
unzip -p "$portable" AllNotes.exe | cmp - "$exe"
apk="$out/allnotes-$version-android-arm64.apk"
apksigner sign --ks "$keys/android.p12" --ks-key-alias allnotes --ks-pass "file:$keys/android.pass" \
  --v4-signing-enabled false --out "$apk" "$input/intermediate.apk"
apksigner verify --verbose --print-certs "$apk" | tee "$build/android-signature.txt"
grep -Fq 'a0749e40fa13a4d0fe220241093fc3dc570ea8cebcfc2049f2f99d6dedc1aaf0' "$build/android-signature.txt"
cp "$input/SOURCE.txt" "$out/BUILD.txt"
{
  printf 'Actions: Windows x64, Linux x64, Android ARM64\nLocal: macOS ARM64, iOS Simulator, signing and Windows installer\n'
  go version
  xcodebuild -version
  openssl x509 -in "$keys/windows.crt" -noout -fingerprint -sha256 | sed 's/^/Windows /'
} >> "$out/BUILD.txt"
grep -Fq '6A:40:B1:08:D9:FC:37:63:DE:B1:E3:A7:DF:C9:7B:80:3B:26:3F:E8:6D:CB:6C:17:2E:FC:F9:37:E9:80:B7:C7' "$out/BUILD.txt"
[[ $(git rev-parse HEAD) == "$commit" && -z $(git status --porcelain) ]]
(cd "$out" && shasum -a 256 BUILD.txt allnotes-* > SHA256SUMS && shasum -a 256 -c SHA256SUMS)
printf 'Upload only files from: %s\n' "$out"
