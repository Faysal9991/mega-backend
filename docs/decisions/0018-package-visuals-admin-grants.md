# ADR 0018 — Package visuals and isolated administrative grants

Status: owner-authorized backend batch, 2026-12-01; independent review pending.
Baseline 0b40753 plus preserved Room Lock/Agency Media edits. New owner request
supersedes previous image-only/visual deferrals only for this batch. No legacy
source or Flutter compatibility is assumed.

## Existing owners and new state

Reuse Packages, Delivery/Media, Access and Wallet. Migration15 is additive;
original migrations1–14 and all financial tables/history are preserved. Media
keeps its private intent/claim/READY/GC lifecycle, quotas, bounded two processors,
checksums, object preconditions, fencing and server-generated keys. Network calls
and image decoding occur outside transactions. Only approved objects are public.
New package assets retain account owner/target and add a package FK; attachment
requires READY, exact purpose, package and uploading administrator ownership,
packages.manage and media.manage. Another administrator uploads their own asset
to replace it; no arbitrary key or imported original URL is accepted.

Visual versions and normalized asset references are immutable; the current head
uses predecessor CAS. Full replacement is explicit: omit a category/remove its
map entry to clear it. All fields are optional; priorities default0 and colors
canonicalize to uppercase #RRGGBB. Historical visual references are retained by
existing GC, so replacement does not erase history. Archive/retention policy is a
future gate; the existing100-assets/admin quota remains. No binaries in SQL.

Each category chooses highest visual priority then smallest immutable package
ID. Categories include logo, profile_frame, comment_frame, chat_bubble_frame,
badge, entrance, vehicle and independent bubble_color. A missing category falls
back to another eligible package. A single bounded SQL projection checks current
active package configuration, active account, starts_at <= statement_timestamp()
< expires_at and absence of revocation; no job/cache authorizes a benefit.
Current visual versions affect subscribers without modifying purchased snapshots.
Historical badge_asset_id/entrance_asset_id definition fields remain readable/writable
under their prior rules; the new visual head is authoritative for the new resolver,
and no old purchase snapshot is backfilled or rewritten. Existing gift animation
URL formats remain unchanged; unvalidated SVGA remote references are not added.
Profile detail/update uses the same package-owned read adapter in its existing
authorized transaction; optional package_visuals is omitted when empty. Directory
lists stay compact and may omit visuals; identity/profile visual resources resolve
on demand. No per-row remote calls or directory N+1 queries are introduced.
The existing shared authorization gate stays intact; profile detail adds one
bounded SQL read, so old query-count measurements are historical, not new results.

## Raster profile package-raster-v1

Actual bytes, not filename or MIME alone, determine acceptance. Existing PNG
validation limits input2MiB, dimensions4096, decoded4 million pixels; output
preserves alpha and bounds main1024px/8MiB and thumbnail256px. Frame overlays
require at least1% output pixels with alpha <=50% and some visible artwork; an entirely
blank or fully opaque frame fails. Logos/badges support PNG or animated GIF;
profile/comment/bubble frames currently support PNG; entrance supports GIF.

GIF preflight precedes standard-library DecodeAll: input2MiB, canvas <=1024px per
axis/1 million pixels, <=120 frames, cumulative frame rectangles <=8 million
pixels, delay >=20ms/frame, <=30 seconds per cycle. Every sub-block and trailer
is bounded; truncation, unsupported graphic extensions and appended bytes fail.
The complete GIF is decoded and re-encoded, retaining frames/delays/disposal/loop
semantics, with a composited first-frame static PNG thumbnail. Animation remains
the production asset. Duration metadata is per cycle; clients must bound loops.
Format/dimensions/frame count/duration/alpha and immutable asset ID/version are
returned. Pending metadata is not approval; only READY can attach.

## Historical SVGA decision (superseded by ADR0019 on 2026-12-03)

