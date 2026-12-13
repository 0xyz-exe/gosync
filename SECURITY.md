# Security

## Scope and deployment
GoSync currently runs only as a local CLI process. It opens paths explicitly supplied by its invoking user; it has no network listener, credentials, database, telemetry, or remote API. Do not expose it as a service; no service authentication or authorization exists.

## Implemented protections
- Reject source/destination roots that are identical or nested; reject symlink roots.
- Walk directory entries without following encountered symlinks; transfer only regular files.
- Normalize planned relative paths and reject traversal outside destination root.
- Stage output in the destination filesystem directory, hash while streaming, compare to the planned source hash, sync file data, then rename.
- Copy mode does not delete destination-only files.
- Bound workers (1–256); cancel on interrupt/termination signals.

## Limitations / threat model
The engine assumes the caller controls or trusts the selected roots. Path validation is not a full defense against a hostile actor concurrently replacing path components: standard-library path checks have TOCTOU windows, and junction/reparse-point behavior varies by OS. Directory creation and rename can follow filesystem-specific semantics. Windows replacement uses a backup/rename sequence and is not transactionally crash-atomic. No durable operation journal, startup recovery, directory durability guarantee, ACL/ownership preservation, destination-concurrency conflict guard, symlink metadata replication, or hard-link policy exists. No protection against disk exhaustion or maliciously huge trees beyond bounded transfer workers. Avoid running against roots modified concurrently by untrusted users.

Never treat GoSync as the only backup. Keep a separate tested backup before synchronizing important data. Report vulnerabilities privately to the repository owner; repository publication is not yet completed.
