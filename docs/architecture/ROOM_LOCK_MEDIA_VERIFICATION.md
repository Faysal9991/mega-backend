# Room lock / agency media focused verification

Date: 2026-12-01 (Asia/Dhaka). Inspected local HEAD e777157 and clean worktree;
fast-forwarded six already-existing origin/main commits to0b40753, including
ADR0016. No commit created/pushed; no production/development database mutation,
data reset, deployment, infrastructure change or credential rotation.
Independent architecture/security and Wallet reviews remain **pending**.

## Scope and files

ROM-002 and ROM-001/AGY-003 extensions are **implemented**; AGY-004 enforcement is implemented but real continuous qualifying evidence is **blocked**, with scoped
acceptance evidence below, not blanket verified/production approval.

- Existing `internal/modules/live`: protected lock actor policy, ordinary
  audio/video hosting, room lock actor/time/revision and frozen connection SIDs,
  mutation/retry/token gates, signed-event fingerprint compatibility, forced
  provider removal and snapshot reconciliation, configurable mic/camera grace,
  durable warning/removal, own warning status, provider-only track evidence.
- Existing `agency`: optional bounded daily-duration source, exact thresholds,
  calculator-owned calendar/DST/cutoff windows and validation. Existing `wallet`:
  per-account source revision binding before collection and financial acceptance;
  no new writer/rounding/rates/monetary posting.
- Migrations13–14 / explicit SQL / sqlc generated models, worker bounded media
  scans, Access's supported capability catalog and newly-created moderator
  preset. Existing roles and ADR0016 shared-reader code/protocol remain intact.
- Existing Live/capability/profile OpenAPI contracts, strict/request and response
  fixtures, tests, ADR0017, plan, permission/business/coverage/roadmap/API/schema
  documents. Generated model additions in other modules reflect additive schema,
  not new unrelated module behavior.

## Actual commands and outcomes

Local checkpoints: `/tmp/biho-room-final-local-v2.log`, `/tmp/biho-room-final-go-v2.log` (PASS). Final continuity fail-closed source checks: `/tmp/biho-room-final-go-v3.log` (PASS). Earlier checkpoint retained at `/tmp/biho-room-final-local.log`. Final-source checks:
`go mod verify`; `go build ./...`; `go test -count=1 ./...`;
`go test -race -count=1 ./...`; `go vet ./...`;
`go vet -tags=integration ./...`;
`go test -tags=integration -run '^$' ./...`; `make check-generated`;
all six `contracts/openapi/validate_*.py` using
`/tmp/biho-room-openapi/bin/python`; `gofmt -l` for all Go files;
`git diff --check`. No dependency/toolchain change was introduced.

Guarded serial PostgreSQL logs (later scoped results at `/tmp/biho-room-final-postgres-v4.log`, `/tmp/biho-room-final-followups.log`, and `/tmp/biho-room-moderation-diagnostic.log`): `/tmp/biho-room-final-postgres.log` (initial failed attempt retained) and `/tmp/biho-room-final-postgres-v2.log` (final-source follow-up).
Runner `/tmp/biho-room-db.py` parses only literal ignored TEST_DB_* and
TEST_MIGRATION_DB_* values, requires exact biho_live_test app/migrator identities,
sets the explicit acknowledgement, never prints credentials and does not shell
source .env. Tests additionally inspect authenticated actual target identity.
Testing TLS `require` encrypts traffic under the previous owner exception; this
is not a verify-full/production identity-verification claim.

Serial suites use `go test -race -tags=integration -p=1 -count=1 -timeout=30m -v`; the targeted independent-budget probe used `-timeout=10m` with its unchanged three-minute scenario context.

