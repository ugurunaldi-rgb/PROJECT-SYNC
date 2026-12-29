# FlingSync — cloudsync

Go engine and CLI for **one-way incremental sync** between object stores, following
[ADR-0001](docs/adr/0001-sync-engine-architecture.md) (custom Go core + `Provider` adapters).

Adapters today: **S3** (and S3-compatible: Cloudflare R2, Backblaze B2, Wasabi, DigitalOcean Spaces, Hetzner, OVHcloud, MinIO…), **Google Cloud Storage**, **Azure Blob Storage**, **OneDrive / SharePoint** (Graph, with delta), **Google Drive** (with changes feed), **Dropbox**, **Box**, **WebDAV** (Nextcloud, ownCloud, pCloud, Yandex Disk, Koofr, kDrive, NAS), **FTP / SFTP**, **local directory**, **in-memory** (tests).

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
cloudsync sync s3://source-bucket/data gs://target-bucket/data
cloudsync sync gs://bucket/ az://container/backup
cloudsync sync onedrive://me/Documents s3://bucket/onedrive-backup
cloudsync sync gdrive://root/Projects onedrive://me/Projects
```

| Flag | Meaning |
|---|---|
| `--dry-run` | Show the plan, change nothing |
| `--delete` | Remove destination objects that no longer exist in the source |
| `--max-delete N` | Safety belt: abort before any change if more than N deletes are planned |
| `--exclude GLOB` | Skip matching keys (repeatable) |
| `--workers N` | Parallel transfers (default 4) |
| `--src-endpoint` / `--dst-endpoint` | S3-compatible or Azure Blob endpoint URL |
| `-q` | Only print the summary and errors |
| `--state URL` | Keep sync state in Postgres (`postgres://…`, or `CLOUDSYNC_STATE_URL`) instead of a manifest in the destination |
| `--full` | With `--state`: ignore the delta token and list everything (periodic reconcile) |
| `--pair NAME` | Pair name in the state DB (default `"SRC -> DST"`); one run per pair at a time |

