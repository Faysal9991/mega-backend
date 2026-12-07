# Call pricing foundation verification — 2026-12-07

PASS implementation: CAL-002 metadata/quotes/disabled billing foundation per ADR0026;
CAL-003 monetary calling BLOCKED. Calling-only checkpoint139a8c6 contains exclusively
that preceding batch after scoped diff/secret checks. New work is uncommitted; no
push/deployment/infrastructure/Admin UI/dependency changes. Independent review pending.

Changes: migration24/sqlc; protected audited pricing read/write; separate audio/video
immutable versions/CAS heads and indexed history; session-bound expiring quotes;
immutable per-call snapshots; monotonic no-charge receipts/events; idempotent blocked
intents; existing private inbox/WSS references; Wallet-owned hard-denial interface.
Public projections exclude private Admin actor/reason; billing offline push suppressed.
No payer, unit equivalence, rounding, revenue, balance or billable-duration rule invented.
charges_enabled=false, unit=unassigned, monetary fields/payer/operation/billable time
null, financial_effect=none. No debit/reserve/settle/refund or synthetic revenue.

One final cycle, GOFLAGS=-p=2 / GOMAXPROCS=2:
- PASS go build ./...8.81s; go test -count=1 ./...29.80s;
  go test -race -count=1 ./...66.38s.
- PASS go vet ./...2.86s; go vet -tags=integration ./...2.19s;
  make check-generated2.41s; go mod verify6.19s.
- PASS all11 contracts/openapi/validate_*.py validators and strict static fixtures.
- PASS isolated TestIntegrationCallPricingSchema13.60s:23→24, unused Down/Up,
  idempotent Up, retained Down refusal, hard money gate and immutable/default-deny grants.
- UNRESOLVED TestIntegrationCallPricing -race207.37s: permissions/CAS/type isolation,
  stale/expired/foreign quotes, concurrent calls/intents, idempotency and Wallet gate
  assertions PASS; following policy update returned SERVICE_UNAVAILABLE. No availability
  investigation or long-suite retry. Overall affected PG command exits1.
- NOT TESTED final real-response contract capture: PG stopped before fixture output;
  the optional capture validator exits1 for its absent file. Static contracts PASS;
  do not infer complete PostgreSQL/API/provider/replay acceptance.
- PASS final gofmt, git diff --check and non-disclosing local-secret/private-key/AWS
  pattern checks; no matches, .env ignored/untracked, index empty, HEAD139a8c6 unchanged,
  existing migrations1–23 byte-unchanged.

Focused development327.57s exercised pricing/Wallet/snapshot/provider/disabled-policy/
connection-gap logic, then rejected its inbox limit100 against existing max50. Corrected
fixture to50; exact cleanup completed. This new fixture correction is separate from
historical availability issues. Final test also checks a real provider-create retry
before financial intent denial; no financial operation can succeed.

After the incomplete final run, a guarded read-only isolated audit PASS4.82s confirms
hard money gate false, no retained call/configured-price/billing-notification fixture
rows, restored unconfigured heads and exact recovery. Original14 financial table hash
matches the recorded pre-batch Calling/Social fingerprint:
44f0b6e3a9b65a7926a72856a109a7b5415c4817a2a6a1d4947f41b47b547fb8.
No financial records were changed while billing was disabled.

PG commands use python3 tests/tools/run_isolated_db.py and exact acknowledged TLS
biho_live_test roles: go test -tags=integration ./internal/platform/postgres -run
'^TestIntegrationCallPricingSchema$' -count=1 -v; go test -race -tags=integration
./tests/integration -run '^TestIntegrationCallPricing$' -count=1 -timeout=20m -v.
A temporary read-only audit test reused the bounded14-table receipt helper, verified
actual database/role, performed SELECTs only and removed its temporary source.

BLOCKED: owner approval of payer, Coin/Diamond equivalence, partial-minute rounding,
revenue distribution, trustworthy billable media evidence and financial/RTC acceptance.
Provider connection samples remain unproven, gaps discontinuous, never billable proof.
NOT TESTED: actual monetary affordability/insufficient-funds/debits/settlement/refunds,
real SFU/mobile/FCM/production load or independent review. Historical403/503, WSS1013
and Delivery availability remain UNRESOLVED, uninvestigated and not rerun in this batch.
