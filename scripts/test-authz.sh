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
migrate() { "${isolated[@]}" "$d/migrate" "$1"; }
query() { mysql --no-defaults --socket="$d/m.sock" -uroot -NB authz -e "$1"; }
migrate up
migrate down
# The old API could leave a live child under a disabled directory.
query "UPDATE admin_permission_nodes SET status='DISABLED' WHERE route_name='System'"
if migrate up >"$d/invalid-tree" 2>&1; then echo 'Accepted invalid legacy tree' >&2; exit 1; fi
grep -q chk_no_enabled_child_of_disabled_node "$d/invalid-tree"
test "$(query "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema='authz' AND table_name='admin_users' AND column_name='edit_revision'")" = 0
query "UPDATE admin_permission_nodes SET status='ENABLED' WHERE route_name='System'"
migrate up
migrate up
"${isolated[@]}" "$d/cluster" -test.run '^TestAuthorizationCluster$' -test.timeout 300s -test.v | tee "$d/result"
grep -q '^--- PASS: TestAuthorizationCluster ' "$d/result"
if compgen -G "$d/race.*" >/dev/null; then echo 'Race detector reported a failure' >&2; exit 1; fi
