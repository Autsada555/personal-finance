CREATE TABLE security_prices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    security_id UUID NOT NULL,
    user_id UUID NOT NULL,
    price NUMERIC(28,8) NOT NULL CHECK (price > 0),
    currency_code VARCHAR(8) NOT NULL,
    price_at TIMESTAMPTZ NOT NULL,
    source TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (security_id, user_id, price_at, source),
    FOREIGN KEY (security_id, user_id) REFERENCES securities(id, user_id) ON DELETE RESTRICT
);

CREATE INDEX security_prices_latest_idx ON security_prices (user_id, security_id, price_at DESC);
