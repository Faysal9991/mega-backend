# ADR0022 — Dynamic withdrawal methods and private receiver snapshots

2026-12-03; owner-approved focused batch at d9b409c. Independent review deferred,
not production approval. Continue existing Wallet/Access/Media/Delivery/WS owners;
no new financial engine, provider transfer, infrastructure or deployment.

Every new withdrawal requires method_id, method_version_id and receiver_details.
The owner expressly chose mandatory methods. The current enabled immutable version
must match; both method and existing policy diamond limits apply. No automatic
fallback to amount-only requests. Historical records stay readable; a recorded
canonical amount-only request/key can still replay after current authentication,
without reserving again. New method/version/receiver fields are omitted from the
old canonical shape when absent. Existing eligibility/verified activity, accounting,
period limits, rounding, commissions, exchange and VAT rules remain unchanged.

withdrawals.methods.manage is explicit, default-deny for all staff presets and
non-package-safe. Protected App Owner authority is preserved. Authorized staff
can create/list/update methods through Wallet; updates append immutable versions
with current-version CAS, administrator, reason and UTC timestamp. Stable ID/slug;
name/description/logo/limits/fields/order/enabled/fee metadata can change. Mutation
and idempotent replay reauthorize through the existing financial guard/audit system.
No presets or unrelated powers change. Current public list excludes disabled
methods/admin audit metadata; admin list includes them. Order/ID cursor follows
current ordering; edits between pages may change pagination positions.

Provider names are data, not financial branches. Eight fields maximum, unique
ASCII identifiers; text/digits/phone only, explicit required flags and inclusive
Unicode-rune lengths1–128 (digits<=64, phone<=16). Phone permits one leading+ and
ASCII digits. No executable scripts, supplied regex, markup or control/format
characters. Receiver JSON is bounded to4096 bytes; unknown keys fail validation.

A dedicated WALLET_RECEIVER_ENCRYPTION_KEY injects32 decoded bytes. Reuse existing
AES-GCM sealing with per-withdrawal domain-separated AAD and random nonce. New
method-bound canonical retry fingerprints use domain-separated HMAC-SHA256 to
avoid an unkeyed phone/account dictionary hash. Snapshot row is insert-only for
runtime: immutable method JSON/version FK, encrypted receiver and masked values.
No plaintext fallback when key is absent; retain/back up the stable key. Rotation/
re-encryption is a separate operational task, not silently performed here.

Ordinary own history, command outcomes/retry, administrative lists and review
mutations contain masks only (last two characters after four stars; short values
fully masked). The existing withdrawals.review capability can read full configured
receiver fields only through specific GET /admin/withdrawals/{id}, with durable
read audit before response. No receiver values enter audit fields, logs, Wallet
operation policy snapshots, notifications, outbox or FCM payloads. No new reviewer
permission or payout power. Approval remains approved/not_configured; reject/cancel
reuse once-only existing reservation release. Disable affects new requests only.

Method fee settings are metadata_only. Existing approved Wallet policy remains the
sole charged fee. Method fee precedence/additional charging is pending owner policy;
no invented deductions. Actual review events reuse migration19's existing personal
notification producer/outbox/replay/FCM integration; no duplicate event infrastructure.

withdrawal_method_logo extends the existing private Media upload purpose and
PNG/GIF/strict SVGA validators. Upload requires media.manage plus method management;
target is the uploading admin. Assign only READY exact-purpose approved metadata
owned by assigning admin. A later authorized editor can retain that method's already
approved logo; new assignments still require ownership. Immutable versions retain
asset FKs/GC references. Public DTO contains approved asset ID/URL/format/render
metadata only. No binary, Garage provisioning or alternate upload stack.

Migration20 adds method/version/snapshot tables and narrow grants, extends purpose
constraints and adds no financial writer/function changes. Prior withdrawals need
no backfill. Transactional DDL/FKs need normal locking/volume review before future
production application. Down20 refuses retained methods/snapshots/assets/commands/
capability assignments. No force downgrade or destructive production operation.
Historical403/503 and fixture timeouts remain UNRESOLVED without investigation.
