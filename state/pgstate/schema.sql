-- PROJECT SYNC state schema (ADR-0001 §2). Metadata only (ADR-0002):
-- no table may hold object content.
CREATE TABLE IF NOT EXISTS sync_pairs (
    id             bigserial PRIMARY KEY,
    name           text NOT NULL UNIQUE,
    src_uri        text NOT NULL,
    dst_uri        text NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    last_synced_at timestamptz
);

CREATE TABLE IF NOT EXISTS objects_state (
    pair_id    bigint NOT NULL REFERENCES sync_pairs(id) ON DELETE CASCADE,
    path       text   NOT NULL,
    src_etag   text   NOT NULL,
    dst_etag   text   NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (pair_id, path)
);
COMMENT ON TABLE objects_state IS 'Per-object sync metadata. Never object content (ADR-0002).';

CREATE TABLE IF NOT EXISTS cursors (
    pair_id     bigint NOT NULL REFERENCES sync_pairs(id) ON DELETE CASCADE,
    side        text   NOT NULL CHECK (side IN ('src', 'dst')),
    delta_token text   NOT NULL,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (pair_id, side)
);

-- v2: source object id, so ID-only delete events from delta feeds map to paths.
ALTER TABLE objects_state ADD COLUMN IF NOT EXISTS src_id text NOT NULL DEFAULT '';

-- v3: pair settings and scheduling for the job queue (still metadata only).
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS src_endpoint     text    NOT NULL DEFAULT '';
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS dst_endpoint     text    NOT NULL DEFAULT '';
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS delete_missing   boolean NOT NULL DEFAULT false;
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS max_delete       integer NOT NULL DEFAULT -1;
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS interval_seconds integer NOT NULL DEFAULT 0;
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS enabled          boolean NOT NULL DEFAULT true;
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS last_enqueued_at timestamptz;
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS last_status      text    NOT NULL DEFAULT '';
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS last_error       text    NOT NULL DEFAULT '';

