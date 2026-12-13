# GoSync milestone ledger

| Milestone | Status | Evidence / remaining |
|---|---|---|
| M1 Foundation | Partial | PRD, SQLite v1 migrations, persistent profile CRUD, `init`, `profile create/list/show/update/delete` CLI. Job/snapshot persistence and sync-by-profile remain pending. |
| M2 Core copy sync | Partial | Scanner, streaming hashes with metadata rechecks, deterministic plan, dry run, bounded transfer, destination precondition checks, case-collision and reparse-point checks. Broader platform validation pending. |
| M3 Advanced sync | Not done | Bidirectional mode, conflicts, baseline, journal, recovery, watcher/scheduler not implemented. |
| M4 API/dashboard | Not done | No API/authentication/UI/E2E/screenshots. |
| M5 Quality/security | Partial | Windows Go 1.27.5: full tests, vet, module verification and build pass. Race unavailable locally (CGO disabled); Linux race CI is configured but not run. Fuzz, benchmarks and security scanning pending. |
| M6 Distribution | Not done | CI workflow local only; remote repository absent, no publication, Docker, screenshots, or release. |

## Latest local evidence
- `go test -count=1 ./...`: PASS on Windows Go 1.27.5; CLI tests plus SQLite-backed profile persistence/CRUD tests.
- `go vet ./...`: PASS.
- `go mod verify`: PASS.
- `go test -cover ./...`: PASS; CLI package 67.2%, store package 72.1%, overall 56.8% (current branch; launch/main and CLI profile paths are less covered).
- `go test -race ./...`: BLOCKED locally; bundled toolchain reports `go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`. Linux race workflow exists but has not run.
- `go build ./...`: PASS.
- `git diff --check`: PASS after current code/documentation changes.
- GitHub lookup `0xyz-exe/gosync`: repository not found. Nothing published.

This ledger intentionally does not claim completion of the supplied full-project brief.