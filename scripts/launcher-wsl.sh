#!/usr/bin/env bash
# Builds the Windows installer of the launcher inside WSL (Ubuntu), from what is on disk now.
#   scripts/launcher-wsl.sh setup   once: what the build needs (asks for sudo)
#   scripts/launcher-wsl.sh check   the checks of the pages, clippy and the Rust tests
#   scripts/launcher-wsl.sh [..]    the installer, into launcher/target/wsl; the rest goes to `tauri build`
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
work=${XDG_CACHE_HOME:-$HOME/.cache}/modkitsu-launcher
target=x86_64-pc-windows-gnu
export PATH=$work/tools/node_modules/.bin:$HOME/.cargo/bin:$PATH CARGO_TARGET_DIR=$work/target
mkdir -p "$work/src"

# A copy: node_modules of Windows do not run on Linux, and /mnt/c is slow.
rsync -a --delete --exclude=node_modules --exclude=target --exclude=dist --exclude=gen --exclude=.svelte-kit --exclude=build \
	"$repo/launcher" "$repo/web" "$repo/brand" "$repo/LICENSE" "$work/src/"
cd "$work/src/launcher"

if [ "${1:-}" = setup ]; then
	sudo apt-get update
	sudo apt-get install -y nsis gcc-mingw-w64-x86-64 g++-mingw-w64-x86-64 build-essential \
		libwebkit2gtk-4.1-dev librsvg2-dev libayatana-appindicator3-dev libssl-dev
	npm install --prefix "$work/tools" bun@1.5.0
	rustup toolchain install # the version in rust-toolchain.toml
	rustup target add "$target"
	exit
fi

(cd ../web && bun install --frozen-lockfile)
(cd ui && bun install --frozen-lockfile)

if [ "${1:-}" = check ]; then
	(cd ui && bun run check && bun run lint && bun run test && bun run build)
	cargo fmt --all --check
	cargo clippy --all-targets --locked -- -D warnings
	cargo test --locked
	exit
fi

# Public, not secrets: the id Microsoft knows the launcher by, and what ModKitsu signs offline names with.
public() {
	[ -n "${!1:-}" ] || declare -g "$1=$(cd "$repo" && gh.exe variable get "$1" 2>/dev/null | tr -d '\r')"
	[ -n "${!1}" ] || echo "$1 is not set: this build cannot $2." >&2
	export "${1?}"
}
public MODKITSU_MS_CLIENT_ID "sign in with Microsoft"
public MODKITSU_LEASE_PUBKEY "play offline"

rm -rf "$CARGO_TARGET_DIR/$target/release/bundle"
(cd app && bun --bun ../ui/node_modules/.bin/tauri build --target "$target" --bundles nsis "$@" -- --locked)
mkdir -p "$repo/launcher/target/wsl"
cp -v "$CARGO_TARGET_DIR/$target/release/bundle/nsis/"*.exe "$repo/launcher/target/wsl/"
