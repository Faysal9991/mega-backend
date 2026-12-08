# Fresh Database Design

Status: Business schema remains a design/ownership proposal. Authorized Step 6 implements only app schema, private Goose migration history and the generated connection-identity/schema-access query; no business tables or indexes. See POSTGRESQL_FOUNDATION.md and ADR 0006.

Start with an isolated empty PostgreSQL database and deterministic synthetic fixtures. Do not copy or alter Django tables. PostgreSQL is durable authority; Redis holds only explicitly temporary/cache state. Choose identifiers, physical schemas, currencies/units, range limits and retention after reviewing requirements and access patterns.

## Constraints and ownership

- Each module owns its tables and writes. Use normalized relationships, explicit foreign keys and deliberate deletion policies; avoid cascading removal of financial/audit history.
- Distinguish absent values from zero/empty values. Represent instants with timezone-aware PostgreSQL timestamps and expose UTC RFC3339. Define precision and expiry boundary semantics per contract.
- Represent whole diamonds as checked signed 64-bit integers with appropriate range constraints. Fractional amounts/rates require a chosen exact representation and explicit units. No floating-point money.
- Ledger entries are append-only with balanced transactions and explicit issuance, burn and platform accounts. A row CHECK cannot enforce balance across rows: review transaction-finalization validation, privileges and reconciliation together. Do not claim cross-row accounting safety from row constraints alone.
- Balance projection and ledger writes commit together under deterministic locks. Use uniqueness for actor/operation/idempotency scope and durable external references. Bind idempotency to a canonical request fingerprint. Hold/release/capture state transitions must preserve available-funds invariants.
- Persist configuration/rate/commission snapshots needed to explain historical settlement. Preserve lifetime counters separately from spendable balance. No runtime business rules are inferred from legacy names.
- Durable operation, outbox and job/consumer references must support safe retries, conflict detection and recovery. Define retention before pruning idempotency records; deletion must not re-enable duplicate settlement.

## Query and index design process

For each use case record projection, filter/join predicates, authorization scope, stable ordering, page bounds, expected selectivity and transaction/lock needs. Then choose indexes and query shape. Keyset pagination requires a deterministic tie-breaker and documented behavior under concurrent changes. Avoid unbounded COUNT and SELECT *.

Use explicit parameterized sqlc queries. Put generated bindings inside module infrastructure with one owner and documented generation commands when sqlc is introduced. Review generated transaction handling and errors. Do not generate SQL until the schema and relevant use case are authorized.

Use EXPLAIN (ANALYZE, BUFFERS) only in safe staging/synthetic workloads, account for write amplification, inspect pg_stat_statements and lock waits, and measure N+1/round-trip behavior. Never execute production mutation analysis.

## Schema lifecycle and operations

Goose owns versioned schema changes. Review lock duration, backward compatibility, backup/restore and rollback. After deployment use expand/backfill/validate/contract where appropriate; rollback cannot erase settled financial history. Test upgrades from supported schema versions and clean setup on isolated databases.

Bound pgx pools across all processes/replicas and reserve capacity for migrations and recovery. Runtime credentials get least privilege; migration credentials are separate. Transaction code must propagate cancellation and never hold locks across external HTTP calls.

Historical imports, old identifiers/hashes, existing-client compatibility and production cutover require separate owner-approved plans. No import or production connection is part of this foundation.

## Step 6 foundation boundary

Use separate isolated development/integration databases and runtime/migration roles. App uses bounded direct pgxpool; Goose uses explicit direct migration settings and session advisory locking. Destructive test guards verify biho_live_test and its migration identity before writes; no development/default database reset is provided. Existing Coolify testing server is owner-authorized; no local Compose or PgBouncer deployment is introduced. Schema-only rollback is non-CASCADE; populated production rollback and backup/restore remain separately reviewed future work.

## Step 8 identity schema

Migration 00002_identity.sql adds ten identity-owned tables with explicit foreign keys, uniqueness and validation checks; generated query ownership is internal/modules/identity/postgres/identitysql. See IDENTITY_AUTH.md and ADR 0008 for concrete columns, units, expiry, locking and access patterns. Session/refresh lookup hashes and active account/expiry/installation indexes follow actual queries. PostgreSQL also owns fixed-window abuse counters and single-use challenges/proofs. All bearer secrets are hashes; runtime and migration roles remain separate. Explicit migrations are required before API startup; identity Ready checks table artifacts but never migrates. Rollback removes only identity tables in FK order before migration 1 removes the app schema; populated production rollback is not authorized. No wallet/agency/profile expansion.

