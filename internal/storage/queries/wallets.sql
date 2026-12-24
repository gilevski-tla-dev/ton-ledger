-- name: LockUser :one
SELECT telegram_id FROM telegram_users WHERE telegram_id = $1 FOR UPDATE;

-- name: EnsureAddress :exec
INSERT INTO wallet_addresses (blockchain, network, address) VALUES ($1, $2, $3)
ON CONFLICT (blockchain, network, address) DO NOTHING;

-- name: Subscribe :one
INSERT INTO wallet_subscriptions (telegram_id, address_id)
SELECT sqlc.arg(telegram_id)::bigint, id FROM wallet_addresses
WHERE blockchain = sqlc.arg(blockchain) AND network = sqlc.arg(network) AND address = sqlc.arg(address)
ON CONFLICT (telegram_id, address_id) DO NOTHING
RETURNING id;

-- name: CountWallets :one
SELECT count(*) FROM wallet_subscriptions WHERE telegram_id = $1;

-- name: ListWallets :many
SELECT s.id, a.blockchain, a.network, a.address, s.label FROM wallet_subscriptions s
JOIN wallet_addresses a ON a.id = s.address_id
WHERE s.telegram_id = $1 ORDER BY s.id;

-- name: GetWallet :one
SELECT s.id, a.blockchain, a.network, a.address, s.label FROM wallet_subscriptions s
JOIN wallet_addresses a ON a.id = s.address_id
WHERE s.telegram_id = $1 AND s.id = $2;

-- name: RenameWallet :execrows
UPDATE wallet_subscriptions SET label = $3 WHERE telegram_id = $1 AND id = $2;

-- name: RemoveWallet :execrows
DELETE FROM wallet_subscriptions WHERE telegram_id = $1 AND id = $2;
