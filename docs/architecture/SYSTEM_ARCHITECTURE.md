# Greenfield System Architecture

Status: Architecture baseline for review, derived from current `AGENTS.md` and owner direction. No business service is implemented. Module boundaries below are proposed and require feature-specific requirements before implementation.

## System boundary and stack

Build one Go domain-driven modular monolith. Compose the same application services into `cmd/api`, later `cmd/worker`, and later `cmd/realtime` only when their steps require them. Independent process replicas do not imply independent domain implementations or database ownership. No Django runtime, inherited schema or legacy adapter is required.

Use net/http and Chi, PostgreSQL with pgx v5/pgxpool and sqlc, Goose migrations, Redis for suitable temporary state, River for durable jobs, Docker Compose for isolated development dependencies, OpenAPI, slog and useful bounded-cardinality OpenTelemetry/Prometheus signals. Add and pin each dependency when introduced after checking compatibility. Do not invent unverified dependency versions.

```mermaid
flowchart TD
    Client[Clients] --> Edge[Load balancer / TLS boundary]
    Edge --> API[Stateless Go API replicas]
    API --> Services[Application services and domain rules]
    Services --> Repositories[Module-owned repositories]
    Repositories --> PG[(PostgreSQL)]
    Services --> Cache[(Redis: cache / temporary presence)]
    PG --> Worker[Workers: outbox and durable jobs]
    Worker --> Providers[External providers]
    Worker --> RT[Future realtime delivery]
```

This shows intended data flow; no load balancer, worker, Redis or provider integration currently exists.

## Code organization and dependency direction

| Location | Responsibility |
| --- | --- |
| `cmd/` | Composition roots, lifecycle and process startup; no business rules |
| `internal/platform/` | Configuration, HTTP plumbing, logs, connections, telemetry and infrastructure clients |
| `internal/modules/<domain>/` | Domain rules, application use cases, consumer-defined interfaces, transports and infrastructure adapters |
| `internal/shared/` | Only small, proven cross-domain primitives; no shared mutable business state |
| `database/migrations/` | Reviewed fresh-schema Goose migrations |
| `database/queries/` | Explicit sqlc input SQL, organized by owning module when introduced |
| `contracts/` | Reviewed OpenAPI and versioned event schemas |
| `tests/` | Cross-module contracts, integration, regression and load scenarios |
| `deployments/` | Development/staging deployment configuration when authorized |

Dependency direction: transport → application service → domain and repository interfaces. Infrastructure adapters implement those interfaces. Domain logic imports no HTTP, SQL, Redis or provider SDK. Constructors inject dependencies; no service locator, mutable globals, generic repository framework or circular module imports. sqlc persistence types do not become public DTOs.

## Proposed domain ownership

| Domain boundary | Owns | Collaborates through |
| --- | --- | --- |
| Identity | Credentials, verified identity, access/refresh sessions and recovery | Authenticated principal and explicit authorization interfaces |
| Profiles/social | Profiles, relationships and blocks | Identity references and moderation decisions |
| Authorization/moderation | Scoped privileges, resource access policy, enforcement and sensitive-action audit | Consumer-specific permission decisions; distinct account, business, room and entitlement roles |
| Wallet | Monetary balances, holds, ledger, settlement, idempotency and financial recovery | Typed application commands with a single financial write owner |
| Commerce/entitlements | Catalog, gifts, memberships, effects, reseller and purchase eligibility | Server-resolved quotes/snapshots; Wallet-owned settlement |
| Agency/hosting | Agency/host classification and approved live-time rules | Identity and live-session facts; Wallet for payouts |
| Rooms/realtime | Room state, seats, ownership, immutable live-session identity and recovery | Auth/entitlement checks and versioned events; future media adapter |
| Engagement | Leaderboards, Gift Chain, Fireworks, Rocket and games if approved | Committed domain facts; Wallet for every monetary effect |
| Messaging/feed | Messages, content, visibility and approved audit/retention behavior | Membership, blocks and moderation policies |
| Operations | Notifications, support and analytics; scoped admin application use cases | Owning-domain services; no privileged direct balance writes |

