#!/bin/sh
# One-time setup, run as root after installing runsc and the first release.
set -eu
cd "$(dirname "$0")"
test -x /usr/local/bin/runsc
test -x /opt/orbipin/current/rootfs/runner
test -x /opt/orbipin/current/orbipin-sandboxd
test -f /opt/orbipin/current/config.json
if ! id -u orbipin-sandbox >/dev/null 2>&1; then
    useradd --system --user-group --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin orbipin-sandbox
fi
install -m 0644 orbipin-sandbox.service /etc/systemd/system/
systemctl daemon-reload
systemctl enable orbipin-sandbox.service
systemctl restart orbipin-sandbox.service
