# Package visuals / administrative grants verification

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
