# GoSync milestone ledger

Repository: https://github.com/0xyz-exe/gosync (public), branch `main`.

| Milestone | Status | Evidence / remaining |
|---|---|---|
| M1 Foundation | Partial | SQLite schema v3, persistent profile CRUD, `init`, transactional source/destination snapshots and successful-baseline persistence. Stored profile executions persist job status/history; journal supports prepared/applied/committed/recovery-required records with transition tests and reopen persistence. Journal is not yet integrated into file operations or replay/reconciliation. |
| M2 Core copy sync | Partial | Direct-path and stored copy profiles execute; baseline metadata cache supports incremental planning with `--verify` full planning hashes; profile runs persist observations and advance baselines only after transfer and full post-sync verification. Dry-run avoids state writes. Cross-process locks for each root acquired in sorted order before scans and held through baseline advancement; local contention/cancellation regression passes. Durable profile job status/history implemented; interruption/failure-injection coverage remains missing. Ignore patterns rejected. |
| M3 Advanced sync | Not done | Mirror deletion, genuine bidirectional reconciliation, conflict management, baseline, durable journal/recovery, watcher/scheduler not implemented. |
| M4 API/dashboard | Not done | No REST API, authentication, dashboard, E2E, or screenshots. |
| M5 Quality/security | Partial | Local Windows tests/vet/module verification/build passed. Exact-head cross-platform CI and Linux race passed at run 49091829713. Local Windows race remains blocked by CGO-disabled toolchain. Fuzzing, benchmarks, vulnerability/secret scans remain pending. |
| M6 Distribution | Partial | Public repository and CI exist. No Docker support, screenshots, or release. |

## Latest evidence
- Latest local and published commit: `be554eb2937c61aa51be60107bd2bf97d5deb39f`.
- Exact-head CI: https://github.com/0xyz-exe/gosync/actions/runs/49115839479 — PASS on `be554eb2937c61aa51be60107bd2bf97d5deb39f` (Windows, macOS, Linux tests/build/vet/module verification; Linux race).
- Stored profile execution persists source/destination observations and advances successful copy baseline after transfer and full post-sync hash verification. Dry-run does not write state. Fail-closed detection rejects changed destination contents that conflict with a prior baseline.
- Snapshot and baseline reads are transactionally consistent; writes compare-and-swap expected generations to reject stale writers. Stale generation regression tests pass.
- Local work in progress: profile planner now reuses matching baseline hashes by path/size/mtime; `--verify` forces content hashing. Same-metadata source edit test passes. Cache remains heuristic for file edits preserving metadata; post-sync verification hashes full trees.
- Remaining major work: no durable job history, cross-process root lock, mirror/bidirectional reconciliation, journal/recovery, watcher/scheduler, API, dashboard, Docker, or screenshot gallery.
- Latest local Windows tests, vet, module verification, build, and diff check passed. Coverage: 70.3%. Native Windows race unavailable (CGO disabled); latest exact-head Linux race was successful CI above.

This ledger intentionally does not claim completion of the full project brief.