# PROJECT SYNC — cloudsync

Go engine and CLI for **one-way incremental sync** between object stores, following
[ADR-0001](docs/adr/0001-sync-engine-architecture.md) (custom Go core + `Provider` adapters).

Adapters today: **S3** (and S3-compatible: MinIO, Cloudflare R2, Wasabi…), **local directory**, **in-memory** (tests).

## Build

```bash
go build -o cloudsync ./cmd/cloudsync
go test -race ./...
```

## Usage

```bash
cloudsync sync s3://source-bucket/data s3://backup-bucket/data
cloudsync sync ./local-dir s3://bucket/prefix --delete --max-delete 100
cloudsync sync s3://a/ s3://b/ --dry-run --exclude "tmp/*" --exclude "*.log"
cloudsync sync s3://a/ s3://b/ --dst-endpoint https://<account>.r2.cloudflarestorage.com
```

| Flag | Meaning |
|---|---|
| `--dry-run` | Show the plan, change nothing |
| `--delete` | Remove destination objects that no longer exist in the source |
| `--max-delete N` | Safety belt: abort before any change if more than N deletes are planned |
| `--exclude GLOB` | Skip matching keys (repeatable) |
| `--workers N` | Parallel transfers (default 4) |
| `--src-endpoint` / `--dst-endpoint` | S3-compatible endpoint URL |
| `-q` | Only print the summary and errors |

Exit codes: `0` ok, `1` some objects failed (others still synced), `2` bad arguments, `3` `--max-delete` exceeded.
Credentials come from the standard AWS chain (env vars, `~/.aws`, IAM role).

## How incremental sync works

The destination keeps a manifest at `.cloudsync/manifest.json` (moves to Postgres per the ADR).
For each synced key it records the source ETag and the destination ETag after the copy. An object
is copied only if it is new, its source ETag changed, or the destination copy was modified or deleted
out of band. ETags are never compared across providers; pre-existing identical objects are adopted
when both sides share a hash (e.g. MD5). Copies stream from `Get` to `Put` (S3 uses the transfer
manager, multipart for large objects). The source is never written.

## Layout

- `provider/` — `Provider` interface, `Object`/`Caps`/`ChangeSet`, error classes (ADR-0001 §1)
- `provider/{s3,local,memory}` — adapters
- `provider/providertest` — conformance suite every adapter runs
- `syncer/` — planner + parallel executor
- `cmd/cloudsync` — CLI
- `internal/s3fake` — in-process fake S3 (gofakes3) for tests, no network or credentials

## Next

Azure Blob / GCS / OneDrive (Graph delta) adapters, Postgres state, River job queue, two-way sync.
