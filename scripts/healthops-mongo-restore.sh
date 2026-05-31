#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage: scripts/healthops-mongo-restore.sh --input DIR [options]

Restores a backup created by scripts/healthops-mongo-backup.sh.
The script stops the HealthOps app container, restores MongoDB with --drop,
restores the HealthOps data volume, and starts the app again.

Options:
  --input DIR         Backup directory containing mongodb.archive and healthops-data.tar.gz
  --compose-file F   Compose file (default: compose.yaml)
  --database NAME    MongoDB database (default: value from metadata.env or healthops)
  --yes              Required confirmation for restore
  --help             Show this help

Example:
  scripts/healthops-mongo-restore.sh --input /backup/healthops/20260531T120000Z --yes
EOF
}

input_dir=""
compose_file="compose.yaml"
database=""
confirmed="false"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --input)
      input_dir="${2:?--input requires a backup directory}"
      shift 2
      ;;
    --compose-file)
      compose_file="${2:?--compose-file requires a file}"
      shift 2
      ;;
    --database)
      database="${2:?--database requires a database name}"
      shift 2
      ;;
    --yes)
      confirmed="true"
      shift
      ;;
    --help|-h)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ -z "$input_dir" ]]; then
  echo "--input is required" >&2
  usage >&2
  exit 2
fi
if [[ "$confirmed" != "true" ]]; then
  echo "Restore is destructive. Re-run with --yes after verifying the backup path." >&2
  exit 2
fi
if [[ ! -f "$compose_file" ]]; then
  echo "Compose file not found: $compose_file" >&2
  exit 1
fi
if [[ ! -f "$input_dir/mongodb.archive" ]]; then
  echo "Missing backup file: $input_dir/mongodb.archive" >&2
  exit 1
fi
if [[ ! -f "$input_dir/healthops-data.tar.gz" ]]; then
  echo "Missing backup file: $input_dir/healthops-data.tar.gz" >&2
  exit 1
fi

if [[ -z "$database" && -f "$input_dir/metadata.env" ]]; then
  database="$(grep '^MONGODB_DATABASE=' "$input_dir/metadata.env" | tail -1 | cut -d= -f2- || true)"
fi
database="${database:-${MONGODB_DATABASE:-healthops}}"

command -v docker >/dev/null 2>&1 || {
  echo "docker is required" >&2
  exit 1
}

compose=(docker compose -f "$compose_file")

echo "Stopping HealthOps app..."
"${compose[@]}" stop healthops

echo "Restoring MongoDB database '$database' with --drop..."
"${compose[@]}" exec -T mongo sh -c '
  mongorestore \
    --username "$MONGO_INITDB_ROOT_USERNAME" \
    --password "$MONGO_INITDB_ROOT_PASSWORD" \
    --authenticationDatabase admin \
    --archive \
    --drop \
    --nsInclude "$1.*"
' sh "$database" < "$input_dir/mongodb.archive"

echo "Restoring HealthOps data volume..."
"${compose[@]}" run --rm --no-deps --entrypoint sh healthops \
  -c 'mkdir -p /app/data && tar -C /app/data -xzf -' < "$input_dir/healthops-data.tar.gz"

echo "Starting HealthOps app..."
"${compose[@]}" up -d healthops

echo "Restore complete from: $input_dir"
