# GoSync milestone ledger

Repository: https://github.com/0xyz-exe/gosync (public), branch `main`.

| Milestone | Status | Evidence / remaining |
|---|---|---|
| M1 Foundation | Partial | SQLite schema v3, persistent profiles, snapshots/baselines, durable jobs and operation journal. Profile copies journal source intent plus prior destination hash. `recover --profile` reconciles already-published content or replays a pending copy only when source and destination match recorded SHA-256 preconditions; ambiguous rows remain pending. Removes only old regular `.gosync-*.tmp` files. Reopen, idempotency, replay, external-change, and temp-cleanup tests pass. Process-kill/failure-injection coverage and crash recovery on every boundary remain pending. |
| M2 Core copy sync | Partial | Direct-path and stored copy profiles execute; baseline cache/`--verify`; stored jobs/history; cross-process OS root locking (subprocess test); successful profile copies have journaled intent and terminal state. Fail-closed pending-operation check blocks sync until `recover` reconciles provably completed writes. Ignore patterns rejected. |
| M3 Advanced sync | Partial | Mirror CLI `--mode mirror --delete --dry-run` now prints sorted destination-only deletion candidates after successful source/destination scans; tests prove preview is read-only and non-dry-run execution refuses deletes. Profiles may store `mirror` mode. No deletion occurs; durable inverse journal/recovery still required. Bidirectional sync, conflicts, watcher/scheduler remain unimplemented. |
| M4 API/dashboard | Not done | No REST API, authentication, dashboard, E2E, or screenshots. |
| M5 Quality/security | Partial | Local Windows tests/vet/module verification/build passed. Exact-head cross-platform CI and Linux race passed at run 49091829713. Local Windows race remains blocked by CGO-disabled toolchain. Fuzzing, benchmarks, vulnerability/secret scans remain pending. |
| M6 Distribution | Partial | Public repository and CI exist. No Docker support, screenshots, or release. |

## Latest evidence
- Last verified code: `56cc171c3cbcd77ec87a914a51f724eda2294368`; latest remote CI success `49171691454` passed Windows, macOS, Linux, and Linux race on this SHA. Mirror CLI work is in progress locally, not yet verified or published.
- Mirror planner-only commit enables a sorted deletion preview after successful scans, gated by `--mode mirror --delete --dry-run`. Actual deletes remain disabled pending durable inverse journal/recovery.
- At `56cc171`, local `go test -count=1 ./...`, `go vet ./...`, `go mod verify`, `go build ./...`, and `git diff --check` passed.
- Recovery journals source SHA-256 and prior destination SHA-256/absence; `recover --profile` replays only if both sides satisfy the recorded preconditions. Tests cover existing target, absent target, idempotence, and preserving changed destination. Pending replay is not complete fault-injection or process-kill recovery coverage.
- Baseline planner reuses hashes by path/size/modtime; `--verify` forces hashing. Metadata-preserving edits require `--verify`.
- Root locks cover canonical ancestor roots and are cancellation-aware; subprocess lock test is present. Profile jobs and SQLite journal persist.
- AGENTS.md is absent. PRD.md currently specifies `copy` only and explicitly excludes mirror/bidirectional/API/UI in initial scope; reconcile the user's broader feature brief against that source before destructive implementation. Never enable deletes without explicit per-run authorization, durable inverse/recovery data, complete scans, and destination precondition checks.
- Not implemented: mirror, bidirectional sync/conflicts, watcher/scheduler, authenticated API, dashboard, Docker, security scans, Playwright E2E/screenshots, final metadata/release checks. Node 20 deprecation warnings remain in CI action versions.
- Resume from `ec50bfc099fd175cdebadb646be2e74654b5c36c`: remote `main` matched at start of this session. Read `PRD.md`, `TASK.md`; `AGENTS.md` is absent. No mirror code was implemented in this session. Begin with a separately testable mirror planner that rejects incomplete scans and requires explicit per-run deletion authorization; do not execute deletes until inverse intent and recovery are durable. Then continue the remaining backlog. Do not repeat recovery implementation already committed.

This ledger intentionally does not claim completion of the full project brief.