These are candidate ownership boundaries, not a mandate to create all packages now. Split or consolidate after requirements establish cohesive invariants. Cross-module reads use narrow interfaces or deliberate read projections. One module cannot independently write another module's tables. Shared database availability does not authorize bypassing an owner.

## Transaction and financial boundary

PostgreSQL is authoritative. Wallet owns all spending and monetary writes, including admin, games, gifts and reseller operations. The initiating use case resolves catalog price, recipients, eligibility, session and approved commission configuration server-side.

For atomic cross-domain settlement, the owning application use case coordinates one pgx transaction through an explicit internal unit-of-work boundary. Modules participate using transaction-scoped repositories; no independently committed subtransaction or arbitrary SQL access to another owner's tables. Validate and lock relevant mutable state inside this transaction with a documented global lock order; eligibility reads requiring consistency must not race with role/catalog changes. The concrete coordinator and lock order must be reviewed per operation before code.

The same transaction commits debit/credit, balanced append-only ledger, operation state, scoped idempotency result, required entitlement/order state and outbox records. Financial uniqueness and constraints live in PostgreSQL. No external network call occurs while a database transaction is open. External payouts use a committed pending intent, an idempotent worker/provider request, and a reconciled terminal transition; provider timeouts are ambiguous outcomes requiring status recovery, not automatic duplicate payment.

Whole diamonds use checked int64 arithmetic; fractional rates use exact arithmetic with approved per-operation rounding. Wire types, limits, rates, taxes, role eligibility and rounding remain undecided. Holds, lifetime counters and spendable balances are separate concepts. Ledger corrections use compensating entries. Cache is never spending authority.

## Events, durable jobs and multi-instance correctness

Commit critical events to a transactional outbox. A dispatcher may deliver more than once; consumers deduplicate by event/operation reference and persist results atomically with effects. River provides durable jobs when introduced; specify retries, backoff/jitter, recovery ownership and failed-job inspection. Coordinate periodic jobs across replicas. Do not claim exactly-once delivery.

Events carry an event ID, version/type, aggregate/session ID, revision or stream sequence, UTC timestamp and minimal payload. Specify ordering per aggregate, not globally. Reconnect uses authorized snapshots and replay/revision checks; a room ID is not a live-session ID. Redis Pub/Sub can accelerate ephemeral delivery but provides no critical replay guarantee.

HTTP instances are stateless; sessions and idempotency survive process loss. Temporary connection maps are local only. Future realtime fanout must reach each instance serving authorized subscribers; test missed messages, duplicates, stale revisions and reconnection to another instance. No correctness dependency on sticky sessions, process-local scheduler locks or process-local financial deduplication.

## Resource and failure controls

One bounded pgxpool per process. Budget connections across maximum API, worker and realtime replicas plus migration/operations reserve against the PostgreSQL connection limit. Keep transactions short with timeouts/cancellation; measure pool wait and lock contention. Define pool sizes from measured workload and deployment budget, not arbitrary defaults.

Bound request bytes, query results, pagination, goroutines, work queues, outbound payloads and retries. Use explicit SQL projections, stable keyset orderings and indexes derived from predicates/joins. No per-row provider calls or unbounded default counts. Profile before optimizing; p95 ≤200 ms is a target, not a measured result.

Cache keys are versioned with TTL/invalidation after commit and stampede control. Cache outage falls back only where correct and bounded; coordination/authorization failure must not become fail-open privilege or double spending. Separate evictable cache from coordination needs. Apply backpressure when workers or clients are slow.

Liveness measures process viability; readiness measures ability to serve required work and becomes false during draining. Dependency failures must not trigger restart storms via liveness. Shutdown stops admission, drains bounded work and safely relinquishes jobs/connections; committed pending work remains recoverable.

## Security and observability

