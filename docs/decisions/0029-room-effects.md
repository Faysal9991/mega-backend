# ADR0029 — nonfinancial Rocket and room celebrations

Status: owner-authorized implementation; independent review pending.2026-12-08.
Events acceptance remains BLOCKED; checkpoint0444008 is local-only, not main.
No legacy reference evidence is available; no inferred old business/financial rules.

Delivery owns effect_catalog/immutable effect_versions, explicit effects.manage and
 effects.trigger (default-deny, non-package-safe), existing Access audit/idempotency,
and existing outbox leases. No implicit Room Admin/Global Moderator/premium rights.
Known effect types are rocket_launch,birthday_celebration,party_fireworks,host_entrance,
gift_celebration; future custom lowercase slugs require no format change. Trigger
categories are admin_test/host_entrance/gift/scheduled_event. Only staff test endpoints
can trigger non-gift effects in this batch; host_entrance additionally requires the
actual room owner. No automatic package entrance or birthday booking behavior changes.

Dedicated room_effect uploads require media.manage plus effects.manage; existing
PNG/GIF/limited SVGA validation, bounded processors/storage/profile are reused. No
package asset/entitlement copying. Activation requires READY/nonexpired validated
asset and current enabled configuration. expires_at remains the existing Media
lifecycle deadline, not an invented extension; expired assets need a fresh approved
upload. Immutable versions and previous-version CAS retain actor/reason. Disabling
or changing the current version suppresses pending/replayed old effects. Already
sent bytes/public approved media cannot be retracted; clients enforce expiry.

Current Live membership, account, global bans, room state/session, permissions and
captured lock admission are checked at trigger/replay/provider boundary. No room
join/token/seat grant. Reads reuse Access shared transactions; writes use existing
deterministic authority then per-session revision. No external I/O inside transactions.
Server metadata<=2048B is sent using the existing LiveKit RoomService reliable Data
Messages adapter, topic biho.room.effect.v1. No animation binary or FCM wakeup.2 active
per room,8 pending,6/account/min,10/room/min, max30s duration, latest10 active replay.
Outbox claims order unexpired predecessors per session; retries preserve event ID,
sequence, asset and expiry. At-least-once, never exactly-once. An authorization change
after an already-authorized network send cannot retract transmitted bytes.

Gift effects use an AFTER INSERT trigger on existing room_gifts to snapshot an
explicit enabled gift/effect binding into existing Delivery outbox. Wallet remains
the only financial writer. Worker requires a committed matching Wallet gift operation,
balanced existing ledger, same sender/recipient and current room authority/block safety.
Only fresh<=30s settled gifts may emit; inactive/spam/late effects skip without
reversing or altering payment. Animation never attests settlement. One effect per
gift operation, independent of quantity; no paid Rocket or new exchange/revenue rule.
Scheduled Events can link eligible effects through explicit effects.manage plus owner
visibility or events.manage; no booking/financial mutation or Events acceptance claim.

Catalog lifetime limit64, immutable history retained. Ephemeral effect events and
terminal effect outbox retained24h; existing minute maintenance processes bounded
1000-row expiry/pruning batches. No new scheduler/goroutine/queue/storage. Old gift
sources cannot recreate effects after cleanup because settlement freshness is checked.
Unused migration27 down supported; retained effects/media/jobs/audit/capability use
blocks rollback pending reviewed recovery. No performance guarantee without load tests.
