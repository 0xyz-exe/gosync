# GoSync

GoSync is a local-first Go directory copy utility. The initial implementation provides deterministic dry-run planning, streaming SHA-256 comparisons, bounded concurrent transfers, and destination-local staged file writes. It is deliberately non-destructive: destination-only files are retained.

> **Status: early development.** This is not yet the full synchronization platform described in `PRD.md`. There are no profiles, persistent database, bidirectional sync, mirror deletion, API, dashboard, authentication, crash journal, watcher, Docker image, or release. Do not use as a backup system without independent backups.

## Requirements
Go 1.27 or newer (module target `go 1.27.0`). No third-party dependencies.

## Quick start

```sh
go run ./cmd/gosync sync --source ./source --destination ./backup --dry-run
go run ./cmd/gosync sync --source ./source --destination ./backup --workers 4
go run ./cmd/gosync version
```

`--workers` is bounded to 1–256. Source must be an existing real directory. Destination may be absent and will be created. Equal or nested source/destination roots are rejected. Symlinks and non-regular files are skipped; symlinks are not followed. Files are compared by size then SHA-256. A matching file is not rewritten. Copy mode never deletes destination-only files. A source changed since planning causes that file's transfer to fail rather than publishing stale bytes.

Dry-run prints the proposed file copies and byte estimate. It does not create the destination directory or change files. The current estimate includes every file requiring copy/update; it does not estimate compression or deduplication.

## Safety and limitations

Each transfer writes a temporary file in the destination directory, checks the planned content hash, syncs the file, then renames it into place. Ordinary transfer failures clean up the temporary file. Replacement semantics differ across platforms; Windows replacement uses a backup/rename sequence and is not a crash-atomic transaction. There is no persistent journal, directory fsync guarantee, restart reconciliation, ACL/ownership preservation, conflict detection against destination edits after planning, ignore rules, or process-crash cleanup. Avoid concurrent external edits to either tree while running. Use tested independent backups for important data.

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
- License: [LICENSE](LICENSE)

No dashboard screenshots or benchmark results are included: neither UI nor reproducible benchmark suite exists yet.