## Step 9 populated profile evolution and scoped staff schema

Migration 3 creates app.profiles, backfills every existing display_name/avatar_url and drops those fields from identity_accounts. Profiles' account foreign key cascades only with account deletion; there is no account-deletion API in this step. The migration creates access_owners, access_roles, access_role_permissions, access_assignments and access_audit. Permission values have a fixed CHECK catalog; unique role names confer no authority. Role deletion cascades permission/assignment links, with an atomic audit. Account IDs order directory keyset queries using the account primary key; profile lookup uses its primary key; access_assignments(role_id,account_id) supports role-revocation/deletion joins. No count/N+1 directory query. Audit IDs are random hex, timestamps PostgreSQL timestamptz, metadata excludes raw changed values; runtime has INSERT only for audit and SELECT only for protected owners. Startup requires all 16 module artifacts in the existing timeout, never auto-migrates. Populated upgrade/rollback and coordinated binary compatibility are documented in PROFILES_AUTHORIZATION.md.


## Authorized financial schema

Migration 4 adds wallet_accounts, wallet_operations, wallet_entries, economy_policies, economy_commands, agency_host_associations, wallet_withdrawals and wallet_withdrawal_events. The single Wallet Engine owns all financial writes. Available and held accounts use exact bigint diamonds; issuance is an explicit bounded negative supply contra-account. SECURITY DEFINER posting with qualified names/fixed search_path and runtime privilege separation protect balances/entries; deferred conservation/audit checks reject incomplete commits. Composite owner/operation/page and account-entry indexes follow actual history/period queries. Policy publication revision and effective selection are separate; immutable command outcomes bind actor/kind/key/fingerprint. Associations retain nonoverlapping intervals. Reservation/review/release states never imply provider settlement. See FINANCIAL_ENGINE.md for full ownership, source metadata, query bounds, trusted-activity boundaries and safe upgrade/rollback limitations. Runtime initialization never migrates.

## Live / agency additive schema

Migrations 5–8 add agency profiles keyed by existing agency-owner account IDs, scoped managers, single-pending host applications, distinct room/session identities, memberships and unique occupied seats, ordered leased provider operations, immutable provider delivery evidence, connection-SID intervals, scoped command fingerprints and immutable live policy versions. Existing association history and Wallet foreign keys are preserved. Query-derived account/SID inspection, account/end-window activity, active agency-host and active publisher indexes support bounded lookups; no schema is copied from a legacy database. New tables/indexes are additive. Down guards preserve retained business evidence and policy history. No production migration/rollback has run; see LIVE_AGENCY.md and consolidated verification for the isolated test evidence.

Migration 7's account/time/id index supports the first immutable account-restriction ceiling inside each completed interval, including after account unrestriction. This is an indexed lateral lookup in the single bounded activity query, not per-row remote/SQL calls. The active room-members partial index matches the actual room_id/state/order predicates. Restriction history has no runtime UPDATE/DELETE grant. Existing permission CHECK extension in migration 5 takes an exclusive lock until that migration commits; no production lock-duration or rollout claim is made. Production migration and backup/restore execution remain separate approvals.

Migration 8 adds agency_activity_contexts, an append-only account/agency/effective-floor journal with a descending account/revision index. The latest context bounds qualifying source intervals; a NULL agency clears active qualification on leave. New agency membership starts from zero and prior history remains (owner-confirmed ADR 0013). Existing current associations are initialized from their effective start; no legacy activity is imported. Runtime grants permit SELECT/INSERT only; rollback refuses retained context evidence.

## Delivery schema — migration 9

Fresh additive catalog/current pointer plus immutable versions/recipient policy, immutable room-gift financial/version references, recoverable delivery_outbox, private asset intents/links, encrypted push devices/revisions/expiry, opt-in preferences, notification/announcement history and command fingerprints. No image/base64 binaries in PostgreSQL. Catalog order/id indexes cover all/admin and active mobile predicates; active-owner asset index bounds quota reads without scanning deleted history. Outbox topic/available/id and exhausted-lease indexes match claims/recovery. Push account/session and expiry indexes match bounded binding checks/cleanup. Notification fanout uses explicit IDs; no global token scan/count. Runtime cannot update immutable versions, room gifts, notifications, command outcomes, asset identity/checksum/keys, catalog stable identity or outbox payload. Mutable column grants are narrow; lifecycle/authorization still use existing security lock. Down9 refuses retained business/delivery/policy/permission evidence. Private provider configuration, retention, backup/restore and production rollout remain separate gates; isolated upgrade/rollback evidence is in DELIVERY_BATCH_VERIFICATION.md.

