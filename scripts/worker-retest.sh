#!/usr/bin/env bash
# Run from the repository root. Requires a non-root user and disposable local sockets.
set -euo pipefail
. scripts/test-services.sh
go build -race -o "$d/worker" ./cmd/worker
# Refuse to count a skipped suite as evidence.
go test -race -p 1 -count=1 -v ./internal/modules/jobs ./internal/platform/scheduler ./internal/modules/taskcenter | tee "$d/tests"
grep -q '^--- PASS: TestCenterCommands ' "$d/tests"
grep -q '^--- PASS: TestWorkerCluster ' "$d/tests"
grep -q '^--- PASS: TestProcessesAcceptAndTakeOver ' "$d/tests"
grep -q '^--- PASS: TestPausedTriggerTransaction ' "$d/tests"
grep -q '^--- PASS: TestSchedulerScriptOutage ' "$d/tests"
if grep '^--- SKIP:' "$d/tests" | grep -v '^--- SKIP: TestProcessHelper '; then exit 1; fi
