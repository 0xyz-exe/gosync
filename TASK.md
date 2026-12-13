# GoSync milestone ledger

Repository: https://github.com/0xyz-exe/gosync (public), branch `main`.

| Milestone | Status | Evidence / remaining |
|---|---|---|
| M1 Foundation | Partial | SQLite schema v3, persistent profile CRUD, `init`, transactional source/destination snapshots and successful-baseline persistence. Stored profile executions persist job status/history; journal supports prepared/applied/committed/recovery-required records with transition tests and reopen persistence; successful profile copies journal operations. Journal replay/reconciliation and ambiguous failure recovery remain unimplemented. |
| M2 Core copy sync | Partial | Direct-path and stored copy profiles execute; baseline metadata cache supports incremental planning with `--verify` full planning hashes; profile runs persist observations and advance baselines only after transfer and full post-sync verification. Dry-run avoids state writes. Cross-process locks for each root acquired in sorted order before scans and held through baseline advancement; local contention/cancellation regression passes. Durable profile job status/history implemented; interruption/failure-injection coverage remains missing. Ignore patterns rejected. |
| M3 Advanced sync | Not done | Mirror deletion, genuine bidirectional reconciliation, conflict management, baseline, durable journal/recovery, watcher/scheduler not implemented. |
| M4 API/dashboard | Not done | No REST API, authentication, dashboard, E2E, or screenshots. |
| M5 Quality/security | Partial | Local Windows tests/vet/module verification/build passed. Exact-head cross-platform CI and Linux race passed at run 49091829713. Local Windows race remains blocked by CGO-disabled toolchain. Fuzzing, benchmarks, vulnerability/secret scans remain pending. |
| M6 Distribution | Partial | Public repository and CI exist. No Docker support, screenshots, or release. |

## Latest evidence
- Latest pushed commit before current changes: `adf044ed73e3c566d06ca1cddf695cba3927adc1`; exact-head CI 49123765191 passed on Windows, macOS, Linux, Linux race.
- Baseline planner uses stored hashes for matching path/size/modtime; `--verify` forces source and destination hashes. Edits preserving size+mtime require `--verify`.
- Profile jobs persist running/terminal status. Schema v3 journal includes state transitions; successful copies are journaled. Uncommitted operations block the next real run for that profile rather than risk overwriting uncertain files. Automatic replay/reconciliation remains unimplemented.
- Root locks use OS file locking across canonical ancestor paths, sorted to avoid deadlock; cancellation-aware, held through sync completion. In-process contention tested; cross-process subprocess proof remains missing.
- Local latest tests, vet, module verification, build and diff check passed before current edits. Linux race and cross-platform CI passed at 49123765191 on `adf044e`; changes since that SHA need fresh CI.
- Remaining: cross-process lock proof, crash/failure injection, safe mirror/bidirectional sync, conflict UX, watcher/scheduler, authenticated REST API, dashboard, Docker, Playwright, screenshots, security scans, complete release.
- Native Windows race is unavailable (CGO disabled); use Linux CI.

This ledger intentionally does not claim completion of the full project brief.