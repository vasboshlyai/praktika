CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    full_name     VARCHAR(150) NOT NULL,
    phone         VARCHAR(20)  NOT NULL UNIQUE,
    email         VARCHAR(100) NOT NULL UNIQUE,
    password_hash TEXT         NOT NULL,
    role          VARCHAR(10)  NOT NULL DEFAULT 'client' CHECK (role IN ('client','admin')),
    created_at    TIMESTAMP    NOT NULL DEFAULT now()
);

CREATE TABLE accounts (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users(id),
    number     VARCHAR(20) NOT NULL UNIQUE,
    type       VARCHAR(20) NOT NULL DEFAULT 'current' CHECK (type IN ('current','savings')),
    balance    BIGINT      NOT NULL DEFAULT 0 CHECK (balance >= 0),
    status     VARCHAR(10) NOT NULL DEFAULT 'active' CHECK (status IN ('active','blocked')),
    opened_at  TIMESTAMP   NOT NULL DEFAULT now()
);

CREATE TABLE transactions (
    id              BIGSERIAL PRIMARY KEY,
    from_account_id BIGINT REFERENCES accounts(id),
    to_account_id   BIGINT REFERENCES accounts(id),
    amount          BIGINT    NOT NULL CHECK (amount > 0),
    type            VARCHAR(10) NOT NULL CHECK (type IN ('transfer','deposit')),
    created_at      TIMESTAMP NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token      VARCHAR(64) PRIMARY KEY,
    user_id    BIGINT    NOT NULL REFERENCES users(id),
    expires_at TIMESTAMP NOT NULL
);

CREATE INDEX idx_accounts_user ON accounts(user_id);
CREATE INDEX idx_tx_from ON transactions(from_account_id);
CREATE INDEX idx_tx_to ON transactions(to_account_id);
