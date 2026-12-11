# PROJECT SYNC — cloudsync

Prototype CLI for **one-way incremental sync** between object storage buckets.
Works between any two backends: S3 (and S3-compatible: MinIO, Cloudflare R2, Wasabi…) and local directories.

## Install

```bash
pip install -e ".[s3]"      # runtime with S3 support
pip install -e ".[test]"    # + pytest and moto for tests
```

## Usage

```bash
cloudsync sync s3://source-bucket/data s3://backup-bucket/data
cloudsync sync ./local-dir s3://bucket/prefix --delete
cloudsync sync s3://a/ s3://b/ --dry-run --exclude "tmp/*" --exclude "*.log"
cloudsync sync s3://a/ s3://b/ --dst-endpoint https://<account>.r2.cloudflarestorage.com
```

| Flag | Meaning |
|---|---|
| `--dry-run` | Show the plan, change nothing |
| `--delete` | Remove destination objects that no longer exist in the source |
| `--exclude GLOB` | Skip matching keys (repeatable) |
| `--src-endpoint` / `--dst-endpoint` | S3-compatible endpoint URL |
| `-q` | Only print the summary and errors |

Exit code: `0` success, `1` some objects failed (others still synced), `2` bad arguments.
Credentials come from the standard AWS chain (env vars, `~/.aws`, IAM role).

## How incremental sync works

The destination holds a manifest at `.cloudsync/manifest.json`. For every synced key it records
the source change token (ETag / size+mtime) and the destination token after the copy. On the next run an
object is copied only if it is new, its source token changed, or the destination copy was modified or
deleted out of band. Tokens are never compared across providers, so S3 → local or S3 → R2 is safe.
Identical pre-existing objects (same backend type) are adopted without copying. The source is never written.

## Layout

- `src/cloudsync/stores.py` — `ObjectStore` interface + `LocalStore`, `MemoryStore`, `S3Store`
- `src/cloudsync/sync.py` — planner and executor
- `src/cloudsync/cli.py` — CLI
- `tests/` — engine tests (in-memory), local/CLI tests, S3 tests via moto (no network)

## Known limits (prototype)

- Objects are read fully into memory (no streaming/multipart yet).
- Sequential copies (no parallelism yet).
- Azure Blob / GCS backends not yet implemented (interface is ready for them).
