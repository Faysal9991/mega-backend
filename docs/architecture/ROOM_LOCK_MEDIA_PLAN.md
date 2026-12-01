# Room lock and agency media implementation plan

Owner request: 2026-12-01. Inspected clean local HEAD e777157; fast-forwarded
existing origin/main to 0b40753 (six existing commits) to preserve completed
Live/Agency/Wallet and ADR0016 shared authorization reads. No new commit created.

1. Extend existing immutable Live policy/CAS/audit with protected lock actor
   categories, agency restrictions and microphone/camera requirements. Additive
   migrations13–14 only; preserve old policies and activity history.
2. Add admission lock commands and lock actor/time/revision. Serialize with the
   existing exclusive security gate; retain grandfathered provider SIDs, deny
   ordinary token issuance while locked, and reconcile stale-token arrivals.
   Do not represent eventual provider removal as pre-connection admission control.
3. Permit ordinary audio/video hosting without creating an agency association.
   Keep agency compatibility and qualifying activity separate. Add immutable
   bounded observations using provider snapshots and signed track events;
   qualifying required-media intervals additionally require trusted continuous
   coverage. Pause on uncertainty, resume only with fresh qualifying evidence,
   apply validated warning/removal after grace, with no provider call in a tx.
4. Focused unit/HTTP/provider/PostgreSQL regressions, current-month Wallet and
   shared-reader regressions. Then one final build, uncached tests/race, vet,
   sqlc/OpenAPI/format checks and serial isolated PostgreSQL checks. Record
   actual failures and outcomes in one focused verification report.

Acceptance gates: independent architecture/security/financial reviews remain
pending; real LiveKit E2E remains NOT TESTED unless actually run. No production
infrastructure, data reset, deployment, commit/push or unrelated modules.

## Finalization only — 2026-12-01

1. Inventory the three retained synthetic profiles and every account/profile
   reference in the acknowledged isolated test database. Require independent
   fixture evidence, exclude financial/real-user references, and delete only
   the proven exact set in one guarded transaction; verify before/after.
2. Retain both 403/503 failure records and run at most two focused diagnostic
   scenarios with original pool topology, limits, authorization assertions and
   redacted phase/error evidence. A passing traced run is not a root-cause fix.
3. Preserve continuous-media fail-closed behavior. Verify migrations13–14,
   generation, affected checks, secrets, Git state and document consistency;
   reuse passing broad-suite evidence unless relevant source changes require it.
4. Report PASS, unresolved, blocked and NOT TESTED separately; stop without
   features, infrastructure changes, commit, push or deployment.

Finalization outcome: exact synthetic cleanup and final local/schema/data checks
PASS; one bounded topology-preserving diagnostic PASS without reproducing the
two historical failures, whose cause remains unresolved. Continuous collection
remains blocked; real LiveKit E2E is NOT TESTED and independent review is pending.
Evidence: ROOM_LOCK_MEDIA_VERIFICATION.md. Stop here; no commit/push/deploy.
