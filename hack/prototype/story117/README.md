# Story 1.17 spike harness (archive)

Product converter entrypoint and image live under:

- `build/converter/entrypoint.sh`
- `build/converter/Containerfile`
- `internal/worker/converter.go`

Build product images with `make images`.

This tree keeps the original etl7 evidence harness (`harness.py`, `manual/`) for
audit only. Do not treat it as the living product path.
