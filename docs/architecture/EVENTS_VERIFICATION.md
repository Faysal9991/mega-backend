# Scheduled Events verification —2026-12-08

Scope: owner-authorized scheduled Live Events, performer slots, RSVP/invitations,
private posters and existing durable notifications/reminders. ADR0028, migration26,
events.openapi.json; EVT-001/002/003 implemented, independent review pending.

Phase0 PASS: initial main77b4457 contained Call Pricing checkpoint separately.
Scoped Feed diff/generated/migration/secret checks passed; only verified62-file Feed
batch committed45517e4 and pushed normally to origin/main. HEAD and origin/main matched
with clean tree before Events. No force push. New Events changes remain uncommitted;
no push/deploy/independent review of this batch. Monetary billing remains DISABLED.

Development: targeted Events domain/API/access and command compilation passed.
Migration26 isolated unused rollback/upgrade and protected audit/capabilities passed9.91s.
First Events PostgreSQL development run failed198.98s at a restricted-account expectation:
existing Identity correctly returned UNAUTHENTICATED; test was corrected from FORBIDDEN.
No historical availability investigation. Subsequent checks expanded to actual API
contracts, current reminders, category CAS, cross-event overlap and retained rollback.

Final cycle (GOMAXPROCS=2, GOFLAGS=-p=2; no unrelated PostgreSQL suites):

| Check | Outcome |
|---|---|
| go build ./... | PASS8.10s |
| go test -count=1 ./... | PASS30.36s |
| go test -race -count=1 ./... | PASS75.60s |
| go vet ./... / go vet -tags=integration ./... | PASS2.96s/2.16s |
| go mod verify | PASS6.15s; no new dependency |
| All13 contracts/openapi/validate_*.py | PASS; existing pinned Python environment |
| Isolated TestIntegrationEventsSchema | PASS10.11s:25→26 unused down/up, retained-audit rollback refusal, protected audit/capabilities and monetary gate |
| Isolated TestIntegrationEvents under -race | UNRESOLVED174.70s: SERVICE_UNAVAILABLE creating a slot; remainder did not execute |
| One affected Events -race retry | UNRESOLVED75.14s: SERVICE_UNAVAILABLE creating event; no availability diagnosis or hidden test retry |
| TestIntegrationEventsFinancialAudit | PASS4.46s; exact cleanup and original14 financial fingerprints unchanged |
| Actual Event/Get, Mine page, Categories HTTP envelopes | PASS against Events OpenAPI; actual private poster HTTP200 also reached before failure |
| Formatting/diff/secret, tracked migrations1–25, HEAD/index | PASS; ignored .env untracked, no matching secrets, HEAD45517e4/index empty |

`make check-generated` could not fetch Go proxy metadata (DNS failure); its original
failure is retained. Built the already cached pinned sqlc1.31.1 with GOPROXY=off,
GOSUMDB=off and -mod=readonly into /private/tmp, verified `version`=v1.31.1, then
ran `sqlc diff`: PASS/no differences. No Makefile/dependency/infrastructure change.

Focused follow-ups only: canceled slot history is host-only, including after private→
public changes. New SQL projection regression passed3.92s under -race with the actual
isolated app role. Events build/race/vet and pinned sqlc diff rechecked after that fix;
Delivery/Realtime/Events OpenAPI rechecked for strict5-reference scheduled_event payload
and private-content negatives. Worker startup now requires Events schema readiness.
Final financial audit after retry/privacy cleanup passed4.72s; original14-table SHA256:
`44f0b6e3a9b65a7926a72856a109a7b5415c4817a2a6a1d4947f41b47b547fb8`.
Only acknowledged biho_live_test/app/migrator via tests/tools/run_isolated_db.py/TLS;
no production connection. Actor-scoped exact fixture cleanup, no financial writes.

Acceptance remains incomplete: final PostgreSQL lifecycle/race run did not reach
cross-event approval, reminders/replay, category CAS, terminal room-link transitions
or concurrent maintenance completion. These have focused fixtures but are NOT VERIFIED
by the final run; earlier partial development evidence is not full acceptance. No
historical failure is marked resolved, and no release/production readiness is claimed.

UNRESOLVED: historical403/503, WSS1013/Delivery availability, Call Pricing PostgreSQL
SERVICE_UNAVAILABLE and earlier Feed intermittent results retain their recorded status.
NOT TESTED: real Garage/FCM/Android/iOS/LiveKit acceptance, deployment, production load;
no latency/RAM/throughput improvement is claimed. Independent review pending.

Follow-up2026-12-09 (owner master plan Phase1): original results above are preserved.
See ACCEPTANCE_PHASE1_VERIFICATION.md. Confirmed AuthorizedRead panic fixed without
changing permissions/locks/deadlines; focused read regression passed. Rocket core
PostgreSQL acceptance passed228.81s after separating fresh-session replay from earlier
30s-TTL retries. Financial fingerprints/exact cleanup passed. Events HTTP/BookingOwner
deadline gate remains BLOCKED; historical availability, real integrations and independent
review remain unresolved/pending. No current-task commit/push/deployment.
