# Focused social batch
Baseline ade513d; clean worktree; Withdrawal Methods already committed, no checkpoint needed.
Owner request authorizes friendship/follow/block/privacy only. No legacy behavior is inferred.
1. Add migration21, pair serialization, durable request generations/idempotency, indexed own-user projections and follow counters.
2. Reuse current Identity authorization, private WS leases, notification inbox/outbox and generic FCM payloads.
3. Add strict HTTP/OpenAPI contracts and focused state/API/two-pool PostgreSQL verification.
4. Run one final verification pass; report actual evidence, leave independent review pending. No new batch commit/push/deploy.
Privacy: requests default nobody (opt in everyone); presence default nobody (opt in friends).
All lists and follow counts are own-user only; blocked relationships disappear immediately and never revive on unblock.
Crossed requests conflict and require explicit acceptance of the original request ID.
