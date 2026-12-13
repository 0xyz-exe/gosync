# GoSync milestone ledger

Repository: https://github.com/0xyz-exe/gosync (public), branch `main`.

| Milestone | Status | Evidence / remaining |
|---|---|---|
| M1 Foundation | Partial | SQLite schema v2, persistent profile CRUD, `init`, transactional source/destination snapshots and successful-baseline persistence integrated into successful stored copy runs. No durable job history or operation records. |
| M2 Core copy sync | Partial | Direct-path and stored copy profiles execute; profile runs persist source/destination observations and advance a successful baseline only after transfers plus full post-sync hash verification. Dry-run avoids snapshot/baseline writes. No baseline-driven planner/cache, durable jobs, interruption/failure-injection coverage, or process-level root locking. Ignore patterns rejected; verification override unavailable. |
| M3 Advanced sync | Not done | Mirror deletion, genuine bidirectional reconciliation, conflict management, baseline, durable journal/recovery, watcher/scheduler not implemented. |
| M4 API/dashboard | Not done | No REST API, authentication, dashboard, E2E, or screenshots. |
| M5 Quality/security | Partial | Local Windows tests/vet/module verification/build passed. Exact-head cross-platform CI and Linux race passed at run 49091829713. Local Windows race remains blocked by CGO-disabled toolchain. Fuzzing, benchmarks, vulnerability/secret scans remain pending. |
| M6 Distribution | Partial | Public repository and CI exist. No Docker support, screenshots, or release. |

## Latest evidence
- Latest local and published commit: `87579773c4ee1dfdfd97b9c0c6c7a82ab1698486`.
- Exact-head CI: https://github.com/0xyz-exe/gosync/actions/runs/49107755203 — PASS on `87579773c4ee1dfdfd97b9c0c6c7a82ab1698486` (Windows, macOS, Linux tests/build/vet/module verification; Linux race).
- Stored profile execution persists source/destination observations and advances successful copy baseline after transfer and full post-sync hash verification. Dry-run does not write state. Fail-closed detection rejects changed destination contents that conflict with a prior baseline.
- Snapshot and baseline reads are transactionally consistent; writes compare-and-swap expected generations to reject stale writers. Stale generation regression tests pass.
- Local checkpoint adds baseline/snapshot metadata reuse for profile planning; metadata match is heuristic and can miss content changes preserving size+mtime. Force SHA-256 mode bypasses that cache; direct path sync hashes unconditionally. Profile baseline divergence validation also reuses validated prior hashes. Verify local tests before publication; no new exact-head CI yet.
- Remaining major work: no durable job history, cross-process root lock, mirror/bidirectional reconciliation, journal/recovery, watcher/scheduler, API, dashboard, Docker, or screenshot gallery.
- Latest local Windows `go test -count=1 ./...`, vet, module verification, build, `git diff --check`: PASS. Native Windows race testing unavailable (CGO disabled); Linux race passed in exact-head CI.

This ledger intentionally does not claim completion of the full project brief.