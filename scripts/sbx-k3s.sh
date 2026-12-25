#!/usr/bin/env bash
# Start a throwaway k3s inside the Docker cloud sandbox, which has no init system.
# Run inside the sandbox, then: KUBECONFIG=/etc/rancher/k3s/k3s.yaml deploy/cluster/install.sh
set -euo pipefail
K3S_VERSION=v1.37.4+k3s1
url=https://github.com/k3s-io/k3s/releases/download/${K3S_VERSION/+/%2B}

# The sandbox lacks both; the kubelet needs them.
[ -e /dev/kmsg ] || sudo mknod /dev/kmsg c 1 11
[ -e /etc/hosts ] || printf '127.0.0.1 localhost %s\n::1 localhost\n' "$(cat /proc/sys/kernel/hostname)" | sudo tee /etc/hosts >/dev/null

# Without systemd "/" is not a shared mount, which node-exporter's host volume needs.
sudo mount --make-rshared /

if [ ! -x /usr/local/bin/k3s ]; then
  tmp=$(mktemp -d)
  curl -sfL "$url/k3s" -o "$tmp/k3s"
  (cd "$tmp" && curl -sfL "$url/sha256sum-amd64.txt" | grep ' k3s$' | sha256sum -c)
  sudo install -m 755 "$tmp/k3s" /usr/local/bin/k3s
  sudo ln -sf k3s /usr/local/bin/kubectl
  rm -rf "$tmp"
fi

pgrep -x k3s-server >/dev/null && exit 0
# /var/lib/docker is ext4; containerd cannot stack overlayfs on the root overlay.
sudo sh -c 'setsid nohup k3s server --disable traefik --disable gateway-api-crd \
  --data-dir /var/lib/docker/k3s --kube-proxy-arg=conntrack-max-per-core=0 \
  --write-kubeconfig-mode 644 >/var/log/k3s.log 2>&1 </dev/null &'
