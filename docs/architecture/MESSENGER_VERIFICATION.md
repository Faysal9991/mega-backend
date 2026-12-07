# Private Messenger Phase1 — verification

2026-12-07; baseline/HEAD5b77997. Preflight was exclusively the completed Social
batch; scoped diff/secret checks passed and the ONE authorized local Social
checkpoint5b77997 was created. No Messenger commit, push, deployment or infrastructure.
MSG-001/MSG-003 implemented, independent review pending. MSG-002 voice BLOCKED:
current Media has no secure audio validator; audio inputs rejected. No E2EE claim.

Scope/files: messenger domain/PostgreSQL/HTTP, migration22/sqlc; existing Social
authorization composition, private Media purpose/proxy/GC, Package projections,
optional bounded Realtime typing snapshot/consent/last-seen and existing notification/
outbox/FCM extensions. Contracts, ADR0024, architecture, rules/permissions, roadmap
and feature matrix updated. Calls/pricing/Wallet extension points documented only
in MESSENGER_CALL_EXTENSION_POINTS.md; financial rules need explicit approval.

PASS — ONE final `go build ./...`, `go test -count=1 ./...`,
`go test -race -count=1 ./...`, `go vet ./...`, integration-tag vet,
`make check-generated`, `go mod verify`, formatting/diff and non-disclosing .env/
private-key/AWS-marker checks. Nine OpenAPI validators passed in aggregate: the
Realtime validator initially failed resolving the new external typing schema;
made that small schema self-contained, added equality verification and reran only
Realtime/Messenger validators successfully. Actual PostgreSQL-backed HTTP response
fixtures also validate. Final scoped integration-tag vet passed after adding the
bounded-history regression. No unrelated full suite repeated.

PASS — acknowledged isolated biho_live_test only, serial affected PostgreSQL/race:
MessengerSchema11.39s (21→22, unused down/up, retained refusal, audit/UNLOGGED
privileges), existing DispatcherInflightShutdownRecovery15.89s, full Messenger
315.07s. Two independent pools and TLS gateways cover canonical conversation,
send/retry/key conflicts/order, private cross-user denial, actual WSS cross-instance
hints/typing/start-stop/reconnect/replay, explicit first delivery/seen timestamps,
multiple-device markers, replies, reaction change/removal, edit CAS/history,
self-hide, redacted tombstones, reports during blocks/peer restriction, consented
online/last-seen, READY private PNG/thumbnail proxy, wrong-owner/invalid assets,
Package expiry/revocation/explicit badge deny and bounded unread backpressure.
Separate maximal escaped-text/private-hide/keyset HTTP regression passed12.85s.
Real image processing used a bounded fake object provider; not Garage E2E.

PASS — fourteen financial tables' full-row receipts unchanged, SHA256
`44f0b6e3a9b65a7926a72856a109a7b5415c4817a2a6a1d4947f41b47b547fb8`.
Exact tracked fixture cleanup and zero residue passed; manifests removed.
Migrations1–21 unchanged. .env ignored/untracked; staging empty; HEAD remains5b77997.

Development findings: receipt parameter inference42P08 fixed with explicit named
bigint casts; strict command field-presence validation, bounded pending-row receipt
queries/composite-index hide lookups and conservative escaped-JSON pagination keep
writes/responses bounded. Typing schema resolver issue corrected as above. Early
immediate reconnect attempts hit the existing3s authorization DB budget; documented
bounded client reconnect backoff recovered, including the final race run. One
transient deadline was still observed; no root-cause/performance fix is claimed.

UNRESOLVED — historical403/503/fixture timeouts retained and uninvestigated;
independent review pending. NOT TESTED — real Garage/FCM/devices, frontend/fleet/
proxy/load/RAM/p95/p99/production acceptance and unrelated long PostgreSQL suites.
No measured speedup, production-readiness or guaranteed push receipt claim.
Next gate: owner/independent review and separately approved external acceptance;
stop at Messenger Phase1. Paid calls, hidden monitoring and other excluded work
remain unimplemented.
