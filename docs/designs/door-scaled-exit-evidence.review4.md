# Review 4: door-scaled exit evidence (proportionality), fourth pass

Reviewer: fresh-context Design Critic Goldfish. Mode: REVIEW.
Baseline read: `docs/SPINE.md`, `AGENTS.md`,
`door-scaled-exit-evidence.review3.md`, and the engine code this design
touches (`status_command.go`, `status_evidence.go`, `artifact_pin.go`,
`merge_danger.go`, `lint.go`, `ratchet.go`, `frontmatter_strict.go`,
`vocabulary_manifest.go`, `report/report.go`, `cmd/pylos/main.go`,
`manifests/vocabulary.json`, `manifests/ratchet.json`,
`pylos/templates/plan.md`, `docs/CHANGELOG.md`, `internal/version`). No Go
toolchain in this environment; every claim verified by reading, not running.
Baseline note: the orchestrator's pointer named a repo-root `SPINE.md`; the
live copy is `docs/SPINE.md`.

## Verdict

**ACCEPT — all six fourth-pass fixes confirmed against code; zero majors; two
residual nits, each a one-clause fix.** The transition semantics are now
specified grade-aware with both-direction tests, the severity-moves-with-grade
clause matches the exit path, the contradiction check names the right corpus
and the right tool, the scaffold is pinned to no-key, the ratchet rejection
stands on the no-consumer ground beside the stored ratios it must stand
beside, and the CHANGELOG delta states the tightening a user can actually
observe. The two nits below do not block implementation: the first is
under-specification with a fail-first test as the safety net, the second is an
unnamed residue inside an already-documented gap.

---

## Findings

### 1. Nit — The advisory case's return value is unspecified, and the command's exit path upstream of `ApplyStatus` is grade-blind

- **Affected scope**: "Where the door is read" (refusal-semantics sentence);
  Milestone 2; `status_command.go:60-64` (`ApplyStatus` returns blockers on
  `len(blockers) > 0`), `cmd/pylos/main.go:636-642` (`if len(findings) > 0` →
  render, exit 1, grade-blind).
- **Finding**: The design says `ApplyStatus` "blocks only on FORCED-grade
  (severity `error`) findings" and that its contract comment changes to say
  so. That fixes the refusal decision. It does not fix what `ApplyStatus`
  *returns* for the advisory case, and the only consumer named nowhere in the
  design — the `status` case in `cmd/pylos/main.go` — exits 1 on any returned
  finding, grade-blind. If an implementer keeps returning advisory findings
  (a natural reading of "the caller renders them"), a two-way plan with an
  unresolved pin completes the move and then exits 1, contradicting the
  design's own "accepted with exit 0". The Milestone 2 fail-first test would
  catch that variant before it ships, so this is an ambiguity with a safety
  net, not an open defect.
- **Recommendation**: One clause: the advisory case returns no findings, so
  the command's grade-blind `len(findings) > 0` exit stays untouched and
  correct. The advisory pin surfaces at lint, which the failure table already
  says.

### 2. Nit — The gated path's attestation residue is unnamed: nothing binds the plan's `door:` key to the PR body line the merge gate actually verified

- **Affected scope**: "Who owns the trigger" (merge-gate bullet); Milestone 2
  USAGE.md deliverable.
- **Finding**: On the gated path, what the merge gate checker-verified is the
  PR body's `Merge danger:` line, not the plan's `door:` key. No rule
  cross-checks the two artifacts, so a gated, merged change can carry a plan
  whose key disagrees with its own gated PR body (a non-schema diff gives the
  derivation nothing to catch it). The dangerous directions are covered:
  a `two-way` key over a schema surface trips the contradiction check, and a
  `two-way` body over a derived one-way diff trips `MERGE_DANGER_DOWNGRADE`
  (`merge_danger.go:206`). But "a `door: one-way` declaration on a merged,
  gated change is verified attestation" overstates it — the key itself was
  never verified; the gate verified a sibling artifact. The USAGE.md residue
  sentence names only the direct-to-main gap.