Validate identity server-side; use short-lived access tokens and rotating/revocable refresh sessions under a reviewed policy. Session revocation semantics and provider selection require identity design. Derive actor identity from authenticated context. Deny resource access by default, enforce ownership/scoped admin permissions and audit sensitive actions.

Use TLS at the approved edge and trusted proxy configuration, least-privilege credentials, secret injection, upload validation and provider signature/replay checks over required raw bytes. Never log tokens, credentials, raw sensitive payloads or private profile data. Request IDs must be bounded/validated and are correlation values, not authorization.

Measure latency percentiles, throughput/errors, SQL count/time/rows, CPU/RSS/allocations, pool wait, network bytes, queue age/depth, outbox lag and reconciliation failures. Labels must have bounded cardinality; user IDs, room IDs and request IDs do not become metric labels. Keep telemetry access restricted.

## Deferred seams and unresolved decisions

Document future ports for media token issuance, room operations, node health and cluster registry; create no speculative interfaces/packages yet. No LiveKit SDK/configuration, SFU routing, server provisioning or admin registration implementation belongs to this step.

Before feature implementation, approve identifier/wire amount types, role policies, financial rules, session lifetimes, retention/privacy requirements, provider contracts, availability objectives and expected workloads. See the feature matrix, database design, API standards and testing strategy. Reference source gaps block affected business decisions, not foundation work.

## Step 8 implementation boundary

Identity is the first business module: HTTP DTOs -> identity application services/rules -> small Store/Repository/GoogleVerifier/PasswordHasher boundaries -> generated PostgreSQL repository and bounded Google/Argon2 adapters. API composition injects one repository/service and registers only authorized identity routes using the existing router extension. Authentication has no Redis dependency; no in-memory revocation/rate state. Existing HTTP drain closes optional cache then PostgreSQL. Schema checks are read-only; migrations remain explicit. See IDENTITY_AUTH.md and ADR 0008. Other module boundaries remain proposed/deferred.

## Step 9 profile and authorization modules

Profiles owns app.profiles and its editable fields. Identity owns authentication, aliases, contact email, restrictions and sessions; its generated profile read projection preserves /identity/me without duplicate writable profile columns. Transaction-scoped profile initialization is composed by Identity's infrastructure on signup only. Access owns protected authority, custom staff roles/assignments and append-only audit. Its application service coordinates module-owned profile and Identity security adapters in one bounded PostgreSQL transaction. See PROFILES_AUTHORIZATION.md and ADR 0009 for concrete dependencies, locking, scope and limitations. Redis has no authorization role.


## Financial modules

Wallet is the single diamond write owner; its PostgreSQL adapter reuses Access's existing authoritative transaction/advisory lock and Identity-owned account checks. A narrow Wallet-owned transaction initializer supports atomic Google signup without a circular import. Pure agency activity calculation accepts only an injected trusted source, collected before financial locks and revalidated against current policy/association/period before reservation. Runtime collection and payout providers remain unavailable; no LiveKit, Redis authority, new background service or second balance writer is introduced. See FINANCIAL_ENGINE.md / AGENCY_ACTIVITY.md and wallet.openapi.json.

## Authorized LiveKit / agency batch (2026-11-25)

Owner request at baseline 645c75c authorizes live-room management, agency workflows and verified activity. Detailed boundaries, safe recovery and limits are in [LIVE_AGENCY.md](LIVE_AGENCY.md) and ADR 0012. The live application uses provider interfaces and PostgreSQL-backed state; the existing pure agency calculator and single Wallet Engine remain owners of eligibility calculation and financial writes. LiveKit performs media transport. Clustering/provisioning, frontend/UI and unrelated business modules remain deferred. Review and real provider E2E remain separate gates.

## Authorized delivery extension

