#!/usr/bin/env bash
set -euo pipefail
umask 077

usage() {
  cat <<'EOF'
Usage: scripts/healthops-mongo-backup.sh [options]

Creates a Docker Compose backup containing:
  - MongoDB database archive
  - HealthOps data volume archive (.jwt_secret, .ai_enc_key, logs)
  - restore metadata

Options:
  --output DIR        Backup root directory (default: ./backups)
  --compose-file F   Compose file (default: compose.yaml)
  --database NAME    MongoDB database (default: ${MONGODB_DATABASE:-healthops})
  --help             Show this help

Example:
  scripts/healthops-mongo-backup.sh --output /backup/healthops
EOF
}

output_root="./backups"
compose_file="compose.yaml"
database="${MONGODB_DATABASE:-healthops}"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --output)
      output_root="${2:?--output requires a directory}"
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

if [[ ! -f "$compose_file" ]]; then
  echo "Compose file not found: $compose_file" >&2
  exit 1
fi

command -v docker >/dev/null 2>&1 || {
  echo "docker is required" >&2
  exit 1
}

timestamp="$(date -u +%Y%m%dT%H%M%SZ)"
backup_dir="${output_root%/}/${timestamp}"
mkdir -p -m 700 "$backup_dir"
chmod 700 "$backup_dir"

compose=(docker compose -f "$compose_file")

echo "Writing MongoDB archive..."
"${compose[@]}" exec -T mongo sh -c '
  mongodump \
    --username "$MONGO_INITDB_ROOT_USERNAME" \
    --password "$MONGO_INITDB_ROOT_PASSWORD" \
    --authenticationDatabase admin \
    --archive \
    --db "$1"
' sh "$database" > "$backup_dir/mongodb.archive"

echo "Writing HealthOps data archive..."
"${compose[@]}" exec -T healthops tar -C /app/data -czf - . > "$backup_dir/healthops-data.tar.gz"

cat > "$backup_dir/metadata.env" <<EOF
HEALTHOPS_BACKUP_CREATED_AT=$timestamp
HEALTHOPS_COMPOSE_FILE=$compose_file
MONGODB_DATABASE=$database
EOF

echo "Backup complete: $backup_dir"
