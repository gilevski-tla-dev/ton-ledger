# Architecture

## Current runtime

One Go process polls Telegram for messages and button clicks in private chats. Before polling, it connects to the local PostgreSQL database through the pgx driver and applies embedded Goose migrations. The application and migrations share a single connection pool with up to eight connections.

The bot is a modular monolith. `cmd/bot/main.go` wires the PostgreSQL store and TON Center client alongside the TonAPI client and cache adapters. The services depend on the `wallet` domain types and the `blockchain` registry and interfaces. Telegram, SQL drivers and HTTP clients stay outside the services.

- `internal/telegram` handles commands, callback data, prompts, localization, keyboards and delivery. It accesses language preferences through `LanguageStore`.
- [WalletService](../internal/service/wallets.go) normalizes addresses with the selected adapter, validates labels and manages subscriptions through `WalletRepository`. It owns the subscription limit.
- [BalanceService](../internal/service/balances.go) resolves subscriptions through `WalletService` and requests public data through `BlockchainProvider`. It filters tokens and computes USD valuations.
- [PriceService](../internal/service/prices.go) coordinates `PriceProvider` and `PriceCache`. It owns freshness, request coalescing and fallback to stale quotes.
- `internal/storage` executes sqlc-generated queries and controls transactions. `internal/toncenter` handles HTTP requests, rate limits, response validation and conversion to domain types.

The PostgreSQL store persists language preferences. The first menu or help request creates a row with a Telegram ID, language and creation time. The default language is English. A concurrent first visit cannot overwrite an existing choice. A language change uses an upsert so that buttons on older messages also work. The bot edits the menu only after the write succeeds. A storage failure produces a bilingual warning and leaves the existing menu intact.

The go-telegram/bot SDK polls and routes updates in arrival order. Handlers enqueue work in eight bounded FIFO queues. A private chat always maps to the same worker, so a language change precedes a subsequent help request. Chats sharing a worker also share any delay. Each button click is acknowledged before editing the menu. Group messages and callbacks from a different user cannot change preferences.

Menu replies are best effort. Telegram can confirm updates while work is still in memory, so a restart may lose pending replies. A rate-limited send is retried once after the requested delay. Application logs omit raw SDK errors, request URLs and message bodies.

## Telegram Mini App

The optional `-web` listener serves `web/dist` and the [read-only API](../internal/miniapp/handler.go) in the polling process. Both interfaces share the same service instances, provider rate limits and cache. The web client sends raw Telegram launch data in the `Authorization: tma <initData>` header on each API request. The server verifies the signature with the bot SDK, requires a positive user ID and accepts launch times up to one hour old with 30 seconds of forward clock skew. Treat the header as a credential. Responses use `Cache-Control: no-store`.

- `GET /api/wallets` lists the authenticated user's subscriptions without blockchain calls.
- `GET /api/wallets/{id}` returns all visible assets from the same seven-second portfolio scan used for chat previews. Only chat messages truncate the results to three additional jettons. The API sets `more` if the scan stopped before the last page. Opening the app selects the first wallet and triggers its balance check. Refresh reloads the list and the selected portfolio. The client keeps amounts, USD values and subscription IDs as decimal strings.

### Frontend layers

