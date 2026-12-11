# Common error codes

Status: Step 4 implemented for review. Stable machine codes; clients branch on code, not message. HTTP mapping is centralized in `internal/platform/response`.

| Code | HTTP | Fixed public message |
| --- | --- | --- |
| `INVALID_REQUEST` | 400 | Invalid request |
| `INVALID_JSON` | 400 | Invalid JSON request |
| `UNSUPPORTED_MEDIA_TYPE` | 415 | Unsupported media type |
| `VALIDATION_FAILED` | 422 | Invalid request data |
| `UNAUTHENTICATED` | 401 | Authentication required |
| `FORBIDDEN` | 403 | Access forbidden |
| `NOT_FOUND` | 404 | Resource not found |
| `METHOD_NOT_ALLOWED` | 405 | Method not allowed |
| `CONFLICT` | 409 | Resource conflict |
| `PAYLOAD_TOO_LARGE` | 413 | Request body too large |
| `RATE_LIMITED` | 429 | Too many requests |
| `SERVICE_UNAVAILABLE` | 503 | Service temporarily unavailable |
| `REQUEST_TIMEOUT` | 504 | Request deadline exceeded |
| `INTERNAL_ERROR` | 500 | Internal server error |

INVALID_REQUEST includes nonobject/null JSON roots and nonoverflow body read failures. INVALID_JSON includes malformed/empty JSON, unknown struct fields, type mismatch, duplicate keys and trailing input. VALIDATION_FAILED covers explicit semantic field diagnostics. Unknown failures, invalid public metadata and serialization failure become INTERNAL_ERROR without raw causes or stacks. REQUEST_TIMEOUT is a cooperative context deadline before commitment; parent cancellation does not fabricate a timeout response.

405 preserves Allow; admission 503 includes Retry-After: 1. Callers returning 429 or other temporary failures must supply an appropriate Retry-After per operation policy. HEAD suppresses all bodies. Parser-level errors occur before this engine and may use different transport responses.

Auth/forbidden/conflict/rate-limit codes are common contracts only; no authentication, permission, business operation or rate-limit service is implemented. Field details use reviewed static metadata, lexical sorting/deduplication and at most 20 items. Financial success must only follow the authoritative commit.

Step 8 reuses existing registry entries rather than adding duplicate authentication errors: UNAUTHENTICATED for unknown identifier/wrong/no password, invalid/replayed Google proof or invalid/revoked bearer; FORBIDDEN for restrictions after valid proof/credentials; CONFLICT for alias uniqueness; VALIDATION_FAILED for malformed setup input; RATE_LIMITED with Retry-After:60; SERVICE_UNAVAILABLE for unavailable security state or missing Google audience. Raw provider/SQL/credential causes are never public. Success codes and projections are defined in identity.openapi.json.

## Step 9 reuse

No new error codes: strict JSON/unknown fields use INVALID_JSON (400), semantic/null/Unicode/pagination/catalog failures VALIDATION_FAILED (422), missing/expired/revoked session UNAUTHENTICATED (401), missing scoped authority/protected-owner changes FORBIDDEN (403), absent authorized target NOT_FOUND (404), uniqueness/reference/list-cap/bootstrap conflicts CONFLICT (409), per-account minute budget RATE_LIMITED (429, Retry-After: 60), unavailable security/audit storage SERVICE_UNAVAILABLE (503). Existing middleware cancellation mappings remain unchanged. Success codes: PROFILE_FETCHED, PROFILE_UPDATED, PERMISSIONS_FETCHED, USERS_FETCHED, USER_FETCHED, USER_PRIVATE_FETCHED, RESTRICTION_UPDATED, ROLES_FETCHED, ROLE_SAVED, ROLE_DELETED, ASSIGNMENTS_FETCHED, ASSIGNMENTS_UPDATED. See profiles.openapi.json.


## Financial batch

