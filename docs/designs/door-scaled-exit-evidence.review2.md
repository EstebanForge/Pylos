# Review 2: door-scaled exit evidence (proportionality), revised draft

Reviewer: fresh-context Design Critic Goldfish. Mode: REVIEW.
Baseline read: `docs/SPINE.md`, `AGENTS.md`, the prior review
(`door-scaled-exit-evidence.review.md`), and the engine code this design touches
(`merge_danger.go`, `artifact_pin.go`, `status_evidence.go`, `status_command.go`,
`lint.go`, `ratchet.go`, `baseline.go`, `suppress.go`, `doc_lifecycle_rules.go`,
`vocabulary_manifest.go`, `frontmatter.go`, `frontmatter_strict.go`,
`manifests/vocabulary.json`, `manifests/rules.json`, `report/report.go`).

## Verdict

**REVISE again — one new blocker.** All nine findings from the prior review are
genuinely addressed; the confirmations at the end of this report list them with
the code evidence. But the revision inherited an unverified premise from the
original draft that the prior review also missed: **PYLON087 is not advisory by
default today — it is FORCED.** The grade-scaling mechanism, the failure-behavior
table, and the ratchet section are all built on the wrong starting state, and the
ratchet section describes the count movement in the wrong direction for the
change that would actually be made. Four nits remain on top.

---

## Findings

### 1. Blocker — PYLON087 fires at FORCED today; "stays advisory by default" is factually wrong, so the mechanism is a demotion, not a promotion

- **Affected scope**: Design sections "Grade scaling", "Failure behavior"
  (third bullet), "Manifest and ratchet interaction";
  `cli/internal/rules/artifact_pin.go` (both PYLON087 emission sites call
  `errFinding`), `cli/internal/rules/lint.go:1253` (`errFinding` hardcodes
  `Severity: error, Grade: FORCED`), `cli/internal/rules/ratchet.go`
  (`advisoryCounts` filters `Severity != advisory`), `baseline.go`
  (FORCED-grade findings are gate-blocking and baseline-exempt),
  `suppress.go` (only advisory-grade findings are suppressible).
- **Finding**: The design states "`PYLON087` `artifact_pin_unresolved` stays
  advisory by default" and "Unresolved pin otherwise: advisory." The code says
  otherwise: every PYLON087 finding is emitted through `errFinding`, which sets
  severity `error` and grade `FORCED`. There is no grade-normalization pass and
  no manifest-severity override anywhere in the pipeline (`rules.json` severity
  is stale metadata; nothing reads it to re-grade findings). So today an
  unresolved commit-shaped pin on *any* shipped plan — declared door or not,
  one-way or two-way — is already FORCED at `pylos lint`, exit 1, and not even
  suppressible. The prior review's ratchet analysis ("promotion moves a finding
  out of the advisory counts, so totals drop") carried the same false premise;
  this report corrects it.
- **Why this breaks the design as written**: The door-scaling mechanism is
  described as promoting an advisory default for one-way plans. In reality the
  only implementable version of it is the opposite move: demote the default
  emission from `errFinding` to advisory, then restore FORCED for
  `door: one-way`. That is a deliberate relaxation of an existing gate — today's
  exit-1 lint failures become exit 0 for two-way and undeclared plans. The spine
  permits it (two grades, and proportionality is the stated goal), but a design
  that weakens a current FORCED while describing itself as "keeping the default
  untouched" is misrepresenting its own diff. Three concrete text-level
  consequences:
  1. "Grade scaling" and the failure-behavior bullet describe a promotion from
     an advisory baseline that does not exist. The catalog and `rules.json`
     severity (`advisory`) match the *post-change* aspiration, not current
     emission behavior.
  2. "Manifest and ratchet interaction" gets the count direction backwards for
     the actual change: pins are excluded from advisory counts today (severity
     error), so demoting them *raises* per-zone advisory counts on adoption,
     PYLON042 blocks, and `--update` is required to absorb the *rise* — the
     exact opposite of the "totals drop and `RunRatchet` stays green" narrative.
     The one-way promotion then removes those findings from the counts again.
     Both movements, in order, must be described.
  3. Nothing in the milestones covers the migration: shipped plans that fail
     lint with exit 1 today will pass with exit 0 after the change. That
     behavioral delta needs its own fail-first tests (today's FORCED cases
     flipping to advisory under two-way/undeclared) and an explicit CHANGELOG
     entry, or users will read it as a silent gate weakening.