The React app follows [Feature-Sliced Design](https://feature-sliced.design/docs/reference). Import other slices through their public `index.ts` using `@/` paths. Dependencies between slices go down the table. Use relative imports within a slice.

| Layer | Responsibility |
| --- | --- |
| [app](../web/src/app) | Mount React, initialize Telegram, follow its theme, select the language and host browser demo controls. |
| [pages/portfolio](../web/src/pages/portfolio) | Coordinate loading, selection, refresh, visibility and error states. Abort the previous request when the wallet changes. |
| [widgets/assets](../web/src/widgets/assets) | Render the asset list and own the asset detail sheet. |
| [features/copy-address](../web/src/features/copy-address) | Copy wallet and contract addresses, with manual selection when clipboard access fails. |
| [entities/wallet](../web/src/entities/wallet) | Define wallet, balance and asset types, API calls, development fixtures and coin icons. |
| [shared](../web/src/shared) | Provide the Telegram bridge, authenticated HTTP client, localization, formatting and reusable sheet with Telegram back-button handling. |

CI checks dependencies and public imports with [Steiger](../web/steiger.config.js). Single-use slices trigger a warning so the asset list can keep its own sheet while the app has one page.

### Telegram Web A interface

The UI follows the Money screen in [Telegram Web A by Ajaxy and contributors, revision 5ccf8da](https://github.com/Ajaxy/telegram-tt/tree/5ccf8da8192c3013ef64609d4624dc94b33a3c6a/src/components/modals/wallet) ([upstream GPL v3](https://github.com/Ajaxy/telegram-tt/blob/5ccf8da8192c3013ef64609d4624dc94b33a3c6a/LICENSE)). TON Ledger implements these patterns in React and CSS, using the Mini App theme and local portfolio state.

- [Shared UI](../web/src/shared/ui) adapts the interaction patterns of Web A's [Button, RippleEffect, ListItem and Modal](https://github.com/Ajaxy/telegram-tt/tree/5ccf8da8192c3013ef64609d4624dc94b33a3c6a/src/components/ui) and [Island and Control](https://github.com/Ajaxy/telegram-tt/tree/5ccf8da8192c3013ef64609d4624dc94b33a3c6a/src/components/gili/layout). The sheet uses the browser dialog element and Telegram's BackButton.
- [WalletCard](../web/src/pages/portfolio/ui/WalletCard.tsx) uses Web A's card proportions and balance hierarchy. [useCardFold](../web/src/pages/portfolio/ui/useCardFold.ts) tracks how much of the card has scrolled past the viewport and applies the fold without rerendering React components.
- [Spoiler](../web/src/shared/ui/Spoiler.tsx) replaces concealed values with particles on the card, in rows and in asset details. This is a display preference. The authenticated client still receives the data. Reduced motion disables the fold and leaves the particles static.

## Adding a network

The immutable [registry](../internal/blockchain/registry.go) is the source of truth for enabled networks. Only TON mainnet is registered in production. Telegram lists entries in registration order. A disabled network stays visible on existing subscriptions and users can remove them. A missing provider never redirects a request to another network.

1. Add an adapter in `internal/blockchain/<chain>` implementing `blockchain.BlockchainProvider`. Return a stable `wallet.Network{Chain, Environment}` from `Info()` with the display name, provider name for the privacy notice and an optional address hint. Both identifiers must match `^[a-z0-9][a-z0-9_-]{0,23}$` to fit Telegram callbacks. Treat them as permanent database keys.
2. Implement local validation in `NormalizeAddress`. Return the canonical key or `wallet.ErrAddress`. Use `DisplayAddress` for the public form. Keep case when the chain requires it. Pass only canonical addresses to the balance client.
3. Implement `NativeBalance` and zero-based `Tokens(ctx, address, page, size)`. Honor deadlines, validate ownership of returned data and set `More` when another page exists. Return unsigned decimal strings in display units. Use `BaseUnits` for tokens with unknown decimals. Token identity comes from the canonical contract, with `native` reserved for the network coin. Set `DisplayContract` when the public format differs. A chain can supply a featured token in `Pinned` and optionally implement `PinnedProvider` for incomplete scans.
4. For USD values, implement `service.PriceProvider.GetPrices` for native and contract IDs. Return an error on request failure. Omit unknown assets only on success. Create one `PriceService` per network using the shared cache. An entry without prices can still display balances.
5. Register the adapter in [cmd/bot/main.go](../cmd/bot/main.go). The registry rejects duplicate IDs and mismatched price networks. Adding a standard network needs no handler, SQL or cache changes.

For example, given an initialized provider and rate client, append this entry to the existing registry arguments.

```go
blockchain.Entry{
    Provider: provider,
    Prices: service.NewPriceService(provider.Info().ID, rates, sharedCache,
        cfg.PriceCacheTTL, cfg.PriceCacheStaleTTL),
},
```

Use the [offline network tests](../internal/telegram/networks_test.go) as a reference. They exercise identical account and contract IDs across chains and environments, address retries, refresh, token navigation and disabled networks. Run `make check`, then `make test-db` and `make test-redis` with the local services running.

## Wallet subscriptions

The [TON address parser](../internal/blockchain/ton/address.go) normalizes supported mainnet formats to lowercase raw addresses. Each adapter defines its own canonical form. PostgreSQL identifies an address by `(blockchain, network, address)` and keeps one subscription per user and address row. [Migration 3](../internal/storage/migrations/00003_blockchains.sql) assigns existing addresses to `ton:mainnet` in place. Downgrade refuses to discard other networks. The subscription owns the label. Every lookup, rename and removal uses both the Telegram ID and the subscription ID. Deleting a subscription leaves the shared public address row intact. Future monitoring jobs should select only addresses with active subscriptions. Watching an address does not prove ownership.

Each addition runs in a read-committed transaction. A row lock on the user serializes concurrent additions for that user. A unique constraint rejects equivalent duplicates. After insertion, the repository passes the count to the limit check supplied by `WalletService` while it still holds the lock. A failed check rolls back the entire transaction. This order gives duplicate errors priority even at the limit. The limit shown in the menu is advisory.

The bot keeps a pending address or rename prompt in memory per private chat for up to five minutes. An address prompt retains the selected network across validation retries. A rename prompt retains the subscription ID. A menu action, cancellation or restart clears the prompt. Telegram buttons reference subscription IDs so an old confirmation cannot remove a newly created subscription for the same address.

## Automatic balances

Adding a wallet loads balances from the committed subscription without a second database read. For an existing wallet, `BalanceService` resolves the subscription ID against the caller's Telegram ID before calling the provider for the stored network. The list of saved addresses stays local. Refreshing a card repeats the lookups. The bot stores no balance history.

For TON, the [TON Center client](../internal/toncenter/client.go) checks the address in `GET /api/v3/accountStates` and the owner of each row in [GET /api/v3/jetton/wallets](https://docs.ton.org/api/v3/jettons/get-jetton-wallets). It uses integer nanotons and decimal strings for jetton quantities. Token symbols are restricted to short plain text. The client identifies USDT by its master address and passes metadata flags to the service.

The overview fetches up to 100 jettons per page, with one extra row to detect more pages. It consolidates duplicate master addresses and tracks USDT separately. If a scan ends early, the service keeps the pages already loaded and marks the result incomplete. Telegram token navigation still uses eight-row pages. A separate USDT lookup can fill a missing first-page balance when more pages exist. Invalid, scam and NSFW entries are excluded before valuation and preview selection.

The seven-second handler deadline covers database reads, balances and quotes. TON Center requests time out after three seconds. Anonymous calls share one slot per second. The portfolio scan reserves time for pricing. The service keeps successful lookups if another fails and records a check time only when a balance request succeeded.

## Price cache and valuation

`BalanceService` requests prices for the native asset, the official USDT master and other visible masters with known decimals. The TonAPI adapter maps the native asset to `gram` in the rates query and accepts both native names in responses. Jettons are matched by normalized address. The adapter limits responses to 1 MiB, declines redirects and uses a separate two-second HTTP timeout.

Each network has its own in-flight price requests. Redis and the local fallback share the same logical key `<chain>:<environment>:usd:<asset>`. Redis adds a `price:v2:` prefix. For example, a native TON lookup uses `price:v2:ton:mainnet:usd:native`. Old keys expire automatically. A Redis MGET reads all requested keys. Fresh hits return without a rates request. The remaining identifiers are batched in groups of up to 100. A successful response writes prices and confirmed absences via pipelined SET with expiry. Lookups that fail leave earlier prices intact.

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
