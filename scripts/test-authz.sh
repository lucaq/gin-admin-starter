#!/usr/bin/env bash
set -euo pipefail
. scripts/test-services.sh
mysql --no-defaults --socket="$d/m.sock" -uroot -e 'CREATE DATABASE authz CHARACTER SET utf8mb4'
go build -o "$d/admin" ./cmd/admin
go build -o "$d/migrate" ./cmd/migrate
go test -race -c -o "$d/cluster" ./internal/bootstrap
# Pass only disposable resources, never the caller's secrets or .env.
isolated=(env -i PATH="$PATH" HOME="$HOME" TZ=UTC GORACE="halt_on_error=1 log_path=$d/race" GIN_MODE=release APP_ENV=test
  GIN_AUTHZ_DIR="$d" GIN_AUTHZ_BROWSER="${GIN_AUTHZ_BROWSER:-}" DB_DSN="root@unix($d/m.sock)/authz?parseTime=true"
  REDIS_ADDR="$d/r.sock" ADMIN_JWT_SECRET="$(openssl rand -hex 32)"
  MEMBER_JWT_SECRET="$(openssl rand -hex 32)")
for step in up down up up; do "${isolated[@]}" "$d/migrate" "$step"; done
"${isolated[@]}" "$d/cluster" -test.run '^TestAuthorizationCluster$' -test.timeout 300s -test.v | tee "$d/result"
grep -q '^--- PASS: TestAuthorizationCluster ' "$d/result"
if compgen -G "$d/race.*" >/dev/null; then echo 'Race detector reported a failure' >&2; exit 1; fi
