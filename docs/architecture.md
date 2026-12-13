# Architecture

## Current runtime

One Go process polls Telegram for messages and button clicks in private chats. Before polling, it connects to the local PostgreSQL database through the pgx driver and applies embedded Goose migrations. The application and migrations share a single connection pool with up to eight connections.

Handlers use the Preferences interface. The PostgreSQL store executes sqlc-generated queries. The first menu or help request creates a row with a Telegram ID, language and creation time. The default language is English. A concurrent first visit cannot overwrite an existing choice. A language change uses an upsert so that buttons on older messages also work. The bot edits the menu only after the write succeeds. A storage failure produces a bilingual warning and leaves the existing menu intact.

The go-telegram/bot SDK polls and routes updates in arrival order. Handlers enqueue work in eight bounded FIFO queues. A private chat always maps to the same worker, so a language change precedes a subsequent help request. Chats sharing a worker also share any delay. Each button click is acknowledged before editing the menu. Group messages and callbacks from a different user cannot change preferences.

Menu replies are best effort. Telegram can confirm updates while work is still in memory, so a restart may lose pending replies. A rate-limited send is retried once after the requested delay. Application logs omit raw SDK errors, request URLs and message bodies.

## Planned wallet architecture

The following sections describe later milestones.

### Subscription model

One Go process serves the Telegram interface and runs background jobs. PostgreSQL stores normalized TON addresses once per network. A subscription connects a Telegram user to an address and holds that user's label and notification settings. Every edit must check the caller's ownership of the subscription. Watching an address does not prove ownership of the wallet.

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
