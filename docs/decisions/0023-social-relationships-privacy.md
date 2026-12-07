# ADR0023 — Social relationship and privacy policy

2026-12-07. Owner-authorized focused batch; independent review pending.

Social owns relationships; Identity owns authentication/restrictions, existing
Realtime owns private leases/inbox/replay, Delivery owns durable push dispatch.
No new dependency, worker, Redis requirement or notification infrastructure.

Canonical ordered account pairs contain one request generation and deterministic
state. Explicit recipient acceptance establishes friendship. Crossed send conflicts;
accept/reject/cancel name the current opaque request ID. Friendship never creates
follow. Actor-scoped command keys bind target/action/request ID and retain original
outcomes; current block policy overrides replay. New intent needs a new key.
Terminal requests remain for stale-generation rejection; history/receipts persist.

Indexed owner/kind/peer edges project friends, pending requests, follows and blocks.
Transactional follow counters eliminate repeated COUNT queries. Counters and lists
are own-user only; own totals include retained relationships with restricted peers,
while eligible lists omit those peers. Hard deletion removes relationships/counts.
No third-party graph/count endpoint. IDs are opaque32 lowercase hex strings.

Default requests=nobody; owner can opt into everyone. Default presence=nobody;
owner can opt into friends. Online friends requires friendship, target consent,
active account and current authorized WS lease; exposes account IDs only. Block
wins over every social/presence permission and hides reverse-block details.

A block removes friendship/pending requests and both follows atomically; audit
records actual block/unblock changes and retains opaque actor/target IDs after
account deletion (no cascading audit erase). Unblock removes only the caller's block and
restores nothing. Room participation/bans and financial rules do not change.
Personal seat invitations now reject blocks and retain author references. Prior
authorless invitations cannot be attributed retrospectively; no fabricated author.
Authored social/invitation notices expire on block, stay expired on unblock, and
queued push resolves current blocks/expiry. Previously authorized network writes
cannot be retracted. Financial/system notification semantics remain unchanged.

Authorization reuses Identity's installation→sorted-account→session shared locks,
then sorted per-account Social advisory locks. All instances use the same locks;
no lock upgrades, global exclusive security gate or external I/O in Social tx.
Existing Live invitations hold both account write locks and serialize with Social.
Reads/mutations are bounded by8s (isolated remote fixtures use30s),120 attempts/actor/minute and100 rows/page; body1KiB.
Per-actor list lock avoids observing a partially committed social mutation; SQL
statement snapshots apply to peer privacy/revocation changes. Lists are keyset,
not frozen snapshots. Generic FCM payload has only an opaque notification ID and
account_event category; inbox is authoritative and delivery is at least once.

Migration21 is additive; transactional DDL needs normal deployment lock review.
Down refuses retained Social state/history/receipts/notifications. Never delete
retained audit/idempotency data to force rollback. An older binary would need
restoration before removing schema required by new queries. No deployment approved.