-- v4: panel users (MFA mandatory), sessions and audit log.
CREATE TABLE IF NOT EXISTS users (
    id             bigserial PRIMARY KEY,
    email          text NOT NULL UNIQUE CHECK (email = lower(email)),
    password_hash  text NOT NULL,
    role           text NOT NULL CHECK (role IN ('admin', 'operator', 'viewer')),
    totp_sealed    text NOT NULL DEFAULT '',   -- AES-GCM sealed secret, '' = not enrolled
    totp_pending   text NOT NULL DEFAULT '',   -- sealed secret during enrollment
    totp_last_step bigint NOT NULL DEFAULT 0,  -- replay protection
    disabled       boolean NOT NULL DEFAULT false,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS sessions (
    token_hash text PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    mfa_ok     boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_user ON sessions(user_id);

CREATE TABLE IF NOT EXISTS audit_log (
    id      bigserial PRIMARY KEY,
    at      timestamptz NOT NULL DEFAULT now(),
    actor   text NOT NULL,           -- user email, "api-token" or "system"
    action  text NOT NULL,
    target  text NOT NULL DEFAULT '',
    ip      text NOT NULL DEFAULT ''
);

-- v5: usage metering (billing is by transferred volume). One row per real run.
CREATE TABLE IF NOT EXISTS usage (
    id              bigserial PRIMARY KEY,
    pair_id         bigint REFERENCES sync_pairs(id) ON DELETE SET NULL,
    pair_name       text NOT NULL,           -- kept when the pair is deleted
    run_at          timestamptz NOT NULL DEFAULT now(),
    bytes_copied    bigint NOT NULL DEFAULT 0,
    objects_copied  bigint NOT NULL DEFAULT 0,
    objects_deleted bigint NOT NULL DEFAULT 0,
    mode            text NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS usage_run_at ON usage(run_at);

-- v6: cloud connections managed from the panel. Secrets are sealed (AES-GCM,
-- CLOUDSYNC_SECRET_KEY) before they reach the database; meta holds only
-- non-secret details (tenant id, client id, account, region).
CREATE TABLE IF NOT EXISTS connections (
    id         bigserial PRIMARY KEY,
    name       text NOT NULL UNIQUE,
    kind       text NOT NULL,
    meta       jsonb NOT NULL DEFAULT '{}',
    sealed     text NOT NULL,
    created_by text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS src_conn_id bigint REFERENCES connections(id) ON DELETE RESTRICT;
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS dst_conn_id bigint REFERENCES connections(id) ON DELETE RESTRICT;

-- Pending OAuth sign-ins: single use, short lived; the PKCE verifier is sealed.
CREATE TABLE IF NOT EXISTS oauth_states (
    state_hash text PRIMARY KEY,
    conn_name  text NOT NULL,
    kind       text NOT NULL,
    meta       jsonb NOT NULL DEFAULT '{}',
    verifier   text NOT NULL,
    actor      text NOT NULL DEFAULT '',
    expires_at timestamptz NOT NULL
);

-- v7: connection health, so the panel can say "sign in again" before a pair fails.
-- health: '' (unknown), 'ok', 'reauth' (sign-in expired or revoked), 'error'.
ALTER TABLE connections ADD COLUMN IF NOT EXISTS health text NOT NULL DEFAULT '';
ALTER TABLE connections ADD COLUMN IF NOT EXISTS health_error text NOT NULL DEFAULT '';
ALTER TABLE connections ADD COLUMN IF NOT EXISTS health_at timestamptz;
CREATE INDEX IF NOT EXISTS usage_pair_run ON usage(pair_id, run_at);

-- v8: run history kept by us (River prunes finished jobs). One row per attempt
-- that reached the providers; failed_objects maps up to 50 keys to their error.
CREATE TABLE IF NOT EXISTS run_log (
    id              bigserial PRIMARY KEY,
    pair_id         bigint NOT NULL REFERENCES sync_pairs(id) ON DELETE CASCADE,
    started_at      timestamptz NOT NULL,
    finished_at     timestamptz NOT NULL DEFAULT now(),
    status          text NOT NULL,             -- ok | error
    mode            text NOT NULL DEFAULT '',  -- full | delta
    trigger         text NOT NULL DEFAULT '',  -- '', full, approved
    objects_copied  bigint NOT NULL DEFAULT 0,
    objects_deleted bigint NOT NULL DEFAULT 0,
    objects_skipped bigint NOT NULL DEFAULT 0,
    bytes_copied    bigint NOT NULL DEFAULT 0,
    objects_failed  bigint NOT NULL DEFAULT 0,
    error           text NOT NULL DEFAULT '',
    failed_objects  jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS run_log_pair ON run_log(pair_id, id DESC);

-- v9: sync direction and conflict policy. mode: 'mirror' (one way) or 'bisync'.
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS mode text NOT NULL DEFAULT 'mirror';
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS conflict_policy text NOT NULL DEFAULT '';
ALTER TABLE run_log ADD COLUMN IF NOT EXISTS conflicts jsonb NOT NULL DEFAULT '[]';

-- v10: client-side encryption. crypt_conn_id is an encryption_key connection;
-- crypt_side: '' (none), 'dst' (encrypt what is written to the destination)
-- or 'src' (the source holds encrypted objects: decrypt them, e.g. a restore).
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS crypt_conn_id bigint REFERENCES connections(id) ON DELETE RESTRICT;
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS crypt_side text NOT NULL DEFAULT '';

-- v11: SHA-256 of each object's content, computed by us during the transfer.
ALTER TABLE objects_state ADD COLUMN IF NOT EXISTS sha256 text NOT NULL DEFAULT '';

-- v12: per-user connection rights, set by admins in the admin panel. Admins
-- reach every connection; other users only those listed here. level: 'read'
-- (browse, copy from) or 'write' (also copy into). root: folder the user is
-- limited to inside the connection ('' = all of it).
CREATE TABLE IF NOT EXISTS connection_access (
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    conn_id bigint NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
    level   text NOT NULL CHECK (level IN ('read', 'write')),
    root    text NOT NULL DEFAULT '',
    PRIMARY KEY (user_id, conn_id)
);

-- v13: tenancy. Every customer (a company or a person) is an org; users,
-- connections, pairs, usage and audit rows belong to one. Rows that existed
-- before stay in org 1. Names are unique per org.
CREATE TABLE IF NOT EXISTS orgs (
    id          bigserial PRIMARY KEY,
    name        text NOT NULL,
    kind        text NOT NULL DEFAULT 'company' CHECK (kind IN ('company', 'personal')),
    require_mfa boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now()
);
INSERT INTO orgs (id, name, kind, require_mfa) VALUES (1, 'Varsayılan', 'company', true) ON CONFLICT (id) DO NOTHING;
SELECT setval('orgs_id_seq', GREATEST((SELECT max(id) FROM orgs), 1));
ALTER TABLE users        ADD COLUMN IF NOT EXISTS org_id bigint NOT NULL DEFAULT 1 REFERENCES orgs(id) ON DELETE CASCADE;
ALTER TABLE connections  ADD COLUMN IF NOT EXISTS org_id bigint NOT NULL DEFAULT 1 REFERENCES orgs(id) ON DELETE CASCADE;
ALTER TABLE sync_pairs   ADD COLUMN IF NOT EXISTS org_id bigint NOT NULL DEFAULT 1 REFERENCES orgs(id) ON DELETE CASCADE;
ALTER TABLE usage        ADD COLUMN IF NOT EXISTS org_id bigint NOT NULL DEFAULT 1 REFERENCES orgs(id) ON DELETE CASCADE;
ALTER TABLE audit_log    ADD COLUMN IF NOT EXISTS org_id bigint NOT NULL DEFAULT 1 REFERENCES orgs(id) ON DELETE CASCADE;
ALTER TABLE oauth_states ADD COLUMN IF NOT EXISTS org_id bigint NOT NULL DEFAULT 1 REFERENCES orgs(id) ON DELETE CASCADE;
ALTER TABLE users        ALTER COLUMN org_id DROP DEFAULT;
ALTER TABLE connections  ALTER COLUMN org_id DROP DEFAULT;
ALTER TABLE sync_pairs   ALTER COLUMN org_id DROP DEFAULT;
ALTER TABLE usage        ALTER COLUMN org_id DROP DEFAULT;
ALTER TABLE audit_log    ALTER COLUMN org_id DROP DEFAULT;
ALTER TABLE oauth_states ALTER COLUMN org_id DROP DEFAULT;
ALTER TABLE sync_pairs  DROP CONSTRAINT IF EXISTS sync_pairs_name_key;
ALTER TABLE connections DROP CONSTRAINT IF EXISTS connections_name_key;
CREATE UNIQUE INDEX IF NOT EXISTS sync_pairs_org_name  ON sync_pairs(org_id, name);
CREATE UNIQUE INDEX IF NOT EXISTS connections_org_name ON connections(org_id, name);
CREATE INDEX IF NOT EXISTS usage_org_run ON usage(org_id, run_at);
CREATE INDEX IF NOT EXISTS audit_org ON audit_log(org_id, id DESC);
CREATE INDEX IF NOT EXISTS users_org ON users(org_id);

-- v14: cron schedules. A pair runs on interval_seconds or on cron (5-field
-- expression, optional CRON_TZ=); next_run_at is computed by the scheduler.
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS cron text NOT NULL DEFAULT '';
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS next_run_at timestamptz;

-- v15: sign-in with Google or Microsoft. subject is the provider's permanent
-- user id, never the email address. Users created this way have no password
-- (password_hash '') until they set one.
CREATE TABLE IF NOT EXISTS user_identities (
    provider   text NOT NULL,
    subject    text NOT NULL,
    user_id    bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, subject)
);
CREATE INDEX IF NOT EXISTS user_identities_user ON user_identities(user_id);

-- v16: drag-and-drop transfers survive a restart. status is transfer.Status
-- as JSON; beat is the owner's heartbeat (NULL = released, free to take over).
CREATE TABLE IF NOT EXISTS transfers (
    id          text PRIMARY KEY,
    org_id      bigint NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
    status      json NOT NULL, -- not jsonb: names may hold characters it refuses
    copied      bigint NOT NULL DEFAULT 0, -- bytes of the files that are complete
    runner      text NOT NULL,
    beat        timestamptz,
    crashes     int NOT NULL DEFAULT 0,
    started_at  timestamptz NOT NULL,
    finished_at timestamptz
);
CREATE INDEX IF NOT EXISTS transfers_open ON transfers(beat) WHERE finished_at IS NULL;
CREATE INDEX IF NOT EXISTS transfers_started ON transfers(started_at DESC);
CREATE INDEX IF NOT EXISTS transfers_org ON transfers(org_id);
-- until when the team may see the names in this transfer: its owner said so
ALTER TABLE transfers ADD COLUMN IF NOT EXISTS shared_until timestamptz;
-- Destination names chosen while copying ("name (2).txt"), kept until the
-- transfer ends so that a resumed one does not copy those files again.
CREATE TABLE IF NOT EXISTS transfer_names (
    transfer_id text NOT NULL REFERENCES transfers(id) ON DELETE CASCADE,
    want        text NOT NULL,
    got         text NOT NULL,
    done        boolean NOT NULL DEFAULT false,
    PRIMARY KEY (transfer_id, want)
);

-- v17: share links that we close ourselves. The address is not stored (it
-- opens the file); link_id lets the cloud's API close it.
CREATE TABLE IF NOT EXISTS share_links (
    id         bigserial PRIMARY KEY,
    org_id     bigint NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
    conn_id    bigint NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
    path       text NOT NULL,
    link_id    text NOT NULL,
    created_by text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    try_at     timestamptz NOT NULL DEFAULT now(), -- closing failed: next attempt
    UNIQUE (conn_id, link_id)
);
CREATE INDEX IF NOT EXISTS share_links_expires ON share_links(expires_at);
CREATE INDEX IF NOT EXISTS share_links_org ON share_links(org_id);
CREATE INDEX IF NOT EXISTS share_links_link ON share_links(link_id);

-- v18: transfers is the record of who moved what. Uploads, downloads and the
-- runs of syncs get a row too (kind); names is what the search looks through.
ALTER TABLE transfers ADD COLUMN IF NOT EXISTS by_email text;

-- what a person accepted and when; cloud '' = the terms of the account itself
ALTER TABLE users ADD COLUMN IF NOT EXISTS terms_due boolean NOT NULL DEFAULT false;
CREATE TABLE IF NOT EXISTS consents (
    user_id  bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    cloud    text NOT NULL,
    version  text NOT NULL,
    at       timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE transfers ADD COLUMN IF NOT EXISTS kind     text NOT NULL DEFAULT 'copy';
ALTER TABLE transfers ADD COLUMN IF NOT EXISTS names    text NOT NULL DEFAULT '';
UPDATE transfers SET by_email = COALESCE(substring(status::text from '"by":"([^"]*)"'), '') WHERE by_email IS NULL;
CREATE INDEX IF NOT EXISTS transfers_by ON transfers(by_email, started_at DESC);
-- A sync belongs to whoever made it: apart from the account's admins nobody
-- else sees it.
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS created_by text;
-- Files and folders of the source that take part; empty = all of it.
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS only_paths text[] NOT NULL DEFAULT '{}';
-- Percent of the run going on now; null when none is.
ALTER TABLE sync_pairs ADD COLUMN IF NOT EXISTS progress smallint;
UPDATE sync_pairs p SET created_by = COALESCE((SELECT a.actor FROM audit_log a
    WHERE a.org_id = p.org_id AND a.action = 'pair.create' AND a.target = p.name ORDER BY a.id DESC LIMIT 1), '')
    WHERE created_by IS NULL;
-- staff: a rank in the site's own team, whose panel reaches across accounts.
-- blocked: kept out by that team; disabled is up to the account's admins.
ALTER TABLE users ADD COLUMN IF NOT EXISTS staff   text NOT NULL DEFAULT '' CHECK (staff IN ('', 'operator', 'admin', 'owner'));
ALTER TABLE users ADD COLUMN IF NOT EXISTS blocked boolean NOT NULL DEFAULT false;

-- Which endings of a transfer are mailed: all, stopped, finished or never.
ALTER TABLE users ADD COLUMN IF NOT EXISTS mail_tell text NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS summary_at timestamptz;
ALTER TABLE users ADD COLUMN IF NOT EXISTS mail_lang text NOT NULL DEFAULT '';

-- One open "forgot password" link per user.
CREATE TABLE IF NOT EXISTS password_resets (
    user_id    bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);

-- Spaces joined from several clouds, as JSON; '' = never saved.
ALTER TABLE users ADD COLUMN IF NOT EXISTS spaces text NOT NULL DEFAULT '';

-- Invitations: who invited an account, and whose address is known to be theirs.
ALTER TABLE orgs ADD COLUMN IF NOT EXISTS invite_code text UNIQUE;
ALTER TABLE orgs ADD COLUMN IF NOT EXISTS invited_by bigint REFERENCES orgs(id) ON DELETE SET NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS email_ok_at timestamptz;
ALTER TABLE users ADD COLUMN IF NOT EXISTS confirm_hash text;

-- The free volume a month became 10 GB for newcomers: accounts made before
-- keep their 50. Runs once, when the column is added.
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = current_schema()
                   AND table_name = 'orgs' AND column_name = 'first_free_bytes') THEN
        ALTER TABLE orgs ADD COLUMN first_free_bytes bigint;
        UPDATE orgs SET first_free_bytes = 50000000000;
    END IF;
END $$;
