#!/bin/sh
# Installs the ModKitsu agent on a Linux machine with systemd.
#
#   agent.sh --url https://modkitsu.com --token <one-time token>
#   agent.sh --url https://modkitsu.com        updates the agent that is here; servers keep running
#   agent.sh --uninstall        removes the agent; servers and their worlds stay
set -eu
umask 022

die() { echo "modkitsu: $*" >&2; exit 1; }

url='' token='' uninstall=''
while [ $# -gt 0 ]; do
	case $1 in
	--url) url=${2%/}; shift 2 ;;
	--token) token=$2; shift 2 ;;
	--uninstall) uninstall=yes; shift ;;
	*) die "unknown option $1" ;;
	esac
done

[ "$(id -u)" = 0 ] || die "run this as root (sudo)"
[ -d /run/systemd/system ] || die "this machine does not run systemd"

if [ -n "$uninstall" ]; then
	systemctl disable --now modkitsu-agent.service modkitsu-helper.service modkitsu-link.service 2>/dev/null || true
	rm -f /etc/systemd/system/modkitsu-agent.service /etc/systemd/system/modkitsu-helper.service \
		/etc/systemd/system/modkitsu-link.service /var/lib/modkitsu-agent/relays.json \
		/usr/local/bin/modkitsu-agent /var/lib/modkitsu-agent/state.json
	rm -rf /var/lib/modkitsu/update
	systemctl daemon-reload
	echo "The agent is removed. Server files stay in /var/lib/modkitsu."
	exit 0
fi

[ -n "$url" ] || die "--url is required"
[ -n "$token" ] || [ -s /var/lib/modkitsu-agent/state.json ] || die "this machine is not a node yet: --token is required"
case $url in
https://* | http://127.0.0.1:* | http://localhost:*) ;;
*) die "the address must use https" ;;
esac
case $(uname -m) in
x86_64) arch=amd64 ;;
aarch64) arch=arm64 ;;
*) die "unsupported processor $(uname -m)" ;;
esac
for tool in curl sha256sum useradd groupadd runuser; do
	command -v "$tool" >/dev/null || die "$tool is missing"
done

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL "$url/agent/modkitsu-agent-linux-$arch" -o "$tmp/modkitsu-agent"
curl -fsSL "$url/agent/modkitsu-agent-linux-$arch.sha256" -o "$tmp/sha256"
[ "$(sha256sum "$tmp/modkitsu-agent" | cut -d' ' -f1)" = "$(cat "$tmp/sha256")" ] || die "the download is damaged"
install -m 0755 "$tmp/modkitsu-agent" /usr/local/bin/modkitsu-agent

getent group modkitsu-agent >/dev/null || groupadd --system modkitsu-agent
id modkitsu-agent >/dev/null 2>&1 ||
	useradd --system --gid modkitsu-agent --no-create-home --home-dir /var/lib/modkitsu-agent --shell /usr/sbin/nologin modkitsu-agent
install -d -m 0755 /etc/modkitsu /var/lib/modkitsu
install -d -m 0700 -o modkitsu-agent -g modkitsu-agent /var/lib/modkitsu-agent

cat >/etc/systemd/system/modkitsu-helper.service <<'UNIT'
[Unit]
Description=ModKitsu helper: the fixed operations that need root

[Service]
ExecStart=/usr/local/bin/modkitsu-agent helper
Group=modkitsu-agent
RuntimeDirectory=modkitsu
RuntimeDirectoryMode=0750
Restart=always
RestartSec=2

[Install]
WantedBy=multi-user.target
UNIT

cat >/etc/systemd/system/modkitsu-agent.service <<'UNIT'
[Unit]
Description=ModKitsu agent: the outbound connection to ModKitsu
Wants=network-online.target
Requires=modkitsu-helper.service
After=network-online.target modkitsu-helper.service

[Service]
ExecStart=/usr/local/bin/modkitsu-agent run
User=modkitsu-agent
Group=modkitsu-agent
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ReadWritePaths=/var/lib/modkitsu-agent
CapabilityBoundingSet=
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
UNIT

systemctl daemon-reload
systemctl enable modkitsu-helper.service modkitsu-agent.service >/dev/null 2>&1
systemctl restart modkitsu-helper.service
i=0
while [ ! -S /run/modkitsu/helper.sock ]; do
	i=$((i + 1))
	[ $i -lt 50 ] || die "the helper did not start; see: journalctl -u modkitsu-helper"
	sleep 0.2
done
[ -z "$token" ] || runuser -u modkitsu-agent -- /usr/local/bin/modkitsu-agent enroll --url "$url" --token "$token"
systemctl restart modkitsu-agent.service
# The helper started it. Enrolled anew, it has to read the new keys; otherwise it is left alone.
[ -z "$token" ] || systemctl restart modkitsu-link.service
if [ -z "$token" ]; then
	echo "The agent is updated to version $(/usr/local/bin/modkitsu-agent version)."
	exit 0
fi
echo "This machine is connected to ModKitsu."
echo "Players connect to the port of each server: open it in your firewall if you have one."
echo "Servers that use the relay of ModKitsu need no open port."
