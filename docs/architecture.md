# Architecture

The first milestone contains only the executable, configuration and a local PostgreSQL service definition. The following design guides later milestones.

## Subscription model

One Go process serves the Telegram interface and runs background jobs. PostgreSQL stores normalized TON addresses once per network. A subscription connects a Telegram user to an address and holds that user's label and notification settings. Every edit must check the caller's ownership of the subscription. Watching an address does not prove ownership of the wallet.

## Event processing

1. Subscribe to distinct addresses through [TON Center Streaming](https://docs.ton.org/api/streaming/overview). Start with confirmed actions and reconcile finalization or invalidation.
2. On reconnect, fetch overlapping history from API v3. Persist a stable action identity so replaying the same action does not enqueue a second notification. A single trace can contain multiple actions.
3. Save the action, its processing checkpoint and a [River job](https://riverqueue.com/docs/transactional-enqueueing) in one PostgreSQL transaction. Dispatch work in batches for addresses with many subscribers.
4. Apply each subscriber's rules. Group the legs of a recognized swap into a single alert. Treat token names and metadata as untrusted. Identify jettons by master address and store amounts as integer base units with explicit decimals.
5. Send through rate-limited workers. Prioritize transaction alerts over daily reports. Respect Telegram's retry delay on HTTP 429. Store the returned message ID to update provisional alerts.

## Delivery guarantees

A committed job survives a restart. A timeout after Telegram accepts a message can still cause a duplicate on retry. Track delivery attempts and distinguish permanent failures from temporary errors. Measure queue age, provider lag and Telegram throttling before adding a separate broker.

## Privacy

Never ask for signing keys or wallet recovery phrases. Keep bot tokens, database credentials and the mapping between Telegram users and watched addresses out of logs. Scope subscription lookups by user ID and check them again before delivery.
