# Testing Strategy

Status: Foundation regression and Step 4 contract tests are executable. Business tests and database/infrastructure fixtures remain deferred.

## Acceptance layers

- Domain units: approved rule fixtures, range/overflow, exact rounding and state transitions; no database dependencies in pure domain logic.
- PostgreSQL integration: fresh isolated schema, Goose upgrades, constraints, sqlc queries, cancellation, locking, concurrency and rollback. Verify behavior against real PostgreSQL, not SQL mocks alone.
- Redis integration when introduced: TTL/invalidation, bounded failure behavior, eviction assumptions and multi-instance coordination. Use isolated fixtures.
- API contracts: compare code with reviewed OpenAPI; success, empty/null fields, validation, auth, forbidden, conflict, throttling, timeouts, request IDs and safe errors.
- Security: resource ownership, scoped admin permissions, refresh replay/revocation, challenge verification, provider signature/replay and bounded input. Never use production credentials or personal data.
- Financial: balanced ledger and per-wallet reconciliation including holds; duplicate keys/payload conflicts, multi-recipient rounding, role/config changes, concurrent spending, provider ambiguity, refund/release/capture and crash points before/after commit and event acknowledgement. All monetary writers must go through Wallet.
- Durable work/realtime: duplicate delivery, exhausted retries, restart recovery, stale sequence rejection, missed Pub/Sub, authorized snapshots and reconnect across instances. At-least-once delivery must not duplicate financial effects.
- Selective reference comparisons only when an old behavior is adopted as an approved new requirement. Do not enforce vulnerable behavior or old response formats for parity.

## Commands and gates

For Go changes run gofmt, `go test ./...`, `go vet ./...`, and applicable `go test -race ./...`. When sqlc is introduced regenerate with its pinned version and verify no drift. Add lint/security/CI checks when configured; record unavailable checks explicitly. No integration check may silently pass because a dependency was skipped.

Current tests cover configuration, logging, lifecycle and API response/error/validation boundaries. Step 4 adds synthetic fixtures compared to real writer output and separate OpenAPI/JSON Schema validation; reproduction commands are in contracts/openapi/README.md. Common auth/error codes are contract fixtures, not proof of authentication/authorization implementation. Final runs include uncached coverage and race checks.

## Performance protocol

Define workload mix, dataset size/skew, payload sizes, concurrency, replica count, tool versions, host CPU/RAM, database settings/pools and warmup/run duration. Use fixed sanitized/synthetic data and label it accurately. Capture p50/p95/p99, throughput, errors, SQL count/time/rows, CPU/RSS/allocations, pool wait/lock waits, network bytes, job depth/age and outbox lag. Include overload, slow client, dependency outage and drain scenarios.

General API p95 ≤200 ms is an initial goal, not a guarantee. Zero duplicate monetary effects and zero unexplained reconciliation differences are acceptance invariants. Compare like workloads; never claim an unmeasured improvement. No load baseline has been measured for the current foundation.

## Current task evidence

The implementation roadmap records inspection facts. Record actual current command outcomes in the foundation verification report. Real local HTTP lifecycle and test-only contract routes are exercised. Database, Redis, SQL generation, provider, distributed multi-instance and load verification are deferred; no such production capability is implemented. Step 4 tests cover wrapped/unknown errors, decoder precision/duplicate/case policies, known/chunked overflow, deterministic diagnostics/pagination, HEAD/204, informational/Flush/final commitment, pre/post-commit and encoding panics, short/failed writes, private-data protection and shared-helper concurrency. Existing configuration/logging/lifecycle regressions remain enabled.

## Step 5 operational acceptance

Health fixtures are compared with router responses and validated against a separate operational OpenAPI referencing common schemas. Deterministic channel gates cover startup, accepted probes draining after readiness clears, ordinary admission saturation and graceful/forced shutdown. Atomic lifecycle access and terminal stop behavior are exercised concurrently. HEAD/405/Allow/cache/request-ID/JSON/privacy contracts and executable startup probes are included. Existing abort-logging/TCP tests remain active. No future dependency check or production capacity is inferred.


## Step 6 PostgreSQL acceptance

