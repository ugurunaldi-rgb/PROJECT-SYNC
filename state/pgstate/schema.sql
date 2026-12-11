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
