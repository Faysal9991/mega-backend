# Approved identity rules — Step 8

Source: owner Step 8 request; no legacy authentication behavior is an implementation requirement. Concrete contracts/defaults are in ../architecture/IDENTITY_AUTH.md.

- IDN-001: only nonce-bound, server-verified Google login creates an ordinary account. Provider google + verified sub are authoritative. Returning login never overwrites ANY profile/contact field; no email/phone linking, phone signup, email/password login, OTP or public password signup.
- IDN-002: username/phone aliases are unique and set only with authenticated, fresh Google identifiers proof. Canonical phones are UNVERIFIED aliases, not ownership or recovery evidence. Conflicts never transfer aliases.
- IDN-003: initial password and recovery require fresh single-use proof from the linked Google subject; changes require that proof or current password plus live session. All sessions are atomically revoked after password mutation. Argon2id and durable pre-work budgets are mandatory.
- IDN-004: opaque hashed access/refresh secrets; single-use refresh rotation; reuse revokes its family. Clients serialize refresh and reauthenticate after ambiguous failure. Session/account/installation state is PostgreSQL-authoritative on every protected request. Redis absence cannot weaken security.
- IDN-005: installation IDs bind requests/sessions and restrictions, but are resettable, not physical-device attestation. Restricted accounts retain their Google binding and cannot sign up again through the same subject; restricted installations cannot create another account. Reset-resistant physical bans require a separately approved attestation design.

Defaults (not new business roles): 15-minute access, 30-day absolute family, 5 live families/account, 5-minute nonce/proof, exact normalization, rate and hashing budgets documented in IDENTITY_AUTH.md. No staff grants/business classification is inferred from Google/client input. Flexible permissions, agency/host workflows, broader profiles and push-token delivery remain deferred.

## Step 9 approved profile and scoped authorization rules

Owner Step 9 request at baseline 069175538e11575d5c5b23f97b6541cc3ca4e7c7 is the requirements source. Profiles owns display_name, bio and readable Google/default avatar. Self-edit only display_name/bio; null/unknown/credential/role/status/alias fields are rejected. Empty string clears, omission preserves; no normalization; concurrent changes to the same field use last commit. Name is at most 80 Unicode code points / 256 UTF-8 bytes, bio 500 code points / 2048 bytes; controls disallowed except LF/tab in bio. Existing Google seed data is retained without truncation. Identity keeps email, bindings, aliases, sessions and restrictions. Returning Google login never overwrites profiles.

Fixed permissions users.read, users.private.read (also users.read), users.profile.update and users.restrict are PostgreSQL-authoritative. Custom role names do not establish authority. Only separately protected owner manages staff roles/assignments; ordinary APIs cannot grant/change/remove protected owner. Bootstrap selects an existing active Google-linked account; no first-user promotion/account creation; one concurrent winner. Owners cannot be restricted or targeted by role assignment APIs; self-assignment is rejected. Restriction and session revocation commit together; lifting never revives sessions. All privileged mutations require atomic safe audit, including reason/correlation. Agency/host classification and premium entitlements remain separate and deferred. See PROFILES_AUTHORIZATION.md for full edge/locking/contracts.


## Owner-authorized diamond economy batch

One spendable diamond balance per account combines recharge, gift earnings, transfers and authorized commission/reward/adjustment sources while retaining immutable operation provenance. Current verified producers are transfers, configured gift distributions and explicitly audited protected-owner issuance/retirement; no unverified purchase/reward provider adapter is enabled. All money movement belongs to Wallet, uses checked whole-diamond int64 balanced postings, actor/operation-key fingerprints and atomic commit. Redis never authorizes spending or eligibility.

