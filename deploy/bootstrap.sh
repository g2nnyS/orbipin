#!/bin/bash
# Debian 13 with PostgreSQL 17, Caddy and runsc already installed.
set -euo pipefail
cd "$(dirname "$0")"
id orbipin >/dev/null 2>&1 || useradd -r -U --home-dir /var/lib/orbipin --shell /usr/sbin/nologin orbipin
install -d -m 755 /opt/orbipin/releases
install -d -m 700 /etc/orbipin /etc/orbipin/keys
if [[ ! -e /etc/orbipin/vault.key ]]; then
  (umask 077; head -c 32 /dev/urandom > /etc/orbipin/vault.key)
fi
if [[ ! -e /etc/orbipin/production.env ]]; then
  install -m 600 /dev/null /etc/orbipin/production.env
fi
systemctl enable --now postgresql
as_pg() { runuser -u postgres -- "$@"; }
if [[ $(as_pg psql -Atc "SELECT 1 FROM pg_roles WHERE rolname='orbipin'") != 1 ]]; then
  as_pg createuser --no-superuser --no-createdb --no-createrole orbipin
fi
if [[ $(as_pg psql -Atc "SELECT 1 FROM pg_database WHERE datname='orbipin'") != 1 ]]; then
  as_pg createdb --owner=orbipin orbipin
fi
as_pg psql -v ON_ERROR_STOP=1 -d orbipin <<'SQL'
REVOKE ALL ON DATABASE orbipin FROM PUBLIC;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
ALTER ROLE orbipin SET statement_timeout='12s';
ALTER ROLE orbipin SET idle_in_transaction_session_timeout='20s';
SQL
caddy validate --config ./Caddyfile --adapter caddyfile
install -m 644 Caddyfile /etc/caddy/Caddyfile
systemctl enable caddy
systemctl restart caddy
