#!/usr/bin/env bash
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
