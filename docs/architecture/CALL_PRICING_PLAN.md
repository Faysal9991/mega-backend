# Private call pricing/billing foundation plan

Baseline139a8c6 is the owner-authorized local Calling-only checkpoint after exclusive
scope/diff/secret checks. New batch remains uncommitted; no push/deployment/review.

1. Migration24/sqlc: immutable separate audio/video rate versions (unassigned units),
CAS heads, audited protected read/write capabilities, bounded admin history, expiring
actor/session/conversation quotes and immutable per-call snapshots.
2. Reuse Calling/Social current authorization and pair transactions. Optional quote
binding at start; stale/expired/foreign quotes reject. Snapshot creation, call state,
receipt/event references and notification inbox writes commit together. Old calls
remain explicitly without pricing snapshots; no retroactive invented pricing.
3. Closed billing metadata state machine and durable idempotent nonmonetary intents.
Wallet owns the payment interface and hard denial. No approval input/toggle can enable
debit, reservation, settlement or refund. Amount/payer/billable duration remain null;
no ledger or synthetic revenue writes. Insufficient-funds calculation is blocked until
payer/unit/rules exist; never misreport a configuration failure as insufficient funds.
4. Existing call connection evidence is not continuous billable media proof. Receipt
tracks unproven/discontinuous evidence and terminal no-charge disposition, never derives
billable time from acceptance, ringing, client clock or provider samples. Reuse private
inbox/WSS reference signals; suppress billing offline push and enforce replay privacy.
5. Focused state/API/isolated two-instance PostgreSQL tests and financial fingerprints,
then one final build/unit/race/vet/sqlc/OpenAPI/affected PG/format/diff/secret cycle.
Historical403/503/WSS1013/Delivery availability remain UNRESOLVED, no investigation or
long unrelated suites. Independent review/production paid calling remain blocked/pending.

Implementation complete with financial acceptance gate intact. Verification evidence:
CALL_PRICING_VERIFICATION.md. Unit/schema/contracts and financial read audit PASS;
final affected PG run SERVICE_UNAVAILABLE/remaining capture UNRESOLVED/NOT TESTED.
No availability investigation, monetary approval, independent review or new commit.
