#!/usr/bin/env bash
# Sync the working tree into a Docker cloud sandbox and run a command there.
# usage: scripts/sbx.sh 'go test ./...'     (SBX_NAME picks the sandbox, default: modkitsu)
set -euo pipefail
name=${SBX_NAME:-modkitsu}
cd "$(git rev-parse --show-toplevel)"
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
git ls-files -co --exclude-standard -z | while IFS= read -r -d '' f; do [ -e "$f" ] && printf '%s\0' "$f"; done |
  tar --null -T - -czf "$tmp/src.tgz"
export MSYS_NO_PATHCONV=1
command -v cygpath >/dev/null && src=$(cygpath -w "$tmp/src.tgz") || src="$tmp/src.tgz"
sbx --no-input --cloud cp "$src" "$name:/home/agent/src.tgz" >/dev/null
sbx --no-input --cloud exec "$name" bash -c '. /etc/profile.d/dev.sh; d=$HOME/modkitsu; mkdir -p $d && find $d -mindepth 1 -maxdepth 1 ! -name node_modules ! -name web -exec rm -rf {} + ; if [ -d $d/web ]; then find $d/web -mindepth 1 -maxdepth 1 ! -name node_modules -exec rm -rf {} +; fi; tar -xzf $HOME/src.tgz -C $d && cd $d && eval "$0"' "${*:?usage: sbx.sh <command>}"