[Official format](https://github.com/svga/SVGA-Format) describes2.x as
zlib-compressed Protobuf, distinct from SVG/XML and legacy1.x containers.
[Official player organization](https://github.com/svga) supplies format/player
references; no maintained Go-compatible security validator was established for
this batch. A format schema or playback library is not a reviewed upload
validator. No extra parser dependency or arbitrary SVGA upload is approved.
SVGA bytes, XML/SVG and spoofed MIME are rejected; vehicle remains unattachable.
Valid-SVGA acceptance/animated SVGA overlays/preview and Flutter playback are
BLOCKED/NOT TESTED, not silently substituted with static assets.

Candidate future profile svga-2x-v1 must validate zlib+MovieEntity actual version,
compressed/decompressed bounds, finite positive dimensions/FPS/frame count and
duration, image count/decoded pixels, supported shapes/alpha, safe embedded
names, no external URLs/audio/paths/unknown dependencies, and a reviewed preview.
No candidate is an accepted format yet. Selecting a maintained parser and actual
mobile compatibility is a separate reviewed gate.

## Free grants and accounting isolation

New commands require packages.grant (grant/extend) or packages.revoke (revoke),
never package-safe powers. The old packages.entitlements.manage catalog entry
and historical direct records remain; it does not implicitly grant the new
staff permissions. Existing protected-owner/capability restrictions still apply.

The existing grant route creates source=admin_grant, a root grant with package
version/administrator/reason and an immutable operation reference. Optional
starts_at is a future UTC timestamp within365 days; absent means database now.
Optional duration_days is integer1–365; absent uses current configured duration
in seconds, including existing sub-day defaults. Active eligible package and
active existing target are required. At most100 unexpired terms/account remain.
Each administrative operation atomically stores actor/operation-scoped canonical
idempotency, audit and package rows. Equal requests retry prior committed result;
mismatched payloads conflict. UTC timestamps normalize to microseconds; asset
maps and colors canonicalize before fingerprinting. Distinct keys are distinct
grants; overlapping grants coexist and are not merged.

Extension requires previous_operation_id CAS and positive duration_days. It
appends a new admin_grant entitlement segment after the root's latest expiry,
or at database now after expiry; no gap is credited and prior periods remain.
The new end is bounded within two years of now. Root revocation appends an
operation and revokes only that root's segments; unrelated grants/purchases stay
valid. A segment cannot be individually managed through the legacy revoke route.
Revoked roots cannot extend. Revoke supports optional predecessor CAS and always
serializes at the existing authorization boundary. History and own grant lists
are bounded50+1 keysets and retain future/expired/revoked records and revoked_at.

Paid renewal excludes only NEW admin_grant segments. Legacy direct and purchased
periods retain their approved queue semantics. The migration preserves the Wallet
posting function verbatim except this matching exclusion; no rate/rounding,
posting accounts, profit or settlement rule changes. Free grants never call the
purchase/Wallet adapter or write balance/ledger/profit/purchase rows. Wallet stays
the sole financial writer. Existing paid periods are never edited or reflowed.

## Mobile / deferred transport

Use approved asset ID/version/format/main URL/thumbnail URL/dimensions/frame_count/duration_ms,
visual_version_id, valid_until and category/color. Cache by asset ID/version and expire benefit
selection at entitlement boundaries; re-resolve after configuration/revocation.
Future comments carry only server-resolved small references, never binaries or
client visual powers. Do not accept client package/track assertions as authority.
Mobile should permit at most two simultaneous animations, one entrance at a time,
stop offscreen/background animation, cap each presentation at30 seconds/two loops,
and fall back to the approved static preview on unsupported formats. These are
client integration requirements, not implemented/enforced Flutter behavior.
No Live Comment transport/WebSocket, UI, Rocket/Games/Gifting workflows or
infrastructure is added. Real Garage/Flutter playback and production capacity
remain NOT TESTED; Room/Agency continuous evidence remains fail-closed/blocked.

2026-12-03 follow-up: ADR0019 supersedes the blocked SVGA subsection only with the
strict `svga-2x-bitmap-v1` profile and recorded headless Flutter evidence. Other
player/client and real Garage gates remain explicit. Exact replay decoding now
preserves int64 values with json.Number; endpoint-specific DTOs reject unsupported
properties even when empty; badge/entrance visual selection observes active
explicit global denies using the existing protected-owner precedence.
