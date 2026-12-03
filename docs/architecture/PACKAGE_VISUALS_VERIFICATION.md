# Package visuals / administrative grants verification

Current follow-up: 2026-12-03 at HEAD53e55da; see the completion section below.
The 2026-12-01 sections are historical evidence, not fresh rerun claims. Old
`/tmp` logs/cleanup manifests are no longer present in this resumed environment;
the durable failure excerpts/hashes in this report and ROOM_LOCK_MEDIA_VERIFICATION.md
remain. No historical raw-log retention is claimed today.

2026-12-01, Asia/Dhaka. Owner-authorized cohesive backend batch, ADR0018;
plan: PACKAGE_VISUALS_PLAN.md. Independent architecture/security/financial
review remains pending. Initial HEAD0b40753 plus retained Room batch; that batch
was externally committed ase36fd46 during work. This agent made no commit/push,
deployment, production access, infrastructure change or credential rotation.

## Delivered scope

ENT-002/ENT-003 and MED-002 extension implemented: purpose-bound PNG overlays and
complete bounded animated GIF validation/preview/metadata through existing
Media/S3; immutable package visual CAS/audit; per-category current benefit
selection and profile/mobile metadata; explicit packages.grant/packages.revoke,
schedules/day overrides, immutable extension segments/history and root-specific
revocation. Paid queue excludes only new admin_grant terms. Legacy direct/paid
periods and Wallet-owned balanced posting/profit policy remain. No binaries in
PostgreSQL, new dependency, UI, comment/WebSocket or unrelated business workflow.

Changed areas: migration15, Packages/Delivery SQL and sqlc models, existing
Media processing/lifecycle, Packages application/HTTP/read projections, one
package-owned read adapter used by Profile detail/update, permission catalog,
OpenAPI/fixtures/validators and necessary architecture/business/plan documents.
Original migrations1–14, shared authorization protocol and Room/Agency production
rules remain intact. Required-media continuity remains fail-closed; snapshots
never create new required-media minutes.

## Actual verification

Full local checkpoint: gofmt; go mod tidy/verify; go build ./...;
go test -count=1 ./...; go test -race -count=1 ./...; go vet ./...;
integration-tagged vet/compile-only; make check-generated; all six OpenAPI
validators; git diff --check: PASS. No go.mod/go.sum changes. Logs:
/tmp/biho-visual-final-*.log and /tmp/biho-visual-final-results.json.

| Isolated PostgreSQL/race check | Actual result |
| --- | --- |
| schema15 upgrade/idempotence, retained-history refusal and unused15 down/up | PASS21.955s command; older schema/data never reset |
| cohesive visuals/grants | PASS239.51s subtest: actual controlled PNG/GIF intent/READY processing, failed/pending/foreign/purpose rejection, concurrent visual CAS, deterministic fallback/tie, profile + real module HTTP, concurrent administrators/retries, schedule/expiry, history, extension/root revocation and zero financial effects |
| paid purchase/renewal | PASS99.49s: duplicate/concurrent spending, exact profit/balance/reconciliation, active free grant does not move paid queue, grant-only revoke rejects paid ID and free revocation preserves purchased timestamps |
| audit rollback | PASS17.59s: rejection rolls back package version, free grant and visual head |
| authorization/moderation | three subtests PASS16.33s /159.11s /127.12s; parent later FAILED during subsequent package fixture creation with SERVICE_UNAVAILABLE / DEADLINE_EXCEEDED; no cause/fix inferred |
| remaining package expiry / ranking | PASS88.16s /96.32s after a clean-data audit; only these previously unrun cases were executed, no passing authorization cases repeated |

The cohesive command passed391.061s including setup/cleanup; the failed authority
command356.593s. The expiry/ranking package completed215.546s (213.27s scenario).
Commands use existing acknowledged exact biho_live_test app/migrator identities,
-race -tags=integration -p=1 -count=1; CLI budgets do not increase existing
per-request/database/scenario deadlines. Deterministic fake S3 avoids real
Garage resources. Credentials remain in ignored environment input, never argv.

Source review then anchored visual SQL to indexed account entitlements, reused
grant revision ordering for pagination, added (account_id,id) history lookup,
returned safe static-preview URLs/UTC valid_until, required meaningful PNG alpha
(1% pixels <=50% opacity plus visible artwork), and aligned portable ID/color
patterns. Relevant package/profile/Delivery race tests, build, vet, generation
and affected contract validators PASS; broad passing suites were not repeated.
Final schema/query follow-up outcome is recorded below after completion.

## Failures, limits and remaining gates

