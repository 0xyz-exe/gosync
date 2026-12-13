# GoSync milestone ledger

Repository: https://github.com/0xyz-exe/gosync (public), branch `main`.

| Milestone | Status | Evidence / remaining |
|---|---|---|
| M1 Foundation | Partial | SQLite schema v3, persistent profiles, snapshots/baselines, durable jobs and operation journal. Profile copies journal source intent plus prior destination hash. `recover --profile` reconciles already-published content or replays a pending copy only when source and destination match recorded SHA-256 preconditions; ambiguous rows remain pending. Removes only old regular `.gosync-*.tmp` files. Reopen, idempotency, replay, external-change, and temp-cleanup tests pass. Process-kill/failure-injection coverage and crash recovery on every boundary remain pending. |
| M2 Core copy sync | Partial | Direct-path and stored copy profiles execute; baseline cache/`--verify`; stored jobs/history; cross-process OS root locking (subprocess test); successful profile copies have journaled intent and terminal state. Fail-closed pending-operation check blocks sync until `recover` reconciles provably completed writes. Ignore patterns rejected. |
| M3 Advanced sync | Not done | Mirror deletion, genuine bidirectional reconciliation, conflict management, baseline, durable journal/recovery, watcher/scheduler not implemented. |
| M4 API/dashboard | Not done | No REST API, authentication, dashboard, E2E, or screenshots. |
| M5 Quality/security | Partial | Local Windows tests/vet/module verification/build passed. Exact-head cross-platform CI and Linux race passed at run 49091829713. Local Windows race remains blocked by CGO-disabled toolchain. Fuzzing, benchmarks, vulnerability/secret scans remain pending. |
| M6 Distribution | Partial | Public repository and CI exist. No Docker support, screenshots, or release. |

## Latest evidence
- Latest exact-head CI pending at compaction; latest completed run `49124576972` passed Windows, macOS, Linux and Linux race on `6aa2da7e9f2e844d6f8e7024130ba521a102aacd`.
- Baseline planner reuses hashes by path/size/modtime; `--verify` forces source and destination hashes. Edits preserving size+mtime require `--verify`.
- Profile jobs persist running/terminal status. Schema v3 journal supports transitions and reopening; successful profile copies journal intent and terminal state. Uncommitted operation rows block future sync for that profile; no automatic replay/reconciliation yet.
- OS file locks cover canonical ancestor roots, sorted to avoid deadlock; cancellation-aware, held through sync. A subprocess regression proves lock exclusion/release; cross-platform CI passed on that test.
- Latest local tests, vet, module verification, build and diff check passed on current implementation before last commit; current exact-head CI `49124838489` pending.
- Remaining: crash/failure injection, safe mirror/bidirectional sync, conflict UX, watcher/scheduler, authenticated REST API, dashboard, Docker, Playwright screenshots, security scans, complete release.
- Native Windows race unavailable (CGO disabled); Linux CI covers it.

This ledger intentionally does not claim completion of the full project brief.