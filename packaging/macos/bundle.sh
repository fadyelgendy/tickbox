#!/bin/sh
# bundle.sh BINARY VERSION OUT_ZIP
#
# Wraps the macOS tickbox-gui binary (ideally universal) in tickbox.app and
# zips it. Also writes the tickbox-desktop Homebrew cask for that zip to
# homebrew/Casks/ beside it, next to GoReleaser's own cask. Runs on any OS,
# so releases can be built on Linux. GoReleaser calls it after making the
# universal binary.
#
# The app isn't signed with a Developer ID or notarized: the Go linker
# ad-hoc signs the arm64 code, which is enough to run once macOS's
# quarantine flag is cleared (see the README).
#
# tickbox.icns was packed from packaging/linux/tickbox.svg rendered at
# 16-1024px, stored as PNG entries (icp4, icp5, ic07-ic14).
set -eu

bin=$1
version=$2
out=$3
here=$(cd "$(dirname "$0")" && pwd)

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

app=$work/tickbox.app
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp "$bin" "$app/Contents/MacOS/tickbox-gui"
chmod 755 "$app/Contents/MacOS/tickbox-gui"
sed "s/VERSION/$version/g" "$here/Info.plist" > "$app/Contents/Info.plist"
printf 'APPL????' > "$app/Contents/PkgInfo"
cp "$here/tickbox.icns" "$app/Contents/Resources/tickbox.icns"

mkdir -p "$(dirname "$out")"
out=$(cd "$(dirname "$out")" && pwd)/$(basename "$out")
rm -f "$out"
(cd "$work" && zip -qry "$out" tickbox.app)

# The Homebrew cask, with this zip's checksum.
sum=$(sha256sum "$out" 2>/dev/null || shasum -a 256 "$out")
sum=${sum%% *}
casks=$(dirname "$out")/homebrew/Casks
mkdir -p "$casks"
sed -e "s/VERSION/$version/" -e "s/SHA256/$sum/" -e '1,2d' "$here/tickbox-desktop.rb" > "$casks/tickbox-desktop.rb"
