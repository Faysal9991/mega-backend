# Deferred one-to-one calls — design extension points only

Phase1 provides an authorized immutable conversation pair, current friendship/
block gate, participant-scoped durable hints, report references and existing Media/
Package boundaries. None of these is evidence that a call connected or was billed.

A later approved phase can introduce a distinct immutable call_session_id and
explicit ringing/accepted/connecting/connected/ended/rejected/busy/missed states,
server timestamps and timeout/reconnect recovery. A provider interface would
issue scoped LiveKit call-room tokens after current participant authorization and
consume trusted connection evidence; conversation IDs must not become live-session
identities. Keep ringing notification references generic and recipient-isolated.
No call state, room, provider token, endpoint, scheduler or SDK change exists now.

Future admin-configurable per-minute audio/video pricing must use immutable
snapshots and explicit permissions/audit. Wallet remains the sole reservation,
capture, release, refund and settlement owner with atomic ledger/idempotency/outbox.
The owner must approve currency, payer(s), rate units, rounding, connection evidence,
free/grace/hold periods, reconnect/disconnect rules, maximum exposure, insufficient
funds, provider outage, cancellation/refund and terminal settlement before any
financial implementation. Do not derive billable time from typing, presence,
notification receipt, client clocks or unverified participant reports.

Call/conversation safety reports can later link call_session_id under a separately
approved retention and audited moderation policy. No hidden monitoring, staff
content reader, silent recording, pricing rule or billing behavior is authorized.

2026-12-07 update: private backend signaling/history is now implemented for the
authorized isolated test configuration only (ADR0025, CALLING_VERIFICATION.md).
The paid financial boundary and real RTC/production acceptance remain deferred.
