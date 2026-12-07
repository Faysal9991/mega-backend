# Social — focused verification

2026-12-07; baseline/HEAD ade513d, initially clean. Withdrawal Methods was already
committed; no checkpoint needed. SOC-001/SOC-002/PRS-002/NTF-004 implemented;
independent review pending. No new batch commit, push, deployment or infrastructure.

Scope: new Social domain/SQL/API, migration21/sqlc, API composition, existing
Delivery generic push and block-aware Live seat invitation notices. Contracts,
ADR0023, roadmap, rules/permissions, architecture and coverage matrix updated.
Generated existing-module model additions follow the shared sqlc schema input;
no existing financial business writer or migrations1–20 changed.

PASS — `go build ./...`; `go test -count=1 ./...`; `go test -race -count=1 ./...`;
`go vet ./...`; integration-tag vet; `make check-generated`; `go mod verify`;
all eight `contracts/openapi/validate_*.py` validators, format/diff checks and
non-disclosing comparisons against ignored .env secrets/private-key/AWS markers.
.env remains ignored/untracked; staging empty and HEAD unchanged. After the final
scoped storage-error classification correction, Social race tests passed again;
no unrelated full suite repeated. Final scoped integration-tag vet also passed. Actual PostgreSQL-backed HTTP envelopes also
pass validate_social.py with the captured temporary response fixtures.

PASS — isolated migration20→21, unused down/up, idempotent upgrade, retained-state
rollback refusal and narrow counter/audit/notification privileges. Existing
DispatcherInflightShutdownRecovery passed with race using the existing adapter.

PASS — Social business assertions in the first final race run: two independent
pools, duplicate/crossed/stale requests, accept/block/follow/remove races, follow
independence/counts/cursors, private/consented online friends, actual HTTP/auth,
recipient replay isolation, generic fake-FCM failure/retry, restrictions/revocation,
hard deletion, preserved block audit and rate limits. Fourteen financial tables
were byte-for-byte unchanged (SHA256
`44f0b6e3a9b65a7926a72856a109a7b5415c4817a2a6a1d4947f41b47b547fb8`).
That invocation FAILED its final fixture-residue check: notification retention had
pruned expired inbox rows before cleanup could find their push intents. Cleanup
now selects exact tracked installation IDs. Opt-in manifest recovery passed5.44s
with zero residue; the corrected affected Social race invocation PASSED263.40s,
including zero tracked fixture residue and the same financial hash. Only this
affected scenario was repeated. The separate focused unfollow/bilateral-block race check PASSED47.59s: friendship
and reverse follow survive own unfollow/retry; own block lists stay isolated and
unblocking one direction cannot bypass the remaining block or restore edges.

Development findings: synthetic Identity fixtures required Profiles rows and
explicit session removal before synthetic hard deletion; existing Identity FKs
were preserved. Concurrent Social requests against the remote fixture exceeded
the initial5s transaction budget; production uses a bounded8s, tests explicitly30s.
This is not production latency evidence. Initial tool runs required Go cache/
network access and a temporary Python validator environment. Missing credentials,
SQL internals and secret values were never printed. Storage failures now remain
503, distinct from invalid/revoked proof401. These findings do not diagnose any
historical403/503 or fixture timeout.

Privacy/business choices: request/presence defaults nobody/nobody; own graph/counts
only, consented friends-only online IDs; explicit request-generation acceptance,
no implicit crossed acceptance or follow. Block removes conflicts and suppresses
authored personal notices; unblock restores nothing. Restricted peers remain in
own follow totals but are omitted from eligible lists. Audit retains opaque IDs
after account deletion. Prior authorless invitations cannot be attributed; no
historical author is fabricated. Already-authorized network bytes cannot retract.

UNRESOLVED — historical403/503/fixture timeouts retained, uninvestigated. Independent
review pending. NOT TESTED — production/fleet/load/RAM/p95/p99, physical clients,
real-device FCM, unrelated long PostgreSQL suites. No measured speedup or production
readiness claim. Next gate: owner review/independent review and separately approved
external acceptance; stop at this Social batch.