- **Recommendation**: Either extend the documented residue ("the plan's
  `door:` key and the PR body line are never cross-checked; a gated plan whose
  key disagrees with its gated body is caught by nothing") or state the
  transfer is by institution, not by check. One clause; the design need not
  close the gap.

---

## Focus-point confirmation (all six fourth-pass fixes verified against code)

1. **Grade-aware refusal semantics in `ApplyStatus`, both-direction tests** —
   Confirmed as written. "Refusal semantics are explicit and grade-aware:
   `ApplyStatus` blocks only on FORCED-grade (severity `error`) findings, and
   its 'returned findings are blocking' comment changes to say so" is in
   "Where the door is read", matching review 3's recommendation (a). The
   transition-boundary tests cover both directions in the section body
   ("one-way plus unresolved pin refused with exit 1, two-way and undeclared
   plus unresolved pin accepted with exit 0") and again in Milestone 2
   ("fail-first tests at lint and at the transition boundary in both
   directions"). The premise holds in the tree: `ApplyStatus` refuses on any
   returned blockers (`status_command.go:115`) and the command exits 1 on any
   returned finding (`main.go:636-641`) — both grade-blind today, so the
   filter must be added, and the design now says where. Residual return-value
   ambiguity: Finding 1.
2. **Severity-moves-with-grade clause** — Confirmed and accurate.
   Milestone 2: "promotion sets grade and severity together", and the Grade
   scaling bullet names the reason: "the lint exit path (`HasBlocking`) keys
   on severity, not grade." Verified: `promoteStrictProofFindings` writes
   `Grade = report.GradeForced` **and** `Severity = "error"`
   (`lint.go:268-276`); `HasBlocking` returns true on
   `Severity == SeverityError` (`report/report.go:50-57`). The clause matches
   the precedent it cites.
3. **Contradiction check reads the judged plan's own frontmatter** —
   Confirmed and accurate. "The check reads the judged plan's own frontmatter
   directly; the corpus helper `schemaContractSurfaces` is the wrong tool
   here, because its status filter excludes shipped plans and would skip
   exactly the population under judgment." Verified: the helper skips any plan
   whose status is not `accepted`/`in-progress`
   (`merge_danger.go:361-363`), so it can never see the shipped plan under
   judgment. The check stays a pure function of local frontmatter — no git,
   no network.
4. **Scaffold as commented placeholder, no key** — Confirmed and
   self-consistent. Milestone 1: "plan template line as a commented
   placeholder (`pylos new` scaffolds no key, so fresh plans stay in the
   undeclared population)". This pins the review-3 fork (empty value vs.
   `two-way` vs. no key) to the option that preserves Milestone 4's nudge
   population and matches the failure table's "no `door:` declared: today's
   grades". The current template has no `door` line
   (`pylos/templates/plan.md`), and a commented line inside or beside the
   frontmatter block trips neither the strict key set nor the parser.
5. **Narrowed `ratchet.json` rejection rationale** — Confirmed and accurate.
   "Rejected on the no-consumer ground, not a blanket principle. Stored
   proof-coverage ratios are recomputed at every `--update` and track code
   resolution; a declaration rate would be a document fact that feeds nothing
   and goes stale." Verified: `RatchetBaseline` carries `proof_coverage` with
   `contract_ratio` (`ratchet.go:27,40`; `manifests/ratchet.json:5-8`), so the
   blanket-principle phrasing would have contradicted the same file; the new
   rationale does not.
6. **CHANGELOG delta rewritten to the user-visible tightening** — Confirmed
   and accurate. Milestone 2: "CHANGELOG entry stating the user-visible delta
   (one-way shipped plans with unresolved pins now exit 1; two-way and
   undeclared stay advisory at the rule's first-released default)". Verified
   against release state: PYLON087 sits under "Unreleased" 2026-12-13 in
   `docs/CHANGELOG.md` and `internal/version` is `1.6.0`, so no user ever ran
   the FORCED emission and the first-released default framing is correct. The
   ratchet step's framing moved with it: "adopting the release adds the pins
   as an ordinary new advisory rule (a rise that `pylos review ratchet
   --update` absorbs once)" — new-rule adoption, not development history; the
   command name matches the CLI (`pylos review ratchet [--update]`,
   `main.go:54,669`).

## Carry-forward claims re-verified this pass

- `statusEvidenceFindings` emits PYLON009/065/031/010 only
  (`status_evidence.go:21-34`); `artifactPins` is lint-corpus-only and emits
  advisory at both sites (`artifact_pin.go:47,55`); the transition path never
  runs it. The design's "today they do not share it" premise is still true.
- The plan strict key set lacks `door` (`internal/resolve/frontmatter_strict.go`,
  no `door` entry) — Milestone 1's entry is real and needed.
- `mergeDangerDoors` is the closed two-value table (`merge_danger.go:32`);
  `closedSetMap` marshals in declaration order (`vocabulary_manifest.go:206`),
  so Milestone 1's sorted-render requirement stands; the
  `ai_authored_contributed` / `enforced_by: PYLON041` precedent exists
  (`vocabulary.json:486`).
- `clockDrivenRules` is `PYLON015/026/027/043/059` (`ratchet.go:55`) — PYLON087
  enters the advisory counts; `ratchetRegression` emits PYLON042 at severity
  error, grade FORCED (`ratchet.go:305-308`) — the door-stripping flip side
  works once the post-promotion re-baseline lands, which the ordering
  paragraph right above it prescribes.
- Fail-open skips are verbatim in the tree: non-repository → skip
  (`pinToplevel`), shallow → skip (`pinShallow`), matching "prove nothing and
  never fire, on both paths".
- `validateOneWayConsistency` applies the release-marker / `Data migration:`
  pairing checks to one-way lines (`merge_danger.go:113`), matching failure
  bullet 4.

## Determinism check

Sound. No model calls, no network. The door is local frontmatter; the
contradiction check is a pure function of the judged plan's own frontmatter;
pin resolution is local `git rev-parse` with fail-open skips; grades stay
two-valued; sorted rendering keeps manifest regen byte-stable. The two nits
above are specification-precision items, not determinism risks: both fixes are
one clause each and pure functions of local input.
