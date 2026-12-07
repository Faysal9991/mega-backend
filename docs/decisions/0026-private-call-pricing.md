# ADR0026 — Private call pricing and disabled Wallet billing

2026-12-07; owner-authorized. Calling-only checkpoint139a8c6 is local; this batch is
uncommitted, no push/deployment. Independent review pending. No historical behavior
or financial rules are inferred. Production calling remains disabled under ADR0025.

Admin may configure separate audio/video whole int64 rate metadata per minute and
request charges on/off. Unit is deliberately unassigned: this is neither Coin nor
Diamond pricing and supplies no conversion, payer, rounding, revenue split or total.
Initial immutable versions have null rate and no actor (unconfigured), requested=false;
every configured version has current actor, previous version, reason and atomic audit.
Protected calls.pricing.read/write are non-package-safe and absent from role presets.
Reads are audited; existing Access transaction/gate owns current authorization. CAS
heads and actor/key fingerprints prevent lost updates/duplicate versions across nodes.
Per-kind revision keysets<=50 use the unique index; no COUNT or additional pool/client.

charges_requested is intent metadata; charges_enabled is ALWAYS false. No API/env/
permission/approval boolean can bypass financial acceptance. Owner must separately
approve payer identity, unit/equivalence, partial-minute rounding and host/platform
allocation. Real billable media evidence, financial tests and RTC acceptance are also
required before implementing monetary operations or production paid admission.

Quotes require current Calling/Social/Identity friendship/block/session authorization,
are server generated, actor/session/conversation/type bound, expire within60s and never
refresh on retry. Rate versions are immutable. Stale/expired/foreign/used quotes reject
at start; price head SHARE lock serializes snapshots against Admin changes. Idempotent
start replay preserves its original operation even if its quote has since expired.
Optional quote_id preserves existing disabled-billing isolated test starts; absence
snapshots current metadata, never consents to paid charges. A future paid batch must
explicitly design mandatory quote consent and mid-call charge-disable semantics.

Calling owns quote/snapshot/receipt/event/nonmonetary-intent writes (migration24).
Snapshots reference immutable versions; later Admin changes never reprice an existing
call. Existing pricing_policy_ref remains reserved/null, operational billing_state
stays disabled; /calls/{id}/billing exposes the separate metadata workflow. Legacy
calls have explicit legacy_no_snapshot disposition, no backfill/invented rate.

State: requested=false→disabled, requested=true→blocked_policy; any call termination
→closed_no_charge. No reserved/charged/settled/refunded success state exists. Payer,
amounts, Wallet operation and billable duration remain null, financial_effect=none.
Current receipt is monotonic and terminal-immutable; append-only receipt events and
actor/key intent receipts support safe retries. Intent keys bind call/action/snapshot;
current authorization is rechecked on retries and before/after the Wallet boundary.

Wallet owns PrivateCallPayments, the sole future reserve/charge/settle/refund boundary.
The production adapter authorizes current participants and hard-denies every operation
with FINANCIAL_CONFIGURATION_REQUIRED before any balance lookup/account initialization/
ledger writer. The default adapter also denies. DB call_money_enabled() is immutable
false; pricing permissions cannot change it. Calling calls this boundary outside its
transactions and records only disabled/blocked intentions. It has no ledger SQL, money
amount inputs or financial writer. Repeated Wallet denials are side-effect-free;
durable intent fingerprint conflicts are Calling-owned. A future approved Wallet
implementation must define actual operation IDs, canonical fingerprints, reservations,
balanced settlement/refunds and failure reconciliation before enabling anything.

Insufficient funds cannot be evaluated without an approved payer/unit; no available
balance, affordability, zero-price settlement or invented INSUFFICIENT_DIAMONDS result
is returned. Provider failure likewise never causes a debit or synthetic refund.
Original Wallet/economy/withdrawal/package financial records remain untouched.

Accept/ring/client timer/provider samples are never billable proof. Existing verified
connection observations remain unproven; missing observations are not_available;
reconnection/gap/epoch evidence is discontinuous. Observed connection milliseconds are
informational only, distinct from null billable duration. No continuous trusted media
collector, hidden monitoring, recording or E2EE claim is introduced. Late events,
provider failures and terminal/reconnect transitions reuse the existing call authority
and revision fences; receipt updates share the same pair transaction.

Existing durable inbox/outbox/WSS carries call_billing hints with only call_id,
receipt_revision,state and server event ID. Current call visibility filters list,
cursor/ACK/unread/replay. Billing pushes are suppressed at enqueue and resolution;
no Admin reason, staff identity, credentials or monetary contents in user hints.
Public quotes/receipts exclude private Admin actor/reason. Already-delivered bytes
cannot be retracted. This is at-least-once reference signaling, not settlement proof.

Down24 refuses retained versions/quotes/snapshots/commands/notifications/capabilities/
audits; unused down/up is supported. Existing migrations1–23 and financial rules are
unchanged. Historical403/503/WSS1013/Delivery availability remain UNRESOLVED without
investigation; real provider/mobile/load/independent acceptance remain separate gates.
