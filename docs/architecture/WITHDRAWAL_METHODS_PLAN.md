# Dynamic withdrawal methods — focused plan

2026-12-03; clean committed/pushed baseline d9b409c. Owner requires method_id for
all new withdrawals; historical records and canonical prior-request retries remain.
Independent review deferred/pending; no commit/push/deployment/infrastructure.

1. Extend Wallet with immutable method versions, CAS admin updates, bounded lists,
   explicit default-deny/non-package-safe withdrawals.methods.manage capability.
2. Reuse Media uploads/PNG-GIF-SVGA validators for withdrawal_method_logo purpose,
   READY uploader-owned references and immutable-version GC retention.
3. Strict bounded receiver schemas (text/digits/phone, no scripts/regex), encrypted
   immutable receiver snapshot, masked ordinary reads, audited specific reviewer
   detail using existing withdrawals.review. Dedicated injected encryption key.
4. Validate current method/version/limits before Wallet reservation; canonical
   idempotency and current auth first, existing eligibility/fee/ledger unchanged.
   Method fee metadata only: precedence/extra charging is pending owner policy.
5. Reuse existing withdrawal transitions/notification triggers; approved never paid.
6. Focused policy/API/isolated two-instance PostgreSQL checks and before/after
   receipts; one final local/affected-PG verification, contracts/coverage and report.
   Historical403/503/fixture timeouts remain UNRESOLVED without investigation.
