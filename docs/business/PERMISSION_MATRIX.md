# Step 8 identity permission matrix

| Action | Required authority | Restrictions / effect |
| --- | --- | --- |
| Challenge | Valid installation + durable abuse budget | Restricted installations denied |
| Google login/signup | Valid signed audience/issuer/expiry, nonce, fresh iat and unused challenge | Only creation path; ordinary privileges; subject binding, no contact matching |
| Password login | Existing alias + matching Argon2id credential | Generic failures; never creates; account/installation active |
| Protected current identity | Live access token + bound installation | PostgreSQL checked on every request; database failure denies |
| Identifiers | Live session + bound single-use identifiers Google proof | No ownership claim for phone; conflicts atomic |
| Password setup/recovery | Linked-subject fresh password Google proof | Account/installation active; all sessions revoked atomically |
| Password change | Same proof OR live session + current password | Credential snapshot rechecked under account lock; all sessions revoked |
| Refresh | Unused refresh token + bound active installation/account/family | Atomic rotation; reuse commits family revocation |
| Logout / all | Live bound session | Current family / all account families revoked |
| Restriction management | Internal repository interface only | No HTTP route; scoped staff permissions/workflows deferred |

Account restriction status, future staff grants and business classifications are distinct. No universal user_type. No protected request relies on Redis or a client actor/device ID as authentication.

## Step 9 approved scope

| Action | Required authority | Boundary |
| --- | --- | --- |
| Own profile read/PATCH | Live bound session | Own account from server identity; display_name/bio only |
| Public profile by ID | Live bound session | Four public fields only |
| Own effective permissions | Live bound session | Current PostgreSQL state; no Redis |
| Admin directory/basic user | users.read | Bounded ID cursor / status + public fields |
| Private contact/aliases | users.private.read AND users.read | Separate projection; no secrets/session/device/staff data |
| Admin profile PATCH | users.profile.update | Same field allowlist + atomic audit/reason |
| Restrict/lift | users.restrict | Protected owner forbidden; Identity owns write/session revocation; atomic audit |
| List/create/edit/delete staff roles | Protected owner | Four fixed permissions; role name irrelevant; bounded lists |
| Read/replace assignments | Protected owner | Self and protected-owner assignment changes denied; atomic audit |
| Bootstrap | Explicit operator + dedicated migration credential | Selected active existing Google-linked account; serialized single winner; no HTTP |

Earlier Step 8 restriction/admin deferrals describe that phase; this explicit Step 9 authorization supersedes only the rows above. Agency audio/video host classifications, premium entitlements and other business permissions remain separate/deferred. No universal user_type.


## Cohesive financial batch (explicit owner authorization)

| Action | Required authority | Additional boundary |
| --- | --- | --- |
| Own wallet/history/detail, transfer/gift, eligibility/request/history | Live bound active session | Server actor; own financial projection; explicit valid policy; no Redis authority |
| Cancel own pending withdrawal | Live bound owner session | Idempotent full reservation release; approved/terminal requests cannot be client-cancelled |
| Read policy publication history | economy.policies.read | Bounded immutable versions |
| Publish economic/activity policy | economy.policies.write + protected owner | Explicit required settings, previous version CAS, effective timestamp and atomic old/new-ID audit |
| Inspect operation | wallet.operations.read | Full postings only through this scoped admin projection |
| Review pending/approved withdrawal | withdrawals.review | Approval retains held diamonds; reject releases once; cannot settle or initiate payout |
| Issue/retire via adjustment | wallet.adjust + protected owner | Single Engine; explicit source reference/direction/amount/reason/idempotency and atomic audit |
| Manage minimum host association | agency.hosts.manage + protected owner | Existing distinct active account/agency beneficiary; nonoverlapping effective dates, history and audit |

The fixed catalog is now the four Step 9 user permissions plus these six financial permissions. Editable role names never grant authority; only protected owner manages grants. Financial critical writes still require protected owner even if the permission name appears in a staff role. Account status, host classification, premium entitlements and wallet ownership remain separate. No new generic staff or universal user_type privilege is introduced.

## Live / agency batch permissions