Default unit/race suites need no live credentials; lifecycle tests inject a database starter. Explicit build-tag integration runs fail on missing settings instead of silently skipping. They require test environment/name/roles and BIHO_INTEGRATION_ACK=biho_live_test, then verify authenticated identity before migrations. No automatic reset/default database selection or destructive development test exists. Synthetic fixtures are confined to app in the test database and cleaned up. Goose up/down/up, concurrent upgrades and transactional failure rollback, privilege/cross-database isolation, pool wait bounds, running-query cancellation, parameter precision and transactions/constraints are tested against the owner's real testing server. Generated bindings are checked via pinned sqlc diff. API smoke uses the development runtime role and exercises startup-before-bind plus probes and SIGTERM. No load/production-performance or populated-schema disaster-recovery claim follows from these checks.

Step 6 follow-up acceptance: injected transaction stubs plus actual isolated PostgreSQL transactions cover commit-on-success, rollback on callback error/panic/cancellation, independently bounded cleanup and original error/SQLSTATE classification. Availability tests use a controlled clock/channel barriers, bounded genuine waiters and concurrent HTTP probes. Real test-pool exhaustion simulates dependency unavailability without server/infrastructure mutation; recovery and a successful gated check during real shutdown are tested. Existing dedicated test credentials and destructive-target guards remain unchanged.

## Step 7 Redis acceptance

Default unit/race tests use controlled isolated TLS RESP doubles, not a shared server, for outage/auth recovery, TLS verification/default bypass rejection, cancellation/deadline behavior, hard socket/worker caps, no retry replay, cache hit/miss/expiry/limits, redaction and lifecycle. Real tests use the redis_integration tag, explicit authorized-endpoint acknowledgment and existing local REDIS_URL; missing settings/TLS/auth/ACL are reported blocked. Each run uses crypto-random versioned test prefixes, short TTLs and cleanup of tracked keys only with an independent deadline. No global key enumeration/deletion or server/ACL mutation is allowed. Step 6 tests/behavior remain preserved.

## Step 8 identity verification

Default tests use signed RSA/controlled TLS JWKS fixtures against the production Google validation logic, fixed Argon2 policy/limits, negative application authorization and actual common-router DTO/response fixtures. Real state/concurrency semantics are tested explicitly with `go test -race -tags=integration -p=1 -count=1 ./internal/platform/postgres ./internal/modules/identity/postgres` under existing guarded test settings. Do not parallelize foundation schema resets with identity consumers. Two separate pools model API instances for signup/refresh/revocation/durable rate state; local pool close models security-state loss without changing the server. Random tracked fixture cleanup and strict database/role acknowledgment remain mandatory. Actual API Redis mode checks also assert 401 for untrusted current-identity requests. See STEP8_VERIFICATION.md for executed results and untested live Google flow. Architecture acceptance is not implied by passing tests.

## Step 9 acceptance

Run profile Unicode/partial-update and strict HTTP suites, profile OpenAPI fixtures/byte assertions, complete identity regressions, then guarded isolated PostgreSQL tests serially (-tags=integration -p=1): platform/postgres (including populated Step 8 -> 9 backfill/rollback), identity/postgres, access/postgres. Do not overlap schema-reset tests with consumers. Explicit BIHO_INTEGRATION_ACK=biho_live_test and dedicated TEST_DB_*/TEST_MIGRATION_DB_* are mandatory. Test actual composition under enabled/disabled/unavailable optional Redis with -tags=redis_integration ./cmd/api; test fixture owner bootstrap only on the acknowledged isolated DB, never deployed owner authority. Record actual commands/results in STEP9_VERIFICATION.md; tests do not imply live Google mobile E2E, production or performance acceptance.


## Cohesive financial batch verification

Use the single FINANCIAL_VERIFICATION.md report. Test checked arithmetic, policy rounding/conservation, strict HTTP/source authority, Step 9 newline/escaping regressions and synthetic trusted activity. Real PostgreSQL packages run serially in the explicitly acknowledged biho_live_test target only: platform/postgres migration/transaction suite first, then identity, access and wallet security/concurrency/audit/idempotency/reconciliation; never overlap schema resets with consumers. Wallet tests bootstrap only synthetic selected existing Google accounts and clean tracked fixtures with the dedicated migrator. Non-settling test policy fixtures are not production economic configuration. Ambiguous response after a real committed transaction must yield one effect and prior outcome on key retry, never automatic retry. Actual optional-cache API regression exercises authenticated Wallet/review permission revocation across enabled/disabled/unavailable Redis. Final mandatory build/default/race/vet/sqlc/OpenAPI/module/format checks remain required; production/load/provider/live-activity assertions are separate and remain untested.