Commercial settings have no active defaults: transfer min/max/fees/caps, gift catalog/distribution/VAT and withdrawal review policy must be explicitly configured in immutable versions. Largest-remainder gift allocation and ceil transfer/withdrawal fee arithmetic are explicit supported policy choices; unsupported alternatives remain configuration-required. Inclusive diamond tax allocation is not fiat tax payment. Withdrawals are safe review-only reservations; approval is not payout, rejection/cancellation releases once, no request is settled without an integrated provider. Agency audio/video hosts additionally need current calendar month verified activity through eligibility check time: default at least 15 distinct qualifying days, each with at least 120 verified live minutes, configurable by immutable applicable audio/video/shared policy version. Qualification needs no month-end wait. The configured IANA business timezone defines day/month boundaries; completed authoritative intervals only, with overlaps deduplicated and no client duration or fabricated activity. Recheck atomically at withdrawal acceptance, independently of display. The next month resets the calculated count without modifying activity or withdrawal history. This owner-confirmed current-month rule supersedes the previous-completed-month proposal (ADR 0011); all other wallet/withdrawal requirements remain unchanged. See FINANCIAL_ENGINE.md / AGENCY_ACTIVITY.md for exact policy, timezone, interval, source and temporal-history semantics and remaining gates.

## LiveKit / agency authorized policy boundary

The owner-authorized batch at 645c75c is specified by ADR 0012 and LIVE_AGENCY.md. One immutable agency owner account ID identifies each agency and preserves financial references; one active agency/classification association per host. Approval closes no other association silently. Leaving/classification changes retain effective history. No universal user_type is introduced. Independent-host publishing and ownership transfer are unspecified and denied; cross-host-type compatibility defaults to deny until explicit configuration/immutable admin policy. Agency membership requests use host applications; agency ownership/managership alone confers no host classification or wallet authority. Audience may observe as authenticated active members; only eligible host/co-host/audio-seat participants qualify for activity. Moderator is a room role with no implicit publisher grant. Peers cannot moderate peer co-hosts/moderators; the host and scoped staff retain the stronger boundary.

Current calendar month, 15 distinct qualifying days and 120 verified minutes per day remain the approved initial withdrawal defaults, editable through existing immutable audio/video/shared activity policies with explicit IANA timezone. No month-end wait. Missing verified time is never guessed. New live policies/classifications cannot alter completed evidence or saved financial decisions. Historical transition proration remains unapproved; this batch preserves the existing calculator/Wallet policy selection without inventing proration or conversion rates. See consolidated evidence for real-provider and review gates.

Owner-confirmed lifecycle policy (ADR 0013): leaving clears the active agency/host eligibility context and preserves history. Joining another agency, or rejoining after leave, starts a new qualifying day/minute context from zero. Classification changes within the same uninterrupted agency retain its context. The append-only agency activity-context journal and association writes commit together through agency/postgres, also reused by the compatible financial-admin entry point. Existing non-agency Wallet rules apply without an active association; balances, ledgers and saved withdrawal decisions are unchanged. Independent financial review remains pending.

Account-restriction ceilings are append-only server timestamps. A completed interval that crosses a restriction is clipped at its first restriction; unrestriction cannot restore the discarded suffix. Fresh authenticated/verified connections may start later intervals. Completed activity before the restriction and historical financial decisions stay unchanged. Supported engineering limit: 50 active room memberships per account. Provider absence and empty-room presence differ; an unexpected provider SID never reopens a completed business session.

Owner clarification (ADR 0013): leaving clears current agency/host/eligibility context while retaining membership, verified activity and financial history. Existing Wallet current-association behavior is preserved. New-agency membership starts day/minute calculation from zero per the owner's follow-up; no balance/history erasure is authorized.

## Authorized catalog/media/push follow-up

ADR 0014 specifies live-gift catalog authority and explicit active_publishers recipient mode. Existing Wallet allocation, VAT, rounding, immutable financial policy, funds/role/idempotency rules remain unchanged. Live gifts additionally bind room/session and an immutable catalog version, committing a delivery intent atomically. Room event/provider acknowledgment is separate from financial commit and recipient receipt; duplicates never spend again. Non-room Wallet gifting retains its older policy catalog and emits no room animation. Presigned JPEG/PNG uploads are private until validated variants; avatar attachments require own approved assets and CAS. Ordinary accounts cannot upload agency/gift purposes. Banner is unsupported. Push is explicit opt-in per fixed type, tied to live session/installation and encrypted token revision; no arbitrary broadcasts/private payloads. No new commission/rate, fiat tax settlement, dynamic infrastructure or independent review approval is introduced.

## Owner-approved package and moderation rules

