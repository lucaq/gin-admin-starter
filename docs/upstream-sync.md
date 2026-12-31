# Reviewing and selectively syncing upstream changes

[简体中文](upstream-sync.zh-CN.md)

Use this guide in a project derived from Gin Admin Starter. Review several versions at once or focus on a single module. **Report your findings first. Only change the project when the owner has authorized implementation.** The public starter repository and the derived project's own code and records are sufficient.

**Example request for a coding agent**

> Follow docs/upstream-sync.md in gin-admin-starter to compare v0.4.0 with this project. Recommend changes, cite evidence and propose verification steps. Leave files untouched.

You can specify a commit or narrow the request to “the task center and its dependencies only.” If an older project lacks this guide, read it in the [upstream repository](https://github.com/lucaq/gin-admin-starter).

## 1. Establish the project baseline

Read the derived project's root `AGENTS.md`, including [Upstream Starter and Sync history](getting-started.md#track-upstream-changes). Note the current branch, commit, uncommitted changes and selected frontend. Keep three facts separate.

- **Original baseline** identifies the source of the project. Keep it permanently.
- **Last verified full sync** can serve as the starting point for comparison. Otherwise start at the original baseline.
- **Partial syncs** cover only their recorded scope. A project that adopted only the v0.3.0 Worker guides still needs to review the task center changes from that version.

For older projects, check import records. Mark unverified fields `unknown`, compare target files, callers and tests directly, and explain any uncertainty. Never infer the baseline from a nearby tag.

## 2. Pin the target and inspect upstream changes

Compare two commits in the **upstream checkout**. This example reviews v0.3.0 through v0.4.0. Substitute the actual starting point and target.

```sh
base=$(git rev-parse --verify 'v0.3.0^{commit}') &&
target=$(git rev-parse --verify 'v0.4.0^{commit}') &&
printf '%s\n' "$base" "$target" &&
git log --oneline "$base..$target" &&
git diff --stat "$base" "$target"
```

Report the target ref and full SHA. Under the [release policy](../CONTRIBUTING.md#releases), routine fixes can ship without a tag. Distinguish the latest release from the default branch tip and state which you used. If you cannot verify the target, identify the missing evidence.

For each intervening version, read available release notes, upgrade guides and migrations. Use `git diff "$base" "$target" -- <path>` to inspect implementation and tests. Trace dependencies, configuration, OpenAPI, clients and deployment changes. For example, when reviewing staff edits in v0.4.0, use the [upgrade guide](security-upgrade.md) to check the form revision, API conflict response and database changes together.

## 3. Compare behavior in the derived project

Compare upstream behavior before and after the change with the current local implementation. Follow callers, local customizations, previous partial syncs and relevant tests. Check the same scenarios even when files have been renamed or split.

| Class | Evidence | Recommendation |
| --- | --- | --- |
| A | Equivalent or stronger local behavior | Retain it and cite verification |
| B | Only some scenarios covered | Fill the gaps |
| C | Same issue confirmed | Prioritize a fix by impact |
| D | Different local business rules or architecture | Design an adaptation |
| E | Feature unused in this project | Skip and explain why |
| F | Insufficient evidence | Specify the smallest useful check |

## 4. Propose a plan

Lead with priorities and what to keep. Use one row per behavior. Assess priority separately from classification. Distinguish static reasoning, historical tests and checks performed now.

| Change | Local evidence and gap | Class | Priority and impact | Proposal and acceptance check |
| --- | --- | --- | --- | --- |
| Example – staff edits | Form sends a revision, server check unverified | F | Review early due to concurrent edits | Inspect the write condition and verify that a stale submission returns a conflict |

List the implementation order, dependencies, compatibility, migration and recovery steps. For decisions requiring the owner, give options and a recommendation with reasons.

## 5. Confirm scope

**Stop here for a review or planning request.** Leave files and sync history untouched. Do not start services, operate on databases or publish changes. If implementation is already authorized, continue within that scope.

## 6. Adapt the selected changes

- Port changes and prerequisites by module. Preserve the local Go module, branding, business rules, permissions, environment and deployment choices. Never overwrite the whole project.
- Update the [selected frontend](frontend.md#frontend-selection-for-a-derived-project), API contracts, configuration examples, tests and docs as applicable. Check external callers even for API-only projects.
- Compare Goose history and actual schemas. Allocate the next available local migration version where needed and preserve applied migrations. Determine whether old and new APIs, clients and Workers can coexist and specify the rollout order.

## 7. Verify and review

Use the derived project's checks. A React project retaining the starter Makefile can run `make check WEB=react`. Adjust for the selected frontend. For authorization or job changes, refer to the scenarios in upstream `make test-authz` or `make test-worker`. Verify migrations, upgrade recovery and failure cases in isolation. Arrange independent review of high-risk changes and retest fixes.

Report passes, failures, skips and gaps. Follow the project's authorization scope for commits, pushes and deployment.

## 8. Record verified results

After validation, append the date, upstream tag or ref, full SHA, scope, retained differences, deferred work and results to the existing [Sync history](getting-started.md#track-upstream-changes) in the derived project. A review alone does not count as a sync.

Record a full sync only when all applicable components have been synced and verified. Revisit deferred items during the next comparison so that partial updates never hide outstanding work.
