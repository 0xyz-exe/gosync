# GoSync

GoSync is a local-first Go directory copy utility. The initial implementation provides deterministic dry-run planning, streaming SHA-256 comparisons, bounded concurrent transfers, and destination-local staged file writes. It is deliberately non-destructive: destination-only files are retained.

> **Status: early development.** Profiles persist in SQLite and can run copy-mode sync jobs. Stored profile planning reuses cached hashes where file size and modification time match the last successful baseline; `--verify` forces fresh SHA-256 planning hashes. Metadata-based reuse can miss adversarial edits preserving both values; post-sync verification still hashes both trees. No job history; ignore patterns unsupported; bidirectional sync, mirror deletion, API, dashboard, authentication, crash journal, watcher, Docker image, and release remain unimplemented. Do not use as a backup system without independent backups.

## Requirements
Go 1.27 or newer (module target `go 1.27.0`). SQLite persistence uses the pure-Go `modernc.org/sqlite` driver.

## Quick start

```sh
go run ./cmd/gosync init
go run ./cmd/gosync profile create --name documents --source ./source --destination ./backup
go run ./cmd/gosync profile list
go run ./cmd/gosync sync --profile documents --dry-run
go run ./cmd/gosync sync --profile documents --workers 4
go run ./cmd/gosync version
```

The SQLite store persists profiles (`create`, `list`, `show`, `update`, `delete`) with `--db PATH` override; default path is under the user's config directory, or `GOSYNC_DB`. `sync --profile NAME_OR_ID` runs the stored copy profile. `--source`, `--destination`, and `--workers` override stored values; `--verify` forces SHA-256 hashing during planning even where stored metadata matches. Without `--profile`, both paths are required and workers default to the available CPU count. Only copy mode is supported. Profile ignore patterns are rejected rather than silently ignored. Successful profile sync persists snapshots and baseline; job history and operation records are not implemented.

`--workers` is bounded to 1–256. Source must be an existing real directory. Destination may be absent and will be created. Equal or nested source/destination roots are rejected. Symlinks and non-regular files are skipped; symlinks are not followed. Files are compared by size then SHA-256. A matching file is not rewritten. Copy mode never deletes destination-only files. A source changed since planning causes that file's transfer to fail rather than publishing stale bytes.

Dry-run prints the proposed file copies and byte estimate. It does not create the destination directory or change files. The current estimate includes every file requiring copy/update; it does not estimate compression or deduplication.

## Safety and limitations

Each transfer writes a temporary file in the destination directory, checks the planned content hash, syncs the file, rechecks the planned destination state, then renames it into place. Ordinary transfer failures clean up temporary files. Go's `os.Rename` semantics differ by platform; no cross-platform crash-atomic guarantee is claimed. A narrow time-of-check/time-of-use window remains between destination revalidation and rename. Profiles can be stored in SQLite, but jobs do not persist a baseline or recovery journal. There is no directory fsync guarantee, startup recovery, ACL/ownership preservation, ignore-rule enforcement, or process-crash temporary cleanup. Avoid concurrent external edits to either tree while running. Use tested independent backups for important data.

The scanner records regular files, not empty directories. Metadata-based hash caching is not used. Hashing both trees is I/O intensive. Path checks do not eliminate all filesystem TOCTOU races, especially with hostile concurrent directory mutation.

## Development

```sh
gofmt -w cmd/gosync/*.go
go test ./...
go test -race ./...   # requires CGO-enabled toolchain
 go vet ./...
go build ./cmd/gosync
```

## Project docs
- Requirements and explicit scope: [PRD.md](PRD.md)
- Current milestone ledger: [TASK.md](TASK.md)
- Security and threat model: [SECURITY.md](SECURITY.md)
- Stack: [TECHSTACK.md](TECHSTACK.md)
- Contribution workflow: [CONTRIBUTING.md](CONTRIBUTING.md)
- Verified engineering notes: [SKILLS.md](SKILLS.md)
- License: [LICENSE](LICENSE)

No dashboard screenshots or benchmark results are included: neither UI nor reproducible benchmark suite exists yet.
