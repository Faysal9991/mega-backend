# Dynamic withdrawal methods — focused verification

2026-12-03; baseline/HEAD d9b409c. WDR-002 implemented; independent review deferred/
pending, not production approval. No commit/push/deploy/infrastructure changes.

PASS — Wallet-owned custom method create/CAS update/activate/disable/list, explicit
default-deny/non-package-safe management, immutable configurations and READY Media
logo references; existing PNG/GIF/strict SVGA validation and GC retention reused.
New requests require method/version and validated structured receiver. Receiver is
AES-GCM encrypted, retry fingerprint keyed, ordinary/retry/list/mutation views
masked; specific full review uses existing permission with durable read audit.
Legacy canonical byte shape/prior retries preserved. Fees metadata_only: existing
Wallet policy is the sole charged fee. No new writer, conversion or paid state.

PASS — build;32 other packages passed the full unit invocation, Access catalog
migration manifest test extended to20 and its focused rerun passed. Full race/vet,
integration-tag vet, sqlc consistency, module verification, seven OpenAPI validators
and actual shared method response fixture PASS. Added canonical-compatibility/key
privacy regressions passed with race. Corrected contract-only strict integer/end
assertions verified in the affected wallet validator; no unrelated long reruns.

PASS — acknowledged isolated biho_live_test only: schema19→20, unused down/up,
retained-data refusal and narrow privileges; cross-admin method edits retaining
approved logos; selected FinancialEngine initialization, dynamic-method and existing
withdrawal review/release subtests. Final selected run403.83s; dynamic183.99s,
existing withdrawal137.06s. Covers capability revocation/retry, invalid logos/fields,
limits/CAS/snapshots/disabled pending requests, encryption/masking/audited reviewer,
legacy/current retry, two-instance duplicate/overspend, existing status notification
replay without receiver data, rejection/cancellation and zero reconciliation.
The existing engine's broad success log does not mean skipped subtests ran.

Focused failures: new JSON []byte binding under existing pgx Exec mode produced
reproducible22P02; switched new JSON parameters to established text→jsonb pattern,
without changing pool/infrastructure. Manual admin fixture required Google linkage;
fixture corrected without weakening bootstrap. Overspend assertion expected only
INSUFFICIENT_DIAMONDS although existing eligibility legitimately returns
WITHDRAWAL_NOT_ELIGIBLE; both valid denials accepted while enforcing one reservation,
release/conservation. Failed fixtures cleaned; only affected checks/setup rerun.
These findings do not diagnose historical intermittent403/503 or fixture timeouts.

PASS — final read-only audit:28 pre-existing full-row receipts unchanged,11 financial
tables identical; aggregate SHA256
`3e98030dce9ed48403cc3455384e8bf6e2bd32adf382d24a89bca9df662f7756`.
Method/version/receiver tables empty; all18 fixture aggregates zero, outbox/personal
notification/push/socket tables empty, reconciliation0, other transactions0.
Migrations1–19 unchanged, including13 lock columns4 and14 enabled evidence triggers6.
Final format/diff/credential checks passed; .env ignored/untracked, staging empty.

UNRESOLVED — historical403/503/fixture timeout preserved; method fee charging/
precedence awaits owner policy. BLOCKED — no implementation blocker; runtime
method-bound creation/decryption needs the dedicated stable receiver key injected.
NOT TESTED — real payouts (excluded), real Garage/FCM/device/provider/fleet/load/
production acceptance and unrelated long PostgreSQL suites. No performance or
production-readiness claim; independent review explicitly not performed.