### Current-month agency withdrawal decision

For ADR 0011, injected clocks must prove qualification immediately on the fifteenth completed 120-minute date, current business month-start through source cutoff, business-timezone monthly reset without history mutation, overlap deduplication and rejection of future/incomplete data. Revalidate the fresh per-command source snapshot's policy/association/month in the existing financial transaction; an earlier eligibility display cannot authorize acceptance. Keep historical previous-period policy JSON readable, but reject that selector for new policies/evaluation. The guarded Wallet PostgreSQL race suite must exercise real acceptance, changed/unavailable sources, immutable snapshots and reservation/release reconciliation. Its 15-day UTC fixture explicitly skips when fifteen completed current-month dates cannot yet exist; deterministic calendar tests never depend on the wall clock. Record actual runs/skips in FINANCIAL_VERIFICATION.md.

## Live / agency batch

Controlled official SDK HTTP/token/checksum tests are distinct from real SFU E2E. Default tests cover strict HTTP DTOs, role compatibility/token grants, signed-body tampering and bounded provider timeout/admission. The `integration`-tagged Live PostgreSQL suite requires the existing exact guarded test database/roles and tracks only its own synthetic accounts/agency/room/event/policy fixtures for cleanup. It exercises multiple pools, idempotency, membership/seat/closure races, dedup/out-of-order/reconnect evidence, audit rollback, classification history and the injected Wallet activity source. Existing agency calculator tests cover overlapping/midnight/month/DST activity and existing Wallet integration tests retain transactional reservation/revalidation/reconciliation tests. Serialize schema-mutating packages with -p=1 and finish migration suites before starting any consumer suite. Run full/race/vet/build/generated/OpenAPI checks and report exact results in LIVE_AGENCY_VERIFICATION.md. No live E2E claim follows from deterministic mocks or synthetic SQL activity history.

The final Live suite additionally checks capacity races, immutable account-restriction ceilings, restriction/audit rollback, old-session revocation after unrestrict, fresh authentication, preservation of prior completed activity, provider absence versus empty presence, unexpected SID recreation and durable audit target/fingerprint. The actual API integration uses a closed loopback Redis endpoint and no real LiveKit credentials, verifies new route composition and cross-request scope revocation, then joins server shutdown before inspecting logs. All test cleanup remains scoped to tracked synthetic IDs; new restriction-history cleanup uses the isolated migrator role because runtime cannot erase it.

## Delivery batch checks

Use pure image/crypto/template/config tests, controlled official SDK HTTP servers and shared HTTP/OpenAPI fixtures. Guarded migration9 upgrade/down/up precedes serialized -p=1 delivery/Wallet/Live/Access/Identity/API PostgreSQL/race regressions. Test only tracked synthetic accounts, funds/policies/objects/devices; reconcile and reverse only fixture postings, retaining unrelated balances. Controlled store/provider outages, CAS/lease/rotation/audit races and cancellation are required; real S3/FCM/SFU tests require separate controlled credentials/resources. The API outage regression uses a closed loopback Redis port, never stopping a shared cache. A tiny image microbenchmark is labeled synthetic; production-like latency/resource/backlog acceptance remains unmeasured. Actual commands/outcomes and unrun gates live in DELIVERY_BATCH_VERIFICATION.md.

## Consolidated capability/package acceptance

Use the guarded isolated database with one final sequential schema-first run (-p=1), no overlapping suites or unrelated-session termination. Migration diagnostics record safe categories and session/lock aggregates; the foundation fixture enumerates current migrations, retains all assertions/deadlines and recovers only its exactly matched synthetic account. Exercise global cross-room moderation, hidden JWT/SDK permissions and public filtering, private/role/deny revocation across instances, distinct live bans, audio/video self-seat races, per-field settings, policy CAS, package-safe catalog rejection, active/expired/revoked/current-version benefits, atomic purchase/profit/queued-renewal idempotency/concurrent spend, audit rollback, lease fencing and ranked cursor traversal/restart. Existing Identity/Profile/Wallet/Agency/delivery suites remain required; actual API tests include new routes with optional Redis unavailable. One full uncached local verification set, all six OpenAPI validators, generated consistency and secret checks conclude source freeze. Real providers/client signals, capacity/performance and independent reviews remain separately reported gates.