Initial controlled media approval failed SQLSTATE42501: migration15 omitted
UPDATE privileges for its new metadata columns. Exact column grants were added;
unused15 guarded down/up PASS11.90s, corrected cohesive development run
PASS163.29s subtest /193.889s package and final cohesive run above passed. Original
log /tmp/biho-visual-grants-dev.log is retained. No assertion or deadline weakened.

UNRESOLVED: later package fixture SERVICE_UNAVAILABLE/DEADLINE_EXCEEDED. Cleanup
audit afterward found zero synthetic profiles, package catalog, visual/grant
rows/assets, active transactions and ledger differences. The original Room
batch's two intermittent403/503 logs/evidence remain unchanged and unresolved;
a successful strict moderation run is not proof of resolution. No infrastructure
or timeout change was used to mask availability failures.

BLOCKED: MED-003 SVGA2.x validation/vehicle animations/animated SVGA overlays and
preview. A maintained compatible safe server validator was not established;
all SVGA uploads remain rejected. Candidate profile and official source references
are in ADR0018. No arbitrary animation or invented Flutter compatibility accepted.

NOT TESTED: real Garage/CDN, real Flutter playback/client CPU/memory/battery,
production load/p50/p95/p99/RSS/backlog/retention/capacity and deployment. After
the owner requested an early finish, queued long Media, Room/Agency, shared-reader
and API PostgreSQL reruns were canceled before starting; their previous evidence
is retained, with current full unit/race checks and scoped current authorization/
mobile projection evidence above. No fresh full PG coverage for those suites is
claimed. No test was interrupted mid-fixture. Original Room continuous-collector
and real-SFU admission/revocation gates remain open. Stop at this batch.

Final follow-up PASS: guarded unused15 rollback/upgrade with the new history
index11.22s /13.340s package; focused final SQL projection7.36s /9.408s package
(seed metadata only): account-first fallback, public static preview, explicit UTC
expiry, revision cursor, own grants, revocation and expiration. No slow grant/
paid suites repeated. Final affected race/build/vet/sqlc and three affected
OpenAPI validators PASS after these source changes.

Final data audit PASS: zero synthetic profiles, package catalog/visual/grant
rows, package assets, other active transactions and ledger differences. All
11 retained pre-existing financial table full-row fingerprints match the earlier
cleanup receipt after fixture cleanup. Original Room failure logs/migrations13–14
and review evidence are byte-unchanged; shared-reader implementation and dependency
files are unchanged. Wallet dispatcher text differs from migration11 only by the
explicit new-free-term queue exclusion.

Retained failed authority log SHA-256: `0d1f07d25f6774d217e546b361b0d63a0a84003487794adb3a70daefab8839e6`.
Final credential/format/Git scan is recorded below. No running test or queued
scheduler is left intentionally active. Stop after reviewable implementation;
release/independent review gates are not waived by the request to finish early.

Final configured-secret/credential-shape, ignored .env, gofmt and diff checks PASS.
Git HEAD e36fd46; 43 modified tracked /16 untracked files,
zero staged files/deletions. This agent created no commit/push/deployment.


## Completion follow-up — 2026-12-03

Source and contract changes: exact int64 idempotent replay via json.Number;
endpoint-specific DTOs reject unsupported fields even if empty and explicit zero
start times; effective badge/entrance honors active explicit global denies;
PNG/GIF alpha metadata reflects rendered/used pixels. ADR0019 implements only
`svga-2x-bitmap-v1` with maintained pinned Protobuf decoding after bounded wire/
zlib preflight, inline PNG resources, constrained alpha/affine animation, static
preview and canonical full-animation output. Existing Media fencing/ownership/
purpose/READY/CAS/audit/GC is reused. Migration16 adds only necessary metadata and
guarded checks/privileges; migrations1–15, Wallet production writer and required-
media continuity logic are byte-unchanged. sqlc shared models regenerate because
all modules read the same schema, without new module behavior or dependency.

Independent reviewer agent was explicitly owner-authorized. Its read-only review
found/followed fixes for replay precision, DTO strictness, visual-deny precedence
and alpha rendering, then cleared the inspected validator/wiring/attachment/
migration/contracts paths with no remaining concrete source blocker. Its three
negative-fixture masking findings were corrected and rechecked. This is actual
independent source review, not invented full architecture, financial release or
production approval.

Actual final local set PASS: `gofmt -l cmd internal tests` (empty), `go mod tidy`,
`go mod verify`, `go build ./...`, `go test -count=1 ./...`,
`go test -race -count=1 ./...`, `go vet ./...`, integration-tagged compile-only
and vet, `make check-generated`, all six executable OpenAPI validators and
`git diff --check`. go.mod/go.sum unchanged. Logs `/tmp/biho-completion-final-*`.
Targeted SVGA negative/resource/alpha race tests PASS; bounded 30s fuzz run
PASS343,816 executions/31.895s, no crash. This is bounded fuzz evidence, not proof
against every malformed input or a production throughput measurement.