## Dynamic capabilities/packages — migrations10–11

Read-only supported capability catalog replaces the role-permission CHECK with a catalog FK. Room-policy versions are append-only with a current head/revision; scoped expiring overrides retain immutable audit evidence. Global live bans are separate from Identity status/installations. Room visibility/announcement/admission lock and hidden/self-call/private-entry provenance extend existing membership; private provenance prevents revoked staff access surviving as an ordinary membership.

Packages have stable catalog codes, immutable versions and composite current-version ownership FK, immutable entitlement periods, append-only revocations/purchases/profit and command outcomes. The approved full-platform/no-VAT policy credits the Wallet-owned platform:packages account; no independent profit balance writer exists. Purchased periods append after prior unexpired same-package terms, enforced again while Wallet accounts are locked. Existing Wallet posting is retained privately for prior operation kinds; only the public Wallet entry routine is runtime executable. Asset-reference indexes protect historical package images from GC.

Actor/expiry, package/id, price/version, asset-reference, audit target/id and bounded recovery indexes follow explicit queries. Discovery snapshots are actor/revision/time bound with expiry indexes; only host terms contribute priority. Triggers invalidate relevant listing changes, not ordinary mutes/audience subscriptions. Live operation lease tokens fence stale completion/retry; the existing100-attempt limit remains. New migrations group trusted DDL within existing Goose transactions; no historical migration, production role/limit or data reset is altered. Down guards refuse retained package/configuration/activity/running-provider data; production rollout/drain/restore remains separately reviewed.

## Room admission and media evidence (schema13–14)

Additive room lock actor/time/revision and `(room_id, revision, participant_sid)`
admission records preserve established connections. Append-only observations
have `(participant_sid, observed_at DESC)` latest-state access; closed intervals
have `(participant_sid, ended_at, started_at)` access for an account's bounded
month query. A partial event index serves signed track/left veto predicates.
The immutable epoch clips legacy presence; no historical row is rewritten.
PostgreSQL range union yields at most32 daily source rows without N+1 provider
calls. Per-account evidence revisions change through source-write triggers and
are compared under Wallet's existing security lock. No ledger/account balance
schema is changed. Down migrations refuse retained history/configuration.
Upgrade/refusal evidence and unrun reset-cycle limits are recorded in
ROOM_LOCK_MEDIA_VERIFICATION.md; no production locking/performance claim.


Migration15 (ADR0018) extends existing delivery_assets with a package FK and
validated format/frame-count/duration/alpha metadata; purpose linkage is constrained
and runtime receives only required new metadata UPDATE columns. Normalized
package_visual_versions/assets and CAS heads retain approved references, using
asset-reference and (package_id,id) indexes. Administrative roots and immutable
revisioned operations map each appended grant segment; unique segment IDs prevent
ambiguous root ownership. Existing entitlement expiry indexes, a new (account_id,id) grant-history index and a
single bounded current-visual query avoid per-item remote calls. Only new
admin_grant terms are excluded by matching paid-renewal query/Wallet dispatcher
predicates. Existing financial schema and history are unchanged. Runtime cannot
update/delete visual/grant history. Down15 refuses retained configuration/grants/
assets/permissions; only an unused migration may safely roll back to14. No reset
of earlier schema/data is part of this batch.


Migration16 (ADR0019) adds versioned Media processing profile, FPS, embedded image
count, decoded pixels and proven overlay eligibility. Only validated package
purposes accept the SVGA bitmap profile; runtime receives exact metadata column
UPDATE privileges. Existing asset format/MIME/frame constraints expand to the
strict profile, retaining all historical rows. Down refuses retained SVGA intent/
asset or >120-frame data; no data deletion is a rollback mechanism. Immutable
asset/visual history, wallet ownership, schema1–15 and Room continuity semantics
remain unchanged.