| Permission / authority | Supported scope |
| --- | --- |
| agencies.manage | Inspect agency directory, approve/reject/restrict/update agency profiles, delegate managers |
| agency.hosts.manage (existing) | Inspect host association history, approve/reject host applications globally, change classification; does not grant financial writes |
| live.rooms.moderate | Admin room list/detail/close, room moderation and explicit provider reconciliation; protected account rules remain in Access |
| live.activity.read | Bounded account/SID inspection with association/classification and verified/open/invalidated timestamps |
| live.policies.manage | Read/publish immutable live capacity/seat/host-type compatibility policy with predecessor CAS and audit |
| Agency owner / delegated manager | Own agency application list/decisions; only owner or agency staff delegates managers |
| Room host | Own room close/roles/seats/moderation; never client-asserted ownership |
| Co-host / room moderator | Audience moderation and seats; cannot appoint roles, change host or moderate peer co-hosts/moderators |
| Active authenticated audience | Join/leave/token; microphone only after eligible audio-seat invitation/acceptance |

All staff grants use Step 9 authoritative persisted assignment/revocation. Privileged and ordinary domain mutations persist audit in the same transaction as state/idempotency/provider intent. Financial activity thresholds still require existing Wallet policy permissions/protected-owner boundary; the new policy permission does not bypass that authority. No admin UI is implemented.

Agency profile administration does not itself confer global host-application approval: that requires agency.hosts.manage or the target agency's intrinsic owner/delegated manager authority. Staff self-delegation, host self-approval and self-classification are denied. Account restriction atomically revokes sessions, ends local room membership/seats and records an immutable activity ceiling plus pending provider-removal intent. Unrestriction cannot revive prior sessions/activity; physical media convergence remains explicit provider work.

## Delivery batch at c749cec (ADR 0014)

| Action | Authority |
| --- | --- |
| List current active catalog, send to eligible verified publisher, own gift history | Current authenticated account; room/recipient authority additionally rechecked by Live under Wallet transaction |
| Catalog create/version/deactivate/order/category and explicit recipient mode | gifts.manage; reason, actor/operation idempotency, previous-version CAS and audit |
| Own avatar intent/completion/attachment | Current session/account, own asset/target; approved state and expected previous asset ID |
| Agency/gift upload purposes | media.manage; agency logo target additionally agencies.manage; ordinary agency ownership alone is insufficient |
| Agency logo attachment | media.manage + agencies.manage, matching asset target; audit |
| Device registration/removal and preferences/history | Own current authenticated installation/session/account; no client actor/installation override |
| Fixed-template announcement (max100 explicit accounts) | notifications.announce + atomic audit/idempotency |
| Safe delivery inspection / failed-intent replay | deliveries.read / deliveries.retry respectively; replay additionally reason/audit/idempotency, never money posting |

Protected owner inherits the fixed 19-permission catalog through existing authorization; this is not independent review acceptance. Business roles and premium/room roles never grant these scopes. Worker credentials perform only trusted persisted intent processing; network calls hold no authority transaction. Tokens, credentials and raw provider errors have no response projection.

## Consolidated dynamic capabilities and packages

Access.Resolve merges current owner/staff/room/package/direct authority once; applicable denies and mandatory account/install/live/resource restrictions dominate ordinary grants. Owner protection cannot be removed through editable roles/overrides; mandatory participation restrictions still apply. Existing /identity/me/permissions keeps its staff projection (implicit public entry/purchase omitted for nonowners); /identity/me/powers exposes complete current capabilities, optionally scoped to a room. This is one engine with different projections.

Global Moderator is an explicitly assigned staff capability set, created through the existing owner-only role system/preset API; names do not authorize. Defaults: entry/private entry/hidden entry, kick/mute/seat removal, self-call/seat join/leave and global-live-ban administration. Existing room moderator is still a separate scoped membership. Protected owner targets/ownership changes remain guarded. Hidden membership cannot publish and is excluded from ordinary lists; operational administrators retain identity/audit visibility. Private-entry provenance and all privileged self-call grants are rechecked and recovered after revocation.

capabilities.manage publishes immutable room role policy; direct overrides remain protected-owner administered. packages.manage controls versioned catalog/benefits/history/subscribers; packages.entitlements.manage controls audited direct grants/revocations; packages.purchases.read inspects bounded purchases. packages.purchase is an ordinary authenticated default, explicitly deniable before a new debit; committed receipt retries remain retrievable. Packages may select only room.enter, room.seat.self_join, room.seat.self_leave, benefit.badge and benefit.entrance. Hidden/private entry, staff delegation, moderation, global bans and financial/owner powers are never purchasable. See ADR0015 and capabilities.openapi.json.

