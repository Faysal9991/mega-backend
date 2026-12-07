# ADR0024 — Private Messenger Phase1

2026-12-07; owner-authorized. Social-only local checkpoint5b77997 completed after
exclusive diff/secret checks; Messenger remains uncommitted. Independent review
pending. No historical source or client compatibility inferred; no E2EE claim.

Messenger owns ordered one-to-one conversation/message state, per-participant
unread/read markers, per-installation monotonic acknowledgements, replies,
reactions, edits, tombstones, self-hides and report references. Existing Social
owns current Identity security and sorted account gates; Realtime/Delivery own
WebSocket/inbox/outbox/FCM; Media owns validation/private objects and GC; Packages
owns current effective benefits. No new dependency, socket server, job framework,
Redis requirement, financial writer or hidden staff conversation reader.

Canonical sorted pair is unique. Every ordinary operation and history/event/media
read requires current active mutual friendship, current active identity/session/
installation and no block either direction. Following grants nothing. Block removes
friendship, so unblock alone never restores messaging. Conversations and events
remain retained; renewed mutual consent can restore ordinary history access.
Safety reports and private self-hides are participant-only and remain possible
while blocked or peer restricted; actor restrictions always win. They use the same
sorted pair locks (including restricted peer) and cannot send content to that peer.
Reports store reason enum and optional message ID, no copied private contents.
No moderation/admin read endpoint, covert subscription or bypass exists.

Within a short authorized transaction, account/pair locks serialize conversation
creation, sequence allocation, edit CAS, reaction changes, unread/receipt updates,
idempotency, event and notification writes across instances. Installation→sorted
accounts→session→sorted Social advisory locks; no upgrades/global exclusive auth
lock for Messenger. Actor/key fingerprint binds conversation and command payload.
Retries return the committed reference receipt after rechecking current authority;
no private body in receipt storage. DB cancellation never publishes uncommitted
success. Existing financial authorization/writes are unchanged.

Message sequence and conversation event revision are distinct monotonic int64s.
History is descending keyset, byte-budgeted for worst-case JSON escaping; durable event recovery is ascending keyset. Pages
carry the current conversation revision watermark for snapshot/reconnect recovery.
Per-user self-hide events are filtered from the peer event stream; gaps are legal.
The existing inbox gives recipient-scoped ordered reference-only hints, not bodies,
quoted text, binaries or VIP styles. Clients fetch current authorized snapshots,
batch event recovery, deduplicate event_id/notification_id and reset expired/private
cursors. Notifications are capped1000/30days by existing infrastructure; Messenger
events/state remain authoritative. Existing generic account_event opt-in push only
for new messages to the other participant; no receipt/reaction/edit push preview.
At least once, no exactly-once or guaranteed receipt claim. Client reconnect uses
existing bounded backoff; previously authorized network bytes cannot be retracted.

Explicit delivered acknowledgement records first delivery time; seen implies
received and records first seen time. Sending, writing a socket frame and ACKing
an inbox notification do not imply a device delivered/read the message. Aggregate
markers are monotonic across devices; device IDs never appear in response. Pending
unseen incoming rows are capped(default1000); receipts and deletion decrement the
maintained unread counter only for removed pending rows. No repeated history COUNT.
Hidden/deleted messages are excluded from receipt body updates. Edits require
sender/current revision, preserve prior private bodies; delete-everyone erases body,
attachment, quote and old edit bodies, retaining tombstone/revision/time metadata.
Delete-self affects only the caller and syncs only their own notification stream.
Reply references same-conversation currently visible nondeleted message; quote body
is never copied around a later tombstone or self-hide. One reviewed emoji per actor.

Defaults are constructor-injected and validated:4KiB Unicode text,100/page,
30 sends/actor/minute,1000 pending unread,6s typing TTL. Existing shared Social
120 attempts/actor/minute also applies, no unbounded per-IP in-memory map. Runtime
DB budget8s (isolated remote fixtures30s); the gateway keeps its existing3s DB/5s
auth budget and admission/read/write caps. UNLOGGED expiring typing rows are not
inbox events and may disappear on crash. Existing gateway optionally reads at
most8 currently authorized typing intents in its already-authorized transaction;
empty snapshot clears, expires_at bounds client display. Existing bounded worker
maintenance reaps expired intents. No extra send goroutine/queue or socket route.

Existing private heartbeat leases determine online status. New aggregate last-seen
records a coalesced authenticated heartbeat (15s write window), approximately; never infer an
exact offline time. Both online and last-seen use existing target presence consent
(default nobody, opt-in friends), current friendship/blocks/account status. No
installation/session list, device count or public online lookup is added.

Messenger image is a new private purpose in the existing Media pipeline. Own
upload intents, quotas, checksums, size/pixel limits, decode/re-encode, ETag checks,
fenced READY lifecycle and bounded processors remain. PNG/JPEG input becomes safe
PNG main/thumbnail, stored under private keys using private ACL/no-store, with no
public URL. Only original sender-owned READY assets attach; no client object keys,
remote URLs or cross-user assets. The visible authorized message is the download
capability: binary REST proxy rechecks authorization after remote I/O. Remote calls
occur outside DB transactions; same two-slot processor admission bounds read RAM.
GC retains referenced message assets; delete-everyone schedules existing media_gc.
Real Garage E2E NOT TESTED. Audio parser/validation does not exist: voice BLOCKED,
no unchecked audio accepted. Premium visual references use two existing per-author
projections/page, current expiry/revocation/explicit deny and approved asset formats;
no client-supplied styles or per-message SDK calls.

Migration22 is additive. Unused down restores prior functions/constraints; retained
content, reports, receipts, last-seen or private assets refuse destructive rollback.
No content retention purge, account erasure or historical import is implied; retained
conversation FKs require a separately reviewed lifecycle before account hard-delete.
No deployment, data reset, infrastructure modification, paid calls or cutover.