The consolidated request at e94b765 approves arbitrary package names/codes, current versioned benefits for existing active subscribers, independent simultaneous packages, expiring/revocable powers and highest host-package live-list priority. Purchases use the shared Wallet balance and immutable price/version/period records. The owner explicitly confirmed 100% of package diamonds becomes platform profit, with no VAT/agency commission, recorded in a separate append-only profit table atomically with ledger and entitlement creation. Buying an unexpired same package appends a new paid period after the prior term; it does not rewrite existing periods. Future periods grant no current powers until they begin. Revocation does not shift other queued periods or automatically refund funds.

Global Moderator is staff authority, not an agency host classification or package. Invisible entry remains identified/auditable, excludes ordinary participant projections and forbids publishing; visible self-call participation remains capacity/occupancy/privilege checked. Global live bans affect participation only, preserving account/device state, financial history and completed verified activity. Explicit entry denials cut only their applicable live scope. Audio/video host classification, current-month withdrawal rules and agency context/history resets remain unchanged. ADR0015 specifies exact scope, package-safe actions and pending external/review acceptance.

2026-11-26 owner review: globally live-banned accounts cannot exercise live room moderation or issue additional global live bans; no protected-owner exception is authorized. Room Admin defaults are kick/mute/seat removal/self-leave; close, role appointment and room ban require explicit audited policy or separately assigned global staff power. Removing a restriction restores eligibility/authority, not old memberships or verified activity. See architecture/AUTHORIZATION_SOURCE_REVIEW.md.

## Owner-approved room lock and agency media rules (2026-12-01)

ADR0017 implements ordinary audio/video hosting without agency qualification;
ordinary own-room lock/unlock; protected configurable agency-host lock denial;
explicit global moderator capabilities and hidden locked-room entry; premium
tiers do not bypass admission. Existing provider connections remain; previously
issued tokens require eventual provider removal and cannot be invalidated by
PostgreSQL checks alone. Ownership/agency transitions retain lock history and
re-evaluate current authority, including idempotent retries.

Required unmuted microphone for audio_host and camera for video_host default to
30-second warning grace. Protected policies can disable the requirement, set
0–300s grace, or select warning/session removal, independently of hosting
compatibility. Grace and unverifiable gaps earn no time. Required-media
intervals need matching provider observations plus trusted continuous coverage;
snapshots alone establish no qualifying duration. Verified recovery needs a new
compliant pair with that coverage. Provider observation/content limits are
explicit in ADR0017; an unmuted track proves neither human speech nor meaningful
camera content. Historical pre-cutover records remain. Source daily range union
preserves exact overlap/calendar arithmetic, current-month 15-day/120-minute
thresholds and configurable policies; per-account evidence revisions reject
stale withdrawal acceptance after late events. No ledger/rate/rounding changes.

Continuity acceptance correction: two endpoint snapshots cannot establish that
required media remained unmuted between reads. Stock LiveKit snapshots therefore
award no new required-media intervals; continuous evidence is not fabricated.
Only a trusted continuous collector may attest such windows; its integration is
blocked pending a verified provider contract. Protected explicit requirement
disablement permits presence evidence. Historical pre-cutover time remains.


Package visuals/free grants (ADR0018, owner request2026-12-01): each eligible
visual category resolves independently from current active packages by visual
priority descending then package ID ascending. Missing categories fall back;
starts_at <= database statement time < expires_at and revocation/account status
apply without jobs. Current visual policy changes affect subscribers without
rewriting paid snapshots. Transparent overlays support PNG under package-raster-v1 and the strict
svga-2x-bitmap-v1 profile (ADR0019); full GIF animation is retained for
logos/badges/entrance. SVGA vehicle/overlay animation retains its frames;
unsupported audio/vector/mask/external-resource inputs fail closed. Active
explicit global badge/entrance denies suppress those categories under existing
protected-owner precedence.
Free admin_grant terms coexist with purchases and do not join paid renewal queues;
legacy direct and purchased queue semantics remain. Extensions append only their
grant's segments after expiry or now, preserve prior evidence, and require a
predecessor operation. Revoking a root affects only its own segments. No diamond,
ledger, profit, price/rate/rounding or settlement policy is introduced. Duration,
scheduling/resource bounds and mobile requirements are explicit in ADR0018.

