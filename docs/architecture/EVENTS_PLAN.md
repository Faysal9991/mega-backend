# Scheduled Events implementation plan — 2026-12-08

Phase0: only verified Feed changes committed45517e4 and normally pushed to origin/main;
HEAD/origin/main synchronized and tree clean before Events. Call Pricing already in
77b4457, not mixed/recommitted. Original availability and monetary-disabled gates remain.
No commit/push/deploy/review of the new Events batch.

1. Migration26/sqlc: categories/history, scheduled events/revisions/audit, bounded slots,
unique booking state/counters, invitation/RSVP audience and durable notice cursors.
UTC RFC3339 instants, Asia/Dhaka display, explicit draft/published/rescheduled/canceled/
live/completed transitions. Capacity includes the host. Draft poster optional, publish
requires owned READY private event_poster. No existing private asset reuse.
2. Existing Access current identity/account/global permission locks and Live-owned
eligibility guard. Ordinary hosts follow existing room.enter/ban/agency compatibility
rules; no new silent Room Admin/package rights. Protected events.manage,
events.bookings.manage,events.categories.manage for audited staff operations.
3. Pending requests reserve nothing; approval reserves bounded capacity and rejects
cross-event performer overlaps. Current actor/host/requester locks, event row and unique
constraints serialize nodes. Slot windows do not overlap within an event; max32 slots,
1000 audience/request rows,<=500 Going including host, <=20 performers/slot.
4. Current friend/block/account/live restrictions protect invites/private reads/replay.
Public means authenticated active users. Event live link requires actual OPEN host-owned
matching room; invite-only requires private/hidden room. No membership/seat/token grant;
all attendees still pass existing Live locks/bans/admission. Completion never closes rooms.
5. Reuse Delivery event_notice jobs, inbox/WSS/generic FCM, lease fences and indexed50-row
fanout.15min/1min reminders only if due in future, canceled/revised on schedule changes;
current revision/privacy rechecked on reads/push. Existing minute maintenance completes
<=10 ended events. No new scheduler/goroutine/event infrastructure.
6. Focused unit/API/isolated PG tests and financial fingerprints; one final build/unit/
race/vet/sqlc/OpenAPI/affected PG/format/diff/secret cycle. Historical failures uninvestigated;
independent review, real provider/device/load acceptance pending.
