-- name: GetLanguage :one
SELECT language FROM telegram_users WHERE telegram_id = $1;

-- name: CreateUser :exec
INSERT INTO telegram_users (telegram_id) VALUES ($1)
ON CONFLICT (telegram_id) DO NOTHING;

-- name: SetLanguage :exec
INSERT INTO telegram_users (telegram_id, language) VALUES ($1, $2)
ON CONFLICT (telegram_id) DO UPDATE SET language = EXCLUDED.language;