Focused authorization review (2026-11-26): run guarded platform PostgreSQL migration12/custom-policy regressions first, then packages/postgres filtered review (two independent HTTP servers/pools), package powers/purchase/ranking regressions, Access and actual API regressions serially. The new synthetic contention measurement is opt-in (`BIHO_AUTH_LOCK_BENCHMARK=1`, filter `TestIntegrationConsolidatedCapabilitiesPackages/review_concurrent`) so it does not inflate the normal security/financial scenario budget. Eight requests per concurrency1/4/8, observer/pool definitions and recorded results are in architecture/AUTHORIZATION_SOURCE_REVIEW.md; no production-capacity claim. Runtime statement/request timeouts and existing assertions are unchanged.

Authorization lock phase1: before/after identical bounded opt-in HTTP benchmark includes pgx query counts; shared-vs-exclusive queue ordering, cross-pool same-actor reads, role/live-ban revocation, cancellation/rollback and write/audit rejection use actual server-observed waits. Final integration suites serialize Access, package authority/financial cases, Identity and API. See architecture/AUTHORIZATION_LOCK_PHASE1.md; production/E2E remain untested.

## Room lock/media focused regression (ADR0017)

Use the existing acknowledged isolated PostgreSQL database with two pools and
controlled provider snapshots/signed event fixtures. Check lock categories,
agency/direct/package restrictions, current ownership/association transitions,
lock/join serialization, stale connection removal, hidden JWT/evidence, exact
mic/camera/grace/recovery behavior, unknown observation breaks, daily range union
and financial evidence version revalidation. Shared authorization phase1 remains
a regression gate. Preserve all pre-existing records; migration checks use
upgrade/idempotence and retained-history rollback refusal rather than reset.
Local build/uncached unit/race/vet/sqlc/all OpenAPI checks precede serial database
suites; repeat passing suites only after a relevant change. The single actual
result/limitation report is architecture/ROOM_LOCK_MEDIA_VERIFICATION.md.
Real SFU E2E and production-like performance remain separate acceptance gates.


Package visuals/free grants (ADR0018): pure raster tests preflight GIF budgets,
preserve animation, check PNG alpha and reject unsupported SVGA. Controlled S3
and acknowledged serial PostgreSQL tests cover READY/purpose/owner/CAS, current
per-category fallback/priority, profile/mobile projection, schedules/expiry,
concurrent administrators/retries, extension/revocation history, rollback on audit
failure and zero financial effects. Actual paid renewal with a simultaneous free
term and grant-only revoke denial protects purchase isolation. Relevant existing
ranking, Room/Agency, shared-reader, Media and API regressions remain gates. Run
one final broad local set and focused serial -p=1 PG set; record failures/skips and
unrun provider/Flutter/load checks in PACKAGE_VISUALS_VERIFICATION.md. Schema tests
only upgrade/idempotence, retained-data refusal and unused new-migration rollback;
never reset existing data to exercise older full down cycles.

Personal realtime focused acceptance: strict shared protocol fixtures, exact Origin/
native/TLS-proxy trust,5s pending auth and IP admission, logout/rotation/expiry/device/
account lifetime checks, own-only ACK/presence, two PostgreSQL pools without Redis,
commit-order replay/evicted cursor, package fanout and fake-FCM retry. Run guarded
migration19 unused down/up plus affected serialized DB tests and financial receipts;
no production resets or unrelated historical403/503/fixture-timeout investigation.
See WEBSOCKET_NOTIFICATIONS_VERIFICATION.md for actual results and limitations.

Dynamic withdrawal methods: strict shared contract fixtures and receiver validation,
READY purpose/uploader asset checks plus approved-reference retention; explicit
capability/revoked replay; dedicated-key encryption/masking/audited review; mandatory
new method/version with old canonical retry; disabled/snapshot/CAS/bounds; two pools
race duplicate/overspend; existing review/release/not-paid and personal notifications.
Guard schema20 unused down/up/retained refusal and financial before/after receipts.
No independent review or historical availability investigation in this batch.
