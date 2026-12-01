# Authorization lock phase 1 — 2026-11-26

Baseline 06a5560, clean worktree. Scope: same advisory key772341909, shared locking only for proven data-read-only authorization transactions; exclusive by default for mutation, audit, Wallet, provider recovery, discovery snapshots and uncertain callbacks. Preserve Identity synchronization and immediate post-commit revocation. No schema/key/dependency/protocol redesign, deployment, commit or push.

Plan: inventory/classify existing transactions; instrument and run the existing bounded synthetic HTTP benchmark BEFORE changes; introduce a separate read-only consumer boundary and same-key shared locking without upgrades; test shared-reader overlap against exclusive writers, cancellation/rollback, account security, package rights and cross-instance moderation; run focused PostgreSQL regressions and the identical AFTER benchmark, then one final complete local verification set and relevant serial isolated PostgreSQL suites. Record measurements, remaining exclusive paths and limitations here. Real E2E/production performance are NOT TESTED.

Important finding: existing Security.Installation performs an UPSERT even for GET requests, and Security.Account uses FOR UPDATE. These cannot be labeled read-only unchanged. The shared path needs an existing-installation locking SELECT plus compatible account read locks while retaining the original installation-before-account order. Rate-budget writes remain in the pre-existing separate preflight transaction and do not grant authority.

## Decision and classification

Phase1 explicitly opts **11** known Access projections into shared authorization; **109** inventory routes remain exclusive. This is a conservative boundary change, not an HTTP-method heuristic. Generic Unit/pgx.Tx callbacks remain potentially mutating by contract and still perform installation UPSERT in their unchanged guard. Even apparently read-only callbacks are not automatically upgraded to a new reader interface. This preserves the stated mutation/uncertain-path rule without rewriting module guards.

Shared boundary: access.ReadUnit exposes only read methods; readView does not embed/expose Unit or a transaction, so consumers cannot request an audit, mutate or upgrade the lock. Internal unit mutators/audit also explicitly reject readOnly state. Existing Within/Authorized/Financial always start exclusive, and optional ReadRepository fallback keeps legacy adapters exclusive. Both modes use the SAME bigint key. Mixed old exclusive processes and new shared readers remain mutually synchronized.

These are **data-read-only** transactions with locking SELECTs, not PostgreSQL READ ONLY transactions (PostgreSQL row locks are needed to preserve Identity synchronization). Shared paths never UPSERT installations, never create missing identities, and use FOR SHARE on the existing installation then lexically sorted account rows. These row locks conflict with existing login/logout/password/account/installation writers, while remaining compatible with other readers. Session authority is rechecked after account locks; the apparently repeated access check is deliberately retained. Shared authorization explicitly uses READ COMMITTED; it resolves current grants only after acquiring the advisory lock. No cache/Redis/preflight snapshot grants authority. Durable rate accounting remains its existing independent preflight transaction.

Safe redundant read removal: unscoped and scoped /identity/me/powers reuse the current transaction's protected owner list (one redundant SELECT removed). Clock-sensitive package/direct powers are still freshly resolved after security row locks; reusing the earlier complete result was rejected because expiration could occur while waiting for those locks. No financial or permission policy changes.

