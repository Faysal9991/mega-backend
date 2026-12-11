# Remaining master plan — Phase1 acceptance,2026-12-09

Baseline f0e5c20, clean feature/rocket-celebrations-20261208. Events0444008 and Rocket
f0e5c20 were already published with owner approval; no checkpoint/commit/push needed.
Current task changes remain uncommitted. docs/REMAINING_MASTER_PLAN.md tracks phases0–7.

Original Events/Rocket reports and SERVICE_UNAVAILABLE observations remain intact.
Expired /private/tmp logs from prior sessions were unavailable; repository reports
are the preserved original evidence, not reconstructed raw error logs.

Bounded first Rocket diagnostic (same deadlines/SQL/auth, test-only safe query tracer):
failed175.83s with confirmed panic at ActiveEffects replay. AuthorizedRead asserted
access.ReadUnit to *unit, but WithinRead intentionally supplies readView. No failed
SQLSTATE was captured in this run; earlier SERVICE_UNAVAILABLE causes remain unknown.
Fixed only the bridge to use existing private r.read and pass opaque readView plus
its transaction, preserving shared security/account locks and capability checks.
Nil callback now fails closed. No API, migration or financial policy change.

A focused isolated read regression verifies actual biho_live_test/migrator and
schema27, authorized replay/no panic, stale room session and global-ban denial,
exact scoped cleanup and14-table original financial fingerprint: PASS31.56s, final
cycle repeat PASS30.38s. Missing Events/Rocket acceptance outcomes follow below.
No overlap of database-mutating tests, production access or deadline/security relaxation.

Paid calling/withdrawal fees remain disabled; no Treasure Bag money rules approved.
Historical403/503, WSS/Delivery/CallPricing availability remain UNRESOLVED. No independent
security/financial review or real provider/mobile/load/release acceptance is claimed.

Additional evidence (original reports untouched): new read regression initially lacked
an Identity-required profile and correctly failed UNAUTHENTICATED; added the required
fixture, not an auth exception. Corrected regression PASS31.56s. Five read-only isolated
probes: mean roundtrip235.00ms, mean trivial server statement0.010ms; no load/capacity
claim and no proof every application query has that server duration.
Events diagnostic172.43s: CapabilityPackages canceled near the10s private-poster HTTP
deadline. Final affected Events317.10s: same HTTP deadline and BookingOwner deadline
29.214s on cross-event approval. No SQLSTATE cause captured; no deadline/lock/security
relaxation. HTTP assertion remains a failing named subtest, allowing later core cases
without silently turning overall acceptance into PASS. Events financial audit PASS5.47s.
Rocket final164.68s got past ordered retry but expected2 replay entries after retries;
one30s effect had validly expired. Corrected fixture uses a fresh separate room/session
and exact event-ID equality for replay; original ordering/two-instance assertions and
production expiry are unchanged. Rocket financial audit PASS5.80s. Focused replay rerun
and final cycle summary pending. No broad historical suite or production changes.

Final single cycle: build8.89s, unit31.02s, race64.67s, vet2.31s, tagged vet1.56s,
pinned sqlc diff0.34s and all14 OpenAPI validators PASS. No schema/Wallet edits.
Events overall FAIL317.10s (HTTP10s deadline plus BookingOwner29.214s deadline),
financial cleanup/audit PASS5.47s. Rocket overall FAIL164.68s at the timing-dependent
replay count, cleanup/audit PASS5.80s. Corrected fresh-session replay affected rerun
PASS228.81s; subsequent exact cleanup/financial audit PASS5.00s. Formatting, actual-secret scan, unchanged migrations/Wallet, HEADf0e5c20
and empty index PASS. Original failures remain recorded; this cycle is not all PASS.

Phase1 handoff: confirmed AuthorizedRead panic fixed; Rocket core PostgreSQL acceptance
now PASS with current membership/ban/lock/session, immutable configuration, concurrency,
provider retry/order, fresh-session replay, invalid-gift isolation and explicit event
reference scenarios. This does not establish positive settled-gift financial/provider
E2E or real RTC/rendering acceptance. Original Rocket failures remain historical evidence.
Events full acceptance remains BLOCKED by observed HTTP/DB deadline failures; their
transport/lock/server cause is not proven by the idle read probe. No unsafe infra fix,
extra deadline, removed privacy check or broad rewrite was attempted. Remaining Events
reminder/category/terminal maintenance cases after cross-event approval did not execute.

All before/after financial comparisons and exact cleanup audits PASS at original SHA256
44f0b6e3a9b65a7926a72856a109a7b5415c4817a2a6a1d4947f41b47b547fb8. Paid calling
stays disabled and withdrawal fees metadata-only. No code/schema/records in Wallet changed.
No commit/push/deploy. Next independently safe approved phase: nonmonetary Treasure Bag
foundation (Phase2), preserving this open Events/release gate; no Phase2 implementation
is mixed into the current acceptance fix. Real integrations/load/review remain later gates.

Publication update2026-12-09: owner subsequently authorized committing/pushing this
scoped Phase1 fix/tests/plan on the current feature branch. Prior uncommitted/no-push
statements describe implementation-time status. Publication does not resolve Events
acceptance, historical availability, financial-policy or independent-review gates.
No main merge, deployment or production release is included.
