# ADR0028: Scheduled events and performer consent

Status: implemented for owner-authorized backend batch; independent review pending.
Date:2026-12-08, Asia/Dhaka. Parent: ADR0023/0027 and existing Live/Delivery authority.
No historical source evidence for Events is available; requirements are the owner's
current request. Nothing here declares observed legacy behavior or financial policy.

Events are scheduling metadata. Existing Live owns host eligibility, bans, room
admission, lock, membership, seats, tokens and provider operations. Start links an
already OPEN host-owned matching-capacity/type room during the scheduled window;
invite-only requires a private/hidden room. No implicit admission, provider room
creation, room closure or financial side effects. Ordinary hosting and Agency Host
classification remain the existing Live rules.

A draft is host-only, defaults invite_only, and may omit poster. Publish requires
an owned READY private event_poster. Separate Media purpose prevents Messenger/Feed
asset reuse or public URL leakage; download rechecks authorization after storage I/O.
Public means authenticated eligible accounts. Invite-only additionally requires a
current mutual-friend invitation. Blocks/account restrictions/Live bans take precedence
on commands, reads, attendees, replay and pushes. Lists do not expose global counts.

Explicit events.manage, events.bookings.manage and events.categories.manage are
protected, non-package-safe capabilities without default role grants. Staff mutations
require reason and existing Access audit; they do not impersonate host start/invites.
Category revisions and all event/booking changes retain append-only actor/reason audit.
Capacity includes the host. Pending bookings hold nothing. Approval auto-RSVPs Going,
checks slot/event capacity and cross-event approved performer overlap. Explicit booking
cancellation is required before an approved performer withdraws Going. Reschedule
cancels all old slots/bookings and changes other Going attendees to Interested;
rebooking requires consent. Cancel/completion retain history and never close rooms. Canceled slot history is
host-only, so publishing a formerly private schedule cannot expose old private slot titles.

UTC RFC3339 instants are authoritative; clients send +06:00 or Z explicitly, never
floating Bangladesh local time. Display timezone is Asia/Dhaka; server clock/countdown
is advisory metadata, not automatic Live admission. Future start<=180days, event<=24h,
32 lifetime slots/event (1..120min,1..20 performers),<=1000 audience/bookings per event.
Slots in one event do not overlap; group capacity models simultaneous performers.
Bounded approval counts use these limits and indexed predicates, never global COUNT.

Existing Access deterministic account/security locks serialize short multi-node writes;
reads use Social shared authority. No network operation occurs inside those transactions.
This favors current correctness over unmeasured throughput; no performance claim.
Upcoming/mine/invited queries use time/ID keysets. Existing Delivery outbox claims and
lease fences process50-recipient continuations.15m/1m reminders scheduled only when
still in future; stale revisions, late reminders and withdrawn recipients are suppressed.
Existing minute maintenance completes<=10 ended schedules per tick. No new scheduler,
queue, Redis durable state or infrastructure. At-least-once retry, deduplicated inbox
references and generic opt-in FCM; actual room/provider/device acceptance remains pending.

Migration26 is additive. Upgrade requires normal existing migrator; no deployment here.
Empty rollback restores25. Retained event/audit/media/jobs/capability usage blocks rollback
pending explicit recovery, avoiding silent loss. Wallet/paid-calling rules and monetary
DISABLED gate are unchanged. New Events changes remain uncommitted and undeployed.
