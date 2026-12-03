# Personal WSS + notifications — verification

2026-12-03; base/HEAD30b7ecd. NTF-003/PRS-001 implemented; independent review pending.
Continued existing plan with owner-approved first authentication frame. No commit,
push, deployment, infrastructure changes or historical failure investigation.

PASS — gateway/current Identity proof, exact Origin/native/TLS-proxy policy,5s auth,
strict frames/admission/control limits, revocation/expiry, bounded write/slow-consumer
closure and shutdown; own inbox/unread/idempotent ACK/presence, bounded replay and
recipient commit order; existing package/withdrawal producers and FCM integration.
Redis fanout optimization is not implemented: PostgreSQL polling is authoritative.

PASS — `go build ./...`;32 other unit packages passed `go test -count=1 ./...`;
new realtime test import corrected and `go test -count=1 ./internal/modules/realtime`
passed. `go test -race -count=1 ./...`, `go vet ./...`, integration-tag vet,
`go mod verify`, `make check-generated`, seven OpenAPI validators and diff check PASS.
After strict Upgrade-envelope handling, affected gateway unit/race, API/worker
build and realtime vet/contract checks also PASS; unrelated passing suites were
not repeated. Shared WSS fixture matches actual output. No speed/capacity claim.

PASS — guarded `run_isolated_db.py` serial checks on acknowledged biho_live_test:
PersonalRealtimeSchema (18→19, unused down/up, retained-data refusal/privileges),
PersonalRealtime (two pools, user/install caps, own replay/ACK, foreign/evicted
cursor, expiry/rotation/device/account checks, grant/extend/revoke/update, fake-FCM
failure/retry,1000-row retention), DispatcherInflightShutdownRecovery and
PackageVisualProjection. FinancialEngine ran ONLY initialization and withdrawal
reserve/review/release/no-settlement subtests, including new notification assertion;
its existing broad success log does not imply other financial subtests ran.

Focused development failures retained here: fanout used processing instead of
existing running lease state; NULL package version during cleanup queued invalid
intent; direct entitlement trigger shadowed ON CONFLICT kind column. Corrected
those reproducible causes; affected schema/package checks passed after correction.
Failed-run fixtures were explicitly scoped by private manifest/synthetic ownership;
one leftover synthetic rate bucket was removed using audited zero-baseline delta.
Final cleanup verified, including expired-notification push intents. No broad reset.

PASS — final read-only audit:24 pre-existing full-row receipts unchanged,11 financial
tables identical; aggregate SHA256
`3e98030dce9ed48403cc3455384e8bf6e2bd32adf382d24a89bca9df662f7756`.
All18 fixture aggregates plus notifications/ws_connections/push_devices/preferences
zero; ledger differences0, other transactions0. Existing migrations1–18 unchanged;
migration13 has4 lock columns, migration14 has6 enabled evidence triggers. Diff/
credential comparisons found no matches against ignored .env or supplied LiveKit
credential digests; .env untracked/ignored, staging empty, HEAD unchanged.

UNRESOLVED — historical intermittent403/503 and fixture timeout retained unchanged;
passing current checks do not diagnose or resolve them. BLOCKED — no implementation
blocker; independent review/external acceptance pending. NOT TESTED — real FCM/device,
physical browser/native, deployed proxy/fleet/load/performance, real Redis fanout,
production/deployment and unrelated long PostgreSQL suites. FCM suppresses sends at
dispatch when a valid socket lease exists; a stale crash lease may suppress a push
within45s and skipped pushes are not automatically rescheduled. Durable inbox replay
remains authoritative; no exactly-once or guaranteed push receipt claim.
