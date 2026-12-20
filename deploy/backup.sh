#!/bin/bash
# Run on the backup host. Never store the age identity or the vault key in Git.
set -euo pipefail
umask 077
: "${ORBIPIN_BACKUP_HOST:?use a trusted SSH host for the database export}"
: "${ORBIPIN_BACKUP_RECIPIENT:?use an age recipient, not a private key}"
dir=${ORBIPIN_BACKUP_DIR:-"$HOME/Library/Application Support/OrbiPin/Backups"}
mkdir -p "$dir"
partial=$(mktemp "$dir/.partial.XXXXXXXX")
trap 'rm -f "$partial"' EXIT
target="$dir/orbipin-$(date -u +%Y-%m-%d).dump.age"
# A forced command can further restrict this SSH identity to the export.
ssh -T -o BatchMode=yes -o StrictHostKeyChecking=yes -o ConnectTimeout=20 \
    "$ORBIPIN_BACKUP_HOST" 'runuser -u postgres -- pg_dump --format=custom orbipin' |
    age -r "$ORBIPIN_BACKUP_RECIPIENT" > "$partial"
test -s "$partial"
mv -f "$partial" "$target"
find "$dir" -maxdepth 1 -type f -name 'orbipin-????-??-??.dump.age' -mtime +7 -delete
