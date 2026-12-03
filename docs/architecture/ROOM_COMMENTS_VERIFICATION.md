# Live Room Comments — verification

2026-12-03, Asia/Dhaka; baseline3976374, clean worktree at start. Previous
Package/SVGA batch is separately committed. CMT-001/CMT-002 implemented;
independent review pending. Plan ROOM_COMMENTS_PLAN.md; owner decisions ADR0020.
No commit/push/deployment, production access, provisioning or infrastructure change.

## Delivered scope and deliberate behavior

Authenticated room/session comment submission/history, Bengali/emoji text bounds,
configurable SQL anti-spam, canonical24h retry receipts, current batched package
visual references, dedicated scoped comment mute/delete with protected-owner
checks, durable moderation audit and tombstones. Existing room/admin/Moderator
presets and microphone/seat/kick/ban behavior are unchanged. Every mutation AND
retry rechecks current authority; comment-muted members may read history.

Existing reliable LiveKit RoomService.SendData and fenced Delivery workers publish
comment/tombstone events with immutable IDs, session, sequence-as-string, sender,
version and server timestamp on biho.room.comment.v1. No image binary/private
original/credential is sent. Current visuals resolve at acceptance/retry/history/
dispatch, including expiry/revocation/deny. Public deletion identifies original
sender, not hidden moderator. Mute/unmute events stay in private command/audit state.
Clients must deduplicate, reconcile gaps/late duplicates and honor tombstones;
provider acceptance is not per-viewer delivery or exactly-once. In-flight data
cannot be recalled atomically when SQL deletion commits later.

Changed areas: additive migrations17–18, Live comments domain/repository/HTTP,
SQL/sqlc shared models, package-owned batch read projection, Access catalog only
(no preset grants), Delivery dispatch/retention, existing RoomService adapter,
API startup configuration and relevant contracts/fixtures/tests/docs. No new
runtime dependency or Wallet/financial writer/schema change. Older schema1–16
is retained. New schema readiness fails closed; API never runs migrations.

## Actual checks

PASS: one broad `go build ./...`, uncached `go test -count=1 ./...`,
`go test -race -count=1 ./...`, `go vet ./...`, integration-tagged compile/vet,
real-provider-tag vet, `go mod verify`, `make check-generated`, all six OpenAPI
validators, diff checks. Initial final-format check listed live.go; gofmt corrected
that formatting. Final gofmt checks are empty. No full
passing suite is repeated for late scoped changes.

PASS focused unit/API checks: strict/non-null/unknown/duplicate fields, Unicode,
invisible/control/bidi abuse, size and quota configuration, protected capability
preset/package boundaries, reliable gift/comment topics, cancellation and packet
limits, error envelopes, runtime response fixture and >2^53 sequence string.
The packet encoder disables HTML escaping for JSON transport, so allowed '<'
characters cannot expand a valid400-codepoint comment beyond the4096-byte packet
budget. Clients still render literal text, not HTML.

| Isolated PostgreSQL/race acceptance | Result |
| --- | --- |
| schema17/18 unused rollback/upgrade, retained event refusal, runtime privilege boundaries | PASS15.96s /17.876s package; no older-schema reset; no blanket outbox DELETE |
| main cohesive comments run | PASS305.23s /307.436s package: six scenarios, Unicode/current membership/session, independent mic mute, dedicated permission grant/revoke/replay, protected owner, concurrent idempotent requests, current priority/PNG/GIF/SVGA, cross-sender deny isolation, expiry/revocation, quotas/entry/global ban/lock interaction, >2^53 sequence, current account status, two-worker retry/order and bounded retention |
| late scoped final regression | PASS334.08s /336.228s package: actual tombstone on retry, revoked delete permission, forged private-event outbox blocked, compact packet encoding, exact sequence/current-account checks and all six scenarios |
| final cleanup/financial receipt | PASS8.20s /12.936s package: all original19 full-row table receipts identical,5 new comment tables empty,18 dependency aggregates zero, zero ledger differences/other active transactions |

