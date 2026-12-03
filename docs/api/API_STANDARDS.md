# API Standards

Status: Step 4 common foundation scoped review complete at c875d876; Step 5 operational probes implemented for review. Common OpenAPI schemas exist in `contracts/openapi/common.openapi.json`; paths remain empty. No business endpoint exists. Operational health routes are defined separately in operational.openapi.json. Examples illustrate shapes, not approved profile functionality.

New APIs use `/api/v1/` independently of old routes. Resource names, methods, trailing-slash behavior, authentication, authorization and request/response schemas must be reviewed in OpenAPI before each endpoint is implemented. No legacy adapters or dual versions are planned. Provider callbacks retain their externally required protocol and raw-body signature semantics.

Success shape:

```json
{"success":true,"code":"PROFILE_FETCHED","data":{},"request_id":"..."}
```

Error shape:

```json
{"success":false,"code":"VALIDATION_FAILED","message":"Invalid request data","error":{"fields":[{"field":"amount","code":"INVALID_AMOUNT","message":"Must be positive"}]},"request_id":"..."}
```

Clients branch on stable machine-readable codes; optional messages are human-readable. Use snake_case fields and UTC RFC3339 timestamps. Empty collections are `[]`. Define optional versus null deliberately. List responses add `meta.pagination` containing `limit`, `next_cursor` and `has_more`; specify cursor type, terminal cursor representation, stable ordering and maximum limit per endpoint.

IDs and amount wire types remain open decisions. Whole-diamond arithmetic is int64 internally, but JavaScript numeric precision requires explicit wire consideration. Do not silently choose a JSON number or string for identifiers or amounts. Document exact units, ranges and fractional representation before financial contracts.

Use 200/201/202/204 appropriately; 204 has no body. A pending financial intent must not be returned as settled. Define 400/401/403/404/409/422/429/500/503 semantics per operation; document 404 concealment policy where needed. Set Retry-After where appropriate. The common registry is defined in [ERROR_CODES.md](ERROR_CODES.md), including 405, 413, 415 and cooperative 504 semantics.

Central response/error/validation helpers must avoid SQL, stack traces and secrets. DTOs are separate from persistence models. Enforce bounded body size, types, ranges, unknown-field policy and pagination; for new JSON DTOs default to rejecting unknown fields unless the reviewed contract allows them. Preserve required provider payloads. Derive actor identity from authenticated context; authorize every resource/action.

Use `X-Request-ID` for the bounded, validated correlation ID and echo it in body-bearing responses; generate one when absent/invalid. Define header validation and trust-proxy policy during HTTP foundation. Never use the ID as an authorization or idempotency key.

Financial endpoints require actor/operation-scoped idempotency keys and canonical request fingerprints. Exact header/key limits and retry response semantics require endpoint review. Same key with a different payload is a conflict; retrying a committed request returns its recorded outcome. Cancellation and timeout are not evidence that settlement did not commit.

OpenAPI schemas and fixtures must cover success, validation, unauthenticated, forbidden, not-found, conflict, throttling and infrastructure failures as applicable. Common fixtures are tested against writer output and validated separately against common schemas. Endpoint-specific implementation and contract verification require later authorization. Do not add placeholder business routes now.

## Step 4 executable policies

Use `response.Writer`, `apperror.Error`, `validation.Decoder`/`Result` and shared `requestmeta` correlation. HTTP mapping belongs only to `response`; unknown failures use fixed INTERNAL_ERROR. Never serialize or log wrapped causes. Field errors are static, bounded to 20, sorted by field/code/message and deduplicated. A syntax guard cannot detect secrets in arbitrary strings; no input-derived messages are allowed.

Use `response.List[T]` on collection DTO fields to encode nil as []; optional/null scalar fields require explicit endpoint decisions. 200/201/202 envelopes are compact pre-commit JSON capped at 1 MiB including newline; handlers must also bound DTOs because encoding/json may allocate internally. 204 has no body or content type/length. HEAD has the equivalent content length and no bytes. Writing after commitment is rejected; write failure is terminal without a second response. Informational status, Flush, partial-panic abort, Allow, Retry-After and cancellation behavior are preserved.