| Suite / filter | Actual result |
| --- | --- |
| platform/postgres `^TestIntegrationRoomMediaSchema$` | PASS:6.48s scenario /8.370s package; idempotent upgrade to14, retained revision prevents down-to13 atomically, runtime append-only evidence privileges |
| live/postgres existing context/lifecycle suite | PASS on source follow-up: context17.65s; complete LiveAgency556.63s, all13 scenarios; subsequent provider-only timeout/fail-closed qualification fixes verified separately |
| live/postgres reconciliation deadline probe | Initial final attempt failed15s aggregate deadline; corrected runtime budget honors configured DB budget with independent provider clock; PASS34.03s /35.478s; test assertions/deadlines unchanged |
| live/postgres focused lock/media | PASS pre-continuity correction348.76s /350.369s; PASS final fail-closed continuity/agency/mic/camera follow-up248.96s /251.014s; actual stock provider cannot award required-media minutes |
| wallet/postgres (all tests) | PASS690.25s scenario /692.246s package, zero reconciliation differences; stale evidence before reservation22.70s PASS; existing fifteen-UTC-date integration scenario SKIPPED early-month (0.38s), deterministic calendar/threshold fixtures PASS |
| access/postgres `^TestIntegrationSharedAuthorization$` | PASS66.57s /68.765s: same-actor shared overlap, queued writer/revocation ordering, global-ban freshness, canceled-reader rollback/no leaked lock |
| packages/postgres selected authority/financial/ranking regressions | Phase1, dynamic room policy, package expiry and Wallet purchase/profit/concurrent-spend PASS; ranking initially failed due the interrupted synthetic public room, then PASS81.53s after exact fixture recovery. Global-ban denial case FAILED403-vs503 in two regular attempts; opt-in guarded tracing rerun PASS171.72s /203.908s package (201.66s scenario), same strict assertions/pool limits. No SQL/connection errors reproduced in that run. Earlier intermittent 503 cause is unconfirmed; no assertion weakened |
| cmd/api `^TestIntegrationLiveAPIUnavailableCache$` | PASS147.86s /150.157s: actual API composition, unavailable optional cache, scoped revocation and graceful shutdown |

Configured-secret scan of all changed/new text files PASS; no schema1–12 migration was modified.

No schema down-to-zero/reset cycle is run: the owner requires retained data.
Upgrade and refusal checks preserve existing records and use exact-ID synthetic
fixtures with bounded cleanup; pre-existing financial data is not discarded.

Development checks retained rather than hidden: first new PostgreSQL attempt
FAILED26.74s because its synthetic credentials lacked the profile row required
by existing authentication. Fixture corrected; subsequent focused two-instance
attempts PASS230.41s and290.41s before the final extended regressions. The first full Live attempt also exposed a now-valid ordinary-user seat
invitation formerly expected to fail; the regression now explicitly expects the
approved ordinary publishing behavior. Reconciliation queued duplicate unknown
participant intents, and its old cleanup lacked the new append-only evidence
FKs. A one-off guarded recovery matched the exact synthetic room/association/SID,
three profile-less test accounts created in that fixture's window, and absence
of sessions/Google/financial references; one transaction removed only those
fixture IDs. Recovery PASS4.50s /5.412s; temporary recovery source removed. No
foreign record or monetary adjustment. The interrupted reconciliation run later
left one complete synthetic public room, which made ranking's has_more assertion
correctly detect an extra item. Exact room/SID/association/profile/role/session
namespaces and absence of Wallet/Google/owner/other-room references identified
one room, three accounts and one staff role; one transaction recovered only that
fixture. Its first recovery attempt hit a PL/pgSQL ambiguous variable and rolled
back completely; the renamed-variable attempt committed. Ranking then passed.
Logs: /tmp/biho-room-interruption-recovery.log and -v2.log. Ownership fixture first targeted a user
already owning another active room, correctly tripping the existing unique
owner index; it now uses a room-free synthetic account. Initial
local compilation found sqlc GREATEST/unnest expressions needing explicit SQL
casts and the capability consistency test needing the additive migration.
An expiry fixture initially FAILED because the SDK treats negative TTL as its
default, not expiration; replaced with a truly expired signed fixture. No test
assertion/deadline/security check was weakened. Historical webhook fingerprint
compatibility, an unknown observation on short provider outages, and financial
revision revalidation were added during source review. Passing broad suites
are not repeated without relevant source changes.

