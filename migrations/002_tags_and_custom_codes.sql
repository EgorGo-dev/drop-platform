ALTER TABLE drops ADD COLUMN IF NOT EXISTS tags TEXT[] NOT NULL DEFAULT '{}'::TEXT[];

CREATE INDEX IF NOT EXISTS idx_drops_tags ON drops USING GIN (tags);

CREATE TABLE IF NOT EXISTS custom_promo_codes (
    id         BIGSERIAL PRIMARY KEY,
    drop_id    INT NOT NULL REFERENCES drops (id) ON DELETE CASCADE,
    code       VARCHAR(64) NOT NULL UNIQUE,
    is_used    BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_custom_codes_drop_used ON custom_promo_codes (drop_id, is_used);