Global live restriction removes every room.* capability, legacy live.rooms.moderate and live.participant.global_ban, including for protected owners; current persisted restriction is checked before mutation/replay. Normal APIs cannot restrict protected owners. Owner approved Room Admin defaults: kick/mute/seat-remove/self-leave only; close, role assignment and room bans require explicit audited policy/global staff assignment. Existing Host/co-host/room-moderator defaults are retained; global Moderator preset never implicitly grants room.close, room.admin.assign or room.participant.ban. Migration12 corrects only the original seed head, preserving custom policy.

ADR0016 changes synchronization, not permissions:11 narrow read projections use shared advisory key772341909 with existing current-state account/session checks and compatible row locks; all mutation, policy, audit, financial and uncertain callbacks retain exclusive entry. No read-view mutation/upgrade or cached authority. See architecture/AUTHORIZATION_LOCK_PHASE1.md for classification and acceptance evidence.

## Room admission lock and agency media (2026-12-01, ADR0017)

| Action | Default authority | Protected constraints |
| --- | --- | --- |
| Lock/unlock own live | Ordinary authenticated current owner | Account/install/global live restrictions and explicit denies; active agency host denied for both audio/video |
| Cross-room lock/unlock | Explicit global `room.lock` / `room.unlock` capability | Current protected Live lock policy must allow the actor category; neither room roles nor package powers create cross-room authority |
| Agency host lock override | Disabled | Protected `agency_host` allows own-room category; `agency_grant_bypass` separately permits allowed global capabilities to bypass agency restriction; direct grants alone cannot |
| Enter locked room | Existing provider SIDs; new authorized hidden Global Moderator | New entry requires `hidden=true`, current global and resource hidden capabilities and provider hidden evidence; all premium tiers otherwise denied; ordinary token issuance denied while locked |
| Publish media | Ordinary or agency host under existing publishing policy | Ordinary live creates no agency relationship/minutes; agency compatibility remains separate |
| Configure safety/media | `live.policies.manage` | Existing immutable policy CAS, strict fields, durable correlated audit, supported warning/removal actions and 0–300s grace; omission preserves previous safety |
| Read media warning | Own active room member | Own status only; observations expire to unverified; no client track/duration authority |

New Moderator preset roles include lock/unlock capabilities; existing roles are
preserved. Hidden participants cannot publish. Lock keeps existing connected
participants and history. Physical removal of stale-token/new unadmitted SIDs is
eventual; self-hosted provider admission is not atomically controlled by SQL.
ADR0016 shared-read protocol is unchanged. Actual checks and limits are in
architecture/ROOM_LOCK_MEDIA_VERIFICATION.md; independent review remains pending.

Required-media qualification remains blocked on trusted continuous evidence.
Stock provider snapshots are not such proof and award zero new required mic/camera
minutes. Current-state enforcement still applies; protected explicit requirement
disablement is separate from an automatic bypass. See ADR0017.


Package visuals/free grants (ADR0018): publishing visuals requires packages.manage;
nonempty asset assignment additionally requires media.manage, READY and exact
purpose/package/uploader ownership. Metadata preview uses existing Media owner/
media.manage access. New grant/extension requires packages.grant; revocation
requires packages.revoke; administrative history permits either. Neither is
package-safe or implicitly granted to Moderator presets. Historical
packages.entitlements.manage entries remain without automatic new permissions.
Grant-specific revoke resources reject purchase/direct IDs and extension IDs;
the existing general entitlement revoke route preserves explicit legacy behavior.
Ordinary users read only their own grants/current terms and approved effective
profile visuals; no private original keys/URLs/credentials are exposed.

Active explicit global benefit.badge/benefit.entrance denies suppress those
effective visual categories under existing protected-owner precedence. Package
visual metadata cannot bypass those same premium-power restrictions. ADR0019
changes format validation only; no new staff permission is introduced.


Live Comments (ADR0020, owner-approved2026-12-03): `room.comment.mute` and
`room.comment.delete` are dedicated, non-package-safe and absent from every staff
role preset, including Room Admin and Global Moderator. Assign/revoke through
existing trusted capability administration. Protected App Owner authority and
target hierarchy remain. Every mutation and retry resolves current scoped power
and global live ban. Comment mute changes only room/session text-posting ability;
delete creates an audited tombstone without kicks/bans. Microphone mute never
suppresses text. Active nonhidden members with current entry authority may submit
and read recent same-session history; muted members may read. No caller style
or arbitrary LiveKit data proves package or comment authority.

