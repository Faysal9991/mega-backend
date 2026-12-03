# ADR0021 — Personal notifications over first-frame authenticated WSS

Status: owner approved transport and scope, implemented; independent review pending.
Date: 2026-12-03. Base30b7ecd; continue WEBSOCKET_NOTIFICATIONS_PLAN.md.

Use the already pinned Gorilla WebSocket dependency. No separate realtime service,
WebSocket stack, room event transport or infrastructure is introduced. Mount the
optional gateway in cmd/api; existing worker owns notification fanout/maintenance.
Personal inbox remains Delivery's existing notifications table. Reuse current
Identity installation/account/session proof and Delivery FCM binding/preferences,
encryption, outbox fencing/retries and invalid-token handling.

WSS upgrade is not authentication. Within5s the first text frame (1KiB maximum)
contains existing access_token, installation_id, client and optional resume_cursor.
No private data or pre-auth ping/operations. Reject query strings, Authorization
headers and subprotocols. Exact HTTPS Origin allowlist; native no-Origin is off by
default and requires WS_NATIVE_ENABLED plus a valid client=native auth frame. This
is authenticated client policy, not hardware/platform attestation. Direct TLS is
accepted; behind TLS termination only explicitly configured peer CIDRs may assert
one exact X-Forwarded-Proto:https. No default proxy trust or forwarded-IP trust.
Operators must strip/overwrite that header at any explicitly trusted proxy. No
proxy/deployment setting was changed by this batch.

Default caps:64 local sockets including32 pending,4 pending per peer IP,4 valid
leases per account and2 per installation across instances. Authentication5s,
heartbeat15s, idle45s, writes5s, controls512bytes/10 per second, input queue8.
One reader/one writer per socket; output is a bounded page of8 (no unbounded send
queue). Close slow consumers. Only notification ACK, ping and close are accepted.
Exact Upgrade route uses gateway admission/deadlines; ordinary HTTP retains its
limits. Shutdown joins hijacked sockets before closing the shared database pool.

Each2s poll and each ACK/control authorization uses current installation, account,
access hash, session revocation and both expiry clocks. Transactions lock in
Identity's installation→account→session order, never use a global exclusive auth
lock per heartbeat, and finish before socket I/O. Invalidations terminate an idle
socket within the next poll plus bounded DB/write work; an already-authorized
write cannot be retracted. Rotation of the access hash requires reconnecting.
Database errors fail closed. Presence is own-user boolean/count only, excludes
invalidated sessions immediately at query time, and crash leases expire within45s.
No social presence, public online lookup or room/media presence is implied.

Before INSERT, the inbox takes a recipient lock and then assigns sequence. This
prevents a delayed commit from appearing behind an already delivered cursor.
Notification IDs are the opaque, recipient-scoped reconnect cursors; evicted or
expired/foreign cursors require a fresh snapshot. At least once, deduplicate IDs;
ACK marks read, it is not a transport delivery receipt. Retain at most1000 newest
rows per recipient and30 days; bounded worker maintenance removes expired rows
and stale leases. Migration19 backfills existing order and creates indexes inside
transactional DDL; future deployment needs normal locking/volume review. Down19
refuses retained inbox/lease/fanout state; never force rollback through retained
notifications.

Existing package grant/extension/revocation, purchase/direct entitlement changes,
package definition/visual-head updates and withdrawal review events produce server
references atomically, without new financial writers or settlement behavior.
Package update fanout advances one recipient per fenced outbox transaction and
rechecks current active entitlement; it is an update hint, not entitlement proof.
It resets retry attempts only after durable recipient progress. Invitations and
announcements retain existing producers. No new invitation/announcement workflow.
Push uses existing opt-in preferences (new package/withdrawal kinds use account_event)
and generic account-update content; live valid personal socket leases suppress
FCM sends. No new remote call occurs inside a business transaction. A stale crash lease can suppress a push produced within45s; skipped pushes are
not automatically rescheduled. The durable inbox/replay remains authoritative;
push is best effort and is not a guaranteed receipt.

Redis fanout is optional; this implementation deliberately uses bounded PostgreSQL
polling for all instances and remains correct with Redis absent/unavailable. No
Redis subscription or fanout optimization is claimed. Polling latency and defaults
are not measured production capacity guarantees. Real-device FCM, fleet/proxy/load
and physical-browser acceptance remain separate gates. Historical403/503 and
fixture timeout remain UNRESOLVED, uninvestigated in this batch.
