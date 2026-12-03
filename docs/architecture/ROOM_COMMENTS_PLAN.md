# Live Room Comments — focused implementation plan

2026-12-03. Baseline3976374; clean worktree at start. Previous Package/SVGA
batch is separately committed. No commit/push/deploy is authorized for this batch.

## Source findings and permission acceptance gate

Live owns room/session membership and current restrictions. Access owns current
capabilities, scoped room policy and protected-target rules. Packages provides
one transaction-bound current visual resolver. Delivery owns fenced durable
outbox claims, retries and existing reliable LiveKit SendData. Client join tokens
and UpdateParticipant already explicitly deny canPublishData. Preserve gift data
and its existing topic; do not accept client data as comment authority.

There is no current comment capability or independent comment-mute state. Owner
clarification was obtained before permission-sensitive implementation:
- Reuse participant.mute for comment mute and participant.kick for deletion, or
  introduce explicitly assigned comment capabilities with default deny?
- Keep comment mute independent of microphone mute, or make either suppress text?
AGENTS.md section2 requires ambiguous permission rules to be escalated; section7
requires explicit authorization without silent privilege expansion. These questions were answered explicitly: dedicated default-deny moderation
capabilities and independent comment mute are the approved rules.

## Implementation sequence

1. Extend existing reliable RoomService adapter with bounded versioned comment
   publication, preserving existing gift behavior. No provider call in a DB tx.
2. After permission decisions, add additive migration17 and sqlc queries for
   session-bound comments, tombstones, comment mutes, actor/request idempotency,
   configurable database quotas and bounded recent history/retention. Never edit
   migrations1–16. Guard rollback against retained history.
3. Authenticate and authorize each write/replay at the existing shared boundary;
   recheck active account, global bans, room/session/current membership, entry
   restrictions, comment mute and selected permission policy. Lock room sequence
   deterministically; transact event, idempotency, audit and outbox together.
4. Resolve only approved active frame/comment/bubble/badge references through the
   package-owned resolver. Filter categories; no binary or caller styling. Keep
   render metadata small and make benefit expiration explicit. Preserve Unicode
   Bengali/emoji; validate bytes, codepoints, controls and strict DTO properties.
5. Extend Delivery dispatcher/topic claim and worker wiring with per-session
   sequence coordination so concurrent workers cannot intentionally claim later
   events ahead of pending earlier ones. Handle expired leases and poison events;
   clients deduplicate event IDs and use sequence/history for reconnect. Transport
   remains at-least-once, with duplicate/reorder recovery, never exactly-once.
6. Add submit/history/delete/mute routes, schemas, code registry entries where
   needed, bounded pagination and safe errors. History must authorize membership
   and current session and preserve moderation tombstones without deleted text.
7. Focused unit/API/PG two-instance/provider-failure/idempotency/moderation/visual
   acceptance, then one final build/unit/race/vet/sqlc/OpenAPI/affected PG set and
   diff/credential checks. Only acknowledged existing isolated DB; no overlapping
   mutation suites. Compare cleanup and financial receipts. Independent review
   remains pending; original unrelated availability evidence stays unresolved.

No app-wide socket, messenger/feed/game, UI, Garage provisioning or infrastructure
change. Real provider checks use only an already approved isolated target and
synthetic records, with scoped cleanup. No required-media evidence fabricated.

Owner accepted dedicated room.comment.mute/delete, default deny for all staff
presets, non-package-safe, existing protected App Owner preserved. Comment mute
is independent of microphone state. ADR0020 records exact implementation bounds.
A reproducible runtime42501 in outbox expiry required additive migration18 with
a narrowly scoped helper; applied17 and previous migrations were preserved.

Completion: schema18 and all six cohesive PG/race scenarios PASS, including late
tombstone replay/private-event guards; real isolated reliable SendData smoke PASS
with owned room cleanup. Final24-table audit: original19 full-row receipts match,
all five comment tables empty, eleven financial fingerprints unchanged and no
ledger differences. Final build/unit/race/vet/sqlc/OpenAPI and credential/diff
evidence in the single report. Independent review and prior external/availability
gates remain; no commit/push/deploy. Stop at this batch.
