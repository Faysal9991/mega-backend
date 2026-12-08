# ADR0027 — Social Feed Phase1

2026-12-08; owner-authorized. Preflight HEAD77b4457 and clean tree: Call Pricing was
already committed/pushed by explicit earlier instruction. No checkpoint needed or
created. Feed remains uncommitted; no push/deploy, infrastructure, Admin UI or new Go
dependency. Independent review pending. User requirements are source of truth; no
legacy source/client behavior inferred. Prior availability/pricing results unchanged.

Feed owns text/image posts, edit audit snapshots, one-hop repost references, unique
actor reactions, comments/replies, private hides/reports/structured mentions, command
receipts and counters. Reuses Identity/Social authorization, Media validation/private
objects and existing recipient inbox/outbox/WSS/FCM. No Messenger or Wallet ownership.

Default Only Me; Friends requires current mutual friendship. Public means current
active authenticated app users, never anonymous. Current blocks/account restrictions
win; following grants no visibility override. Actor identity is current token/session/
installation, never request IDs. Structured mentions<=8 require current mutual friends
and content visibility for notification eligibility; no text parser guesses usernames.
Post4096 UTF8 bytes, comments2048, PNG/JPEG source assets<=4, fixed reaction emoji set
👍/❤️/😂/😮/😢/😡; empty emoji removes reaction. Unknown/duplicate/null JSON rejected,
16KiB bodies. Existing Social120 actor attempts/minute plus Feed60 mutations/minute.

Social exposes a bounded sorted multi-account composition adapter: installation→sorted
account SHARE locks→current session→sorted Social advisory locks. Existing single-pair
callers retain their behavior. Post/source/comment/mention identities are collected
before locks, immutable afterward. Root-before-repost row locks serialize mutations,
CAS edits, parent validation and counters across nodes. Database triggers own counters;
runtime cannot update counter columns. Comment parent FK is same-post; derived depth
0–2 and immutable identities/tombstones are database-enforced. Comment deletion keeps
empty tombstones/null author in reads; blocked/restricted ancestor hides its subtree.
Aggregate counters count retained active rows (including rows hidden for a particular
viewer), not personal actor lists. No reaction-identity listing is exposed.

Reposts reference a root only; no copied source text/assets or chains. Every read
requires both wrapper and current original visibility, plus the sharer's continuing
source permission. Private/deleted/restricted/blocked/unavailable original hides the
entire wrapper. Source attribution remains immutable. Personal source hide applies
to that viewer's wrappers. Safety own post/comment removal and own hide controls can
work without revealing revoked content; ordinary reads/mutations/idempotent replay
recheck current visibility. Later unblock/friendship decisions do not rewrite history.

Latest public, friends, following and profile use indexed descending sequence keysets.
Separate static public/profile paths use partial public/author indexes; friends and
following scan only201 indexed nondeleted candidates, materialize200, then authorize
and select<=20. No relationship filter can move below the physical candidate bound,
no unbounded count/global sort or per-row network lookup. Sparse pages may be empty
with a continuation. Cursor is a numeric continuation position, not a resource ID or
total; private post IDs/text are never returned as cursor markers. Document/source
and arrays are projected in one SQL statement; images<=4/mentions<=8 per post. Comments
use the same bounded window ascending per-post sequence. This bounds work at the cost
of additional pages in sparse feeds; production throughput/latency remains unmeasured.

Dedicated feed_image purpose reuses existing upload quota/checksum/decode/re-encode/
READY pipeline. Private feed object namespace and no public URLs for every visibility;
feed cannot bind Messenger/avatar/package assets. Owned READY approved references
validated atomically, row SHARE lock coordinates with a Feed-only GC row UPDATE lock
before reference checks. Referenced feed images stay live; detached objects follow
existing GC. Private-reader entry points remain purpose-specific. Post/source/asset
authorization before and after bounded external object read; no transaction spans
storage I/O. Cache-Control private,no-store/nosniff; delivered bytes cannot be retracted.
No URL ingestion, media surveillance, storage provisioning or arbitrary file proxy.

Reactions/comments/eligible mentions enqueue minimal feed_event references transactionally;
self events and unchanged reactions suppressed. Same logical actor/key operation never
repeats side effects; differing fingerprint409. Reaction event nonce prevents unlike/
re-like reviving stale events. Mention activation references invalidate removed tags.
Current source/actor/comment/mention visibility filters list/cursor/ACK/unread/push.
Existing FCM emits generic account_event only, no text/images/session/credentials or
private Admin data. Reference IDs/revisions are server-owned; at-least-once clients
must deduplicate and fetch current authorized content. No second event infrastructure.

feed.posts.moderate and feed.comments.moderate are explicit non-package-safe capabilities,
absent from presets. Scoped Access current authority and deterministic participant locks
precede audited redaction. No private-content reader/staff bypass; audit reason/request
and edit history retained. Reports store enum only; hides are actor-private. Deletion
immediately removes API content/image references; old edit snapshots/tombstones retained
backend-side without a history API. Erasure/retention lifecycle needs later review.

Migration25 is additive. Unused Down/Up supported; retained content/media/notifications/
capabilities/audits refuse rollback. Existing migrations1–24 unchanged. Original financial
fingerprints and monetary-disabled Calling state must remain unchanged. Historical
403/503, WSS/Delivery availability and Call Pricing PG failures remain UNRESOLVED without
investigation. Real provider/client/load and independent acceptance are not inferred.
