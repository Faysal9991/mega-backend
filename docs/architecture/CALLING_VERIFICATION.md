# Private calling verification — 2026-12-07

CAL-001 implemented for isolated tests only; ADR0025/calling.openapi.json define
rules/limits. CAL-002 billing deferred. Messenger-only checkpoint113c8ec is local;
new calling work uncommitted, index empty. No push/deployment/infrastructure change,
new dependency or independent review (pending). No historical source/client behavior
inferred. Production/staging admission remains unavailable.

Changes: migration23/sqlc, calling state/history/report/token APIs, pinned sessions,
account-unique slots, opaque max2 room epochs, immutable evidence/events/terminal
metadata/observed segments, explicit audited calls.terminate, existing Social block
hook, verified LiveKit webhook routing and Delivery/inbox/WSS/FCM composition.
Network RPCs occur outside transactions; lease/revision/evidence fences reject stale
results. Max16 epochs, bounded deadlines/budgets/keysets, no COUNT-based history.
Current authorization includes command receipt/terminal replay after block/removal.
No Wallet writes, charging, coins, reservation, global live ban or Agency rule changes.

Single final cycle (GOFLAGS=-p=2, GOMAXPROCS=2):
- PASS go build ./... (10.10s); go test -count=1 ./... (30.92s);
  go test -race -count=1 ./... (70.13s).
- PASS go vet ./... (5.39s), go vet -tags=integration ./... (3.27s),
  make check-generated (1.81s), go mod verify (6.39s).
- PASS all10 contracts/openapi/validate_*.py validators/strict fixtures and actual
  authenticated CallResponse/HistoryResponse fixtures via validate_calling.py.
- PASS acknowledged isolated TestIntegrationCallingSchema:22→23, unused Down/Up,
  idempotent Up, retained Down refusal and narrow/default-deny grants (10.19s).
- PASS final PostgreSQL -race: TestIntegrationCalling (591.10s),
  TestIntegrationSocial (229.89s), TestIntegrationPersonalRealtime (66.02s),
  TestIntegrationSharedAuthorization (89.47s).
- UNRESOLVED TestIntegrationMessenger (99.51s): socket open SERVICE_UNAVAILABLE,
  deadline=true, close1013 RETRY_LATER. No investigation/repeat.
- UNRESOLVED TestIntegrationDispatcherInflightShutdownRecovery (39.54s):
  SERVICE_UNAVAILABLE. No investigation/repeat. The two composite PG commands
  therefore exit1; do not read the new Calling PASS as full regression acceptance.
- PASS gofmt, git diff --check; non-disclosing comparison against ignored local
  secret values plus private-key/AWS patterns; no matching files, .env ignored and
  untracked, HEAD113c8ec unchanged, staging empty, migrations1–22 byte-unchanged.

PG commands use python3 tests/tools/run_isolated_db.py with exact TLS test target:
go test -tags=integration ./internal/platform/postgres -run
'^TestIntegrationCallingSchema$' -count=1 -v;
go test -race -tags=integration ./tests/integration -run
'^(TestIntegrationCalling|TestIntegrationSocial|TestIntegrationMessenger|TestIntegrationPersonalRealtime)$'
-count=1 -timeout=30m -v;
go test -race -tags=integration ./internal/modules/access/postgres
./internal/modules/delivery/postgres -run
'^(TestIntegrationSharedAuthorization|TestIntegrationDispatcherInflightShutdownRecovery)$'
-count=1 -timeout=5m -v.
Calling-only race/vet were rechecked after tightening terminal receipt authorization;
final PG includes the new blocked-replay assertions. Unrelated passing checks were
not repeated after that focused correction.

Synthetic Calling fixture:3 accounts,4 sessions/installations,2 conversations,
2 pools<=4 connections each and one shared trusted fake provider. PASS busy/start/
accept races, selected-device tokens, source-limited official JWTs, signed raw webhook
binding, trusted joins, disconnect/rejoin, provider-unknown snapshot recovery, epoch
rotation/retired evidence, retry/expiry/missed/reject/busy/cancel/hangup, block/history/
replay/report privacy, generic offline push retries, audited explicit termination,
account/device restriction, session revocation, missing credentials, retained-account
FK deletion refusal, cursor pagination and disabled admission. Call metadata never
claims acceptance is media connection. Exact transactional fixture cleanup/manifest
deletion PASS.14 financial tables unchanged in Calling and Social receipts:
44f0b6e3a9b65a7926a72856a109a7b5415c4817a2a6a1d4947f41b47b547fb8.

Development: first new lifecycle test exceeded default45s connection deadline during
fixture work; its cleanup had an incorrect table name. Corrected manifest-scoped
cleanup PASS, then bounded isolated ring1min/connect2min/reconnect1min used. Runtime
defaults remain30/45/20s. Standalone corrected lifecycle PASS440.72s. These new-test
corrections are separate from historical403/503/fixture timeouts, which remain
UNRESOLVED without investigation.

NOT TESTED: real Android/iOS RTC playback, real SFU/FCM acceptance, fleet chaos,
production throughput/RSS/latency/load and independent review. Controlled provider
HTTP/JWT/webhook tests and separate pools establish backend behavior, not real media
acceptance. Observed connection duration excludes known gaps but is not continuous
media or billable evidence. No E2EE/recording claim. Self-hosted old bearer/reconnect
credentials cannot be proven instantly revoked by bounded deletion/quarantine;
ADR0025 documents this limitation. Drain/cleanup authorized test calls before disabling
the test worker. Production remains blocked pending later paid financial rules/tests
and controlled RTC acceptance. Existing Identity has active/restricted account states;
device bans use restricted installations; no deleted/banned enum was invented.
