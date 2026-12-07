# ADR0025 — Isolated-test-only private calling

2026-12-07; owner-authorized backend batch. Baseline113c8ec is the local-only
Messenger checkpoint after scoped diff/secret checks. Calling remains uncommitted;
independent review pending. No deployment or infrastructure changes.

Calling owns migration23/session state, account slots, pinned participant devices,
room epochs, immutable evidence/events/closed duration segments, receipts and reports.
It composes existing Identity/Social pair authorization, Messenger conversation event
writes, Access audits and Delivery notifications/outbox/WSS/FCM. No new dependency,
job framework, financial writer, Agency classification rule or hidden media reader.

`PRIVATE_CALLS_ENABLED` defaults false. True requires environment test, LiveKit
configured, exact biho_live_test/biho_live_test_app database/role and explicit
PRIVATE_CALLS_TEST_ACK=biho_live_test. Constructor independently checks pool target.
There is no staging/production override. Schema is additive; rows do not enable use.
Paid rules, financial acceptance and actual mobile RTC acceptance require a later
owner-authorized batch before any production enablement.

Current mutual Messenger friendship, active accounts/installation/session and no
block either way are required at initiation, acceptance, grant/reconnect and ordinary
history/replay boundaries. Following/Agency role/global live-room privileges grant
nothing. Social block/friend-remove invokes Calling inside its sorted pair transaction
and immediately ends the matching call. Account/session/privacy changes are checked
again by tokens/provider handlers/recovery; remote cleanup is asynchronous. Participant
reports and selected-device hangup remain possible with a blocked/restricted peer;
actor restrictions always win. Staff needs explicit current `calls.terminate`, absent
from presets and package grants. Termination reason/request ID is audited; this
permission grants no conversation inspection, token or media powers.

State flow: ringing→accepted→connecting→connected↔reconnecting→terminal. Callee can
reject/busy while ringing; initiating caller can cancel. Ring deadline30s, provider
connect45s, reconnect20s, maximum age1h (config bounds enforced). Both verified ACTIVE
participants in the exact current room/SID establish connected; acceptance and room
creation do not. Provider events pass existing official signed raw-body verifier;
immutable event fingerprints deduplicate retries. Provider time ordering is per
participant; same-second ambiguity conservatively defers to authoritative snapshots.
Unexpected identity/kind/hidden participant/source/room SID or replacement participant
SID fails the call and queues room close. No automatic reopening of terminal state.

Sorted account SHARE locks then sorted Social transaction advisory locks serialize
participants across instances. Explicit audited staff actions include staff and both
participants in the existing sorted Access lock set. Account-unique slots enforce
one active call, including pending provider cleanup. First callee accept pins its
current session/installation; all other device accepts conflict. Caller device was
pinned at start. Other own devices can read authorized references, never mint tokens
or mutate the selected media leg. Session revocation ends rather than transfers a
call. Explicit reconnect rotates both identities and room epoch, retains selected
sessions, retires old rooms, maximum16 epochs/session. Retries return current state,
keys bind actor/operation/payload/session where relevant, no credentials in receipts.

The existing dispatcher claims private_call jobs with existing lease fences, retry
backoff and failed-job recovery. One bounded recovery hook processes one due session
per second, checks policy/deadlines and polls provider outside transactions. Queries
use indexed next_recovery_at and bounded<=16 rooms; fully closed expired quarantine
sessions get infinity recovery time. History uses (account,created_at,call_id) keysets,
max50, no COUNT. Start budget3/min plus existing Social actor120/min; strict JSON2048
bytes. No transaction spans provider RPC/signing. Revision/evidence-version and lease
fences reject stale snapshots; a late room creation schedules compensating cleanup.
Recovery throughput/revocation latency at fleet scale is not measured or guaranteed.

Rooms have opaque pc_ names, isolated call/epoch identity and max2 participants.
Tokens have opaque participant identities,30s TTL bounded by current selected session
expiry, subscribe plus microphone publication (audio) or microphone+camera (video).
Data publication, metadata update, screen share, metrics, room create/list/admin,
record/egress and agent powers are absent/false. This module issues no additional
participant credentials or recording/egress requests. Credentials are returned only
by no-store token endpoint, never events, history, logs, receipts or push. Worker
reaps retired/terminal rooms for15min after grants and again after retirement/end; known room absence releases slots.

Self-hosted LiveKit removal/permission changes do not invalidate previously issued
bearer tokens; reconnect tokens can refresh beyond original TTL. Backend denial,
room deletion/epoch rotation and bounded quarantine mitigate this, but do not prove
instant revocation or prevent all SFU auto-rejoin without trusted admission/revocation
support. See [official token guidance](https://docs.livekit.io/frontends/reference/tokens-grants/).
Do not enable production or claim strict RTC enforcement until controlled provider
and mobile acceptance establish the required deployment-specific guarantees.

Signals use existing versioned recipient inbox events (`call_event`: call_id,
actor_id,state,revision); conversation `call_updated` events carry call_id reference.
IDs/revisions are server-created, at-least-once, clients deduplicate and fetch current
snapshots. Block/friendship/account checks filter inbox/cursor/ACK/unread and offline
push resolution. Only still-current ringing recipient notifications produce generic
account_event offline push under existing opt-in/online suppression. No private content
or media credentials. Already-authorized delivered bytes cannot be retracted.

First media connection, closed observed segments, ended time/reason and call identity
are retained. Known disconnect intervals are excluded; snapshot gaps close at last
trusted observation. Duration is observed connection time, not proof of continuous
media playback/track delivery and never billable evidence. Terminal timestamps,
identity/type/pricing reference/duration are immutable. Future pricing reference is
reserved but CHECK NULL, billing_state disabled. No diamond/coin/fund/reservation
changes. No E2EE, recording, covert interception or private-media monitoring claim.

Down23 is allowed only without retained call/evidence/receipts/notifications/outbox or
termination grants. Retained data requires reviewed room/evidence/audit recovery;
rollback is not data erasure. No historical source/mobile behavior was invented.