| Method | Path under /api/v1 | Mode / reason |
| --- | --- | --- |
| GET | `/admin/roles` | SHARED — narrow Access read projection |
| POST | `/admin/roles` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| DELETE | `/admin/roles/{role_id}` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| PUT | `/admin/roles/{role_id}` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/admin/users` | SHARED — narrow Access read projection |
| GET | `/admin/users/{account_id}` | SHARED — narrow Access read projection |
| GET | `/admin/users/{account_id}/private` | SHARED — narrow Access read projection |
| PATCH | `/admin/users/{account_id}/profile` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| PUT | `/admin/users/{account_id}/restriction` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/admin/users/{account_id}/roles` | SHARED — narrow Access read projection |
| PUT | `/admin/users/{account_id}/roles` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/identity/me/permissions` | SHARED — narrow Access read projection |
| GET | `/profiles/me` | SHARED — narrow Access read projection |
| PATCH | `/profiles/me` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/profiles/{account_id}` | SHARED — narrow Access read projection |
| GET | `/admin/agency-hosts/{account_id}` | EXCLUSIVE — Wallet/financial owner boundary |
| PUT | `/admin/agency-hosts/{account_id}` | EXCLUSIVE — Wallet/financial owner boundary |
| GET | `/admin/economy/policies` | EXCLUSIVE — Wallet/financial owner boundary |
| POST | `/admin/economy/policies` | EXCLUSIVE — Wallet/financial owner boundary |
| GET | `/admin/financial-operations/{operation_id}` | EXCLUSIVE — Wallet/financial owner boundary |
| POST | `/admin/wallet-adjustments` | EXCLUSIVE — Wallet/financial owner boundary |
| GET | `/admin/withdrawals` | EXCLUSIVE — Wallet/financial owner boundary |
| POST | `/admin/withdrawals/{withdrawal_id}/review` | EXCLUSIVE — Wallet/financial owner boundary |
| POST | `/gifts` | EXCLUSIVE — Wallet/financial owner boundary |
| GET | `/wallet` | EXCLUSIVE — Wallet/financial owner boundary |
| GET | `/wallet/policies` | EXCLUSIVE — Wallet/financial owner boundary |
| GET | `/wallet/transactions` | EXCLUSIVE — Wallet/financial owner boundary |
| GET | `/wallet/transactions/{operation_id}` | EXCLUSIVE — Wallet/financial owner boundary |
| GET | `/wallet/transfers` | EXCLUSIVE — Wallet/financial owner boundary |
| POST | `/wallet/transfers` | EXCLUSIVE — Wallet/financial owner boundary |
| GET | `/wallet/withdrawal-eligibility` | EXCLUSIVE — Wallet/financial owner boundary |
| GET | `/wallet/withdrawals` | EXCLUSIVE — Wallet/financial owner boundary |
| POST | `/wallet/withdrawals` | EXCLUSIVE — Wallet/financial owner boundary |
| GET | `/wallet/withdrawals/{withdrawal_id}` | EXCLUSIVE — Wallet/financial owner boundary |
| POST | `/wallet/withdrawals/{withdrawal_id}/cancel` | EXCLUSIVE — Wallet/financial owner boundary |
| GET | `/admin/agencies` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| PATCH | `/admin/agencies/{id}` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/admin/hosts/{id}/history` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| PATCH | `/admin/hosts/{target}/classification` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/admin/live-activity/{id}` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| GET | `/admin/live-participants/{id}/ban` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| GET | `/admin/live-policies` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| POST | `/admin/live-policies` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/admin/rooms` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| GET | `/admin/rooms/{id}` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| POST | `/admin/rooms/{id}/close` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/admin/rooms/{id}/reconcile` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/agencies` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/agencies/{id}` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| GET | `/agencies/{id}/host-applications` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| POST | `/agencies/{id}/host-applications` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| DELETE | `/agencies/{id}/managers/{target}` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| PUT | `/agencies/{id}/managers/{target}` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/agency-membership/history` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| POST | `/agency-membership/leave` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/host-applications/{id}/decision` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| PUT | `/live-participants/{target}/ban` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/providers/livekit/webhook` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/rooms` | EXCLUSIVE — discovery snapshot creation/cleanup writes |
| POST | `/rooms` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/rooms/{id}` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| POST | `/rooms/{id}/close` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/rooms/{id}/join` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/rooms/{id}/leave` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| DELETE | `/rooms/{id}/members/{target}/ban` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/rooms/{id}/members/{target}/ban` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/rooms/{id}/members/{target}/kick` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| PATCH | `/rooms/{id}/members/{target}/mute` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| PATCH | `/rooms/{id}/members/{target}/role` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/rooms/{id}/moderation-history` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| POST | `/rooms/{id}/seats/accept` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/rooms/{id}/seats/invitations/{target}` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/rooms/{id}/seats/lock` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/rooms/{id}/seats/release` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/rooms/{id}/seats/self` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/rooms/{id}/seats/unlock` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| DELETE | `/rooms/{id}/seats/{target}` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| PATCH | `/rooms/{id}/settings` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/rooms/{id}/token` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/admin/announcements` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/admin/deliveries` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| POST | `/admin/deliveries/{id}/retry` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/admin/gift-history` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| POST | `/admin/gift-recipient-policies` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/admin/gifts` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| POST | `/admin/gifts` | EXCLUSIVE — Wallet/financial owner boundary |
| PUT | `/admin/gifts/{id}` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/gift-history` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| GET | `/gifts` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| GET | `/gifts/{id}` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| GET | `/media/assets/{id}` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| PUT | `/media/assets/{id}/attachment` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/media/assets/{id}/complete` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/media/attachments/{purpose}/{target}` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| POST | `/media/upload-intents` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/notification-preferences` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| PUT | `/notification-preferences` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/notifications` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| DELETE | `/push/device` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| PUT | `/push/device` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/rooms/{id}/gifts` | EXCLUSIVE — Wallet/financial owner boundary |
| GET | `/admin/capabilities` | SHARED — narrow Access read projection |
| GET | `/admin/capabilities/room-policy` | SHARED — narrow Access read projection |
| PUT | `/admin/capabilities/room-policy` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/admin/global-moderator-roles` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/admin/package-entitlements/{id}/revocations` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/admin/package-purchases` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| GET | `/admin/packages` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| POST | `/admin/packages` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| PUT | `/admin/packages/{id}` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| POST | `/admin/packages/{id}/entitlements` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/admin/packages/{id}/history` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| GET | `/admin/packages/{id}/subscribers` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| PUT | `/admin/users/{account_id}/capabilities` | EXCLUSIVE — mutation/audit/provider intent or uncertain token workflow |
| GET | `/identity/me/package-purchases` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| GET | `/identity/me/packages` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| GET | `/identity/me/powers` | SHARED — narrow Access read projection |
| GET | `/packages` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| GET | `/packages/{id}` | EXCLUSIVE — generic SQL/Unit guard with installation UPSERT; no audited narrow reader contract in phase1 |
| POST | `/packages/{id}/purchases` | EXCLUSIVE — Wallet/financial owner boundary |

