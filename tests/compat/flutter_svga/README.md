# SVGA compatibility evidence

Test-only Flutter harness; not a shipped mobile client. Uses pinned
`flutter_svga: 0.0.13` and checked-in lockfile. Fixtures are synthetic and generated
by this repository, without external assets or user data.

From repository root:

```
go run ./tests/compat/generate_svga tests/compat/flutter_svga/assets
cd tests/compat/flutter_svga
flutter pub get --offline
flutter test --reporter expanded
```

The actual decoder and widget renderer must preserve animation and agree with
the Go static preview (each RGBA channel within 1), including overlapping white
alpha composition without channel wrap. Tests use nearest filtering and bounded
canvas. `allowDrawingOverflow=false` and `clearsAfterStop=false` are explicit.
Installed acceptance runtime: Flutter 3.41.0, Dart 3.11.0, Darwin arm64 headless.
See ADR0019 for the accepted profile and verification report for actual outcomes.

Real devices, GPU/browser differences, lifecycle/background/concurrency controls,
battery/performance and Garage/CDN transport are not covered by this harness.
