-- +goose Up
-- Existing rows were validated as TON mainnet by migration 2.
ALTER TABLE wallet_addresses
    ADD COLUMN blockchain text NOT NULL DEFAULT 'ton',
    DROP CONSTRAINT wallet_addresses_network_address_key,
    DROP CONSTRAINT wallet_addresses_network_check,
    DROP CONSTRAINT wallet_addresses_address_check;

ALTER TABLE wallet_addresses
    ALTER COLUMN blockchain DROP DEFAULT,
    ALTER COLUMN network DROP DEFAULT,
    ADD CONSTRAINT supported_network_id CHECK (
        blockchain ~ '^[a-z0-9][a-z0-9_-]{0,23}$'
        AND network ~ '^[a-z0-9][a-z0-9_-]{0,23}$'
    ),
    ADD CONSTRAINT canonical_address CHECK (
        address <> '' AND address = btrim(address)
        AND (blockchain <> 'ton' OR address ~ '^(0|-1):[0-9a-f]{64}$')
    ),
    ADD UNIQUE (blockchain, network, address);

-- +goose Down
-- Refuse a lossy downgrade while addresses from other networks exist.
ALTER TABLE wallet_addresses ADD CONSTRAINT only_ton CHECK (blockchain = 'ton');
ALTER TABLE wallet_addresses
    DROP CONSTRAINT wallet_addresses_blockchain_network_address_key,
    DROP CONSTRAINT supported_network_id,
    DROP CONSTRAINT canonical_address,
    DROP COLUMN blockchain,
    ALTER COLUMN network SET DEFAULT 'mainnet',
    ADD CONSTRAINT wallet_addresses_network_check CHECK (network = 'mainnet'),
    ADD CONSTRAINT wallet_addresses_address_check CHECK (address ~ '^(0|-1):[0-9a-f]{64}$'),
    ADD UNIQUE (network, address);
