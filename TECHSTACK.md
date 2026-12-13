# Technology stack

- Go 1.27 module target; standard library only.
- CLI: `flag`, `os/signal`.
- Traversal and paths: `io/fs`-backed `filepath.WalkDir`, `path/filepath`.
- Content integrity: streaming `crypto/sha256`.
- Concurrency and cancellation: `sync`, bounded workers, `context`.
- Persistence: SQLite via pure-Go `modernc.org/sqlite` v1.42.2. Store layer currently includes versioned migration and profile CRUD; job/snapshot/journal persistence is not implemented.
- HTTP, UI, watcher: intentionally absent.

The SQLite driver is the only direct dependency; module checksums lock its transitive dependencies.