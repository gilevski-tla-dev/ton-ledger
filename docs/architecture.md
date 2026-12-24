# Architecture

## Current runtime

One Go process polls Telegram for messages and button clicks in private chats. Before polling, it connects to the local PostgreSQL database through the pgx driver and applies embedded Goose migrations. The application and migrations share a single connection pool with up to eight connections.

The bot is a modular monolith. `cmd/bot/main.go` wires the PostgreSQL store and TON Center client alongside the TonAPI client and cache adapters. The services depend on the Go standard library and the `wallet` domain package. Telegram, SQL drivers and HTTP clients stay outside the services.

- `internal/telegram` handles commands, callback data, prompts, localization, keyboards and delivery. It accesses language preferences through `LanguageStore`.
- [WalletService](../internal/service/wallets.go) validates input using the domain helpers and manages subscriptions through `WalletRepository`. It owns the subscription limit.
- [BalanceService](../internal/service/balances.go) resolves subscriptions through `WalletService` and requests public data through `BalanceProvider`. It filters tokens and computes USD valuations.
- [PriceService](../internal/service/prices.go) coordinates `PriceProvider` and `PriceCache`. It owns freshness, request coalescing and fallback to stale quotes.
- `internal/storage` executes sqlc-generated queries and controls transactions. `internal/toncenter` handles HTTP requests, rate limits, response validation and conversion to domain types.

The PostgreSQL store persists language preferences. The first menu or help request creates a row with a Telegram ID, language and creation time. The default language is English. A concurrent first visit cannot overwrite an existing choice. A language change uses an upsert so that buttons on older messages also work. The bot edits the menu only after the write succeeds. A storage failure produces a bilingual warning and leaves the existing menu intact.

The go-telegram/bot SDK polls and routes updates in arrival order. Handlers enqueue work in eight bounded FIFO queues. A private chat always maps to the same worker, so a language change precedes a subsequent help request. Chats sharing a worker also share any delay. Each button click is acknowledged before editing the menu. Group messages and callbacks from a different user cannot change preferences.

Menu replies are best effort. Telegram can confirm updates while work is still in memory, so a restart may lose pending replies. A rate-limited send is retried once after the requested delay. Application logs omit raw SDK errors, request URLs and message bodies.

## Wallet subscriptions

The [address parser](../internal/wallet/wallet.go) normalizes supported mainnet formats to lowercase raw addresses. PostgreSQL stores one address per network and one subscription per user and address. The subscription owns the label. Every lookup, rename and removal uses both the Telegram ID and the subscription ID. Deleting a subscription leaves the shared public address row intact. Future monitoring jobs should select only addresses with active subscriptions. Watching an address does not prove ownership.

Each addition runs in a read-committed transaction. A row lock on the user serializes concurrent additions for that user. A unique constraint rejects equivalent duplicates. After insertion, the repository passes the count to the limit check supplied by `WalletService` while it still holds the lock. A failed check rolls back the entire transaction. This order gives duplicate errors priority even at the limit. The limit shown in the menu is advisory.

The bot keeps a pending address or rename prompt in memory per private chat for up to five minutes. It stores only the operation and subscription ID. A menu action, cancellation or restart clears the prompt. Telegram buttons reference subscription IDs so an old confirmation cannot remove a newly created subscription for the same address.

## Automatic balances

Adding a wallet loads balances from the committed subscription without a second database read. For an existing wallet, `BalanceService` resolves the subscription ID against the caller's Telegram ID before contacting [TON Center](../internal/toncenter/client.go). The list of saved addresses stays local. Refreshing a card repeats the lookups. The bot stores no balance history.

The client checks the address in `GET /api/v3/accountStates` and the owner of each row in [GET /api/v3/jetton/wallets](https://docs.ton.org/api/v3/jettons/get-jetton-wallets). It uses integer nanotons and decimal strings for jetton quantities. Token symbols are restricted to short plain text. The client identifies USDT by its master address and passes metadata flags to the service.

The overview fetches up to 100 jettons per page, with one extra row to detect more pages. It consolidates duplicate master addresses and tracks USDT separately. If a scan ends early, the service keeps the pages already loaded and marks the result incomplete. Telegram token navigation still uses eight-row pages. A separate USDT lookup can fill a missing first-page balance when more pages exist. Invalid, scam and NSFW entries are excluded before valuation and preview selection.

The seven-second handler deadline covers database reads, balances and quotes. TON Center requests time out after three seconds. Anonymous calls share one slot per second. The portfolio scan reserves time for pricing. The service keeps successful lookups if another fails and records a check time only when a balance request succeeded.

## Price cache and valuation

`BalanceService` requests prices for the native asset, the official USDT master and other visible masters with known decimals. The TonAPI adapter maps the native asset to `gram` in the rates query and accepts both native names in responses. Jettons are matched by normalized address. The adapter limits responses to 1 MiB, declines redirects and uses a separate two-second HTTP timeout.

Price lookups share an in-flight result per asset within one bot process. A Redis MGET reads all requested keys under `price:v1:usd:`. Fresh hits return without a rates request. The remaining identifiers are batched in groups of up to 100. A successful response writes prices and confirmed absences via pipelined SET with expiry. Lookups that fail leave earlier prices intact.

Each entry records the exact decimal string and retrieval time. Positive quotes expire at five minutes and become stale at one minute by default. Negative entries expire at one minute. Redis reads and writes have a 150 ms budget each. A local LRU mirrors successful reads and all writes. The bot skips Redis for 30 seconds after a cache error and prefers the newest timestamp on recovery.

Quantities and prices use exact rational arithmetic through multiplication and summation. The result is rounded once to two decimal places. Individual rows are rounded separately. Missing prices and unknown decimal scales contribute to the unpriced count. The card distinguishes a partial estimate from a confirmed zero and identifies stale quotes by the oldest retrieval time used.

## Planned monitoring

### Event processing

1. Subscribe to distinct addresses through [TON Center Streaming](https://docs.ton.org/api/streaming/overview). Start with confirmed actions and reconcile finalization or invalidation.
2. On reconnect, fetch overlapping history from API v3. Persist a stable action identity so replaying the same action does not enqueue a second notification. A single trace can contain multiple actions.
3. Save the action, its processing checkpoint and a [River job](https://riverqueue.com/docs/transactional-enqueueing) in one PostgreSQL transaction. Dispatch work in batches for addresses with many subscribers.
4. Apply each subscriber's rules. Group the legs of a recognized swap into a single alert. Treat token names and metadata as untrusted. Identify jettons by master address and store amounts as integer base units with explicit decimals.
5. Send through rate-limited workers. Prioritize transaction alerts over daily reports. Respect Telegram's retry delay on HTTP 429. Store the returned message ID to update provisional alerts.

### Delivery guarantees

A committed job survives a restart. A timeout after Telegram accepts a message can still cause a duplicate on retry. Track delivery attempts and distinguish permanent failures from temporary errors. Measure queue age, provider lag and Telegram throttling before adding a separate broker.

### Privacy

Never ask for signing keys or wallet recovery phrases. Keep bot tokens, database credentials and the mapping between Telegram users and watched addresses out of logs. Scope subscription lookups by user ID and check them again before delivery.
