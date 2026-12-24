# Roadmap

Each milestone has a user-visible acceptance check. Versions describe scope, not release dates.

| Milestone | Acceptance check |
| --- | --- |
| v0.1.0 · Foundation | Run configuration checks locally and start an isolated PostgreSQL instance with Compose. |
| v0.2.0 · Telegram | Open the inline menu with /start, switch from English to Russian and access the source code link from /help. |
| v0.3.0 · Persistence | Keep the language preference after a restart. Introduce pgx, sqlc and Goose migrations. |
| v0.4.0 · Wallets | Add, rename and remove public addresses. Reject equivalent duplicate addresses and enforce the configurable limit per user. |
| v0.5.0 · Balances | View TON, USDT, other jettons and NFTs. Choose a spam filter. Display USD values only where a price is available. |
| v0.5.1 · Network adapters | Select a registered network when adding a wallet. Keep existing TON subscriptions and isolate balances and USD quotes across networks. |
| v0.5.2 · TRON (planned) | Add a TRON address and view TRX and TRC-20 balances alongside existing TON wallets. |
| v0.6.0 · Monitoring | Recover events after a simulated stream disconnect without duplicating recorded actions. |
| v0.7.0 · Notifications | Deliver incoming and outgoing transfers, swaps, NFT movements and configurable large-transaction alerts. |
| v0.8.0 · Daily reports | Receive one balance summary per local day at the configured time. |
| v0.9.0 · Staking and DeFi | Show covered positions by protocol without counting the same assets twice. |
| v1.0.0 · Public launch | Verify user isolation, data deletion, rate limits, restoration from backups and deployment to a Linux VPS. |

Portfolio performance analytics, paid plans and transaction signing are outside this roadmap.
