-- +goose Up
CREATE TABLE telegram_users (
    telegram_id bigint PRIMARY KEY CHECK (telegram_id > 0),
    language text NOT NULL DEFAULT 'en' CHECK (language IN ('en', 'ru')),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE telegram_users;