The c749cec owner batch adds delivery contracts/application adapters and a separately owned cmd/worker for gift data, push and asset GC outboxes. Wallet alone posts finances; Live resolves room eligibility; Profile alone attaches avatar URLs; Identity owns sessions/restrictions and atomically invokes binding/notification effects. The API imports only S3 provider code; Firebase initializes in the worker. No network/image work holds financial or authority transactions. See ADR 0014 / DELIVERY_BATCH.md for ordering, leases, bounds, private-media configuration and explicit real-provider/review gates.

## Consolidated capability/package extension

ADR0015 extends Access as the one PostgreSQL-authoritative capability resolver; Live consumes scoped decisions and owns room/member/provider effects. Packages owns catalog/version/entitlement writes; its small activation adapter binds to Wallet's transaction. Wallet alone owns financial purchase posting, conserved ledger and immutable platform profit. No parallel permission engine, balance cache or financial writer is added. The existing worker now owns bounded live privilege recovery/fenced provider intent drain alongside its delivery dispatcher; all provider I/O follows transaction completion. See CONSOLIDATED_BATCH_VERIFICATION.md for actual checks and remaining independent/E2E/load gates.

ADR0016 adds same-key shared locking only for narrow Access read projections, with shared installation/account row locks and explicit read-committed authority checks. Generic mutation/SQL, Wallet, discovery snapshots, provider/worker and uncertain boundaries stay exclusive; no lock upgrade or key change. Phase1 classification/paired evidence: AUTHORIZATION_LOCK_PHASE1.md.

Personal realtime (ADR0021): optional first-frame authenticated WSS in cmd/api;
Delivery-owned durable inbox and worker fanout/FCM remain PostgreSQL-backed. Short
current Identity reads precede private output; cross-instance user/install limits
and own presence use database leases. PostgreSQL polling is the correctness path
with Redis absent. Room comments/gifts/media remain LiveKit; no app-wide business
command socket. Hijacked connections drain before shared pool shutdown.

Dynamic methods (ADR0022) extend the existing Wallet service/financial guard and
single writer. Method versions and private receiver snapshots share the reservation
transaction. Only specific audited reviewers decrypt; lists/retry remain masked.
Media validation/storage and Delivery/WS withdrawal events remain existing owners.
No external payout adapter, second ledger, event bus or infrastructure component.

Social (ADR0023) owns canonical friendship requests, directional follow/block
edges, privacy and own-user projections. It reuses current Identity security
primitives, the shared bounded PostgreSQL pool and private Realtime presence;
Delivery retains inbox/outbox/FCM ownership. No background Social worker, Redis
requirement, process-local relationship state, financial writer or Live-room ban
is added. Existing Live seat invitations check the shared block projection while
holding current actor/target authorization locks. See social.openapi.json and
SOCIAL_VERIFICATION.md for scope and actual acceptance evidence.

Messenger Phase1 composes Social-owned Identity/pair authorization, Media private
image processing/authorized proxy, Package effective projections and the existing
personal Realtime/Delivery inbox/outbox/gateway/FCM. Only a bounded optional typing
snapshot callback extends the existing gateway. Durable messages/receipts/events
live in PostgreSQL, not socket memory; ephemeral typing uses expiring UNLOGGED rows.
No new queue, subscriber framework, Redis dependency, financial writer or staff
private-content access. ADR0024 and MESSENGER_VERIFICATION.md define exact gates.

Private calling is a test-gated module composing Messenger/Social current authorization,
existing LiveKit adapter and signed webhook ingress, Access audits and Delivery durable
outbox/inbox/WSS/FCM. No new transport/queue/financial writer. ADR0025 describes
state/locks/provider recovery and self-hosted token revocation limits. Production
enablement, paid calling and actual mobile RTC acceptance remain deferred.

Social Feed Phase1 owns posts/reposts, reactions/comments, private image references,
hides/reports/mentions and content audit. It composes existing Social/Identity current
authority, Media private validation/proxy and Delivery/inbox/WSS/FCM. No Messenger/
Wallet data ownership, new event engine or ML. ADR0027/FEED_VERIFICATION.md.
