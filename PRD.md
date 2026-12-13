# GoSync Product Requirements Document

## Overview
GoSync is a local-first, cross-platform directory synchronization engine. Initial delivery prioritizes safe, auditable one-way copy synchronization; destructive mirror behavior, bidirectional reconciliation, HTTP, and UI remain out of scope until their safety contracts are implemented and tested.

## Problem and users
Developers, administrators, and individuals need repeatable local copies of directory trees without retransferring unchanged files or exposing partial destination files after an interrupted write.

## Objectives
- Provide deterministic copy planning and dry runs.
- Hash files with streaming SHA-256; transfer only files absent or different by content.
- Bound worker concurrency; stage writes beside targets; verify before publication.
- Default to non-destructive behavior and report failures clearly.
- Keep core operations independent of future CLI, API, and UI adapters.

## Use cases
1. Preview files a copy profile would create/update.
2. Copy a source tree into a separate destination while retaining unrelated destination files.
3. Re-run cheaply without rewriting unchanged files.
4. Inspect per-file errors and retry after correcting filesystem conditions.

## Functional requirements
- Profiles: SQLite persistence supports create/list/show/update/delete; `sync --profile ID_OR_NAME` executes enabled copy profiles. Roots are validated during profile creation/update and sync. Profile ignore patterns are rejected until implemented.
- Stored profile syncs persist complete source and destination observations separately from a successful copy baseline. The baseline advances only after successful transfers and full post-sync content verification. Dry-runs do not mutate database state. Planning may reuse cached SHA-256 hashes when path, size, and modification time match the prior baseline/snapshot; this is a performance heuristic that can miss adversarial edits preserving metadata. `--verify` forces fresh hashes during planning. Post-sync verification still hashes complete trees. If baseline persistence fails after filesystem writes, command returns an uncertainty error and the previous baseline remains authoritative.
- Mode: `copy` only. No deletion, mirror, bidirectional mode, conflict policy, watcher, or scheduler in initial increment.
- Scanner: recursively enumerate regular files and directories, skip symlinks and unsupported file types, use slash-normalized relative paths, surface scan errors.
- Planner: SHA-256 comparison; stable sorted actions; files absent/different are copied; identical files skipped; destination-only entries retained.
- Dry run: show planned copy/update/skip counts and bytes; never create or mutate destination files.
- Transfer: bounded workers, destination-local temporary file, streaming copy and checksum, file sync, atomic rename; failed writes preserve prior target where platform replacement permits.
- Validation: source/destination must exist as source directory / destination directory or creatable root; roots cannot be equal or contain one another. Symlink roots rejected.
- CLI: `gosync sync --source PATH --destination PATH [--dry-run] [--workers N]`, `gosync version`, `--help`; nonzero exit on invalid input or operation failure.

## Non-functional requirements
- Go stable toolchain; standard library preferred.
- Memory use independent of individual file size; concurrency bounded by worker count.
- Context cancellation propagated to work scheduling.
- No network listener, credentials, telemetry, or external service.
- Cross-platform behavior documented; atomic rename guarantees vary by OS/filesystem.

## User flow
Run sync with explicit roots → validate roots → scan both trees → compare content hashes → print deterministic plan → exit for dry run or transfer staged files → report results.

## Architecture
CLI adapter → validation/scanner → deterministic planner → bounded transfer workers. No database/API/UI in this increment. Future durable state must have explicit migration, transaction, and recovery semantics before claims of crash recovery.

## Algorithms and state
Content SHA-256 is calculated in fixed-size buffers. Planner hashes regular files and compares relative paths by content. No persistent baseline/cache; no rename inference. The journal/baseline schema is intentionally deferred until a durable recovery design is implemented.

## Security
Reject overlapping roots and symlink roots; do not follow symlinks encountered during traversal; confine relative paths to roots; preserve destination-only files; do not expose filesystem access over a service. Residual TOCTOU and platform-specific replacement limitations must be documented and tested.

## Error handling and recovery
Report per-file transfer failures; remove temporary files on ordinary errors; reruns re-scan and re-plan. Profile copy intents persist source and prior destination hashes. `recover --profile` reconciles verified published content or replays only when source and destination still match journaled preconditions; ambiguous modifications remain pending and block sync. Old regular `.gosync-*.tmp` files are eligible for cleanup. This is not exactly-once execution and does not provide process-kill/failure-injection coverage for every crash boundary.

## Acceptance criteria
- Repeat sync transfers zero files for unchanged trees.
- Dry-run leaves filesystem contents unchanged.
- Copy mode never deletes unrelated destination content.
- Streaming checksum is verified before publishing destination file.
- Worker count is bounded and configurable.
- Invalid/overlapping roots rejected.
- `go test ./...`, `go vet ./...`, formatting and build pass on supported runners.
- Documentation and release claims match the tested feature set.

## Milestones
M1 foundation and PRD; M2 copy scanner/planner/transfer; M3 persisted state and bidirectional safety design; M4 API/dashboard only if secure authorization is established; M5 failure, fuzz, race, platform tests; M6 distribution, CI, publication and authentic UI evidence.

## Scope limits
The supplied target brief describes a much larger product than can be honestly claimed from a scaffold. The SQLite profile persistence layer now exists; CLI profile commands are implemented. Sync-from-profile execution and durability state beyond profile/job schema remain planned. SQLite, API, dashboard, Docker, bidirectional sync, recovery journal, authentication, benchmarks, and screenshots remain pending until implemented and verified.