#!/bin/sh
set -eu
cd "$(dirname "$0")"
install -d -m 0700 /etc/orbipin/monitor
install -D -m 0644 check.py /usr/local/lib/orbipin/monitor.py
install -m 0644 orbipin-monitor.service orbipin-monitor.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now orbipin-monitor.timer
systemctl start orbipin-monitor.service
