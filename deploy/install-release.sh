#!/bin/bash
# Provision the constrained deployment account from its public key.
set -euo pipefail
cd "$(dirname "$0")"
read -r kind value _ < "${1:?provide the deployment public key}"
[[ $kind == ssh-ed25519 && $value =~ ^[a-zA-Z0-9+/=]+$ ]]
id orbipin-release >/dev/null 2>&1 || useradd --system --no-create-home --home-dir /var/lib/orbipin-release --shell /bin/sh orbipin-release
install -d -o root -g root -m 755 /var/lib/orbipin-release{,/.ssh}
install -m 755 release.py /usr/local/sbin/orbipin-release
install -m 644 orbipin.service /etc/systemd/system/
install -d -m 700 /etc/orbipin/keys
printf 'restrict,command="/usr/bin/sudo -n /usr/bin/python3 -I /usr/local/sbin/orbipin-release install" %s %s\n' "$kind" "$value" > /var/lib/orbipin-release/.ssh/authorized_keys
chmod 644 /var/lib/orbipin-release/.ssh/authorized_keys
printf '%s\n' 'orbipin-release ALL=(root) NOPASSWD: /usr/bin/python3 -I /usr/local/sbin/orbipin-release install' > /etc/sudoers.d/orbipin-release
chmod 440 /etc/sudoers.d/orbipin-release
visudo -c -f /etc/sudoers.d/orbipin-release
systemctl daemon-reload
systemctl enable orbipin.service
