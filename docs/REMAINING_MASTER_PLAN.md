# Remaining development — resumable execution checklist

Authority: owner master execution request2026-12-09; AGENTS.md/CLAUDE.md apply.
One phase at a time, one final verification cycle per completed phase. No concurrent
DB-mutating tests, production access, unapproved commits/push/deploy/infrastructure.
Do not rebuild completed modules or erase earlier failures. Current financial baseline:
14 tables SHA25644f0b6e3a9b65a7926a72856a109a7b5415c4817a2a6a1d4947f41b47b547fb8.

- [x] Phase0 preserve: clean feature/rocket-celebrations-20261208 at f0e5c20;
  Events0444008 and Rocketf0e5c20 already committed/pushed by subsequent explicit
  owner authorization. Original implementation-time uncommitted notes are historical.
  No new checkpoint needed; no source changes lost; migrations1–27 retained.
- [ ] Phase1 ACCEPTANCE OPEN: bounded Events/Rocket diagnosis completed; confirmed
  AuthorizedRead panic fixed and regression passed. Rocket core acceptance PASS228.81s; full Events acceptance remains
  BLOCKED by observed request/DB deadlines; no security/deadline relaxation. Current
  evidence: architecture/ACCEPTANCE_PHASE1_VERIFICATION.md. Remaining acceptance:
  Verify exact isolated DB/roles/TLS/migrations/fixtures; retain original reports;
  inspect only safe SQLSTATE/query labels/durations, never SQL args/credentials.
  Fix confirmed defects only, preserve deadlines/security, compare financial hashes,
  verify exact cleanup, then final build/unit/race/vet/sqlc/OpenAPI/affected PG cycle.
  Infrastructure barriers stay BLOCKED; independently safe next work may proceed.
- [ ] Phase2 Treasure Bags: dynamic catalog, room/session lifecycle, eligibility,
  limited idempotent concurrent claims/history, expiry/recovery, audit/realtime.
  NONMONETARY ONLY until owner approves funder, allocation, refunds, fees/rounding.
- [ ] Phase3 Games: server-authoritative Ludo/secure dice/turns/reconnect/history,
  quiz/party foundations, admin policy, room/privacy/moderation, bounded durable state.
  No gambling/wagers/rewards/Diamond deduction or speculative financial policy.
- [ ] Phase4 Safety/media: extend existing call reports/restrictions/termination,
  participant-disclosed audited safety/evidence, validated voice attachments and
  missing moderation/history/privacy/abuse APIs. No covert listening/interception.
- [ ] Phase5 Admin MVP: only in an existing explicitly authorized frontend workspace;
  existing dynamic APIs/auth/capabilities/pagination/audit. Missing source=BLOCKED.
- [ ] Phase6 Real integrations: available Garage/LiveKit/FCM/device/RTC/SVGA/WSS,
  Agency media continuity, backup/restore/service recovery. No fabricated E2E or
  production/infrastructure mutation; missing access=BLOCKED/NOT TESTED.
- [ ] Phase7 Reliability/release: bounded100/300/1000 user load tests, API/SQL/pool/
  locks/CPU/RAM/WSS/RTC/network/reconciliation/outbox metrics. Investigate historical
  availability before release; independent security/financial and real acceptance.

Persistent gates: paid calling DISABLED pending payer/currency/rounding/revenue/
settlement/refund approval; withdrawal fee charging DISABLED pending policy;
Treasure Bag money DISABLED; no second Wallet writer or fabricated ledger/revenue.
No production readiness based on unit tests. Each handoff records phase, evidence,
unresolved/blocked/not-tested, Git status and next phase; never skip failed acceptance.

Resume boundary: preserve the confirmed read fix and original failed runs. Do not
repeat the completed preflight or broad historical suites. Finish only outstanding
Phase1 acceptance that can be safely verified; if the deadline/transport barrier is
unchanged, keep it BLOCKED and proceed to approved independently safe Phase2
nonmonetary Treasure Bag scope. Phases2–7 have no implementation edits in this batch.

Latest checkpoint of execution (uncommitted,2026-12-09): Phase0 preservation complete;
Phase1 bounded diagnosis/fix cycle complete with Rocket core PASS, focused shared-read
regression PASS, all non-PG final checks PASS and financial audits unchanged. Phase1
full acceptance remains OPEN/BLOCKED for Events deadline-sensitive scenarios. Resume
independently safe implementation at Phase2; do not repeat already completed Rocket
acceptance without a relevant change or retry historical availability indiscriminately.
