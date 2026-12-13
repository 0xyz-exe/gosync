# GoSync milestone ledger

Repository: https://github.com/0xyz-exe/gosync (public), branch `main`.

| Milestone | Status | Evidence / remaining |
|---|---|---|
| M1 Foundation | Partial | SQLite schema v1, persistent profile CRUD, `init`; schema migration is minimal. No snapshots, baseline, durable job history, or operation records. |
| M2 Core copy sync | Partial | Direct-path copy and `sync --profile ID_OR_NAME` execute with stored roots/workers. CLI source/destination/workers override profile values. Dry-run, incremental SHA-256 plan, bounded workers, transfer preconditions and safety checks. Profile ignore patterns are rejected as unsupported; verification flag unavailable. No profile-linked job/baseline state. |
| M3 Advanced sync | Not done | Mirror deletion, genuine bidirectional reconciliation, conflict management, baseline, durable journal/recovery, watcher/scheduler not implemented. |
| M4 API/dashboard | Not done | No REST API, authentication, dashboard, E2E, or screenshots. |
| M5 Quality/security | Partial | Local Windows tests/vet/module verification/build passed. Exact-head cross-platform CI and Linux race passed at run 49091829713. Local Windows race remains blocked by CGO-disabled toolchain. Fuzzing, benchmarks, vulnerability/secret scans remain pending. |
| M6 Distribution | Partial | Public repository and CI exist. No Docker support, screenshots, or release. |

## Latest evidence
- Last verified local/remote commit before this change: `bfc327cdb0d9288885aabefa2448de709277b0bd`.
- Exact-head CI: https://github.com/0xyz-exe/gosync/actions/runs/49091829713 — PASS (Windows, macOS, Linux tests/build/vet/module checks; Linux race).
- Prior Windows test defect (timestamp-resolution assumption) fixed in `bfc327c`; subsequent exact-head CI passed.
- Local Windows `go test -count=1 ./...`, `go vet ./...`, `go mod verify`, `go build ./...`: PASS before profile-run addition. Re-run after the current change before commit.
- Local `go test -race`: BLOCKED, `go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`; use Linux CI result for race evidence.

This ledger intentionally does not claim completion of the full project brief.