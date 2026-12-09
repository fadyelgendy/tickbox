#!/bin/sh
# msi.sh EXE VERSION OUT_MSI
#
# Builds the Windows installer for tickbox-gui.exe from tickbox.wxs. Needs
# wixl from msitools (pacman -S msitools, apt install wixl, brew install
# msitools). GoReleaser calls it after building the Windows binary.
#
# The installer isn't code-signed, so Windows SmartScreen warns on first
# run ("More info", then "Run anyway").
set -eu

exe=$1
version=$2
out=$3
here=$(cd "$(dirname "$0")" && pwd)

if ! command -v wixl >/dev/null 2>&1; then
	echo "msi.sh: wixl not found; install msitools to build the Windows installer" >&2
	exit 1
fi

# MSI versions are numbers only: 0.5.2-next becomes 0.5.2.
msiversion=$(printf '%s' "$version" | sed 's/[^0-9.].*$//')

mkdir -p "$(dirname "$out")"
wixl -a x64 \
	-D Version="$msiversion" \
	-D Exe="$exe" \
	-D Icon="$here/tickbox.ico" \
	-o "$out" "$here/tickbox.wxs"
