# ADR 0019 — Strict SVGA 2.x bitmap profile

Status: implemented for the owner-authorized completion follow-up, 2026-12-03.
Supersedes only ADR0018's unsupported-SVGA decision. Release evidence and remaining
external gates are recorded in PACKAGE_VISUALS_VERIFICATION.md.

## Decoder and compatibility boundary

Accept `application/x-svga` only for existing package media purposes. This is
`svga-2x-bitmap-v1`, a deliberately restricted binary compatibility profile, not
arbitrary SVGA support or SVG/XML. Use the already-pinned maintained
`google.golang.org/protobuf` v1.36.12 runtime after a separate bounded wire
preflight. The small original descriptor records public interoperability field
numbers/types from [SVGA-Format at a2e3116](https://github.com/svga/SVGA-Format/tree/a2e311655c6b6698cad1922bec466cb43369ac4d).
No upstream format/player source or assets are vendored. The runtime is not itself
an upload safety validator: the application applies the bounds below before and
after parsing, following [Protobuf security guidance](https://github.com/protocolbuffers/protobuf/blob/main/SECURITY.md).

Only exact Movie version `2.0`, inline 8-bit-or-less PNG bitmaps, positive opacity,
full frame sequences, and bounded affine transforms are supported. Reject audio,
vectors/shapes, clipping, masks/mattes, external resources, URLs/paths, legacy
containers, unknown fields, duplicate singular fields/map keys, overflowing
integers, malformed compression and appended streams. Resource names are ASCII
basenames <=64 bytes without `..`, `.matte` or `.vector`; all images must be used.
Layout x/y must be zero. Missing transforms mean identity; a present transform
must be finite and nondegenerate. Missing/zero opacity is unsupported, avoiding
player differences around absent proto3 scalar defaults.

## Enforced budgets

| Resource | Limit |
| --- | --- |
| Input / inflated binary | 2 MiB / 8 MiB, checksum and complete zlib stream required |
| Canvas | integer 1–1024 per axis, <=1,000,000 pixels |
| FPS / duration / frames | FPS in {1,2,3,5,6,10,12,15,20,30}; <=30 s; 1–300 frames |
| Embedded images | 1–32 PNGs; <=2048 per axis; <=8,000,000 decoded pixels total |
| Layers / frame records | 1–16 sprites; exact movie frame count each; <=4096 total |
| Wire work | depth <=6; <=12,000 messages; <=64,000 fields, checked before Unmarshal |
| Affine/layout | coefficient abs<=8; translation abs<=2 canvas; layout <=2 canvas; determinant abs>=0.0001 |
| Drawing work | raw bounds <=2048 per axis, <=4,000,000 total rectangle pixels/frame; clipped <=2,000,000/frame |
| Static preview | composited first frame, <=256px; bounded alpha source-over; never replaces animation |

Decode and re-encode PNGs to strip metadata, then deterministically serialize and
recompress the full animation within the same binary limits. No external fetch,
process execution or database transaction occurs during validation/rendering.
Existing Media processor concurrency, claims, fences, quotas and failure/GC
lifecycle apply. Invalid data can remain private pending intent but cannot become
READY or attach. URLs use existing server-generated immutable keys; no client URL
or SVGA original is exposed as approved media.

For profile/comment/chat overlays require one bitmap sprite, identity transform,
full-canvas fit in every frame, visible artwork, and >=1% source pixels with alpha
<=50%. Positive frame opacity preserves these holes throughout the animation.
`overlay_eligible` is this proof; `transparent` reports alpha capability across
accepted frames and does not promise every composite frame has transparent holes.
Vehicle requires this SVGA profile; entrance allows GIF or this profile. Other
package raster rules remain in ADR0018. Persist profile/FPS/image-count/decoded
pixels/overlay proof with the existing safe dimensions/frames/duration/version.

## Migration and mobile evidence

Additive migration16 changes only Media metadata/checks and exact runtime column
privileges. Migrations1–15 and financial data are unchanged. Down refuses retained
SVGA intents/assets or >120-frame records; deleting approved history to force a
rollback is prohibited. Operators need reviewed recovery before rollback.

Test-only Flutter harness pins [flutter_svga 0.0.13](https://pub.dev/packages/flutter_svga/versions/0.0.13)
with lockfile hashes. It exercises the actual decoder and widget painter in the
installed Flutter headless engine using original synthetic canonical overlay,
affine vehicle and overlapping translucent-white fixtures. First-frame pixels
must agree with the server preview within one channel value, and frame1 must
change. This is evidence for that player/runtime/profile only. It is not a
physical Android/iOS, arbitrary player, production performance or battery claim.
Client integration still must bound concurrent/offscreen/background playback,
loops and presentation time and fall back to approved static previews; backend
metadata does not implement those client controls.

Garage service endpoints were supplied later, but approved isolated-bucket/S3
credentials remain unavailable. Fake object storage proves application
lifecycle and metadata only; real S3/CDN transport, retention and deployment remain
external acceptance gates. No infrastructure is installed or modified.
