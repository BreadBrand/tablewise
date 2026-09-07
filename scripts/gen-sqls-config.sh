#!/usr/bin/env bash
# Regenerates .sqls.yml from .env so DB credentials live in one place.
# Run this any time .env's Postgres values change.
set -euo pipefail

cd "$(dirname "$0")/.."

set -a
source .env
set +a

cat > .sqls.yml <<EOF
lowercaseKeywords: false
connections:
  - alias: ${POSTGRES_DB}
    driver: postgresql
    dataSourceName: "host=127.0.0.1 port=5432 user=${POSTGRES_USER} password=${POSTGRES_PASSWORD} dbname=${POSTGRES_DB} sslmode=disable"
EOF

echo "Wrote .sqls.yml from .env"
