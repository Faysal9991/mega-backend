# Private calling implementation plan
Baseline113c8ec; completed Messenger-only checkpoint committed locally after scope/secret/diff checks. No new calling commit/push/deploy.
1. Isolated-test-only admission flag (production/staging forbidden), explicit state machine and no financial writes. Reuse Messenger/Social current friendship/block/session gates; independent of Agency classifications.
2. Migration23/sqlc: call/session, unique account slots, pinned devices, room epochs, immutable events/evidence, observed media segments, command receipts/reports. Existing notification/outbox/WSS/FCM only. Default-deny audited calls.terminate.
3. Reuse LiveKit adapter/raw-body verifier. Opaque max2 rooms, source-restricted short bearer tokens, current authorization before/after signing. Trusted joins/snapshots only establish connection; no acceptance-as-media proof. Rotate epochs on explicit reconnect, close/quarantine old rooms; document self-host revocation limitations.
4. Existing dispatcher gets one bounded private-call handler/recovery hook. All network calls outside transactions; durable retries/fencing and bounded deadline recovery.
5. Focused unit/token/API and isolated two-instance PG/provider failure/signaling tests; one final verification pass, one concise report. Historical403/503/fixture timeouts UNRESOLVED, no investigation; independent review pending; Android/iOS playback not claimed.

Completed implementation and final verification evidence: CALLING_VERIFICATION.md.
New calling tests PASS; existing Messenger/Delivery regression failures remain
UNRESOLVED without investigation. Independent review and actual RTC acceptance pending.
