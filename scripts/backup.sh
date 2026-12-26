#!/usr/bin/env bash
# Backs up the database and receipts into backups/<time>/ and checks the result.
# Deletes nothing. Copy the folder to another machine or cloud storage: a backup
# on the same disk doesn't survive losing the disk.
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
out="${1:-backups}/$(date +%Y%m%d-%H%M%S)"
mkdir -p "$out"
docker compose exec -T db pg_dump -U catering -Fc catering > "$out/database.dump"
docker compose exec -T db pg_restore --list < "$out/database.dump" > /dev/null
if [ -n "$(docker compose --profile full ps -q api)" ]; then
  docker compose --profile full exec -T api tar -C /data/uploads -cf - . > "$out/uploads.tar"
  tar -tf "$out/uploads.tar" > /dev/null
elif [ -d backend/uploads ]; then
  tar -C backend/uploads -cf "$out/uploads.tar" .
fi
echo "Backup written and readable: $out"
