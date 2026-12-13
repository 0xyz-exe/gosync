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
- Last committed local/remote commit: `cf81e0f0c999cadd69770ceb8f0febe533eae619`.
- Exact-head CI: https://github.com/0xyz-exe/gosync/actions/runs/49096366515 — PASS on `cf81e0f0c999cadd69770ceb8f0febe533eae619` (Windows, macOS, Linux test/build/vet/module checks; Linux race).
- Profile execution added and passed local integration test in that commit; CLI path/worker overrides documented.
- Local commits: `e9d0cd6` adds snapshot/baseline schema and storage; latest working-tree changes integrate snapshots and successful copy baselines into profile sync, plus fail-closed destination divergence handling. Baselines are stored but do not drive planning; no durable jobs or cross-process lock.
- Local `go test -race`: BLOCKED, `go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`; latest supported race evidence is exact-head Linux CI above.

This ledger intentionally does not claim completion of the full project brief.