The first source follow-up passed context/LiveAgency but failed reconciliation
and focused queue drain. Reconciliation's old15-second overall cap and Flush's
10-second cap could expire before the explicitly configured DB budget, leaving
retryable work. Overall operation budgets now derive from bounded DB/provider
settings; earlier caller deadlines still win and provider deadlines/lease retry
semantics remain. Independent-budget probe passed afterward. A subsequent
focused run failed its connection identity query before fixture creation
(DEADLINE_EXCEEDED16.46s); one unchanged-configuration retry passed. One deliberate
turn interruption terminated an in-progress reconciliation attempt before any
reported result; it is not counted as a pass. Read-only diagnostics afterward
found no blocked/idle transactions. No connection/test deadline was increased.

Source review after that local checkpoint consolidated bounded snapshot member/presence/latest-observation reads and COPY inserts, removed duplicate reconciliation intents, re-read current lock state at the provider authorization boundary, broke corroboration after failed reconciliation snapshots, and abandoned missing SIDs without deleting already-verified closed media intervals. Final-source checks follow these corrections; initial failures are retained.

## Regression evidence

Unit/HTTP/provider fixtures cover lock category/default/protected bypass rules,
unsupported policy/action/grace/null/injection rejection, same track/source/mute
compliance, disabled requirements, exact grace and30-second freshness boundaries,
changed tracks/unverified recovery, actual expired signed token, least-privilege
hidden JWTs, signed-track decoding, old event fingerprint stability, current-month
15 dates /120 minutes, fractional thresholds, DST day length/cutoff and malformed
or cross-account daily evidence. Existing agency interval/month/DST/overlap tests
remain active.

The final Live suite adds two pools and controlled provider fixtures for ordinary
audio/video creation without an association; own/cross-room and audio/video
agency lock rules; stale-token/new-SID removal while existing SIDs stay open;
hidden global token grants; policy CAS and direct/package bypass denial;
request-correlated audit and rollback visible from another pool; mic pause/zero
grace/recovery; exact daily overlap union; signed duplicate/out-of-order track
veto and financial revision change; camera session removal, reconnect and short
provider outage; current-owner/agency join/leave transitions; concurrent lock/join.
Older source/restriction fixtures are explicitly anchored before cutover or
supply controlled media evidence to test clipping, retaining their original
history/authorization assertions. Test-source evidence is not a real provider.
Wallet adds a post-collection evidence change immediately before its financial
boundary and asserts no funds reservation. Its existing current-month15-day
integration scenario may skip before sufficient calendar days exist; injected
clock tests establish those boundaries independently.

## Remaining gates and limits

**Real LiveKit E2E: NOT TESTED.** No actual SFU/mobile credentials, tracks,
webhook delivery, hidden visibility, reconnect or deployment revocation was
exercised. Controlled SDK fixtures do not prove physical admission enforcement.
Self-hosted old/refreshed bearer tokens can connect before webhook/worker removal;
zero transient media exposure needs a verified provider admission/revocation
strategy. Identity-only provider removal may interrupt an identity takeover.

Snapshots verify observed track source/mute state at endpoints. A mute/unmute
cycle entirely between reads with no trusted delivered event is undetectable.
The final source **fails closed**: stock LiveKit snapshots never attest continuity
and required mic/camera intervals earn zero new minutes. Only controlled complete
continuous-evidence fixtures enable that internal path. Stock-adapter and pure
regressions explicitly reject snapshot-only required-media qualification. Implementing a real
trusted continuous collector remains BLOCKED; no sampled interval is treated as
financial authority. Missing/failing/stale samples and grace earn zero time. Warning is durable
audit plus own status polling; frontend/realtime delivery remains outside scope.