Exit codes: `0` ok, `1` some objects failed (others still synced), `2` bad arguments, `3` `--max-delete` exceeded, `4` the pair is already running.
Credentials:
- **S3**: standard AWS chain (env vars, `~/.aws`, IAM role).
- **GCS** (`gs://`): Application Default Credentials (`GOOGLE_APPLICATION_CREDENTIALS`, `gcloud auth application-default login`, workload identity).
- **OneDrive / SharePoint** (`onedrive://users/UPN/folder`, `onedrive://sites/SITE_ID/folder`, `onedrive://DRIVE_ID/folder`, or `onedrive://me/folder` with delegated sign-in): `MS_GRAPH_TOKEN`, or DefaultAzureCredential for an app registration (Files.Read.All + Sites.Read.All as a source; Files.ReadWrite.All as a destination). Pilot setup: [docs/PILOT.md](docs/PILOT.md).
- **Google Drive** (`gdrive://root/folder`, or a folder / shared drive id instead of `root`): Application Default Credentials with the Drive scope. As a sync source, Google Docs, Sheets, Slides and Drawings are exported as .docx, .xlsx, .pptx and .pdf (re-exported when edited; Drive's export API caps a file at 10 MB); Forms and other native types are skipped. A Drive destination never lists or touches native documents. Deletes go to the Drive trash.
- **S3-compatible and WebDAV services** are added in the panel (My clouds). The list, with addresses and regions, is `web/src/services.ts`; the server only stores the resulting endpoint (`connections/keyed.go`), so a new S3 or WebDAV service is one line there.
- **Azure** (`az://container/prefix`): `AZURE_STORAGE_CONNECTION_STRING`, or `AZURE_STORAGE_ACCOUNT` + DefaultAzureCredential (env, managed identity, `az login`).

## Broker model (no customer data at rest)

FlingSync is an intermediary: content streams from source to destination and is never written to
our disks or storage; only metadata is kept ([ADR-0002](docs/adr/0002-broker-no-data-at-rest.md)).

## How incremental sync works

State lives either in Postgres (`--state`, package `state/pgstate`: tables `sync_pairs`, `objects_state`, `cursors`, metadata only) or, by default, in a manifest at `.cloudsync/manifest.json` in the destination.
For each synced key it records the source ETag and the destination ETag after the copy. An object
is copied only if it is new, its source ETag changed, or the destination copy was modified or deleted
out of band. ETags are never compared across providers; pre-existing identical objects are adopted
when both sides share a hash (e.g. MD5). Copies stream from `Get` to `Put` (S3 uses the transfer
manager, multipart for large objects). The source is never written.

### Scheduled runs and workers

Pairs can live in the state DB and run on a [River](https://riverqueue.com) job queue in Postgres.
Start as many workers as needed (same or different machines); each pair runs at most once at a time.

```bash
export CLOUDSYNC_STATE_URL=postgres://user:pass@db/cloudsync
cloudsync pair add docs-backup onedrive://me/Documents s3://backup/docs --every 15m --delete --max-delete 100
cloudsync pair add nightly onedrive://me/ s3://backup/me --cron 'CRON_TZ=Europe/Istanbul 0 2 * * *'   # every night 02:00
cloudsync enqueue docs-backup          # run now (deduplicated if already queued)
cloudsync worker --workers 8           # works the queue and schedules due pairs
cloudsync pair list                    # last sync time and status per pair
```

Pairs store URIs and endpoints only; workers take credentials from their own environment. A run that
would exceed `--max-delete` is cancelled for a person to look at; other failures retry with backoff.

The webhook is the operator's: it reports only the pairs of the first (operator) account, never customers'.
Set `CLOUDSYNC_WEBHOOK_URL` on workers to get a JSON POST when a pair starts failing (`run_failed`) and
when it recovers (`run_recovered`); retries of a failing pair stay quiet. The body includes `text`/`content`,
so Slack, Discord, Google Chat and Mattermost incoming webhooks work directly. `ntfy+https://ntfy.sh/TOPIC`
sends ntfy push notifications instead. `cloudsync notify-test` sends a test notification.

Set `CLOUDSYNC_SMTP_URL=smtp://USER:PASSWORD@HOST:587` and `CLOUDSYNC_MAIL_FROM=address` on the API server
to mail people when a transfer that ran for a minute or longer ends. Without them no mail is sent.

Scheduled runs stop before changing anything when they would delete more than 10% of a pair's synced
objects (and more than 5); an admin approves one run with `POST /api/v1/pairs/NAME/run?allow_deletes=true`.
`POST /api/v1/pairs/NAME/preview` (panel: Önizle) is a dry run: what would be copied and deleted, and the
estimated egress cost at the source's list price.

Pairs run one way (`mirror`, default) or both ways (`bisync`, `--mode bisync`): new and changed files flow in both directions, a file
missing on one side is copied from the other (a two-way pair never deletes), and a key changed on both sides is resolved by the
pair's `conflict_policy` (`last_writer_wins` default, `source_wins`, `target_wins`, `keep_both`). The losing
version is first copied to `.conflict/<UTC time>/<key>` (never synced), the conflict is recorded in the run
history and announced through the webhook. Bisync runs list both sides every time (no delta).

Client-side encryption (`provider/crypt`): a pair can encrypt everything it writes to the destination
(`encrypted_side: destination`) or decrypt an encrypted source for a restore (`encrypted_side: source`) with an
`encryption_key` connection (32 random bytes, base64; sealed with CLOUDSYNC_SECRET_KEY). Each object gets a random
data key wrapped with the customer key (AES-256-GCM) and is sealed in 64 KiB AES-256-GCM segments (STREAM
nonces: reordering or truncation fails). Streaming only; listings report plaintext sizes.

Every transfer computes SHA-256 (plus MD5, and SHA-1 when the source reports it) on the stream and checks it
against the digests both sides report and the byte count; a mismatch fails that object with a retryable error.
The SHA-256 is stored with the object's record. With Postgres state, finished records are checkpointed every
200 copies or 30 s, so a worker killed mid-run resumes without copying those objects again.

### REST API, web panel and users

```bash
cd web && npm ci && npm run build && cd ..     # panel is embedded into the binary
go build -o cloudsync ./cmd/cloudsync
export CLOUDSYNC_STATE_URL=postgres://user:pass@db/cloudsync
export CLOUDSYNC_SECRET_KEY=$(openssl rand -hex 32)   # encrypts MFA secrets; keep it stable
cloudsync user add you@company.com --role admin       # asks for a password (min 12 chars)
cloudsync serve --addr :8080                          # behind HTTPS; --insecure-http for local dev only
```

Panel users sign in with email + password and **must** set up TOTP two-factor authentication
(QR code on first login; Google/Microsoft Authenticator etc.). Roles:

| Role | Can |
|---|---|
| Viewer (`viewer`) | see pairs, runs |
| Operator (`operator`) | + add/edit/pause pairs, queue runs |
| Admin (`admin`) | + delete pairs, manage users (roles, disable, reset MFA), read the audit log |

Security details: argon2id password hashes; TOTP secrets sealed with AES-256-GCM; session tokens stored
only as SHA-256 hashes in HttpOnly, Secure, SameSite=Strict cookies (12 h); a custom header guards
cookie-authenticated writes against CSRF; failed logins/codes are rate limited; TOTP codes cannot be
replayed; the last admin cannot be removed; logins, MFA events, pair and user changes go to the audit log.
For automation, `CLOUDSYNC_API_TOKEN` (optional, ≥16 chars) works as an admin bearer token.
`cloudsync user list` and `cloudsync user reset-mfa EMAIL` help when someone loses their phone.

### Delta mode

With `--state`, sources that have a change feed (OneDrive/SharePoint delta, Google Drive changes) are
listed in full only once. The run stores the source's delta token in Postgres (`cursors`), and later runs
plan only what changed since then: new/changed files are checked against the destination with one `Stat`
each, and deletes reported by id are mapped back to paths through the stored source ids. The token only
advances after a run without errors, so failed items are retried. An expired token falls back to a full
listing automatically. Delta mode does not notice edits made directly in the destination; run with
`--full` now and then to reconcile.

## Acceptance and performance
- `CLOUDSYNC_ACCEPTANCE=1 go test -run Acceptance ./provider/gcs`: S3 -> GCS mirror of 10,000 objects, every SHA-256 checked, second run copies nothing (MVP-SPEC §9.1-2; runs in CI).
- `go test ./syncer -run - -bench Copy`: engine cost per worker with in-memory providers (streaming + SHA-256/MD5 verification). Measured about 245 MB/s on one worker of a 4-core CI-class VM, above the 100 MB/s target; real throughput is bounded by the clouds' network.
- `CLOUDSYNC_ACCEPTANCE=1 go test -run ScanMillion ./syncer`: incremental run over 1,000,000 unchanged objects (list both sides, plan, manifest) took about 11 s of engine time (target < 15 min); against S3 add roughly 2,000 list requests (1,000 keys each).

## Layout

- `provider/` — `Provider` interface, `Object`/`Caps`/`ChangeSet`, error classes (ADR-0001 §1)
- `provider/{s3,gcs,azblob,onedrive,gdrive,local,memory}` — adapters
- `provider/providertest` — conformance suite every adapter runs
- `syncer/` — planner + parallel executor
- `api/` — REST API; `web/` — React panel, embedded via `web/embed.go`
- `jobs/` — River queue: `sync_pair` jobs (unique per pair) and the due-pair scheduler
- `provider/registry` — URI → adapter
- `state/pgstate` — Postgres state store (schema migrates on connect; tests need `PGSTATE_TEST_URL`)
- `cmd/cloudsync` — CLI
- `internal/s3fake` — in-process fake S3 (gofakes3) for tests, no network or credentials
- GCS tests use in-process fake-gcs-server; Azure tests run against Azurite when `AZURITE_BLOB_URL` is set (CI does this); OneDrive and Drive tests use `internal/graphfake` and `internal/drivefake`, in-memory API fakes

## Next

Change notifications (S3 events, GCS Pub/Sub, Azure Event Grid), two-way sync.

## Docker

```sh
cp .env.example .env        # set POSTGRES_PASSWORD and CLOUDSYNC_SECRET_KEY (>= 32 chars, back it up)
docker compose up -d --build
docker compose run --rm -it serve user add admin@example.com --role admin
```
One image serves both roles (`serve`, `worker`; distroless, non-root, read-only root FS). Scale workers with
`docker compose up -d --scale worker=3`. Put the panel behind TLS: session cookies are Secure-only.