- **Recommendation**: Pick one, explicitly. (a) Proceed with proportionality:
  re-emit PYLON087 at advisory by default, promote under `door: one-way`,
  restate the mechanism as "demote the unconditional FORCED, restore it for
  one-way", document the exit-code delta, add migration tests for the demoted
  cases, and rewrite the ratchet section for the rise-then-absorb-then-drop
  sequence. (b) Keep the `errFinding` emission and drop the scaling mechanism —
  but then this design has no subject, so (a) is the coherent path. Either way,
  the "Where the door is read" work (shared transition path, fail-open skips
  carried verbatim, transition-boundary tests) stays valid and should proceed;
  it is independent of the emission grade.

### 2. Nit — Failure-behavior bullet 4 inverts the downgrade direction, contradicting the design's own "Who owns the trigger" section

- **Affected scope**: Design section "Failure behavior", fourth bullet;
  `merge_danger.go` (`deriveMergeDanger`, `MERGE_DANGER_DOWNGRADE`).
- **Finding**: The bullet reads "A one-way claim the diff contradicts: blocked
  at merge time by `MERGE_DANGER_DOWNGRADE`." No code path blocks a one-way
  claim contradicted by a diff — the derivation can only produce a minimum
  one-way, which *confirms* a one-way line (`MERGE_DANGER_DERIVED`, advisory).
  What `MERGE_DANGER_DOWNGRADE` blocks is a **two-way** line over a
  one-way-derived diff. The design's own "Who owns the trigger" section states
  it correctly ("blocks a two-way line over a one-way diff"), so the two
  sections disagree. An implementer building from the failure table would hunt
  for a check that does not exist.
- **Recommendation**: Rewrite the bullet: "A two-way claim the derived minimum
  contradicts is blocked at merge time by `MERGE_DANGER_DOWNGRADE`, wherever
  the merge gate runs. A one-way claim is consistency-checked (release marker
  or `Data migration:` pairing), never diff-contradicted."

### 3. Nit — The ratchet's protective flip side is still not written down

- **Affected scope**: Design section "Manifest and ratchet interaction".
- **Finding**: The prior review's finding 5 asked for two additions: the
  budget-tightness reason (now present, correct) and the protective flip side
  (still absent). With the blocker resolved per option (a), the flip side
  becomes even more load-bearing: stripping `door: one-way` from a promoted
  plan flips the pin finding back to advisory, the advisory count rises above
  baseline, and PYLON042 blocks — the ratchet catches door-stripping after
  ship. That is a feature of the design and its strongest answer to the
  "author-side trigger" objection; it belongs in the document.
- **Recommendation**: Add one sentence stating the flip side and that PYLON042
  blocks door removal on a promoted plan.

### 4. Nit — The USAGE.md attestation note is promised but owned by no milestone

- **Affected scope**: Design section "Who owns the trigger", resolved question
  2, Milestone 2.
- **Finding**: The design commits twice to documenting the direct-to-main
  residue in `USAGE.md` "as attestation, not enforcement," but Milestone 2's
  deliverable list (pin check, promotion, contradiction check, tests,
  CHANGELOG) does not include the `USAGE.md` edit. `AGENTS.md` makes
  `USAGE.md` the single command dictionary; a promise outside a milestone is
  how it gets dropped.
- **Recommendation**: Add the `USAGE.md` entry to Milestone 2's deliverables.

### 5. Nit — Deriving the closed set from `mergeDangerDoors` needs a sort for byte-stable regen

- **Affected scope**: Design section "Mechanism", Milestone 1;
  `mergeDangerDoors` (a `map[string]bool`), `vocabulary_manifest.go`
  (`closedSetMap` marshals in declaration order).
- **Finding**: "The enforced truth stays one table" is the right call, but
  `mergeDangerDoors` is a Go map and manifest regen must be byte-stable
  (repo rule). Values pulled from the map must be sorted (`slices.Sorted`)
  before they enter the `closed_sets` declaration, or regen output flaps
  between runs.
- **Recommendation**: One sentence in Milestone 1: closed-set values are
  rendered sorted from `mergeDangerDoors`; regen verified byte-stable.