Actual Flutter PASS: Flutter3.41.0/Dart3.11.0 Darwin arm64 headless;
`flutter pub get --offline` and `flutter test --reporter expanded` in
`tests/compat/flutter_svga`, using pinned flutter_svga0.0.13/lockfile hashes.
Three original canonical bitmap-overlay/affine-vehicle/translucent-white fixtures
pass the real parser and widget painter; RGBA preview differences <=1, animation
changes at frame1 and white alpha does not wrap. Fixture regeneration is byte-
reproducible. This supersedes only the earlier blanket Flutter/SVGA NOT TESTED
statement; real mobile app/device lifecycle/performance is still NOT TESTED.

| Focused isolated PostgreSQL/race check | Actual completion result |
| --- | --- |
| strict moderation + exact >2^53 replay | PASS164.39s /7.94s subtests; parent200.67s, package202.562s; unchanged HTTP/pool topology/deadlines; no availability failure reproduced |
| cross-pool visual deny / expiry / profile projection | PASS26.91s /28.640s package; initial fixture NOT NULL avatar_url omission corrected, not a business failure |
| shared authorization protocol | PASS68.20s /70.373s package, four overlap/writer-order/global-ban/cancel cases; no protocol change |
| Room Lock / Agency Media | PASS417.73s /419.471s package, all six scenarios; initial pre-fixture assertion still expected schema14, corrected to latest16; no lock/media production fix claimed |
| retained SVGA schema16 / privileges | PASS10.01s /12.059s package; retained private SVGA intent refuses down16; exact fixture cleanup |
| Package PNG/GIF/SVGA + grants, paid isolation, audit | PASS283.77s /99.04s /17.53s subtests; parent429.86s /431.280s package; actual canonical SVGA READY metadata and vehicle/overlay attachment, corrupt rejection, financial isolation and audit rollback |
| existing Media catalog + validated uploads | PASS54.99s /136.18s selected subtests; parent218.68s /220.970s package; catalog authority and full validated-upload/duplicate-completion/attachment-race cases only |
| actual API unavailable-cache regression | PASS142.95s /145.375s package: actual startup, protected reads, permission removal/restoration, optional closed-local-cache fallback and safe shutdown |
| final additive schema/retained-history checks | PASS11.71s /11.64s /13.47s: retained visual refusal at15, unused15/16 down/up without resetting older data, retained activity refusal at14, restored latest16; package38.988s |
| before/after full-row financial and fixture audit | PASS: original and final19-table receipts identical; all11 financial tables unchanged, zero account/profile/package/asset/room fixtures, zero ledger differences and other active transactions; final6.41s /7.694s package |

Use `python3 tests/tools/run_isolated_db.py go test -race -tags=integration -p=1
-count=1 -timeout=15m -v -run <explicit selection> <package>`. Runner reads only
literal ignored TEST_DB/TEST_MIGRATION_DB inputs, requires acknowledged exact
biho_live_test app/migrator identities and encrypted transport; each suite also
checks authenticated database/role. No database-mutating suites overlap. No old
schema down-to-zero/reset suite is run. Prior passing ranking/expiry evidence
remains historical; no unnecessary full-suite repeat is claimed.

One completion command was interrupted before visual assertions completed. Audit
proved exactly six known synthetic accounts, three package definitions, two
fixture assets/rooms and twelve zero-balance fixture wallet rows; operations,
entries, withdrawals, purchases and profit were empty. A serializable recovery
under the authorization lock independently verified each account's known session/
installation/hash and fixture ownership, then removed only those exclusive rows.
Recovery PASS16.10s; no financial operation/entry existed or was altered. Original
three reconciliation accounts remain absent. The interrupted command is not a
PASS and is distinct from historical availability failures; its focused cases
are rerun only after baseline receipt comparison.

UNRESOLVED: original two 403-expected/503-observed failures and later package
fixture SERVICE_UNAVAILABLE/DEADLINE_EXCEEDED. Bounded clean-state diagnostics:
2.50s, one session, zero lock waiters/blocked/old transactions, connection limit100;
strict traced moderation passed without reproducing an error. No causal fix or
resolution is inferred. Original sanitized excerpts and raw-log hashes remain in
ROOM_LOCK_MEDIA_VERIFICATION.md; later failed parent hash remains above.
No assertion, deadline, pool/host limit or infrastructure was weakened.

