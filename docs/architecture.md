# Architecture

## Current runtime

One Go process polls Telegram for messages and button clicks in private chats. Before polling, it connects to the local PostgreSQL database through the pgx driver and applies embedded Goose migrations. The application and migrations share a single connection pool with up to eight connections.

Handlers use the Store interface. The PostgreSQL store executes sqlc-generated queries. The first menu or help request creates a row with a Telegram ID, language and creation time. The default language is English. A concurrent first visit cannot overwrite an existing choice. A language change uses an upsert so that buttons on older messages also work. The bot edits the menu only after the write succeeds. A storage failure produces a bilingual warning and leaves the existing menu intact.

The go-telegram/bot SDK polls and routes updates in arrival order. Handlers enqueue work in eight bounded FIFO queues. A private chat always maps to the same worker, so a language change precedes a subsequent help request. Chats sharing a worker also share any delay. Each button click is acknowledged before editing the menu. Group messages and callbacks from a different user cannot change preferences.

Menu replies are best effort. Telegram can confirm updates while work is still in memory, so a restart may lose pending replies. A rate-limited send is retried once after the requested delay. Application logs omit raw SDK errors, request URLs and message bodies.

## Wallet subscriptions

The [address parser](../internal/wallet/wallet.go) normalizes supported mainnet formats to lowercase raw addresses. PostgreSQL stores one address per network and one subscription per user and address. The subscription owns the label. Every lookup, rename and removal uses both the Telegram ID and the subscription ID. Deleting a subscription leaves the shared public address row intact. Future monitoring jobs should select only addresses with active subscriptions. Watching an address does not prove ownership.

Each addition runs in a read-committed transaction. A row lock on the user serializes concurrent additions for that user. A unique constraint rejects equivalent duplicates. If the count after insertion exceeds the configured limit, the entire transaction rolls back.

The bot keeps a pending address or rename prompt in memory per private chat for up to five minutes. It stores only the operation and subscription ID. A menu action, cancellation or restart clears the prompt. Telegram buttons reference subscription IDs so an old confirmation cannot remove a newly created subscription for the same address.

## Automatic balances

Adding a wallet or opening its card loads balances automatically. Every callback resolves the subscription ID against the caller's Telegram ID before contacting [TON Center](../internal/toncenter/client.go). The list of saved addresses stays local. Refreshing a card repeats the lookups. The bot stores no balance history.

The client checks the address in `GET /api/v3/accountStates` and the owner of each row in [GET /api/v3/jetton/wallets](https://docs.ton.org/api/v3/jettons/get-jetton-wallets). It uses integer nanotons and decimal strings for jetton quantities. The first page may trigger an additional query for the official USDT master if more rows exist. This keeps USDT visible without scanning every token. Token symbols are restricted to short plain text. The bot hides entries that TON Center flags as invalid, scam or NSFW.

The seven-second handler deadline covers the database and provider calls. HTTP requests have a three-second timeout. Anonymous requests share one slot per second across chats. The optional key travels in the `X-API-Key` header. The client refuses redirects, bounds response sizes and omits raw errors. A failed lookup never substitutes a zero for missing data.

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