The original two-pool HTTP denial regression returned503 instead of403 in two
regular runs. The first opt-in tracing run passed but replaced the first HTTP
pool after fixture setup and left a separate parent/admin pool. That lifecycle
and sharing difference limits its diagnostic value; it establishes no cause or
resolution. Finalization installs tracing before fixture repositories are
constructed, preserving first-pool sharing with admin paths and exactly two
HTTP pools. Query/connection error types, SQLSTATE, elapsed time, cancellation
and failure-time pool statistics are recorded without SQL arguments, tokens or
private error text. Assertions, pool limits and request/DB deadlines remain
unchanged. The bounded finalization result below is separate from the retained
failures; a pass is not evidence that their cause was fixed.

No p50/p95/p99/throughput/CPU/RSS/allocation/pool-wait measurement, production
capacity or200ms result is claimed. Scan throughput/retention/backlog ownership,
SQL range aggregation at production scale, operational recovery and load tests
remain gates. New migrations refuse retained history on rollback; reviewed data
recovery is required. Next phase is independent review and controlled real-provider
E2E/operational measurement, not deployment or unrelated modules.

The earlier read-only audit (`/tmp/biho-room-final-data-audit.log`) left three
synthetic reconciliation profiles pending exact ownership review. The following
owner-authorized finalization closes that cleanup gap; the original audit is
retained as historical evidence.

## Finalization only — 2026-12-01

Finalization changes only the two existing package integration-test helpers
and the focused plan/report, roadmap, coverage matrix and a business-rule wording
clarification requiring continuous coverage. Test-only opt-in
tracing now preserves HTTP/admin pool sharing. Production behavior, schema,
contracts, dependencies and infrastructure receive no finalization changes.

### PASS: exact synthetic cleanup

Only acknowledged `biho_live_test` with authenticated migrator identity and an
encrypted connection was used. All three exact account IDs were independently
anchored to the reconciliation fixture's creation cohort, synthetic role name,
known generated session/hash and exclusive installation, synthetic agency and
association, and its two reconciliation audit actions. Catalog-enumerated
account/profile and child dependencies were inspected; display-name matching
alone did not authorize deletion. No protected owner, external child or
financial relationship was present.

One serializable transaction took the authorization advisory lock, rechecked
ownership and dependency guards, and asserted exact row counts. It removed three
accounts/profiles; one each of the exclusive agency, host association, role,
role permission, assignment, session, installation, rate-limit bucket and
activity-evidence version; and two fixture audit rows. Row-count/full-row
fingerprints of all eleven financial tables matched before/after. Full-row
fingerprints of all other accounts and profiles matched too. No financial row
was deleted, inserted or adjusted by cleanup. Role cleanup naturally advances
the capability revision. No data reset or production/development access.

Postcommit verification found zero candidate accounts/profiles, zero remaining
synthetic reconciliation profiles, zero ledger differences and zero other
active transactions. Migrations13 and14 are applied, all four lock columns and
six enabled activity-revision triggers exist, and runtime evidence privileges
remain append-only. Private exact-ID manifest and cleanup receipt stay outside
Git under `/tmp/biho-room-finalization-*`; no identity/token is copied here.

### UNRESOLVED: original 403/503 evidence

Sanitized excerpts retained here, with unchanged raw logs and SHA-256:

```text
biho-room-final-postgres-v4.log:
review_integration_test.go:174: PUT /live-participants/<synthetic_id>/ban status=503 want=403 err=<nil>
SHA-256 f59a9378843cf25d2b68c7504d3012ec5ccc46d956da976630c11f275d2ab5b2
biho-room-final-followups.log:
review_integration_test.go:175: POST /admin/rooms/<synthetic_id>/close status=503 want=403 err=<nil>
SHA-256 953fcbd7e7d85c5c42c852884a28c27d78cc6a380b3c667fdc65d0755495622b
```