---

## Prior-findings confirmation (code-verified; no defects, listed for closure)

1. **Shared-chokepoint blocker — addressed.** The draft now states the true
   topology: `statusEvidenceFindings` emits only PYLON009/065/031/010
   (verified against `status_evidence.go`), `statusTransitionBlockers` calls
   nothing else (`status_command.go`), and PYLON087 lives in the separate
   corpus pass `artifactPins` (`doc_lifecycle_rules.go` calls it; the
   transition path never does). The fix (move the pin check into the shared
   path or a shared promotion helper at both call sites, fail-open skips
   carried verbatim on both paths, fail-first tests at the transition
   boundary) matches the code's real shape, and evaluating the prospective
   status at transition time matches how PYLON009 already works.
2. **Direct-to-main overclaim and the local contradiction check — addressed.**
   The failure-behavior bullet now scopes the merge gate to "wherever the merge
   gate runs," the schema-surface contradiction check is implementable purely
   from frontmatter (`schemaContractSurfaces` reads `contract.stable` with
   kind + `repo://` id from plan frontmatter, and `deriveMergeDanger` treats a
   schema-kind surface as the minimum one-way trigger), and the residue is
   documented as attestation in `USAGE.md`. Residual wording defect only
   (Finding 2 above).
3. **PYLON008/PYLON064 claim and the `closed_sets` route — addressed.** The
   wrong rejection path is gone. The draft now declares a `door` closed set in
   `vocabulary.json` `closed_sets` (mechanism exists: `ai_authored_contributed`
   with `enforced_by: PYLON041`), carried by a new PYLON ID, with
   `mergeDangerDoors` as the single enforced table. Byte-stability nit only
   (Finding 5 above).
4. **Trigger-ownership caveat — addressed.** New "Who owns the trigger" section
   plus the hard caveat in resolved question 1: the promotion fires only where
   the door is checker-verified (merge gate or the local contradiction check),
   never on author assertion alone. This is exactly the caveat the prior review
   attached.
5. **Ratchet direction and budget-tightness reason — addressed in text, then
   invalidated by Finding 1.** The draft correctly states that promotion moves
   findings out of advisory counts, that `RunRatchet` fires PYLON042 only on
   rises (verified: the comparison loop emits only on `counts[key] > base`),
   and that `--update` is for budget tightness, not gate greenness. But the
   premise (pins advisory today) is false per Finding 1; rewrite per its
   recommendation. Flip side still missing (Finding 3).
6. **Ratio report-only — addressed.** Declaration-rate ratios are now in the
   rejected-alternatives list as a spine-principle-7 violation, Milestone 4
   keeps the rate line in report output only, and the `door_undeclared` nudge
   is scoped to plans created after the feature ships (`created:` exists in the
   plan key set and `DocMeta`).
7. **Milestone 1 parser and strict-table surfaces — addressed.** Milestone 1
   now names the parser field on plan frontmatter, the strict plan key-set
   entry (`plan` currently lacks `door` in `frontmatter_strict.go`), the code
   table plus `closed_sets`, one manifest regen, and the mirror test — the two
   missing surfaces from the prior review are explicit, and the mirror test
   exists to catch drift.
8. **Unified promotion helper — addressed.** Milestone 3 unifies the
   `StrictProofs` trigger and the door trigger into one promotion helper,
   tested alone and combined, resolving the two-authority objection over
   `promoteStrictProofFindings` (which promotes PYLON040/045/046/082 — verified
   in `lint.go`).
9. **Open question 3 — addressed.** The ratchet-coupled transition refusal is
   rejected with the correct rationale (double-jeopardy once the promotion
   reaches the transition path; a per-document verdict must not depend on a
   ledger-wide aggregate). The ratchet stays a budget reporter.

## Determinism check

Unchanged from the prior review and still sound: no model calls, no network;
the door is local frontmatter; the contradiction check is a pure function of
the plan's own frontmatter; pin resolution is local `git rev-parse` with the
inherited repository-state dependence (shallow clone, gc) and fail-open skips;
output stays two-grade. Exit-code note: under the current code the FORCED pin
path is exit 1 today on all shipped plans; option (a) in Finding 1 changes that
for non-one-way plans, and the design must own that delta explicitly rather
than describe the change as grade-neutral.
