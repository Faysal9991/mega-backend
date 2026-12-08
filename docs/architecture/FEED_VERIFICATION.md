# Social Feed Phase1 verification — 2026-12-08

PASS scoped implementation FED-001 under ADR0027/feed.openapi.json. Preflight HEAD
77b4457 was clean: preceding Call Pricing was already committed/pushed by explicit
prior instruction. No checkpoint needed/created. Feed remains uncommitted; no push,
deploy, infrastructure, Admin UI, new Go dependency or independent review.

Scope: text/private-image posts, CAS edits/audit/redaction, fixed reactions and
trigger-owned counters, bounded replies/tombstones, one-hop attributed shares,
current source/creator/reader privacy, latest/friends/following/profile keysets,
private hide/report/eligible mentions, protected audited moderation and existing
inbox/outbox/WSS/generic-FCM references. No private Messenger attachment reuse,
ML, monetary/Wallet policy changes or private-call monitoring. Static public/profile
index paths and materialized<=200 candidate windows bound sparse feed work;<=20
results,4 images,8 mentions,4096/2048 UTF8 content bytes,16KiB request bodies.

One final cycle, GOFLAGS=-p=2 / GOMAXPROCS=2:
- PASS go build ./...8.98s; go test -count=1 ./...30.12s;
  go test -race -count=1 ./...68.94s.
- PASS go vet ./...2.83s; go vet -tags=integration ./...2.06s;
  make check-generated1.66s; go mod verify6.19s.
- PASS all12 contracts/openapi/validate_*.py validators and strict static fixtures;
  actual PostResponse/PageResponse/CommentsResponse via validate_feed.py0.60s.
- PASS acknowledged isolated migration24→25 test11.02s: unused Down/Up/idempotent
  upgrade, retained refusal, append-only edit/audit and trigger-only counter grants,
  protected non-package-safe moderation capabilities with no preset grants.
- PASS TestIntegrationFeed -race325.14s: four synthetic accounts/installations/
  sessions, two pools<=4 connections each, no Redis; approved private PNG processing,
  two feed images/one Messenger image, purpose/ownership separation, Unicode/emoji,
  concurrent reaction/comment operations and retries/counters, reply depth/deletion,
  source privacy/reposting/follow precedence, all feed modes/keysets, hides/reports,
  minimal inbox payloads/generic fake FCM, actual API/image proxy, account restriction,
  block changes including sharer access revocation, current replay and protected
  audited moderation without private-reader bypass.
- PASS separate read-only financial/recovery audit4.65s: exact fixture cleanup,
  no retained Feed/media/notification rows or manifests, monetary gate still false.
- PASS gofmt, git diff --check, non-disclosing comparison against ignored local
  secret values/private-key/AWS patterns: no matches; .env ignored/untracked,
  staging empty, HEAD77b4457 unchanged, existing migrations1–24 byte-unchanged.

Original14 financial table fingerprints unchanged in the Feed run and separate audit:
44f0b6e3a9b65a7926a72856a109a7b5415c4817a2a6a1d4947f41b47b547fb8.
The audit compares the same run's pre-fixture receipt, streams bounded<=10000 rows/
table and performs SELECTs only; it does not reset data or mask another test failure.

Isolated commands, through python3 tests/tools/run_isolated_db.py with exact TLS
biho_live_test app/migrator role acknowledgement:
- go test -tags=integration ./internal/platform/postgres -run
  '^TestIntegrationFeedSchema$' -count=1 -v
- go test -race -tags=integration ./tests/integration -run
  '^TestIntegrationFeed$' -count=1 -timeout=20m -v
- go test -tags=integration ./tests/integration -run
  '^TestIntegrationFeedFinancialAudit$' -count=1 -v
Temporary Python validation environment uses repository-pinned tools from OpenAPI
README; no project/runtime dependencies changed. Logs/results are under /private/tmp.

UNRESOLVED: development Feed test297.26s reached core/privacy/API fixtures then
SERVICE_UNAVAILABLE; no availability investigation. Final Feed run PASS does not
resolve historical403/503, WSS/Delivery availability or Call Pricing PG failures.
Those suites were not rerun. Prior monetary-disabled status/results remain intact.

NOT TESTED: real storage/CDN/cache revocation/FCM/device acceptance, Android/iOS UI,
production throughput/p95/p99/RSS/load, exhaustive GC fault injection and independent
review. Controlled object/push adapters and separate pools establish scoped backend
behavior only; no real-provider, production-performance or release approval claimed.
Already-authorized delivered bytes cannot be retracted. Retained edit/tombstone erasure
and full moderation/report operations require later review; no hidden content reader.