Raw files remain in `/tmp/`. The earlier diagnostic log's SHA-256 is
`45fd939216f6678e9962d78a1452ae71bc1d6fbab34dac9d2a0b20670ae87106`.
Its passing traced result remains limited by the topology difference described
above. No production change has been made in finalization to mask these failures.

Finalization ran exactly one focused scenario:
`BIHO_ROOM_DIAG=1 python3 /tmp/biho-room-db.py go test -race -tags=integration -p=1 -count=1 -timeout=6m -v -run 'TestIntegrationConsolidatedCapabilitiesPackages/review_live' ./internal/modules/packages/postgres`.
PASS173.28s subtest /200.22s parent /202.435s package, no SQL/connection error
reproduced. Only the selected moderation scenario ran; the parent's generic
completion message is not evidence that purchase/ranking scenarios ran again.
Log: `/tmp/biho-room-finalization-moderation.log`, SHA-256
`2489dd43adbb2488fff90de8fc84cd09887c5309e9d2048a148bd098cdf7ad04`.
No causal fix is claimed and no further passing retries are needed. The two
original failures remain **UNRESOLVED**; the diagnostic establishes only that
this bounded attempt did not reproduce them.

### Focused verification and remaining gates

PASS: focused race regressions
`go test -race -count=1 -run 'Test(RequiredMediaCannotQualifyFromSnapshotsAlone|MediaComplianceAndEvidenceBoundaries|SnapshotDistinguishesMissingAndEmptyRoom)$' ./internal/modules/live ./internal/modules/live/provider`
(1.370s /1.563s); integration package compile-only check (1.213s),
`go vet -tags=integration ./internal/modules/packages/postgres`, and
`make check-generated`. Previously passing full build/unit/race/vet/OpenAPI and
serial integration evidence above is retained without unnecessary repetition.

BLOCKED: AGY-004 real trusted continuous collector contract/integration. Stock
snapshots still attest no continuity and award zero new required-media minutes;
controlled fixtures do not establish real media continuity. Independent
architecture/security/Wallet review remains pending. ROM-002 stays implemented;
no blanket verified status is granted.

NOT TESTED: real LiveKit/mobile E2E, production load/capacity or admission
revocation guarantees. The pre-existing early-month fifteen-date integration
skip remains explicit; deterministic threshold/calendar fixtures passed.

PASS: final configured-secret and credential-shape scans of all66 changed/new
files, ignored `.env`, `gofmt -l`, `git diff --check`, and unchanged historical
failure-log/migration hashes. Migrations1–12, ADR0016 shared-reader implementation,
`go.mod`/`go.sum` and deployment files are unchanged. Migrations13–14 remain
byte-identical to the finalization baseline:

- 13: `4198520ee6f9b90db1eb768cfd48c9391cb1d7ce76e033f855121228080c6e9c`
- 14: `cce192583cc099b899c19bb8d7164a59c593372855665668761bd4433ad5c59c`

Git remains on main at0b40753, equal to the existing local origin/main reference,
with51 modified tracked files and15 untracked batch files, zero staged files and
zero tracked deletions. No remote fetch or new commit was needed. Existing batch
edits remain available for review; finalization adds only the scope stated above.

PASS postdiagnostic: all eleven financial table fingerprints match the cleanup
receipt. Zero deleted-candidate accounts/profiles, reconciliation or consolidated
fixture profiles, synthetic fixture rooms, ledger differences and other active
transactions remain. Both media evidence tables grant runtime SELECT/INSERT and
deny UPDATE/DELETE. No diagnostic test process is left running. Read-only receipts:
`/tmp/biho-room-finalization-db-verification.json`, `-postdiagnostic.json`,
`-fixture-check.json` and `-privileges.json`.
No commit, push, deployment, infrastructure change or new feature was performed.
Stop after this finalization.