Decode using the validated body limit (or a tighter endpoint budget). Require application/json with optional charset=utf-8, parsed with mime.ParseMediaType; unsupported media/parameters/encodings are 415. The root must be an object struct DTO. Reject empty/malformed/unknown-field/multiple-document/trailing-garbage JSON; body overflow, including chunked reads, is 413. Numeric interface values use json.Number. Exact-case enforcement is not claimed: encoding/json matches struct fields case insensitively. Reject duplicates at every object level, including escaped and Unicode simple-fold/case equivalents. Plain DTOs must not use custom nested decoders to bypass strict validation. Null/coercion semantics otherwise follow encoding/json; semantic checks remain explicit. See [engine architecture](../architecture/API_RESPONSE_ENGINE.md) for full bounds and caveats.

Pagination metadata uses limit 1–1000 (operation contracts must choose an appropriate maximum), next_cursor as opaque string/null, and has_more as boolean. Continuing pages require a nonempty cursor, at most 1024 UTF-8 bytes, without controls or whitespace; terminal pages require next_cursor=null and has_more=false. No total counts or cursor engine are introduced. Identifier/amount wire types remain unresolved for future operation contracts.

## Operational probe exception (Step 5)

GET/HEAD /health/live and /health/ready sit outside the business /api/v1 namespace and use the same envelope/header/error helpers. Success codes are HEALTH_LIVE and HEALTH_READY with data {}; unready is SERVICE_UNAVAILABLE/503 with Retry-After: 1. Every application-level probe response sets Cache-Control: no-store; HEAD has no body and the equivalent GET length. Only GET/HEAD are registered; unsupported methods return 405 with Allow: GET, HEAD. Parser-level failures precede middleware. No credentials or dependency diagnostics are exposed. See HEALTH_READINESS.md and operational.openapi.json for lifecycle guarantees and limits.

Step 8 adds only the routes in contracts/openapi/identity.openapi.json and docs/architecture/IDENTITY_AUTH.md. Bearer sessions require X-Installation-ID; protected requests consult PostgreSQL. Authentication responses use no-store and existing safe envelopes. Phone aliases are always unverified. Optional empty/null alias inputs mean unchanged, never removal; at least one nonempty alias is required. Password proof/current-password alternatives are mutually exclusive. Password input lengths are UTF-8 byte limits (JSON Schema lengths count characters); no password trimming. Installation/account IDs are 32 lowercase hex; bearer/proof/challenge tokens are 256-bit opaque base64url; only hashes persist. No legacy compatibility endpoints.

## Step 9 profiles/scoped administration

Concrete new paths and strict DTOs are in contracts/openapi/profiles.openapi.json. Every request uses a live Bearer token bound by X-Installation-ID; all responses are no-store with existing envelopes/request IDs/error mappings. Public profile data has account_id, display_name, bio, avatar_url as non-null core strings (empty allowed), plus optional server-resolved package_visuals when nonempty (ADR0018). Directory defaults to 20 and caps at 100; meta.pagination uses last ID as next_cursor and an empty string on the final page. PATCH preserves omissions, rejects null/unknown fields and applies field-level atomic updates. Profile fields use code-point bounds and explicit x-utf8-byte-length assertions, implemented by validate_profiles.py. Existing /identity/me shape is unchanged. Rate budget is 120 authenticated profile/admin operations per account per PostgreSQL minute; 429 includes Retry-After: 60.


## Authorized financial contracts

`wallet.openapi.json` documents whole-diamond int64 JSON integer amounts, UTC timestamps, opaque lower-hex resource IDs, and strict actor-free request DTOs. Financial lists use maximum50 immutable-ID keysets (default20), no counts; histories omit policy/posting expansion until an owned detail is requested. Every write needs an actor/operation-scoped Idempotency-Key (1–64 safe ASCII characters), canonical fingerprint and current request correlation. Repeat keys return prior immutable outcomes; changed payloads conflict. Provider settlement is always not_configured for current withdrawals, including approved reviews. Supported policy choices must be explicit; snapshots and stored outcomes retain exact integers without float64 decoding. Financial policy/association dates use PostgreSQL UTC microsecond precision. Access/profile standard envelopes/error/request IDs and central shared response budget remain intact.

## Live rooms and agencies

`contracts/openapi/live.openapi.json` specifies mobile, scoped admin and provider-webhook routes under `/api/v1`. Strict per-action DTOs reject caller actor/owner/duration/price fields. Account IDs and room/session/application/policy IDs are 32 lowercase hex characters; provider SIDs/event IDs are separate bounded opaque strings. Idempotency-Key is required for mutations except independently retryable token/reconciliation/provider callbacks. UTC RFC3339 timestamps and explicit null end times preserve incomplete evidence. Lists use limit 1–50 plus keyset cursor. Command results carry the accepted projection plus optional durable operation identity and provider_state=pending/synchronized; read room state before treating a transition as applied. Admin close is scoped even when the caller owns that room. Mobile token responses expose only token, public WSS origin, TTL and session identity. Signed provider callbacks retain raw-body verification semantics and use neither user tokens nor installation headers.

