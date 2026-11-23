-- schema-hash: 9b7355a95f012a3eea4f0c5d8cfa7a95647486eac4c6c33e246eb16d7ba22836
-- Share TwitterAPI.io request admission and provider holds without retaining credentials.
CREATE TABLE IF NOT EXISTS twitter_api_request_gates (
    account TEXT PRIMARY KEY
        CONSTRAINT twitter_api_request_gates_account_check CHECK (account ~ '^[0-9a-f]{64}$'),
    next_allowed_at TIMESTAMPTZ NOT NULL
        CONSTRAINT twitter_api_request_gates_next_allowed_at_check CHECK (isfinite(next_allowed_at))
);
