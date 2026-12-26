#!/usr/bin/env bash
# Restores a backup into a NEW database, leaving the live one alone.
#   scripts/restore.sh backups/20260101-020000 catering_restored
# Use it monthly to prove backups work. To switch over for real, see README.
set -euo pipefail
cd "$(dirname "$0")/.."
from="${1:?backup folder}" name="${2:?new database name}"
[[ "$name" =~ ^[a-z_][a-z0-9_]*$ ]] || { echo "Use only a-z, 0-9 and _ in the name" >&2; exit 1; }
docker compose exec -T db createdb -U catering "$name"   # stops here if it already exists
docker compose exec -T db pg_restore -U catering -d "$name" --exit-on-error < "$from/database.dump"
docker compose exec -T db psql -U catering -d "$name" -c "select (select count(*) from events) events, (select count(*) from payments) payments, (select count(*) from expenses) expenses, (select count(*) from invoices) invoices"
echo "Restored into $name. Receipts are in $from/uploads.tar"
