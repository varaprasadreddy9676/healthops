#!/bin/sh
set -eu

mkdir -p /app/data
chown -R app:app /app/data

log_pipe="${HEALTHOPS_LOG_PIPE:-/tmp/healthops-log}"
rm -f "$log_pipe"
mkfifo "$log_pipe"
chown app:app "$log_pipe"

su-exec app tee -a /app/data/healthops.log < "$log_pipe" &

exec su-exec app /app/healthops > "$log_pipe" 2>&1
