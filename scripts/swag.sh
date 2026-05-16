#!/usr/bin/env bash
# Regenerate Swagger / OpenAPI artifacts from godoc annotations on handlers.
# Requires the swag CLI:
#   go install github.com/swaggo/swag/cmd/swag@latest
set -euo pipefail
cd "$(dirname "$0")/.."

swag init \
  -g cmd/api/main.go \
  -o api/docs \
  --parseDependency \
  --parseInternal \
  --quiet

echo "swagger docs regenerated in api/docs/"