| Code | HTTP | Meaning |
| --- | --- | --- |
| FINANCIAL_CONFIGURATION_REQUIRED | 409 | No applicable enabled/supported explicit policy or review-only workflow configuration |
| INSUFFICIENT_DIAMONDS | 409 | Insufficient available diamonds for requested principal and fee |
| VERIFIED_ACTIVITY_UNAVAILABLE | 503 | Agency host cannot be authorized without trusted monthly activity |
| WITHDRAWAL_NOT_ELIGIBLE | 403 | Configured activity/balance/withdrawal eligibility requirement not satisfied |

Existing VALIDATION_FAILED covers invalid integer/range/min-max/transfer-period-limit inputs; CONFLICT covers fingerprint/version/state mismatches. Unavailable PostgreSQL/audit fails closed as SERVICE_UNAVAILABLE; no SQL/credential/provider details are returned. A successful review response reports settlement_status=not_configured, never paid or settled. Endpoint success/error DTOs and idempotency headers are in wallet.openapi.json.

Live/agency endpoints reuse registered VALIDATION_FAILED, UNAUTHENTICATED, FORBIDDEN, NOT_FOUND, CONFLICT, PAYLOAD_TOO_LARGE, RATE_LIMITED and SERVICE_UNAVAILABLE (plus the existing decoder/lifecycle error codes). No provider SDK/SQL error text is public. Successful stable codes: LIVE_COMMAND_ACCEPTED, LIVE_RESOURCE_FETCHED, LIVE_TOKEN_ISSUED, LIVE_EVENT_ACCEPTED, LIVE_RECONCILIATION_ACCEPTED. Accepted provider intent is not applied media state or financial settlement; live pending/retry semantics are in LIVE_AGENCY.md and live.openapi.json. Conflicting event IDs/command fingerprints/policy predecessors and occupied seats return CONFLICT; byte-bound webhook rejection returns PAYLOAD_TOO_LARGE; invalid signature returns UNAUTHENTICATED; provider recovery failures return SERVICE_UNAVAILABLE for explicit retry.

Delivery endpoints reuse existing stable VALIDATION_FAILED/INVALID_JSON/UNAUTHENTICATED/FORBIDDEN/NOT_FOUND/CONFLICT/RATE_LIMITED/SERVICE_UNAVAILABLE and Wallet financial codes; no provider error strings escape. Delivery outbox diagnostics (not HTTP authorization/financial codes) include PROVIDER_UNAVAILABLE, PROVIDER_REJECTED, RETRY_EXHAUSTED, INVALID_INTENT, INVALID_REGISTRATION, BINDING_OR_PREFERENCE_INACTIVE, ROOM_CLOSED, ROOM_SYNCHRONIZING and object/asset errors. Generic endpoint success is DELIVERY_REQUEST_COMPLETED; POST room gifts explicitly separates financial_status=committed from delivery_status=not_confirmed.

Consolidated discovery adds LIVE_LIST_RESTART_REQUIRED (409): the actor-bound list snapshot expired or a relevant revision/term boundary changed; restart with no cursor. Package purchase reuses FINANCIAL_CONFIGURATION_REQUIRED for missing/inactive authoritative pricing/accounting, INSUFFICIENT_DIAMONDS for available-fund failure, CONFLICT for version/fingerprint/term-quota conflicts, FORBIDDEN for protected powers/denials and SERVICE_UNAVAILABLE for unavailable authority. New generic success is CAPABILITY_RESOURCE_COMPLETED; a purchase reports financial_status=committed only after the atomic Wallet transaction commits, with immutable starts_at/expires_at (renewal may be scheduled). Migration diagnostics retain private inspection and print only safe operation/deadline/SQLSTATE categories.

Room/media extension reuses existing codes: FORBIDDEN for protected agency lock,
nonowner/cross-room and locked ordinary entry/token denial; CONFLICT for policy
predecessor or stale financial evidence; VALIDATION_FAILED for unsupported safety
configuration. LIVE_RESOURCE_FETCHED carries own `media-status` diagnostics;
LIVE_COMMAND_ACCEPTED lock results describe backend authority, not completed
physical provider enforcement. No new error-code alias is introduced.