Other lock-using transactions: bootstrap, migration12 up/down, association-history trigger, Live.Ingest/webhook, capability recovery, provider desired-state/snapshot/reconciliation/intent completion and media GC all remain EXCLUSIVE from entry. Worker claim/ack and external SDK/object/FCM I/O that never held this key remain unchanged. No new schema is required.

## Benchmark and tests

Same synthetic method as AUTHORIZATION_SOURCE_REVIEW: two TCP HTTP servers, four actors, eight requests per concurrency1/4/8, pools max3 each, read-only lock observer, race instrumentation, /profiles/me and production middleware/test HTTP deadline30s. Added an atomic pgx query tracer to both benchmark pools for before AND after; it records counts only, never SQL/args. Counts include preflight, begin/commit, authorization and profile queries; observer queries are excluded. Client: Mac15,12,8 physical cores,16GiB RAM,Go1.26.4 darwin/arm64. Remote DB hardware/network unknown; limitations from the prior report apply. No production result is inferred.

New BEFORE results at 06a5560 (test instrumentation only): p50/p95 ms =4213.44/5678.46 at c1, 11850.89/14886.87 at c4, 15814.12/28126.60 at c8. Peak lock waiters0/3/5; max sampled waits0/9057.90/16773.60ms; total pool waits0/5700.40/14028.99ms. All cases zero errors,15 queries/request (120 total each). Historical c8=22.74s is retained as historical, not substituted for this fresh paired baseline. Log /tmp/biho-lock-before.log.

Focused attempt1 stopped at pool startup (DEADLINE_EXCEEDED,6.72s) before fixture insertion; startup deadline unchanged. One unchanged-deadline follow-up PASS69.03s scenario /70.293s package: concurrent same-actor reads on two pools, shared-only lock mode, read-committed isolation, mutation/audit denial, writer queue/revocation/ban ordering, reinstatement, cancellation and rollback. No deadlock/lock leak observed. Log /tmp/biho-lock-focused.log.

### Paired after measurements

| c | Before p50 / p95 ms | After p50 / p95 ms | Before / after peak waiters | Before / after max sampled wait ms | Before / after total pool wait ms | Before / after SQL per request |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 4213.44 / 5678.46 | 4682.79 / 6484.70 | 0 / 0 | 0 / 0 | 0 / 0 | 15 / 15 |
| 4 | 11850.89 / 14886.87 | 3318.36 / 7264.22 | 3 / 0 | 9057.90 / 0 | 5700.40 / 4111.23 | 15 / 15 |
| 8 | 15814.12 / 28126.60 | 3848.03 / 7577.62 | 5 / 0 | 16773.60 / 0 | 14028.99 / 9598.88 | 15 / 15 |

All24 measured requests per version succeeded. c8 observed p95 reduction73.1%, pool wait31.6%; throughput0.284 ->1.056req/s. c1 p95 worsened14.2%, consistent with small-sample/network variation and possible row-lock overhead; no single-request speedup is claimed. SQL counts remained120 per8-request case, not an invented query-count reduction. Empty acquires before0/3/18, after0/3/17; cancelled0 throughout. Observer samples before105/71/72, after126/49/32. A sampled zero is not a guarantee that no short wait ever occurred. p95/p99 equal the maximum of only8 samples. Instrumented pools retain max3 each; the enclosing fixture's base pool is idle during measurement. Log /tmp/biho-lock-after.log, benchmark subtest PASS102.96s/package140.867s.