Delivery batch contracts are in delivery.openapi.json, fixtures/delivery*.json and validate_delivery.py. New request DTOs opt into canonical snake_case keys; older decoding behavior is retained. Delivery JSON bodies cap at32 KiB and lists at50. int64 prices/quantities are exact JSON integers with overflow checks. Live-gift success reports committed finances and unconfirmed delivery; history exposes provider acceptance separately from receipt. Presigned upload URLs are short-lived secrets for one server-owned private key and must not be logged. Token registration returns only an acknowledgment. Banner/animated-file uploads are unsupported; optional null catalog reference/description fields clear them deliberately.

Consolidated capabilities/package APIs use the existing envelopes, strict canonical snake_case/non-null command decoding, bounded50-item lists and safe scoped admin DTOs. Current powers, package administration, purchases/immutable periods, direct overrides, global moderation and actual ranked discovery are in capabilities.openapi.json and the extended live/wallet contracts. Financial/admin package commands require a single actor/operation-bound Idempotency-Key; read/policy CAS/direct override and staff preset creation retain their documented semantics. Existing Live command zero-field fingerprints remain stable. New room projection fields are additive; older immutable command outcomes may omit them. /rooms now uses opaque actor-bound priority/snapshot cursors; clients restart on LIVE_LIST_RESTART_REQUIRED (409) instead of assuming stable ordering through priority/visibility/time changes. No frontend or legacy adapter was added.

Room lock/media extension (ADR0017): POST `/api/v1/rooms/{id}/lock` and `/unlock`
require Idempotency-Key plus reason; GET `/api/v1/rooms/{id}/media-status` returns
own diagnostic warning state. Existing protected `/admin/live-policies` adds
strict `safety.lock`, `safety.audio`, `safety.video` configuration; omitted safety
preserves the prior effective version. Current Room projections include locked,
lock_actor_id, lock_changed_at and lock_revision. Historical command outcomes
may omit additive fields. Lock denial uses FORBIDDEN; policy CAS uses CONFLICT;
malformed/unsupported policy uses VALIDATION_FAILED; pending provider state is
never proof of physical admission enforcement. See live.openapi.json and ADR0017.


ADR0018 extends capabilities/delivery/profile contracts with PUT/GET
`/admin/packages/{id}/visuals`, visual history, grant extensions/revocations/history,
own grant history and effective identity/profile package-visual resources.
Existing POST package entitlements creates admin_grant; optional grant object
contains starts_at/duration_days. Extensions require previous_operation_id plus
duration_days; publishing visuals uses previous_version_id plus the full desired
optional visual map/color/priority. Existing reason/idempotency/request-ID/no-store
and safe error codes remain. New profile detail/update package_visuals is optional
and omitted when empty; directory responses may omit it. Approved asset references
carry format, immutable asset/visual versions, valid_until, dimensions and animation
metadata; clients refresh entitlement selection and cache only approved binaries.
ADR0019 adds only strict svga-2x-bitmap-v1 to package MIME/purpose contracts,
including vehicles and supported transparent overlays. Unsupported SVGA profiles
return validation failure; private pending intent never implies approval.
Approved metadata includes processing_profile, fps, embedded_images, decoded_pixels
and overlay_eligible. transparent reports alpha capability, not guaranteed
per-frame composite holes. Endpoint-specific DTOs reject unsupported properties
even when empty. Explicit zero starts_at fails validation; absent means immediate.
Stored idempotent outcomes preserve exact int64 tokens. See ADR0018/0019 for
playback requirements; no Live Comment transport is exposed.


Live Comments: POST/GET `/rooms/{id}/comments`, DELETE
`/rooms/{id}/comments/{target}`, PUT `/rooms/{id}/comment-mutes/{target}` under
/api/v1. Every operation binds explicit current session_id. Writes require
1–64-character printable ASCII Idempotency-Key; moderation requires reason.
Accepted mutation202 uses LIVE_COMMAND_ACCEPTED; history200 uses
LIVE_RESOURCE_FETCHED with standard meta.pagination and decimal sequence cursor.
Dedicated strict DTO/event schemas in live.openapi.json; ADR0020 defines limits,
privacy, retention and recovery. No new error code: existing401/403/409/422/429/503
and safe envelopes apply. Event sequence is an int64 decimal string, never float.
