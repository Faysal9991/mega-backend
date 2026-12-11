# Rocket/Celebration plan —2026-12-08

Events checkpoint0444008 is local-only on checkpoint/events-acceptance-pending-20261208.
Rocket work is uncommitted on feature/rocket-celebrations-20261208. Events acceptance
BLOCKED and historical availability UNRESOLVED remain; no push/deploy/review.

Reuse Delivery-owned catalog/media/outbox, existing Access and Live guards, PNG/GIF/
limited SVGA pipeline, native server-only LiveKit reliable Data Messages. Dedicated
room_effect asset purpose, no package entitlement or arbitrary URL reuse. Immutable
versions/CAS/audits; explicit non-package-safe effects.manage/effects.trigger. Types
are configurable slugs, triggers fixed to admin_test/host_entrance/gift/scheduled_event.

Per-room/session2 active effects,8 pending jobs,10 triggers/min and actor6/min; payload
<=2048B, max30s duration, latest10 active replay references under current membership,
lock/global ban/permission/session/state checks. Per-session revision, server event IDs,
UTC expiry and stable source keys; ordered outbox leases/retry, no binary/push contents.
Clients max2 concurrent animations, queue<=4, dedup event ID, drop expired/stale session.

Gift effect intentions snapshot configured effect version in existing gift transaction
via an additive room_gifts INSERT trigger; worker verifies an already-settled matching
Wallet operation and current room/sender eligibility before any effect. No Wallet writer,
charge, synthetic revenue or financial policy. Effect failures never reverse settlement.
Events may explicitly link eligible effects; no booking/state/financial changes.

Focused tests then one final build/unit/race/vet/sqlc/OpenAPI/affected isolated PG/
financial fingerprint/format/diff/secret cycle. Real providers/mobile/load and independent
review remain pending; do not rerun Events acceptance or historical unavailable suites.
