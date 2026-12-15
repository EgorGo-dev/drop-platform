CREATE TABLE IF NOT EXISTS users (
    id            SERIAL PRIMARY KEY,
    email         TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    created_at    TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS drops (
    id              SERIAL PRIMARY KEY,
    title           TEXT NOT NULL,
    description     TEXT,
    code_prefix     TEXT NOT NULL,
    total_count     INT NOT NULL CHECK (total_count >= 0),
    remaining_count INT NOT NULL CHECK (remaining_count >= 0),
    created_at      TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS claims (
    id         SERIAL PRIMARY KEY,
    drop_id    INT NOT NULL REFERENCES drops (id),
    user_id    INT NOT NULL REFERENCES users (id),
    promo_code TEXT UNIQUE NOT NULL,
    claimed_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (drop_id, user_id)
);