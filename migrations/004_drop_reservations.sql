CREATE TABLE IF NOT EXISTS reservations (
    id         SERIAL PRIMARY KEY,
    drop_id    INT NOT NULL REFERENCES drops (id) ON DELETE CASCADE,
    user_id    INT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    promo_code TEXT UNIQUE NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (drop_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_reservations_expires_at ON reservations (expires_at);