Personal notification rules (2026-12-03, ADR0021): inbox read ACK is idempotent and
recipient-only; delivery is at least once and clients deduplicate notification IDs.
Retain newest1000 per recipient/30 days; expired/foreign/evicted reconnect cursors
require fresh snapshot. Online presence exposes only the authenticated user's own
aggregated valid leases, never other users. New package/withdrawal pushes reuse
account_event opt-in and generic content; withdrawal notifications never indicate
payout/settlement. Comment/gift room transport remains LiveKit.

Dynamic withdrawal methods (owner decision2026-12-03, ADR0022): every new request
requires current enabled method/version and validated structured receiver details;
old canonical retries/records remain supported. Both method and existing policy
limits apply; existing policy alone charges fees. Method fees are metadata-only,
charging/precedence pending owner policy. Disabled/changed methods cannot alter
saved pending snapshots or silently cancel holds. Receiver is encrypted, ordinary
views masked, and specific full reviewer reads audited. Approval never means paid.

Social (owner2026-12-07, ADR0023): friendship requires recipient acceptance of the
current request generation; crossed requests conflict, follows remain directional
and independent. Requests and presence default nobody, opt-in everyone/friends
respectively. Block cancels requests/removes friendship and both follows, suppresses
authored personal notices, never changes Live participation or financial powers.
Unblock restores nothing. Own-user graph/counts only; see social.openapi.json.

Private Messenger (owner2026-12-07, ADR0024): one conversation/pair; current active
mutual friends, no blocks for ordinary access. Follow confers no message rights.
Unblock never restores friendship. Explicit incoming delivery/seen ACKs with first
server timestamps and monotonic aggregate/device markers, no transport-as-seen.
Actor/key-bound retries, sender-only edit/delete-everyone CAS, private self-hide,
current visible same-conversation reply references and reviewed emoji reactions.
Delete-everyone purges old edit bodies and produces authorized tombstones. Reports
and private self-hide remain participant-only during blocks/peer restriction.
Private READY sender-owned images only, no unchecked voice; no E2EE/paid calls.

Private calls (CAL-001, ADR0025): isolated test only; current mutual Messenger friends,
active accounts/selected sessions and no blocks. First callee device acceptance is
not media connection; exact trusted provider ACTIVE evidence required. Block/remove
ends matching call, unblock never restores it. Reports and audited explicit termination
have no inspection/media bypass. Observed connection duration is not billable evidence.
No charging/recording/E2EE claim; production remains disabled pending later acceptance.

CAL-002/ADR0026: Admin audio/video rates use unassigned metadata units/minute; requested
charges toggle never enables money. Owner payer/equivalence/rounding/revenue rules are
unapproved. Quotes60s/current-session/version bound; snapshots immutable. Receipt
amount/payer/billable duration/Wallet operation null, no-charge or policy-blocked state.
Provider samples/acceptance/client time are not billable proof. Wallet hard-denies
private call payments before balance lookup; no affordability/payout/revenue inferred.

FED-001/ADR0027: Only Me default, current mutual Friends or authenticated Public;
block/account restrictions and current original access override following/reposts.
One-hop references preserve attribution without copied private content. Four owned
private READY feed images, fixed reactions, depth2 replies, atomic active-row totals
and scoped idempotency. Mentions notify current visible mutual friends only. Current
privacy also gates notification replay and media; delivered bytes cannot be retracted.

## Scheduled Events — owner batch2026-12-08

ADR0028 defines authorized scheduling and performer consent. Capacity includes host;
request is pending only; approval checks slot/event capacity and all approved performer
overlaps. Reschedule cancels old slots/reservations; no automatic migration of consent.
Explicit UTC instants and Asia/Dhaka display; no floating local timestamps. Public is
authenticated, invite-only is current mutual friends plus invitation; block and current
account/Live restrictions override both. Booking/invitation/RSVP never grant Live access.
No tickets, prices, reservations, revenue, Wallet writes or paid-calling enablement.

Rocket batch: ADR0029 defines nonfinancial effect limits/configuration. Animation is
never settlement evidence. No diamond deduction, paid purchase, exchange, distribution
or financial policy change. Existing package visuals/entitlements remain independent.
Explicit scheduled-event effect references do not alter Events booking/financial logic;
Events PostgreSQL acceptance remains BLOCKED. Gift freshness/eligibility/spam failure
skips the optional effect without reversing an already settled gift.
