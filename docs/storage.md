# Storage

## Why JSON files plus a journal

The first release needs a store that:

- uses only the standard library
- survives process restarts
- stays easy to inspect and back up
- keeps memory and CPU low

Each resource is a JSON snapshot. Writes are atomic (temp file, fsync, rename). An in-memory index serves reads. `journal.log` records mutations after the snapshot lands.

Alternatives considered:

- A single append-only log as the source of truth needs replay, snapshots, and compaction before it is pleasant to operate.
- SQLite would add CGO or a third-party driver, which this project does not allow.

The file store is the default, not the only possible store. Implement `storage.Store` to add another backend.

## Data directory

Set `--data-dir` or `KLUDD_DATA_DIR`. The process creates the directory tree on open.

## Concurrency

The file store serializes writers with a mutex and allows concurrent readers. It is intended for one `kludd` process per data directory.
