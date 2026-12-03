# ADR0020 — Server-authored room comments

Status: owner-authorized focused backend batch, 2026-12-03. Baseline3976374.
Independent review pending. No client/UI, infrastructure or commit/push/deploy.

## Authority and privacy

Live owns acceptance/history and comment state; Access authenticates the live
bound session and resolves current scoped powers at every mutation AND replay.
Submission/history require an active nonhidden member, active account, open room,
matching immutable session, current entry authority and no global live ban.
Room admission lock does not silence existing members. History remains readable
while comment-muted; microphone mute does not restrict text. Existing member mute,
seat, kick, ban, room/admin/Moderator defaults are unchanged.

Owner explicitly approved `room.comment.mute` and `room.comment.delete`, both
non-package-safe, default deny for all staff presets including Room Admin/Global
Moderator. Existing protected App Owner authority remains. Existing capability
administration grants/revokes them globally or through trusted scoped overrides/
room policy; no package may confer them. Existing target protection/hierarchy
applies. Moderator deletion never kicks/bans and comment mute never changes
microphone/seats/membership. Moderation requires reason, canonical idempotency and
atomic durable audit with room/session/comment/event references. Hidden moderator
identity stays in protected audit; public deletion sender_id is original sender.
Mute/unmute events are private command/audit state, not public room broadcasts.

## Data and transport

Migration17 adds room/session stream counters, comment text/tombstones, separate
mutes, event history, canonical command receipts and Delivery outbox topic. All
writes use existing guarded transactions and a deterministic room row lock;
sequence numbers are monotonic int64 decimal STRINGS in JSON. No timestamp/UUID
sort is represented as causal order. Stream session mismatch fails closed.

Migration18 adds a narrowly scoped SECURITY DEFINER expiry helper because runtime
has no blanket outbox DELETE privilege. It may remove only >24h-old room_comment
records, within explicit row limits and excluding active running leases. Fixed
pg_catalog search_path, schema-qualified relations, PUBLIC execution revoked;
never touches gift/push/financial outbox data. Migrations1–16 are unmodified.
Both new migrations refuse relevant retained-data rollback. No startup migration.

The existing Delivery dispatcher/worker claims room_comment events with fenced
leases and predecessor eligibility. Pending/running earlier sequence blocks
later claims in that room/session, including retry backoff; exhausted predecessors
become visible failures and successors may progress. Provider calls happen only
after read/claim transactions end. Existing reliable RoomService.SendData is used
with `biho.room.comment.v1`, <=4096-byte server payloads. Gift topic and dispatch
remain unchanged. Existing join/update permissions already deny canPublishData.
Untrusted participant packets are never authorized comments. Future clients must
check server origin using their approved SDK; topic and payload sender_id alone
are not an authorization proof. Client receiver behavior is not implemented here.

Transport is at-least-once: lost responses/expired leases can duplicate or delay
packets, even after a later tombstone. Clients deduplicate event IDs, order/reconcile
sequence, retain tombstones against stale creates, and reconnect with history.
Provider acceptance is not proof every viewer received a packet. In-flight sends
cannot be atomically recalled by a later SQL moderation commit. Queued deleted
creates are suppressed; current history never returns their deleted text.

## Bounds and visual resolution

Accept literal UTF-8, <=400 codepoints/1600 bytes, including Bengali/emoji/joiners.
Reject invalid UTF-8, control/line separators, unsafe formatting/bidi controls,
blank/invisible-only content. Preserve accepted text without normalization;
clients render as text, not HTML. Strict endpoint DTOs reject style/actor fields.
Idempotency keys are1–64 printable nonspace ASCII, scoped actor/room/session for
24h; changed payload conflicts, current authorization/mute still checked first. A post retry after deletion returns
the actual latest tombstone event/sequence for that original comment, never its
deleted text or a synthetic replacement event ID.
Clients must use fresh keys after the documented retention window.

Default per-actor/per-room burst5/10s and global per-actor30/min; LIVE_COMMENT_BURST (1–100)
and LIVE_COMMENT_PER_MINUTE (burst–1000) configure abuse bounds. Same actor/body
repeats within2s are rejected except canonical retry. Per room max1000 retained
comments,10000 commands/24h and1000 mute entries; resource saturation returns429,
including administrative backpressure. Worker purge is bounded1000 rows/pass;
physical deletion can lag24h under backlog. History visibility is always24h,
max50 sequence-keyset rows/page. Closed/stale sessions are denied. Old timelines
outside the retention window require a fresh history snapshot, not gap-free replay.

Package-owned batch SQL resolves current sender visuals for acceptance/retry,
history and dispatch without N+1 queries: profile/comment/chat frame, badge,
bubble_color only. Current priority/fallback, expiry, revocation, account state,
READY metadata and applicable explicit denies remain authoritative. Emit only
approved immutable asset ID/version and small PNG/GIF/SVGA rendering metadata with
valid_until; no binaries, credentials or private originals. Resolve public URLs
through the existing sender package-visual resource; clients cache by asset
version and expire/re-resolve styles at entitlement boundaries. Preserve the
existing two-animation/offscreen/background/static-preview client requirements
in ADR0018/0019; no Flutter enforcement is claimed here. History styles
are current projections, not preserved historical entitlement claims.

## Acceptance

One concise ROOM_COMMENTS_VERIFICATION.md records actual commands, failures,
cleanup/financial receipts and outstanding gates. Use acknowledged isolated
PostgreSQL serially, deterministic fake provider and two pools/instances. Real
provider checks are limited to the already-approved isolated service. No trusted
continuous-media proof, real client delivery or production performance is inferred.
