-- +goose Up
CREATE TABLE wallet_addresses (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    network text NOT NULL DEFAULT 'mainnet' CHECK (network = 'mainnet'),
    address text NOT NULL CHECK (address ~ '^(0|-1):[0-9a-f]{64}$'),
    UNIQUE (network, address)
);

CREATE TABLE wallet_subscriptions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    telegram_id bigint NOT NULL REFERENCES telegram_users ON DELETE CASCADE,
    address_id bigint NOT NULL REFERENCES wallet_addresses,
    label text NOT NULL DEFAULT '' CHECK (char_length(label) <= 40),
    UNIQUE (telegram_id, address_id)
);

CREATE INDEX wallet_subscriptions_address_idx ON wallet_subscriptions (address_id);

-- +goose Down
DROP TABLE wallet_subscriptions;
DROP TABLE wallet_addresses;