Dynamic withdrawal methods reuse existing errors: VALIDATION_FAILED for schema/
receiver/limit/new-method omissions, CONFLICT for stale/disabled configuration or
mismatched retry, NOT_FOUND for missing method/withdrawal, FORBIDDEN for current
capability denial, FINANCIAL_CONFIGURATION_REQUIRED for unavailable receiver key.
No receiver values, configuration secrets or SQL details appear in errors.

Social reuses VALIDATION_FAILED (self, ID/range/privacy), CONFLICT (crossed/stale/
unauthorized request transition or mismatched idempotency payload), FORBIDDEN
(current block/target restriction/privacy), UNAUTHENTICATED (invalid/revoked/
restricted actor proof), NOT_FOUND (missing target), RATE_LIMITED (120/min, retry60s),
and SERVICE_UNAVAILABLE (unavailable authority). Success codes:
SOCIAL_RELATIONSHIP_FETCHED/UPDATED, SOCIAL_PRIVACY_FETCHED, SOCIAL_COUNTS_FETCHED,
SOCIAL_LIST_FETCHED. No internal SQL/actor proof leaks.

Messenger reuses existing errors; MESSENGER_REQUEST_COMPLETED is the only new
success code. VALIDATION_FAILED: bounds/self/marker/emoji; UNAUTHENTICATED: invalid
current actor proof; FORBIDDEN: current friendship/block/restriction or ownership/
attachment denial; NOT_FOUND: missing/nonparticipant/self-hidden resource; CONFLICT:
key mismatch/stale edit/deleted state; RATE_LIMITED: actor/send/backlog/admission
(Retry-After60s); SERVICE_UNAVAILABLE: unavailable authority/private storage. No
message body, object key, SQL or secret is echoed in errors/logs/push previews.

Calling isolated-test-only endpoints use CALL_REQUEST_COMPLETED and existing
VALIDATION_FAILED/UNAUTHENTICATED/FORBIDDEN/NOT_FOUND/CONFLICT/RATE_LIMITED/
SERVICE_UNAVAILABLE errors plus shared decode/body-limit errors. Conflict covers
state/device/idempotency mismatch; no call/provider credentials in errors. Contract:
contracts/openapi/calling.openapi.json;429 Retry-After60,503 Retry-After1.

Call pricing APIs retain CALL_REQUEST_COMPLETED for metadata/intent receipts;
status disabled/blocked_policy and financial_effect none never imply money success.
Wallet private-call interface returns FINANCIAL_CONFIGURATION_REQUIRED before balance
lookup; no invented insufficient-funds result. Stale/expired/used quote or key/CAS
mismatch409; foreign resource404/current privacy403. call_pricing.openapi.json.

Feed uses FEED_REQUEST_COMPLETED and standard validation/auth/NOT_FOUND/FORBIDDEN/
CONFLICT/RATE_LIMITED/SERVICE_UNAVAILABLE codes. Private/unavailable source hides the
wrapper; CAS/key conflicts409, unsupported emoji/depth/asset422.429 Retry-After60,
503 Retry-After1, JSON16KiB and authenticated private PNG proxy. feed.openapi.json.

Scheduled Events reuse VALIDATION_FAILED (strict action shape/time/media bounds),
UNAUTHENTICATED/FORBIDDEN (current account/session/Live/staff authority), NOT_FOUND
(protected event/non-disclosure), CONFLICT (stale revision/booking/capacity/overlap),
RATE_LIMITED (Retry-After60), SERVICE_UNAVAILABLE (Retry-After1). Successful event APIs
use EVENT_REQUEST_COMPLETED; categories/commands/lists use standard envelopes, and
lists use meta.pagination. No SQL/provider/private details in errors.

Effects reuse DELIVERY_REQUEST_COMPLETED and existing errors: validation for unsafe
metadata/assets, forbidden for current authority, conflict for stale versions/session/
disabled policy, rate-limited for bounded effect capacity (Retry-After60), unavailable
for dependencies (Retry-After1). No provider/SQL/internal credentials in responses.