Personal realtime (ADR0021): current authenticated account alone can read its
notifications/unread count/presence and ACK its notification IDs. No new staff or
package capability; no subscription to another account and no business mutation
on WSS. Account/device/session restrictions are authoritative throughout lifetime.
Existing room moderation, protected-owner, package and financial powers unchanged.

withdrawals.methods.manage (ADR0022) — explicit default-deny/non-package-safe;
no staff preset additions, protected owner preserved. Media upload also requires
media.manage; READY purpose/ownership is checked before assignment, previously
approved same-method logos may be retained by another authorized editor.
Existing withdrawals.review alone authorizes specific audited full receiver reads;
ordinary history, retry, administrative list and review mutation remain masked.

Social (ADR0023): current active authenticated account/installation/session only;
actor never comes from request body. Recipient alone accepts/rejects; sender alone
cancels. Either participant removes friendship, either user controls own directional
follow/block, own lists/counts/privacy. No staff/package bypass. Block overrides
social consent and authorized presence; only mutual friends with target consent
see online IDs. Live seat invitation checks blocks, without room kicks/global bans.
Existing account-wide restriction uses Identity restricted; no new banned/deleted
status is invented. Missing/hard-deleted accounts cannot authenticate or interact.

Messenger (ADR0024): current active participant plus current active mutual friend
and no either-direction block for send/read/event/receipt/reaction/edit/typing/
presence/private attachment. Sender alone edits/deletes for everyone at current
revision. Self-hide/report require current active participant; restricted peer may
still be reported without interaction. No staff/package/private-read bypass.
Online/last-seen additionally require target presence=friends. Private Media has
no public URL; only an authorized visible message can proxy image bytes. LiveKit
room rights, Social follow/block, staff financial powers and Wallet do not change.

Private calling: current participants/friends may initiate/read; first callee session
accepts, initiating caller session cancels, selected sessions hangup/reconnect/token.
Blocks/restrictions override contact/history/replay; active participant safety reports
remain allowed with blocked/restricted peer. calls.terminate is explicit, audited,
default-deny and package-unsafe; no staff history/token/media permission. Agency Host
classifications and global live-room bans are independent. ADR0025.

Private price metadata: calls.pricing.read and calls.pricing.write are protected,
non-package-safe explicit capabilities; reads/writes audited, no preset grants. Current
participants/friends only for quotes/receipts/intents/replay; no staff inspection or
monetary override. Financial acceptance cannot be changed by a pricing capability.

Feed: active authenticated users only, current visibility on post/source/comment reads
and interactions. Own/post-author comment deletion, private hides/reports; explicit
feed.posts.moderate/feed.comments.moderate allow audited redaction, not hidden private
reading or Messenger access. Capabilities are non-package-safe/absent from presets.

## Scheduled Events —2026-12-08

| Action | Required authority | Side effect |
|---|---|---|
| Create/publish/edit/start | Current account/session, Live host eligibility, owned event; start requires real OPEN matching owned room | Scheduling only; no admission/token/seat grant |
| Cancel/complete/slots/invite/booking decisions | Event host with current account/Live permissions; invites current mutual friends; approved performer current access | Durable event audit; bounded notifications |
| Read/RSVP/request/poster/attendees | Current event visibility and account/session/Live permissions; block precedence | Private image authorization before/after storage |
| Cross-user event change | Explicit events.manage + reason | Existing Access audit and event audit; no silent Room Admin/premium rights |
| Staff booking decision | Explicit events.bookings.manage + reason | Same capacity/overlap/consent checks; durable audit |
| Category configuration | Explicit events.categories.manage + CAS/reason | Immutable audit of configuration revisions; maximum32 categories |

All three capabilities default-deny and are non-package-safe; no preset role grants.

Rocket/celebrations (ADR0029): effects.manage owns audited versioning/asset assignment/
disable/preview/event links; media.manage additionally required to upload room_effect.
effects.trigger owns explicit test activation under current Live membership/room/session/
lock/global-ban checks. Both are default-deny, non-package-safe with no preset grants.
No Room Admin/Global Moderator or package permissions expand. Current members alone
may read active effect replay; no public room history. Gift worker accepts only trusted
committed Wallet source metadata; no caller can claim gift payment.
