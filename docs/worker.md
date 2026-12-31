# Background jobs and scheduled work

[中文指南](worker.zh-CN.md) · [Setup](getting-started.md) · [Go registration examples](../gin-admin-api/internal/bootstrap/tasks.go)

The API submits work. A separate binary built from the same module runs handlers. Both use the **same MySQL writer, Redis database and application-specific Redis key prefix**. The API never starts a polling loop. Use the [task center](task-center.md) to inspect jobs, schedules, receipts and Worker status. Admin writes require both `JOBS_ENABLED=true` and `TASK_CENTER_WRITES=true` on the API, plus the relevant permissions and policies.

## Try the local example

Use a disposable installation set up with the [normal setup steps](getting-started.md). For upgrades, back up the database and run the pending migrations first. The worker is optional. Starting the API normally leaves it off. The unmodified template has no active business handlers and refuses to run an empty worker.

~~~sh
WORKER_EXAMPLES_ENABLED=true SCHEDULER_ENABLED=true make up WEB=both WORKER=1
docker compose exec worker /tmp/worker submit sample-1
docker compose exec worker /tmp/worker status sample-1
WORKER_EXAMPLES_ENABLED=true SCHEDULER_ENABLED=true make worker-up REPLICAS=3
make worker-logs
make worker-down
~~~

Use the same environment file and Compose project for every command. Repeating the submit command returns the original operation. Status eventually shows a synthetic report reference. Each completion produces one event and two local receipts. Enabling scheduling adds a once-per-minute plan. No real mail, user accounts or external calls are involved. Stop the example workers and allow in-flight examples to finish before removing the example handlers. Persist settings in the selected local configuration if needed. Do not commit real environment files.

`WORKER=1` enables API submission for the combined startup. Independent `worker-up` uses [compose.worker.yaml](../compose.worker.yaml) and expects the writer to be running and migrated. Its environment file only needs database, Redis and worker settings. It leaves the API unchanged. For standalone CLI commands use `docker compose -f compose.worker.yaml exec worker /tmp/worker status sample-1` with the same environment file. Set `JOBS_ENABLED=true` on independent producers. Use `EXTERNAL=1` for preconfigured external services after migrating the writer. To run natively, set the desired flags and connections in a private backend configuration file and use `make -C gin-admin-api run-worker ENV_FILE=/absolute/path/to/worker.env`. The executable accepts `submit` and `status` only with examples enabled.

## Add a task

1. Register a handler by type and positive format version in [registerTasks](../gin-admin-api/internal/bootstrap/tasks.go). Validate any required adapter before declaring its capability. Deploy compatible workers before enabling new producers. A worker ignores unknown formats.
2. Inject the enabled `jobs.Queue` into the owning service during [API initialization](../gin-admin-api/internal/bootstrap/app.go). Use `Queue.Submit` for one job. Use `Queue.Transaction` for the outer business transaction. Only the winner of `jobs.Accept` may write domain data and call `jobs.Enqueue`, `jobs.Complete` or `jobs.Emit`. Propagate every error. See the [transaction and handler examples](worker.zh-CN.md).
3. Authenticate and authorize first. Pass stable references and normalized business values. Never put secrets in keys, targets, results or error codes. Keep the same identity, key, target, version, parameters and absolute availability time on retries. On an ambiguous commit use `Queue.Lookup` for a simple submission or `jobs.Lookup` for an explicit acceptance. A database failure leaves the result unknown. Recheck access before returning any result.
4. Perform long work outside transactions. Return an `Outcome` whose `Apply` callback locks and revalidates domain state in the final transaction. Respect context cancellation. Execution is at least once. Store an external intent with `MarkExternal` before sending. When `ExternalID` already exists only reconcile that reference. Leave inconclusive results in `reconciling`. Local event consumers perform short transactional writes and enqueue separate work for remote effects.
5. Register `scheduler.Task` with five-field `Cron` or fixed `Every` intervals of at least one second. `Singleton` elects one global trigger. `PerInstance` runs a short local callback on every instance. `Capability` uses an exact resource scope and runs only on matching workers. Use `JobKind` for durable dispatch or `Run` for an idempotent short callback. A unique plan, scope and UTC instant prevents duplicate dispatch. Consecutive jobs can overlap. Use a per-type limit or domain lock if needed.

## Deployment and recovery

Build the API and Worker from the backend directory with separate targets.

~~~sh
docker build --target api -t admin-api:local .
docker build --target worker -t admin-worker:local .
~~~

Use non-default production credentials and provide the Worker only its required configuration. It needs no JWT secrets. Allow a termination grace period longer than `WORKER_SHUTDOWN_TIMEOUT`. Stop new submissions and triggers before rolling back. Retain a compatible consumer for pending work and preserve migrations, receipts and history. Never roll back active work by dropping tables.

MySQL 8.4 with InnoDB, row locks and a session-preserving connection for GET_LOCK is the reference setup. Allow one extra SQL connection per election participant. Redis must support Streams, Lua scripts and expiring keys. The Worker can cold-start with unavailable Redis and return to blocking reads on recovery. API authentication and readiness remain fail-closed. Multiple writers, proxy session multiplexing and automatic writer failover require separate validation.

See the [configuration table and failure semantics](worker.zh-CN.md), [environment example](../gin-admin-api/.env.example) and [migration overview](../gin-admin-api/docs/schema-review.sql). Run `make test-worker` from the repository root as a non-root Unix user with Go, MySQL server/client and redis-server available. It creates disposable services on private sockets and runs race-enabled process tests. Regular unit tests may skip these cases without the harness.
