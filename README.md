# TON Ledger

A watch-only Telegram bot for tracking public TON addresses. The project aims to show balances, notify subscribers about transfers and swaps, and deliver daily summaries. It will never require seed phrases, private keys or transaction signing.

**Status — multichain architecture, TON mainnet enabled.** Telegram users can save public TON mainnet addresses, rename them and remove them from their own list. PostgreSQL keeps each user's language and list across restarts. Wallet cards show TON, USDT and other jetton balances with estimated USD values. NFTs and notifications are planned. See the [roadmap](docs/roadmap.md).

## Telegram Mini App

The [React and TypeScript app](web/src/app/main.tsx) shows saved wallets, USD estimates and the assets returned by the portfolio scan in English and Russian. The card shows the native balance and the estimated USD value of all priced holdings. Use **Wallets** to switch wallets and tap the abbreviated address to copy it. Tap the eye or the card balance to hide or reveal amounts across the app. Tap an asset to inspect its exact balance and address. Manage subscriptions with `/wallets` in the bot.

For browser development, use Node.js 24 and npm from the repository root.

```sh
npm ci --prefix web
make web-dev
```

Open the local URL printed by Vite (normally [127.0.0.1:5173](http://127.0.0.1:5173)). The development server uses [fictional data](web/src/entities/wallet/api/demo.ts) and works without Docker, Telegram or a bot token. Keep credentials out of `web/` and all `VITE_*` variables.

Run `npm --prefix web run lint` to check [frontend architecture](docs/architecture.md#frontend-layers) with Steiger. Run `make web-build` to check TypeScript and build the production bundle. The build rejects the demo wallet module.

### Connect a test bot

1. Install the web dependencies above and complete the [local bot setup](#run-locally) through starting PostgreSQL and Redis. Stop any running poller for the same token.
2. Run `make run-web`. This type-checks and builds the app into `web/dist`, then starts the bot and serves the build and API at `127.0.0.1:8080`. Run `make web-build` again after UI changes. For a compiled bot, run `./bin/ton-ledger -web 127.0.0.1:8080` from the directory containing `web/dist`.
3. Use a dedicated HTTPS origin that proxies both `/` and `/api/` to that listener. Forward the Authorization header and keep it out of logs. Configure the [Telegram menu button](https://core.telegram.org/bots/webapps#launching-mini-apps-from-the-menu-button) with the HTTPS URL in [BotFather](https://t.me/BotFather) using `/setmenubutton`.
4. Open the menu button in the bot chat. The production build requires [signed Telegram launch data](https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app). Reopen the app after one hour to renew it. Opening the build directly in a browser shows a Telegram sign-in prompt.

### CloudPub on Docker Desktop

For step 3 above, set `CLOUDPUB_TOKEN` in the root `.env` using the agent token from the [CloudPub dashboard](https://cloudpub.ru/dashboard). With `make run-web` running, use a second terminal:

```sh
make cloudpub-up
```

Use the printed HTTPS URL for the test bot menu. The [CloudPub agent](https://cloudpub.ru/docs/docker) forwards requests to `host.docker.internal:8080`, including the Telegram authorization header. It receives only its own token. The Compose profile keeps it out of normal startup and a separate Docker volume retains the agent configuration between runs.

Run `make cloudpub-down` to stop the tunnel. Restore the bot menu separately if you configured it manually. These commands do not change Telegram settings.

## Run locally

Use Go 1.26 or newer, Make, OpenSSL and Docker Compose v2 with support for `up --wait`. Run commands from the repository root.

1. On a fresh checkout, run `make setup` once. It creates a private `.env` with independent random passwords for PostgreSQL and Redis. If you already have `.env`, keep it.
2. Set `TELEGRAM_BOT_TOKEN` in `.env` using a test bot from [BotFather](https://t.me/BotFather). Keep the token out of commits, screenshots and chat messages.
3. Start Docker Desktop, run `make db-up` and `make redis-up`, then `make run`. The app connects to PostgreSQL and applies pending migrations before polling Telegram.
4. Send `/start` in a private chat, tap **Русский**, then send `/help`. **Исходный код** links to this repository.
5. Stop the bot with Ctrl+C and run `make run` again. Send `/start` and check that the menu is still in Russian. Tap **English** to switch back.

The bot uses [long polling](https://core.telegram.org/bots/api#getupdates). Run one instance per token with no active webhook. GitHub Actions runs temporary checks only. Deployment to a Linux VPS is planned.

## Manage addresses

1. Send `/wallets` in a private chat or open **My wallets** from `/start`.
2. Tap **Add address**, choose **TON · mainnet** and send only a public address for that network. Never send a seed phrase or private key. Use **Cancel** or `/cancel` to stop. Prompts expire after five minutes.
3. Choose **Rename** and send a name of 1–40 printable characters. Each user has a separate name for the same address.
4. Open the list again and select an entry to view the full user-friendly address. Choose **Remove** and confirm to remove your subscription. This only changes your list.

For TON, Telegram displays saved addresses in URL-safe, non-bounceable form (`UQ…` for workchain 0 and `Uf…` for workchain -1). Even if you added an `EQ…` or raw address, the displayed address identifies the same account. PostgreSQL keeps the raw address for duplicate detection.

The bot accepts raw addresses on workchains 0 and -1 and checksummed user-friendly addresses in standard or URL-safe Base64. It treats raw addresses as mainnet and rejects test-only flags. Different formats of one address count once. Validation is local and does not check whether an account is active.

## Wallet balances

Add an address or select a wallet in `/wallets`. Its card automatically checks native TON and nonzero jetton balances. The preview puts USDT first and shows up to three other jettons. Tap **🪙 Tokens** to browse the full list and inspect master addresses. Tap **🔄 Refresh** to request fresh balances. If either lookup fails, the other result stays visible. The time of the check is shown in UTC.

The bot sends the public address to [TON Center API v3](https://docs.ton.org/api/v3/accounts/get-account-states) when it opens or refreshes a wallet. It omits the Telegram ID and wallet name. Without an API key the bot spaces requests across all chats by at least one second. A card normally needs two balance requests. Large wallets can require extra pages and a separate USDT lookup. For higher limits set `TONCENTER_API_KEY` in the local `.env` and restart the bot.

USDT is identified by its [official master address](https://tether.to/en/supported-protocols/). Other tokens can share symbols. Check their master addresses before trusting token names. When decimal precision is unavailable, the bot explicitly labels the integer balance as base units.

## USD values and caching

The bot requests indicative rates from [TonAPI Rates](https://docs.tonapi.io/tonapi/rest-api/rates). It sends the native asset identifier and public jetton master addresses. Wallet addresses, quantities, names and Telegram IDs stay out of price requests. `TONAPI_API_KEY` is separate from the TON Center key. Without a token, price requests are spaced by at least 4.2 seconds across chats.

The total includes TON, USDT at its quoted rate and eligible jettons across pages. It excludes filtered tokens, NFTs, staking and DeFi. The bot adds exact values before rounding the total to cents. The preview shows three other jettons. Open **🪙 Tokens** for individual values beyond the preview.

A **Partial estimate** covers available amounts when balances, token precision or prices are missing. **Value unavailable** means the bot cannot price any positive holding or confirm an empty wallet. The seven-second data budget also applies to large portfolios. Tap **🔄 Refresh** to retry. Balances are fetched again and fresh quotes are reused.

All chats on the same blockchain and network share prices for 60 seconds by default. If a refresh fails, the bot can use a saved quote less than five minutes old and shows its original UTC time. Missing quotes from a successful lookup are cached for 60 seconds. Failures never extend a quote's lifetime.

Run `make redis-up` to start the local Redis cache at `127.0.0.1:6379`. This adds a generated `REDIS_PASSWORD` if an existing `.env` lacks the setting. Run `make test-redis` to check the cache with temporary keys. Redis uses 64 MB with LRU eviction and no disk persistence. During outages the bot uses up to 4096 local entries and retries Redis on the next lookup after 30 seconds. `make db-down` stops both services.

## Local PostgreSQL

PostgreSQL 17 listens on `127.0.0.1` using the port in `.env`. The database and role are both `ton_ledger`. The named volume retains data after `make db-down`. Keep the original password with the volume. Editing the environment alone will not rotate an existing database password.

To check persistence without contacting Telegram, run the following commands with Docker running.

```sh
make db-up
make migrate
make test-db
```

The migration command applies the same embedded Goose migrations as normal startup. Migration 3 assigns existing addresses to TON mainnet and preserves subscription IDs and labels. Stop older bot versions before upgrading because new address writes require an explicit blockchain and network. The integration test creates an isolated schema, saves a language and a named address, reopens the pool and reapplies migrations. The tests check the upgrade from migration 2, cross-network address reuse, persistence, duplicate detection, user isolation and concurrent additions at the wallet limit. It removes its schema on exit.

## Offline checks

After downloading dependencies with `go mod download`, the following commands need neither a Telegram token nor a running database.

```sh
make config-check
LOG_LEVEL=debug MAX_WALLETS_PER_USER=25 make config-check
make check
```

## Configuration

Exported environment variables take precedence over `.env`, followed by built-in defaults. See [.env.example](.env.example). Keep the local `.env` out of version control.

| Variable | Default | Accepted values |
| --- | --- | --- |
| `TELEGRAM_BOT_TOKEN` | Empty | Required for polling, optional for offline checks |
| `TONCENTER_API_KEY` | Empty | Optional TON Center key for balance requests |
| `TONAPI_API_KEY` | Empty | Optional bearer token for TonAPI Rates |
| `PRICE_CACHE_TTL` | `60s` | Fresh quote and negative lookup lifetime, at least 1 ms |
| `PRICE_CACHE_STALE_TTL` | `5m` | Maximum age including fresh time, at least `PRICE_CACHE_TTL` |
| `REDIS_ADDR` | `127.0.0.1:6379` | Redis host and port for the bot |
| `REDIS_PASSWORD` | Generated by setup | Password required by the local Redis container |
| `REDIS_DB` | `0` | Nonnegative Redis database index |
| `APP_ENV` | `development` | `development`, `test`, `production` |
| `LOG_LEVEL` | `info` | Go slog levels such as `debug`, `info`, `warn`, `error` |
| `MAX_WALLETS_PER_USER` | `10` | Positive integer |
| `DEFAULT_SPAM_FILTER` | `moderate` | `off`, `moderate`, `strict` |
| `POSTGRES_PASSWORD` | Generated by `make setup` | Required by Compose, migrations and polling |
| `POSTGRES_PORT` | `5432` | Local PostgreSQL port from 1 to 65535 |

Production logs use JSON. The wallet limit applies to new subscriptions. Lowering it keeps existing entries. The spam filter is reserved for the balances milestone.

## Development

Start at [cmd/bot/main.go](cmd/bot/main.go). The [config package](internal/config/config.go) reads settings and returns an error on invalid input. Its [tests](internal/config/config_test.go) use temporary directories so they never read your local secrets.

- [Bot setup](internal/telegram/bot.go) configures [go-telegram/bot](https://github.com/go-telegram/bot) for long polling. [Handlers](internal/telegram/handlers.go) route commands and button clicks. [Queues](internal/telegram/queues.go) preserve order per chat.
- [Menus](internal/telegram/menu.go) use [English and Russian text](internal/i18n/messages.go). The [conversation test](internal/telegram/bot_test.go) runs the SDK with a simulated HTTP transport.
- [Wallet handlers](internal/telegram/wallets.go) call [WalletService](internal/service/wallets.go) for subscriptions and [BalanceService](internal/service/balances.go) for wallet overviews and token pages. Run `go test ./internal/service` to test these workflows offline.
- The [wallet package](internal/wallet/wallet.go) defines network IDs, subscriptions, label validation and balance types. The [registry](internal/blockchain/registry.go) supplies the network menu and routes balance and price lookups. See [Adding a network](docs/architecture.md#adding-a-network) and the [TON adapter](internal/blockchain/ton/provider.go).
- [Storage](internal/storage/storage.go) uses the pgx driver with `database/sql`. Edit [SQL queries](internal/storage/queries/users.sql) and add new [Goose migrations](internal/storage/migrations) for schema changes. Run `make generate` to regenerate the checked-in sqlc code. This uses sqlc v1.31.1. With that version installed locally, use `make generate SQLC=sqlc`.
- `make check` checks formatting, runs Go vet and tests with the race detector. The race detector requires a C compiler.
- `make build` writes the executable to `bin/ton-ledger`.
- [Architecture](docs/architecture.md) describes the planned event and delivery paths.

Use English for code, documentation, issues and pull requests. Write commit subjects in the [Conventional Commits](https://www.conventionalcommits.org/) format.

## License

GNU Affero General Public License, version 3 only (`AGPL-3.0-only`). See [LICENSE](LICENSE).
