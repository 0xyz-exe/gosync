# Verified engineering lessons

- Hash files with fixed-memory streaming I/O. Capture size/modification time when scanning and recheck before and after hashing; return an error rather than treating a failed hash as a copy plan.
- A sync plan should retain both source hash and destination precondition hash. Recheck the destination immediately before replacement; acknowledge the remaining TOCTOU window unless directory handles and platform APIs eliminate it.
- Bound concurrency with a fixed worker count and task channel. Stop dispatch on context cancellation, close the channel, join workers, and collect per-file errors.
- Keep temporary files in the destination directory so publication stays on the same filesystem. Verify bytes, sync and close before rename. Do not promise crash consistency or identical replacement semantics across OSes without native tests.
- On Windows, inspect reparse-point attributes, not only Go's symlink mode; junctions and other reparse points are not necessarily represented as symlinks.
- SQLite state requires versioned migrations and real file-backed close/reopen tests. A persisted profile is not a persisted sync baseline or crash journal.
- Dry-run must be verified with before/after tree snapshots on both roots, not only by asserting that one expected file is absent.
- Case-fold collision handling should be tested on case-sensitive filesystems; skip only when filesystem behavior prevents creating distinct colliding names.
- Race testing requires a CGO-enabled supported toolchain or verified Linux CI. A workflow definition is not evidence that race tests passed.
