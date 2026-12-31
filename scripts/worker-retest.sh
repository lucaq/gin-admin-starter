#!/usr/bin/env bash
# Run from the repository root. Requires a non-root user and disposable local sockets.
set -euo pipefail
umask 077
for bin in mysqld mysql redis-server go; do command -v "$bin" >/dev/null; done
cd gin-admin-api
go list -deps -test ./internal/modules/jobs ./internal/platform/scheduler ./internal/modules/taskcenter ./internal/bootstrap >/dev/null
GOCACHE=$(go env GOCACHE)
GOMODCACHE=$(go env GOMODCACHE)
d=$(mktemp -d /tmp/gin-jobs.XXXXXXXX)
services=()
cleanup() {
  for pid in "${services[@]:-}"; do kill "$pid" 2>/dev/null || true; done
  for pid in "${services[@]:-}"; do wait "$pid" || true; done
  rm -rf -- "$d"
}
trap cleanup EXIT
export HOME="$d/home"
mkdir "$HOME"
# MySQL 8.0 lacks --no-login-paths. Keep the client on the disposable HOME
# even if the calling shell overrides the login file or default password.
unset MYSQL_PWD MYSQL_TEST_LOGIN_FILE
mysql=(mysqld --no-defaults --mysqlx=0 --skip-networking --datadir="$d/db" --socket="$d/m.sock" --pid-file="$d/mysql.pid" --innodb-buffer-pool-size=64M)
"${mysql[@]}" --initialize-insecure >"$d/mysql.log" 2>&1
"${mysql[@]}" >>"$d/mysql.log" 2>&1 &
services+=("$!")
redis-server --port 0 --unixsocket "$d/r.sock" --unixsocketperm 700 --dir "$d" --save '' --appendonly no >"$d/redis.log" 2>&1 &
services+=("$!")
for ((i=0; i<300; i++)); do
  if [[ -S "$d/r.sock" && -S "$d/m.sock" ]] && mysql --no-defaults --protocol=SOCKET --socket="$d/m.sock" -uroot -e 'SELECT 1' >/dev/null 2>"$d/probe.log"; then
    break
  fi
  sleep 0.1
done
if [[ $i -eq 300 ]]; then cat "$d/mysql.log" "$d/redis.log" "$d/probe.log" >&2; exit 1; fi

export GIN_JOBS_TEST_SOCKET="$d/m.sock" GIN_WORKER_TEST_DIR="$d"
export GOCACHE GOMODCACHE
go build -race -o "$d/worker" ./cmd/worker
# Refuse to count a skipped suite as evidence.
go test -race -p 1 -count=1 -v ./internal/modules/jobs ./internal/platform/scheduler ./internal/modules/taskcenter ./internal/bootstrap | tee "$d/tests"
grep -q '^--- PASS: TestCenterCommands ' "$d/tests"
grep -q '^--- PASS: TestWorkerCluster ' "$d/tests"
grep -q '^--- PASS: TestProcessesAcceptAndTakeOver ' "$d/tests"
grep -q '^--- PASS: TestPausedTriggerTransaction ' "$d/tests"
grep -q '^--- PASS: TestSchedulerScriptOutage ' "$d/tests"
if grep '^--- SKIP:' "$d/tests" | grep -v '^--- SKIP: TestProcessHelper '; then exit 1; fi
