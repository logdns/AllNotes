#!/usr/bin/env bash
# No project signing credentials on hosted runners. NOT a distribution directory.
set -euo pipefail
export LC_ALL=C
cd "$(dirname "$0")/.."
version=$(awk '/^version: /{print $2}' nsgo.yaml)
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ && $(git rev-parse HEAD) == "$GITHUB_SHA" ]]
targets=linux_x64,windows_x64,android_arm64
go tool nsgo check -target "$targets"
go tool nsgo build -target "$targets" -output dist/ci -open=false -installers=true
cd dist
prefix="ci/AllNotes-$version"
mkdir signing-inputs
out=signing-inputs
for suffix in linux-x64.deb linux-x64.pkg.tar.gz linux-x64.AppImage; do
  file="allnotes-$version-$suffix"
  (cd ci/releases && shasum -a 256 -c "$file.sha256")
  cp "ci/releases/$file" "$out/"
done
cp "$prefix-windows_x64/"{AllNotes.exe,THIRD_PARTY_NOTICES.txt} "$out/"
cp "$prefix-android_arm64/AllNotes.apk" "$out/intermediate.apk"
cd "$out"
printf 'AllNotes %s\ncommit %s\nactions %s/%s\n' "$version" "$GITHUB_SHA" "$GITHUB_RUN_ID" "$GITHUB_RUN_ATTEMPT" > SOURCE.txt
go version >> SOURCE.txt
go tool nsgo version >> SOURCE.txt
shasum -a 256 SOURCE.txt AllNotes.exe THIRD_PARTY_NOTICES.txt intermediate.apk allnotes-* > INPUTS.sha256
