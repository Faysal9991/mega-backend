# ADR0017 — room admission lock and agency media evidence

Status: owner-authorized implementation, 2026-12-01; independent review pending.
Baseline 0b40753. This focused request supersedes only the corresponding old
ordinary-host/room-lock/media-requirement deferrals. ADR0016 remains intact.

Use the existing Live module, current capability resolver, exclusive mutation
security gate, immutable Live policy predecessor CAS, strict admin DTOs and
atomic command/audit transaction. No additional dependencies or service writer.
`room.lock` and `room.unlock` are protected, non-package-safe global actions;
the moderator creation preset includes them for newly created roles. Existing
roles are never silently expanded. Ordinary current owners are authorized by
protected Live lock policy, independent of configurable room-role grants.
Explicit scoped denies dominate. Agency association is read afresh, including
on retry; a direct grant cannot bypass a restriction without protected
`agency_grant_bypass` plus an allowed global capability. Cross-room authority
requires a global capability. Lock policy categories and media requirements
are published in the existing `/admin/live-policies` API, effective at commit;
old rows remain immutable and omitted historical safety fields use builtin v1.
An admin publication omitting safety preserves the prior effective safety policy.
No future scheduling or unreviewed enforcement actions are supported.

Ordinary accounts can host audio/video without an agency association. Existing
account/live restrictions, capacity and publishing rules still apply. Agency
hosts retain the separately configured compatibility matrix. Only an active
agency association can establish agency qualification.

Migration13 adds lock actor/time/revision, frozen connection SIDs, an explicit
media cutover timestamp, append-only media observations/intervals, and durable
forced-removal intents. A lock snapshots connected SIDs atomically. Memberships
without a connection do not become grandfathered. Existing connections remain;
ordinary token issuance is refused while locked, including existing members.
A new connection needs hidden mode and current **global** hidden capability
plus resource permission; premium packages do not bypass it. Ownership and
association transitions retain lock state/history and use current authority.
Room ownership transfer itself remains unsupported; regression fixtures test
that changed ownership cannot leave the old owner authorized.

Self-hosted LiveKit does not revoke already-issued tokens on participant removal
or permission updates. Short token TTL alone also does not constrain all SFU
refreshed tokens. Signed joins and bounded provider scans queue physical removal
for unadmitted SIDs; this is eventual enforcement. Brief unauthorized provider
connections/media exposure remain possible, especially on webhook/worker outage.
No PostgreSQL-only, zero-exposure admission guarantee is claimed. A provider
admission hook or a separately verified revocation-capable deployment is a
production acceptance dependency. Identity-only provider removal can also
interrupt an existing participant during an identity takeover; controlled
fixtures do not prove deployed SID/reconnect behavior.

Mic/camera requirements default to required, 30-second grace and warning.
Supported actions are `warn` and `remove_participant`; grace is 0–300 seconds.
Audio hosts require a microphone track, video hosts a camera track, according
to their classification, with room compatibility checked separately. Signed
publish/unpublish events retain their full fingerprint; provider snapshots
supply actual source/mute state. Client mute or duration assertions are never
used. The pinned webhook API does not promise track-mute callbacks: periodic
trusted ListParticipants snapshots are required for mute/unmute observation.

Activity uses two matching compliant observations **and trusted continuous coverage** for the same connection,
association, track signature and effective policy, at most 30 seconds apart.
Only the interval from the previous receipt to the next provider-request start
is recorded; network/queue gaps, missing/failing/stale observations, track
changes and grace are not credited. Recovery needs a fresh compliant pair with continuous coverage.
Provider failures append an unknown observation and break corroboration.
Missed scans undercount; scan scheduling is bounded and has no capacity promise.
Snapshots observe endpoints, not continuous media content; mute/unmute entirely
between reads can escape detection. The stock adapter therefore leaves
`MediaContinuityVerified=false`: required mic/camera observations enforce current
state but award **zero new qualifying intervals**. Only a trusted continuous
collector can attest a window; controlled complete fixtures exercise that path.
A snapshot or unchanged TrackInfo.Version is not used as continuity proof.
Implementing/configuring such a collector remains **blocked** pending a verified
provider event/attestation contract; no client assertion or sampled-time financial
rule is invented. Explicitly disabling a requirement through protected policy
permits the separately documented presence path. Unmuted tracks prove
neither human speech nor meaningful camera content. Warning is durable audit
plus the own-account media-status polling API; no realtime/client UI is added.

The media source preserves historical completed presence before the explicit
cutover. New evidence is append-only; restrictions, current agency activity
context, association lifetimes and late contradictory provider events clip or
veto duration without deleting history. PostgreSQL range union removes overlap
before exact daily sums; calendar windows come from Agency's existing timezone
and DST logic. At most 32 daily rows cross the source boundary, avoiding the
10,000-session materialization bound for frequent observations. No interval or
missing track activity is fabricated to compact data.

Migration14 adds per-account activity-evidence revisions. Wallet fetches a
revision before/after collection and rechecks it under its existing financial
lock; late provider changes reject stale eligibility before any reservation.
Other accounts' observations do not invalidate this account's snapshot.
Current-month 15 qualifying dates / 120 exact verified minutes remain the
initial thresholds; existing financial configuration can change them. There
is no month-end waiting or change to amounts/rounding/ledger ownership.

Migrations are additive and retain data; down migrations refuse retained lock,
media/policy/evidence history. Rollback requires reviewed recovery, not history
removal. Existing schema1–12 and financial records are unchanged. Provider
calls occur outside SQL transactions. Real LiveKit E2E remains NOT TESTED.

Sources: official [token revocation documentation](https://docs.livekit.io/frontends/reference/tokens-grants/),
[webhook events](https://docs.livekit.io/intro/basics/rooms-participants-tracks/webhooks-events/),
and pinned protocol/server SDK source in go.mod. These describe provider limits,
not proof of an actual configured deployment.

Source inspection follow-up: the official server's
[MediaTrackReceiver.SetMuted](https://github.com/livekit/livekit/blob/master/pkg/rtc/mediatrackreceiver.go)
updates mute state without establishing a usable durable mute-event coverage
contract for this backend. TrackInfo.Version is not accepted as continuity
proof. This source inspection is not evidence of a deployed server version.
