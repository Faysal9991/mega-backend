# Client contract — Rocket/celebrations

No client implementation or real-device acceptance in this batch. Listen only to
server-authored biho.room.effect.v1 LiveKit reliable Data Messages. Envelope type is
room.effect.v1, immutable room/session, effect/version, initiator, event ID, sequence,
UTC created/expires, duration/priority and validated asset ID/URL/profile. No binaries.
Do not interpret a celebration as payment; use Wallet's financial receipts separately.

Deduplicate event ID, reject wrong/old room sessions and expired events. Sequence is
ordered per session, not globally; recover current active references from authenticated
GET /rooms/{id}/effects?session_id=...&after_sequence=... after a gap/reconnect. Avoid
replaying lower sequences already consumed. Disable/version changes suppress server
replay; bytes already received cannot be revoked. Do not persist personal room history.

At most2 simultaneous animations, at most4 queued references; drop expired/overflow
entries, prioritize higher priority then sequence, and stop at server duration/expiry.
Cache immutable approved assets by asset ID/format/profile; download separately through
existing media URLs. Never inline asset bytes in signaling or prefetch unbounded
catalogs. Only package-raster-v1 PNG/GIF and svga-2x-bitmap-v1 are supported; reject
unknown profiles/formats and external dynamic resources. No screen capture/recording,
new format, premium entitlement or Flutter/UI work is included.
