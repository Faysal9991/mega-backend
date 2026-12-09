# Rocket/celebration verification —2026-12-08

Scope ENG-003/004/005, ADR0029, migration27, existing Delivery/Access/Live/Media/Wallet
boundary. No new financial writer/policy, deployment, UI or infrastructure. Review pending.

Preflight PASS: main45517e4 had only69 Events source/contract/generated/docs changes plus
a local Go worker executable. Preserved executable outside repository; scoped diff,
format/actual-secret/old-migration/sqlc checks passed. Local-only Events checkpoint
0444008 on checkpoint/events-acceptance-pending-20261208 explicitly labels acceptance
pending. New Rocket work is separate and uncommitted on feature/rocket-celebrations-
20261208. No push/deploy; main/origin-main unchanged. Events acceptance stays BLOCKED.

Development: focused validation/media/provider/Access/API checks; isolated migration27
unused rollback/upgrade/protected capabilities/immutable versions PASS8.87s. Existing
pinned cached sqlc1.31.1 used directly, avoiding historical Go proxy metadata DNS failure.
Final single cycle (GOMAXPROCS=2, GOFLAGS=-p=2):

| Check | Outcome |
|---|---|
| go build ./... | PASS9.50s |
| go test -count=1 ./... | PASS31.69s |
| go test -race -count=1 ./... | PASS70.76s |
| go vet ./...; tagged integration vet | PASS2.84s/2.26s |
| Pinned cached sqlc1.31.1 diff; go mod verify | PASS; no new dependency |
| All14 OpenAPI validators | PASS, including strict effect/media/actor/payment negatives |
| Isolated TestIntegrationRocketSchema | PASS7.42s:26→27 unused rollback/upgrade, immutable versions/default-deny capabilities/monetary gate |
| Isolated TestIntegrationRocket under -race | UNRESOLVED93.45s: SERVICE_UNAVAILABLE at wrong-format rejection; remaining lifecycle/delivery scenarios did not execute |
| Actual configured Preview DTO | PASS against effects.openapi.json |
| TestIntegrationRocketFinancialAudit | PASS4.28s: exact fixture cleanup, no financial record change |
| Formatting/diff/actual-secret/head/index/old migrations | PASS; .env ignored/untracked, no matching secrets, HEAD0444008, index empty, migrations1–26 unchanged |

PNG/GIF/limited SVGA approval, explicit default-deny configuration and same-key
configuration replay were reached before PostgreSQL failure. The remaining disabled/
expired/member/lock/ban/session/concurrent-trigger/ordered-delivery/replay/invalid-gift/
event-link fixtures are implemented but NOT VERIFIED by the final database run. No
hidden retry or availability investigation. Full Rocket PostgreSQL acceptance is
BLOCKED; no release/readiness claim. Effects/Media/SDK boundary unit tests passed.

A focused follow-up added bounded expiry of stale gift-effect intents even when the
provider is disabled, using the existing minute maintenance. Affected Delivery/API
tests and regenerated sqlc diff passed; no unrelated suite repeated. No wallet code
changed except generated model declarations. Original14-table financial SHA256:
`44f0b6e3a9b65a7926a72856a109a7b5415c4817a2a6a1d4947f41b47b547fb8`.
Monetary billing remains DISABLED. Synthetic object/provider fixtures are not actual
LiveKit/Garage/device acceptance. New Rocket changes remain uncommitted/undeployed.

UNRESOLVED: Events full PostgreSQL SERVICE_UNAVAILABLE acceptance and historical403/503,
WSS1013/Delivery/CallPricing availability retained, no investigation or unrelated reruns.
NOT TESTED: real LiveKit/Garage/FCM/mobile/rendering/load, positive fresh settled-gift
financial/provider E2E; no claims from synthetic SDK/provider tests. Review pending.

Publication update2026-12-08: owner subsequently authorized commit/push of the current
feature branch, including its Events checkpoint ancestor. Earlier local-only/uncommitted
notes describe implementation-time status. This is source publication only: Rocket and
Events PostgreSQL acceptance remain BLOCKED, historical failures UNRESOLVED, independent
review pending, monetary billing DISABLED. No main merge, deployment or release approval.

Follow-up2026-12-09 (owner master plan Phase1): original results above are preserved.
See ACCEPTANCE_PHASE1_VERIFICATION.md. Confirmed AuthorizedRead panic fixed without
changing permissions/locks/deadlines; focused read regression passed. Rocket core
PostgreSQL acceptance passed228.81s after separating fresh-session replay from earlier
30s-TTL retries. Financial fingerprints/exact cleanup passed. Events HTTP/BookingOwner
deadline gate remains BLOCKED; historical availability, real integrations and independent
review remain unresolved/pending. No current-task commit/push/deployment.