The profile benchmark path was unchanged when the final powers-only owner-list reuse was refined to preserve expiry semantics; final integration rechecks that reader separately. Rate accounting and query counts include the same existing preflight writes in both versions. No injected sleeps/lock holds in the benchmark; barriers in correctness tests are separate. CPU/RSS, production DB/network, real SDK/mobile/FCM/S3 and production capacity are NOT TESTED.

## Final acceptance

Full local check PASS (go mod verify, build, uncached unit/race, default/tagged vet, integration compile, sqlc consistency, all six OpenAPI validators, format/diff and configured-secret checks). Log /tmp/biho-lock-final-local.log. Final Access PostgreSQL/race PASS362.552s (old Profile/Access277.33s, new shared protocol83.63s); package authority/financial/ranking PostgreSQL/race PASS579.956s (578.28s scenario); actual API PASS170.315s. Identity first stopped at operator connection before fixture creation (12.61s; cause masked by existing test), then the sole unchanged-settings follow-up PASS187.137s. No deadline/limit/assertion was increased. No broad reruns are used to conceal failures. The initial startup deadline failure is retained above. Planned final serial coverage: Access (old regressions + new shared protocol), packages (two HTTP instances/global bans/current policy/package expiry/concurrent moderation/purchase/ledger/ranking), Identity (row/session restriction security) and actual API composition/Redis outage. No schema changes warranting a reset/migration cycle. All data is exact-ID synthetic fixture data in acknowledged biho_live_test.

### Final evidence and handoff

| Check | Result |
| --- | --- |
| Same-key shared/exclusive protocol, two pools, no upgrade, read committed, revocation/ban ordering, cancellation/rollback | PASS, final83.63s scenario; no observed deadlock/lock leak |
| Existing Access/Profile bootstrap/ownership/security/audit regressions | PASS277.33s scenario |
| Concurrent moderator writes, two HTTP instances/global bans, current audited room policies | PASS15.32s /154.91s /155.68s |
| Dynamic package powers/expiry/revocation/seat race | PASS77.37s |
| Wallet-owned concurrent purchase/idempotency/renewal/profit/ledger checks | PASS73.50s |
| Host ranking/cursor/restriction regression | PASS69.18s |
| Identity two-instance login/refresh/revocation/password/restriction security | PASS185.72s scenario on sole follow-up |
| Actual composed API/schema/startup/role revocation/local Redis outage | PASS170.315s package |
| Full build, uncached unit/race, vet, sqlc, six OpenAPI validators, format/diff/secret/dependency checks | PASS |

Commands: guarded runner /tmp/biho-review-db.py loads only literal ignored TEST_DB_*/TEST_MIGRATION_DB_* values, asserts dedicated biho_live_test app/migrator identities and acknowledgment, never prints credentials. Suites ran sequentially, no concurrent DB suites. Before/after:

```sh
BIHO_AUTH_LOCK_BENCHMARK=1 python3 /tmp/biho-review-db.py go test -race -tags=integration -p=1 -count=1 -timeout=30m -v -run 'TestIntegrationConsolidatedCapabilitiesPackages/review_concurrent' ./internal/modules/packages/postgres
```

The same command ran once before and once after. Final serial chain: `go test -race -tags=integration -p=1 -count=1 -timeout=30m -v ./internal/modules/access/postgres`; packages with filter `TestIntegrationConsolidatedCapabilitiesPackages/(phase1|review_live|review_room|package_policy|Wallet_purchase|host_package)`; then Identity/API, with only the pre-fixture Identity connection failure retried once. Logs: /tmp/biho-lock-before.log, /tmp/biho-lock-after.log, /tmp/biho-lock-focused.log, /tmp/biho-lock-final-local.log, /tmp/biho-lock-final-postgres.log. Initial connection failures remain visible; final successful attempts are distinguished from an uninterrupted all-green chain. Broad Wallet/Live/Delivery PG suites were not repeated; their uncached unit/race tests and the selected actual financial/authority/API regressions above ran.

Implementation source: access.ReadUnit/optional ReadRepository, postgres readView/common gate/internal reader selection/mutator rejection; Identity locking SELECT adapters; sqlc queries/bindings. Tests and test-only query tracing, ADR0016, architecture/coverage/roadmap/testing records. No API fields/capabilities, schema, dependency versions, Wallet posting, gifting distribution, LiveKit SDK or production configuration changed. All original tests/assertions and timeouts preserved. No release approval inferred: independent review, real E2E and production performance remain pending. Phase1 complete locally; no commit/push/deploy.
