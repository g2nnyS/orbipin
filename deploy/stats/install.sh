#!/bin/sh
# Invoke from the prepared directory as root, with a prebuilt Linux CLI.
set -eu
binary=$(realpath "${1:?provide the orbipin-stats binary}")
cd "$(dirname "$0")"
install -m 0755 "$binary" /usr/local/bin/orbipin-stats
install -D -m 0644 daily.py /usr/local/lib/orbipin/daily.py
install -m 0644 orbipin-stats.service orbipin-stats.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now orbipin-stats.timer
systemctl start orbipin-stats.service
