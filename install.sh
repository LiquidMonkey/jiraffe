#!/bin/sh
# Installs jiraffe from a GitHub release: picks the build for this OS and
# CPU, checks it against the release's checksums.txt, and copies it to
# ~/.local/bin. No sudo, nothing else is changed. Read it before running.
#
#   curl -fsSL https://github.com/LiquidMonkey/jiraffe/releases/latest/download/install.sh | sh
#
# Settings (environment):
#   JIRAFFE_VERSION      release tag to install, e.g. v0.1.0 (default: latest)
#   JIRAFFE_INSTALL_DIR  where to put the binary (default: ~/.local/bin)
set -eu

repo="LiquidMonkey/jiraffe"
version="${JIRAFFE_VERSION:-latest}"
dir="${JIRAFFE_INSTALL_DIR:-$HOME/.local/bin}"
# For testing against a local build; leave unset.
base="${JIRAFFE_BASE_URL:-https://github.com/$repo/releases}"

fail() {
	echo "jiraffe install: $*" >&2
	exit 1
}

case "$(uname -s)" in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) fail "unsupported OS $(uname -s); download a build from https://github.com/$repo/releases" ;;
esac
case "$(uname -m)" in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) fail "unsupported CPU $(uname -m); download a build from https://github.com/$repo/releases" ;;
esac

if [ "$version" = latest ]; then
	url="$base/latest/download"
else
	case "$version" in
	*/* | *..*) fail "JIRAFFE_VERSION must look like v0.1.0, got $version" ;;
	v[0-9]*) ;;
	*) fail "JIRAFFE_VERSION must look like v0.1.0, got $version" ;;
	esac
	url="$base/download/$version"
fi

if command -v curl >/dev/null 2>&1; then
	fetch() { curl -fsSL -o "$2" "$1"; }
elif command -v wget >/dev/null 2>&1; then
	fetch() { wget -q -O "$2" "$1"; }
else
	fail "needs curl or wget"
fi

if command -v sha256sum >/dev/null 2>&1; then
	sha256() { sha256sum "$1" | cut -d' ' -f1; }
elif command -v shasum >/dev/null 2>&1; then
	sha256() { shasum -a 256 "$1" | cut -d' ' -f1; }
else
	fail "needs sha256sum or shasum to check the download"
fi

archive="jiraffe_${os}_${arch}.tar.gz"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "downloading $archive ($version)"
fetch "$url/$archive" "$tmp/$archive" || fail "could not download $url/$archive"
fetch "$url/checksums.txt" "$tmp/checksums.txt" || fail "could not download $url/checksums.txt"

want="$(awk -v f="$archive" '$2 == f { print $1 }' "$tmp/checksums.txt")"
[ -n "$want" ] || fail "$archive is not listed in checksums.txt"
got="$(sha256 "$tmp/$archive")"
[ "$got" = "$want" ] || fail "checksum mismatch for $archive: the download is broken or was tampered with"

tar -xzf "$tmp/$archive" -C "$tmp" jiraffe
mkdir -p "$dir"
# Copy then rename, so a running jiraffe is never half overwritten.
cp "$tmp/jiraffe" "$dir/.jiraffe.new"
chmod 755 "$dir/.jiraffe.new"
mv -f "$dir/.jiraffe.new" "$dir/jiraffe"

echo "installed $("$dir/jiraffe" --version) to $dir/jiraffe"
case ":$PATH:" in
*":$dir:"*) ;;
*) echo "note: $dir is not on your PATH; add it, e.g. in ~/.profile: export PATH=\"$dir:\$PATH\"" ;;
esac
