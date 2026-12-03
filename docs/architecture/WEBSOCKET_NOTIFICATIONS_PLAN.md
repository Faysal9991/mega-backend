# WebSocket Gateway and personal notifications — focused plan

2026-12-03. Previous Live Comments batch separately committed/pushed25ce1b9 with
explicit owner approval. Fresh preflight is clean. This batch authorizes no commit,
push, deployment, infrastructure change or historical availability investigation.

## Existing owners and boundary

Reuse Identity session/installation/account proof, Access read authorization,
Delivery's PostgreSQL notifications/preferences/push bindings/outbox/FCM worker,
existing package/withdrawal mutations and HTTP composition. gorilla/websocket is
already a pinned indirect dependency; assess reuse rather than adding a second
WebSocket stack. LiveKit retains comments/gifts/media; no room events or binaries
are duplicated into personal sockets. Presence remains own-user only until a
separate privacy/block contract exists.

## Approved authentication

Owner approved FIRST WSS AUTHENTICATION FRAME. Require existing access token and
installation ID within5s, strict1KiB auth frame, no private data/operations before
authentication. Tokens are forbidden in URLs, logs and subprotocols. Exact browser
Origin allowlist; native no-Origin requires explicit configuration plus an
authenticated native client frame. Validate expiry/revocation/account/device state
throughout lifetime. Only defined acknowledgement and connection-control messages
are accepted after auth. Local pending/global/IP resource caps and database-owned
user/installation lease limits apply. No ticket endpoint is introduced.

## Implementation order

1. Specify token/installation/account/device/session revalidation and expiry,
   scoped database connection limits, own presence TTL and graceful close rules.
   Shared/narrow authorization avoids a global exclusive lock per heartbeat.
2. Extend existing inbox with event version, stable order, minimal safe payload,
   read/ack state and bounded retention. Cursor ownership must be verified;
   evicted cursors require a fresh snapshot. No per-user notification leakage.
3. Add authenticated history/unread/ack/own-presence APIs and socket transport.
   Bound connections, handshake/read/write deadlines, ping/pong, queues and frames.
   Close slow consumers; replay remains durable in PostgreSQL. Socket network I/O
   never holds a DB transaction. Client reconnect uses bounded jitter/backoff.
4. Integrate existing package grant/extension/revocation/update and withdrawal
   status transitions transactionally; no new business/settlement workflow. Fanout
   uses bounded durable jobs. Reuse an invitation event only if source exists.
5. Reuse FCM binding/preferences/fenced retry and invalid-token handling; generic
   push content excludes sensitive financial details. No remote push in a Wallet
   transaction. Redis fanout is optional; PostgreSQL supplies missed replay.
6. Focused auth/origin/revocation/expiry, slow-consumer/shutdown, inbox/cursor,
   two-instance/Redis-outage, package/withdrawal and fake-FCM tests. One final
   build/unit/race/vet/sqlc/OpenAPI/affected acknowledged isolated PG set, exact
   cleanup/financial receipt comparison, diff/credential scan and one report.

At-least-once with event-ID deduplication; no exactly-once or real-device FCM claim.
Historical403/503 and fixture timeout remain UNRESOLVED without investigation.
Independent review pending. No social graph/chat/feed/games/UI/Garage provisioning.

Owner subsequently authorized committing/pushing this plan only. The browser authentication decision above supersedes the earlier pending choice.
Implementation proceeds under that decision, without commit/push/deploy.
