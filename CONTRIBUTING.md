# Contributing

1. Open an issue describing the behavior or defect.
2. Keep changes focused; do not claim features absent from code.
3. Format with `gofmt -w cmd/gosync/*.go`.
4. Run `go test ./...`, `go vet ./...`, and `go build ./cmd/gosync`.
5. Include regression tests for behavior changes, especially path containment, cancellation, and write failures.
6. Describe platform and verification limitations accurately.

No contribution license agreement or automated CI is configured yet.