Migration19 extends Delivery's notifications with version1/payload/read_at/expiry
and recipient-ordered sequence; per-recipient INSERT lock precedes sequence assignment.
Indexes serve recipient ordered/unread scans and bounded expiry maintenance. New
ws_connections stores short hash/session/installation-bound leases with account/
expiry indexes for cross-instance connection limits and own presence. No credential
plaintext is persisted. Existing transactional events trigger notification inserts;
package update fanout uses one-recipient fenced outbox transactions. Runtime gets
only notifications UPDATE(read_at), no blanket notifications/outbox DELETE. Fixed
search_path SECURITY DEFINER maintenance/fanout functions bound deletion/progress.
Down19 refuses retained inbox/leases/fanout; assess DDL locks/backfill before any
future deployment. No deployment or production database connection in this batch.

Migration20 (ADR0022): withdrawal_methods stable ID/slug/current pointer, append-only
withdrawal_method_versions with CAS linkage/logo FK/admin/reason, and insert-only
withdrawal_receiver_snapshots FK to existing withdrawal/version, immutable config,
AES-GCM ciphertext and masked JSON. No financial function/writer or ledger changes.
Versions retain Media GC references. Runtime cannot update/delete snapshots/versions;
prior withdrawals need no backfill. Down refuses retained state/capability assignments.

Social migration21 (ADR0023): canonical low/high pair + unique request_id, owner/
kind/peer primary index for bounded keyset projections, append-only block history
indexed by actor/time/id, actor/key idempotency receipts, own privacy and O(1)
transactional follow counters. Identity foreign keys remove deleted accounts' edges;
financial tables and migrations1–20 unchanged. No expensive aggregate in list/count
endpoints. Retained-state rollback refuses; no historical import or legacy adapter.

Messenger migration22 (ADR0024): canonical conversation pair; indexed per-account
activity list; conversation/sequence and revision keysets; counter-backed unread
pending rows capped by policy, cumulative/device markers with first receipt times;
message reply FK constrained to same conversation, per-actor reactions, per-user
hidden rows, edit metadata/body redaction, immutable reference events/commands/
report records. Private Media references retained by existing GC. UNLOGGED typing
has TTL index/bounded cleanup; last-seen stores only aggregate heartbeat time.
Reports/retained conversations use restrictive identity FKs, no implicit erasure.
No financial schema changes. Unused22 down supported; retained state refuses down.

Private calling migration23: account-unique active slots; participant/session pins;
max16 opaque provider room epochs; indexed recovery time and participant timestamp/ID
history; append-only evidence/events/reports/receipts; close-once observed segments.
Immutable identity/pricing-null/terminal metadata; explicit default-deny termination
capability. Short sorted pair transactions; remote provider I/O after commit.
No Wallet or financial schema changes. ADR0025 and CALLING_VERIFICATION.md.

Migration24 adds call price versions/CAS heads and keyset history, actor/session-bound
quotes, immutable per-call price references, monotonic terminal-immutable nonmonetary
receipts/events and idempotent blocked intents. Existing financial schema unchanged;
DB call_money_enabled() hard false. ADR0026; no monetary amount/payer assumptions.

Feed migration25: indexed post/profile/public sequence windows, source references,
private image links, unique actor reactions and trigger-owned counters, depth<=2
comments/tombstones, edit snapshots, structured mentions/hides/reports and actor-key
receipts. Current source/privacy functions also gate inbox/replay/push; history/audits
are append-only to runtime. No financial schema changes. ADR0027.

## Scheduled Events, migration26

ADR0028: scheduled_events UTC time/ID keysets and partial upcoming/due indexes, host
index, unique attached room, private poster reference index; categories revisions;
event_audience unique(event,account); slots and unique(slot,account) bookings with
indexed event/slot/approved-performer predicates. Access deterministic security/account
locks then event row protect overlap/capacity across instances. Bounded per-event
counts<=1000 and slots<=32; no global COUNT. event_commands immutable actor/key canonical
results; event_audit append-only actor/reason/history; event_notices revision/cursor
and existing Delivery outbox expression index support50-recipient fanout continuations.
Current event visibility filters personal realtime and offline pushes. No financial DDL.
Unused down26→25 supported; retained media/history/jobs/permissions block rollback.

Migration27 adds Delivery-owned immutable effect_versions, current catalog with unique
enabled gift binding, event_effect_links, per-session revision and bounded room effect
metadata. Asset-reference, session-sequence, room-rate and expiry indexes follow actual
queries. Existing outbox handles ordered claims, leases and retries; no network in DB
transactions. Existing room_gifts AFTER INSERT snapshots only configured nonfinancial
effect intentions; Wallet ledger unchanged.24h ephemeral metadata/outbox cleanup uses
existing maintenance, <=1000 rows/batch; version/audit retained. Retained rollback refused.
