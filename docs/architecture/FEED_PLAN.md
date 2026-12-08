# Social Feed Phase1 plan — 2026-12-08

Preflight HEAD77b4457 clean: preceding Call Pricing was committed/pushed by explicit
owner instruction. No checkpoint needed/created. Preserve its monetary-disabled and
UNRESOLVED PostgreSQL result. No Feed commit/push/deploy or independent review.

1. Additive migration25/sqlc: posts/edit snapshots, private READY image links,
one-hop original references, unique actor reactions, depth<=2 comments/tombstones,
hides/reports, structured bounded mentions and durable actor/key command receipts.
2. Reuse current Identity/Social authorization with sorted multi-account locks;
root-before-share row locks serialize CAS/counters and concurrent interactions.
Current active account/block/friend privacy applies to every read/mutation/replay,
source reference and notification. Only Me default; Public means authenticated active
app users. Following does not bypass visibility. Reports/hides are actor-private.
3. Dedicated feed_image Media purpose through existing private PNG/JPEG validation,
private cache/object keys and authorized before/after-read proxy. No Messenger asset
reuse or public storage URLs. Up to4 images,4096 UTF8 post bytes,2048 comment bytes,
8 explicit mention IDs; supported fixed emoji list. Only current linked READY assets.
4. Latest/public, friends, following, profile keyset feeds use indexed sequence
windows<=200 candidates/page and<=20 results. Sparse pages can be empty with a
continuation; no unbounded scan/count/global sort. Aggregate counters count retained
active interactions, not actor lists. Private/deleted source hides a repost entirely.
5. Existing notification inbox/outbox/WSS/FCM only, minimal references and generic
push; no self-notification, duplicate logical reaction, private content or unapproved
mention delivery. Eligibility/current visibility also filters cursor/ACK/unread/replay/
push; edit/deletion/block/restriction can suppress stale references.
6. Protected non-package-safe feed.posts.moderate/feed.comments.moderate only audited
redaction, no hidden private-content reader. Focused tests, isolated PG/financial
fingerprints, one final checks cycle, one verification report. Historical availability
issues and Call Pricing result remain UNRESOLVED without investigation.

Implementation and final scoped verification complete: FEED_VERIFICATION.md. Final
unit/race/schema/Feed PG/contracts/financial recovery checks PASS; historical and
development availability remain UNRESOLVED. Real providers/load/review pending.