BLOCKED: real Garage/S3 E2E — owner supplied service endpoints, but an approved
isolated bucket and S3 access-key/secret configuration remain unavailable. No
Garage provisioning/configuration change is performed; fake S3 is not real S3
evidence. Trusted continuous-media collector and actual SFU admission/revocation
acceptance remain external Room gates; provider snapshots still produce no new
required-media qualifying intervals. NOT TESTED: physical Android/iOS playback,
mobile lifecycle/concurrency/battery, production load/latency/RSS/capacity, actual
CDN/retention behavior and deployment. No full-batch100%/production-ready claim.

Owner supplied LiveKit test endpoint https://oralivetest.maxlived.net/.
Read-only HTTPS root GET with normal TLS verification PASS: HTTP200, text/plain,
body `OK` (2 bytes; SHA256
565339bc4d33d72817b583024112eb7f5cdf3e5eef0252d6ec1b9c9a94e12bb3).
The owner then supplied test API credentials. Additional opt-in
`go test -race -tags=livekit_integration -count=1 -timeout=2m -v
-run '^TestLiveKitIsolatedControlAPI$' ./internal/modules/live/provider`
PASS3.40s /5.579s package; tag-specific vet PASS. The actual existing backend
adapter creates one crypto-random, preflight-absent synthetic room, verifies exact
metadata and participant limit, reads an empty snapshot without attesting media
continuity, closes/idempotently closes, and independently verifies exact-room
absence in deferred cleanup. No other room was listed or targeted. This is a
real authenticated control-plane smoke test, not RTC track/continuity E2E.
Credentials entered through non-echo stdin and inherited environment only; no
credential argv, repository file or log. Only nonreversible digests are retained
for leak scanning. Supplied Redis password is unused: no Redis connection or
infrastructure/service configuration change. This supersedes the earlier
credentials-blocked control-API status only. Garage remains a separate storage
acceptance gate; actual WebRTC audio/video, trusted collector and client behavior are
still NOT TESTED/blocked as described above.

Final data receipt PASS: all18 additional fixture/dependency aggregate counts are
zero (sessions/installations/google identities/rate buckets/roles/assignments/
owners/audit/agencies/associations/activity contexts/members/presence/live and
media commands/observations/intervals/outbox). Original three reconciliation
profiles remain absent; no real user record was touched. Migration13's four lock
columns and migration14's six enabled evidence triggers exist; schema restored16.
All eleven financial full-row receipt tuples (table, count, SHA256) match the
original clean baseline; their ordered tab/newline tuple aggregate SHA256 is
`efa51eb3000164879c79bb7192983431ab7ef4d8dbf37d658658717c8b2d798d`.
The retained five platform wallet accounts and financial policy are unchanged.
No financial operation/entry/purchase/profit record remains from these fixtures.

ENT-002/ENT-003 and MED-003 are verified for the stated backend/profile scope,
with external production/media/mobile gates retained. This does not certify
unimplemented collector, arbitrary SVGA, physical clients or release approval.

Final credential/Git receipt PASS: 9 configured secret values plus digests of all
3 newly supplied API/Redis credential values were checked against changed/new
files and completion logs; no match, private key, AWS key or credential DSN.
.env and Flutter generated caches remain ignored. Final gofmt and diff checks
are empty. HEAD53e55da;47 modified tracked files,24 untracked files,0 staged,
0 deleted. Infrastructure, go.mod/go.sum and original migrations1–15 unchanged.
Migration13 SHA256 `4198520ee6f9b90db1eb768cfd48c9391cb1d7ce76e033f855121228080c6e9c`;
migration14 SHA256 `cce192583cc099b899c19bb8d7164a59c593372855665668761bd4433ad5c59c`.
Late opt-in LiveKit control test and expanded read-only audit ran with race;
applicable tag-specific vet PASS after the earlier broad set. No full passing
suite was repeated for these test-only additions. All commands have completed;
no test server/room, worker or scheduled follow-up is left running. No commit/push/deploy, production
access, infrastructure mutation, credential rotation or new Go dependency.


Garage endpoint follow-up — 2026-12-03: owner supplied S3/Web/Admin URLs and
admin/metrics tokens. No token is copied to repository files or logs; no
admin/metrics/RPC call or storage mutation was performed. Anonymous HTTPS GET
to the supplied S3 root with normal TLS verification returned HTTP403, XML
`AccessDenied`: endpoint reachability only, not an authenticated storage PASS.
The repository .env has no S3/Garage/bucket configuration keys. Requested an
approved isolated bucket and S3 access-key/secret configuration path. Admin and
metrics tokens do not substitute for S3 credentials; RPC value supplied is an
unexpanded configuration placeholder and is unused. Upload/approval/delivery/
delete/cleanup E2E remains BLOCKED pending that scoped configuration. Prior
PASS/UNRESOLVED/NOT TESTED results above remain unchanged; no passing suite rerun.
