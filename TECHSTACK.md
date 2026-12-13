# Technology stack

- Go 1.27 module target; standard library only.
- CLI: `flag`, `os/signal`.
- Traversal and paths: `io/fs`-backed `filepath.WalkDir`, `path/filepath`.
- Content integrity: streaming `crypto/sha256`.
- Concurrency and cancellation: `sync`, bounded workers, `context`.
- Persistence, HTTP, UI, watcher: intentionally absent in current increment.

No third-party dependencies or generated assets.