Run against only acknowledged biho_live_test app/migrator roles with encrypted
connections and authenticated identity checks, using tests/tools/run_isolated_db.py,
`-race -tags=integration -p=1 -count=1`. DB mutation suites run serially. Test fixture
IDs are journaled privately outside Git before writes and removed after exact
cleanup. SQL tests use metadata-only approved asset fixtures, not a new upload or
Garage playback claim. Existing Room Lock/global-ban interaction is tested with
comments; prior full Room/financial suite evidence remains historical. No fresh
full old financial/Room suite rerun or production latency/RSS/load claim is made.

PASS real approved isolated LiveKit control smoke:6.05s /7.934s package, existing
adapter create/readback/empty snapshot plus reliable comment SendData acceptance,
close/idempotent close and independent exact synthetic-room absence. Distinct
random room/session IDs; no other room targeted. Credentials supplied through
non-echo input and child environment only, never argv/log/repository. No Redis
connection or configuration change. Empty snapshot does not attest continuity.
No connected viewer/media-track end-to-end delivery is inferred.

## Development failures and corrections

Initial migration17 upgrade failed42P01 because an event index preceded its table;
the transaction rolled back before any fixture. Corrected before17 applied.
A reproducible42501 was the missing outbox DELETE privilege in a new retention
path. Migration18 supplies only bounded expired-comment cleanup with fixed search
path and PUBLIC execution revoked, preserving financial outbox protections and
already-applied17. New JSONB parameters initially failed22P02 under the existing
pgx query mode; explicit text-to-jsonb inputs corrected this. No timeout/assertion
was relaxed. Initial HTTP fixture omitted the required tracked response writer;
the fixture was corrected, preserving central response enforcement. Source review
also corrected batch deny correlation to each sender, with mixed-sender regression.
Unpublished18 expiry predicate was finalized with statement_timestamp and verified
through guarded unused17/18 down/up; schema1–16/data were preserved.

Late review returned the actual latest tombstone on retry, rather than assigning
a synthetic deletion shape to the old create event ID. Dispatcher rejects private
mute events if incorrectly queued. Targeted follow-up checks apply to those changes.

UNRESOLVED: original prior-batch intermittent403/503 and fixture deadline root
cause. These changes address reproducible new comment-path issues only; passing
current tests do not resolve those historical failures or erase their evidence.
BLOCKED: production acceptance pending independent review; prior trusted continuous
media collector/provider gates remain outside this batch. Garage configuration
remains a separate prior acceptance gate; no provisioning attempted here.
NOT TESTED: Flutter UI/physical client receipt/reconnect under real RTC, actual
media tracks/continuous collection, real Garage/CDN, production load/latency/RSS
and deployment. No100% end-to-end/production-ready claim.

Final cleanup receipt aggregate for the ordered11 financial table tuples
(table/count/full-row SHA256): `efa51eb3000164879c79bb7192983431ab7ef4d8dbf37d658658717c8b2d798d`.
Five pre-existing platform wallets and the financial policy are unchanged;
no financial operation, purchase, profit or ledger correction was created by
these tests. Original lock columns4/evidence triggers6 remain present. Baseline
is `/tmp/biho-comments-baseline.log`; final24-table audit is
`/tmp/biho-comments-final-audit.log`. No fixture journal remains intentionally.
Late production fixes received targeted Live/Delivery race/build checks; expanded
read-only audit received real PG/race and tag vet. Broad passing suites were not
repeated. Late real-provider smoke kept distinct random room/session identities.

Final Git/credential evidence PASS: HEAD3976374, 40 modified
tracked files, 17 untracked files, zero staged/deleted files. gofmt/diff
checks empty. Nine configured secret values and three supplied API/Redis credential
digests checked against changed/new files and completion logs: zero matches;
no AWS key/private key/credential DSN shape. .env remains ignored, actual credentials
were not written to repository files. No fixture journals remain. go.mod/go.sum,
infrastructure and migrations1–16 are byte-unchanged. No commit/push/deploy.
No test/server/owned provider room or queued batch job remains intentionally active.

Retained new-path failed log biho-comments-diagnostic.log SHA256 `9f9bde9457c371aa589ea9c4169e3d59a2e6435d8475d43db080993611e3be41`.

Retained new-path failed log biho-comments-postgres-dev-v3.log SHA256 `f4a25b1a35dd41fb394e66a7d24369a679445ffa7b94c20ac1e932cdab92500c`.
