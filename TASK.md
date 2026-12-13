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
- Latest local published commit: `b0c7115d089245647e9b3301c0790ef0041581e0`; a further cross-platform lock improvement is in progress.
- Baseline planner uses stored hashes for matching path/size/modtime; `--verify` forces source and destination hashes. Metadata-preserving edits require `--verify`.
- Stored profile runs persist job status/history. SQLite schema v3 includes a durable operation journal with state transitions and restart persistence tests; actual file copies are not yet journaled/recovered.
- Root lock uses OS file locking, sorted canonical ancestor-path locks, cancellation-aware acquisition, held through scan/copy/verification/baseline. Local same-root contention/cancellation test passes. Cross-process subprocess proof is still missing.
- Latest local Windows tests, vet, module verification, build and diff checks passed before current uncommitted lock tweak. Current latest exact-head CI run 49122905921 passed cross-platform and Linux race on 63e0024; local schema migration recursion fix is later and needs a new exact-head CI.
- Still missing: robust process-level lock verification, operation-journal integration/recovery, safe mirror/bidirectional sync, conflict UX, watcher/scheduler, REST API/auth, dashboard, Docker, E2E screenshots/gallery, security scans, complete release.
- Native Windows race is unavailable (CGO disabled); use Linux CI.

This ledger intentionally does not claim completion of the full project brief.