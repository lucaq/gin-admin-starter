# Task center

Both admin clients use `/api/admin/v1/tasks`. See [Getting started](getting-started.md), the [Worker guide](worker.md) and the [Admin OpenAPI contract](../gin-admin-api/api/openapi/admin.yaml). Opening this menu never starts a Worker. There are no member endpoints.

## Pages, endpoints and permissions

Both admin clients use the same page paths. Read endpoints below are relative to `/api/admin/v1/tasks`. Staff positions keep their separate `job:*` permissions.

| Page | UI path | Read endpoint | Read permission |
| --- | --- | --- | --- |
| Overview | `/tasks/overview` | `GET /overview` | `task:overview` |
| Async tasks | `/tasks/async` | `GET /jobs` | `task:list` |
| Scheduled tasks | `/tasks/schedules` | `GET /schedules` | `task:schedule:list` |
| Execution history | `/tasks/executions` | `GET /executions` | `task:execution:list` |
| Transactional events | `/tasks/events` | `GET /events` | `task:event:list` |
| Workers | `/tasks/workers` | `GET /workers` | `task:worker:list` |
| Runtime settings | `/tasks/settings` | `GET /limits` | `task:limit:list` |

Task details and management history require `task:detail` and `task:action:list` respectively. Task commands use `task:retry`, `task:cancel` and `task:reconcile`. Schedule controls use `task:schedule:status` and `task:schedule:trigger`. Redelivery and limit changes use `task:event:redeliver` and `task:limit:edit`. Commands also require the relevant read permission and business policy.

## Try it locally

1. Migrate an isolated environment with `make migrate-up` and sign in as the initial administrator. History is read-only by default.
2. Enable `JOBS_ENABLED`, `WORKER_EXAMPLES_ENABLED`, `SCHEDULER_ENABLED` and `TASK_CENTER_WRITES` locally. Match `SCHEDULER_TIMEZONE` across API and Workers. Restart the API and the selected client, then start the examples with `make worker-up REPLICAS=2`. Leave examples disabled in production.
3. Check Workers for formats, heartbeat and role. Open Scheduled tasks, inspect the next five times for `example.minute` and choose Run now. Enter a reason without sensitive information and confirm the impact. The optional scoped plan needs the `example:reports` capability.
4. Follow the operation from trigger history to Async tasks, Execution history and Transactional events. Verify one successful report and one receipt per consumer. Inspect Runtime settings. The initial shared job budget is 8. Each Worker defaults to two execution slots shared with events.
5. Restore limits and flags and stop the examples. Configuration flags take effect on restart. History and authorized recovery of previously committed commands remain available with writes off.

## Operations

Live queue counts are independent of the historical window. Completion windows are half-open and use UTC. Success rate excludes cancelled, expired and unknown outcomes. Missing legacy times stay unknown. Use comma-separated job status codes and RFC3339 time filters. A claim can precede actual execution or be a lookup.

Retry early changes only the due time. Relaunch requires current business inputs and records a successor. Cancellation affects every unfinished child and cannot undo external effects. Check unknown external outcomes by original reference only. Redelivery targets one approved consumer with no receipt and no remaining automatic schedule. A further failure returns to review.

Filter by execution method or definition match. Matching requires the same name, scope and definition digest. A pending range covers the overdue cursor through the sample time. Check trigger history for the actual compensation. With Worker access, details include live Workers matching the format and capability. Check free slots separately.

Disabling a reliable plan leaves accepted work intact. Re-enabling starts with the next cycle. Manual runs can overlap the regular cycle. Local callbacks are read-only. Pausing a kind blocks ordinary new admissions. Active work and durable cleanup continue. Reducing a limit never revokes an execution lease.

After a lost response, look up the original command. If still missing, inspect history and retry with the same key. Never reset execution counters, remove receipts or release leases based on heartbeat. A stale sample is flagged at three heartbeat intervals. During Redis outages the API may reject access while Workers continue polling and scheduling with MySQL.

## Integration and upgrades

Only `super_admin` receives initial grants. Assign directory, page and action permissions together. Worker, schedule and limit permissions require ALL scope. Map scoped users to complete operations through `Center.Scopes`. No mapping exposes no business rows to regular users. Keep each operation within one authorization boundary.

In `internal/bootstrap/tasks.go`, register policies by kind and format in `configureCenter`. Recheck authority and business versions in `Validate`. Reconstruct current data in `Rebuild`. For external work, register a lookup-only handler and use `Verification` to build a separate check after cancellation or expiry. Approve consumers by name, kind and format. Share reliable definitions through `scheduler.Catalog`. Never contact external services inside an admin transaction. The report example has no external effects.

Back up and rehearse on a copy. Apply 00008 and 00009 before upgrading compatible consumers. Drain old API traffic before applying 00010 because it adds a new menu component. Deploy API and clients together. Verify read-only behavior before enabling writes. For rollback, stop new commands and triggers, reconcile outstanding requests and retain compatible consumers. Disable the new menu nodes before restoring an old API. Preserve history and deduplication evidence. Avoid Down on populated databases. Monitor index cost and growth.

Run `make check WEB=both` and `make test-worker` for both clients and the isolated MySQL and Redis suite. Repeat the local workflow in each browser client.
