# Door-scaled exit evidence (proportionality)

Status: draft, twice through goldfish design review (door-scaled-exit-evidence.review.md, review2.md). Review 2 caught an emission-grade defect in the new PYLON087 code before implementation: the rule emitted FORCED while the catalog said advisory. Fixed first (advisory end to end, pinned by grade assertions, commit a5b9794), so the advisory default below is the real starting state. No design code exists yet.

## Problem

Braces (mlcarldev's agent-pipeline) applies "as much determinism as necessary, as little as needed". Pylos today applies one evidence bar to every shipped plan, regardless of what the change travels through. A rename branch and a schema migration owe the same evidence. That is over-constraint for reversible work and under-constraint for irreversible work.

Pylos already derives a minimum door from the diff: `deriveMergeDanger` (cli/internal/rules/merge_danger.go) compares the changed paths against schema contract surfaces, and a two-way author line over a one-way diff blocks the merge (PYLON047). The door is the existing proportionality dial. Nothing reads it outside merge time.

## Design

### Mechanism: a declared door on plans

Plans gain one closed-vocabulary frontmatter key:

    door: one-way | two-way

The vocabulary mirrors the PR body's `Merge danger:` line exactly, and the enforced truth stays one table: the code-side `mergeDangerDoors` set feeds both the PR-body validation and the frontmatter closed set, so the two vocabularies cannot drift.

The closed value set is declared in `manifests/vocabulary.json` `closed_sets`, following the existing `ai_authored_contributed` precedent (`enforced_by: PYLON041`). An invalid `door:` value fires the closed-set enforcer; it never fails open as an unknown key. A new PYLON ID carries the enforcement, with a fail-first test for the invalid-value case. Regen renders the values in sorted order from the shared table, so output stays byte-stable.

### Where the door is read

Both evaluation paths must see the promotion, and today they do not share it. `statusEvidenceFindings` (cli/internal/rules/status_evidence.go) emits PYLON009, PYLON065, PYLON031, and PYLON010. PYLON087 lives in a separate corpus pass (`artifactPins`, cli/internal/rules/artifact_pin.go) that the status transition never runs.

Implementation therefore moves the pin check into the shared evaluation path (or applies one shared promotion helper at both call sites), so a one-way shipped plan with an unresolved pin is FORCED at lint and refused by `pylos status <plan> shipped` alike. Refusal semantics are explicit and grade-aware: `ApplyStatus` blocks only on FORCED-grade (severity `error`) findings, and its "returned findings are blocking" comment changes to say so. The advisory case returns no findings at all, so the command's grade-blind `len(findings) > 0` exit upstream stays untouched and correct; the advisory pin surfaces at lint. A two-way or undeclared plan with an unresolved pin ships at the status command and stays advisory at lint; only the one-way case refuses. The existing fail-open skips carry over verbatim: ledgers outside a git repository and shallow clones prove nothing and never fire, on both paths. Transition-boundary tests cover both directions: one-way plus unresolved pin refused with exit 1, two-way and undeclared plus unresolved pin accepted with exit 0.

### Grade scaling

One promotion, one rule, smallest possible surface:

- `PYLON087` `artifact_pin_unresolved` stays advisory by default. For shipped plans that declare `door: one-way`, the finding grade is FORCED. The promotion follows the `promoteStrictProofFindings` pattern and sets grade and severity together, because the lint exit path (`HasBlocking`) keys on severity, not grade.
- Every other rule keeps its catalog grade. No rule changes shape. Stable IDs stay stable.

A one-way change is the irreversible case: the cited commit is the only recovery pointer, so an unresolved pin must stop the ship. A two-way change can be re-merged; advisory stays right. This is the braces lesson in Pylos terms: the evidence bar scales with the door, using a mechanism the spine already supports.

### Who owns the trigger

The promotion never fires on author assertion alone. It fires where the door is checker-verified:

- Merge-gate path: `MERGE_DANGER_DOWNGRADE` already blocks a two-way line over a one-way diff before the plan can ship. A `door: one-way` declaration on a merged, gated change is verified attestation.
- Direct-to-main path: the merge gate never runs, so the declared door is pure attestation there. The design closes most of that hole with one local, deterministic contradiction check: a shipped plan whose own `contract.stable` declares a `schema`-kind `repo://` surface and whose `door:` says `two-way` is self-contradictory under the merge gate's own rule (a schema surface is the minimum one-way trigger). The check reads the judged plan's own frontmatter directly; the corpus helper `schemaContractSurfaces` is the wrong tool here, because its status filter excludes shipped plans and would skip exactly the population under judgment. No git, no network, no new derivation.

The remaining gap stays open and is documented in USAGE.md as attestation, not enforcement: direct-to-main ships, and on the gated path the checker-verified artifact is the PR body's `Merge danger:` line, not the plan's `door:` key. No rule cross-checks the two, so a gated change can carry a plan whose key disagrees with its own gated PR body wherever the diff gives the derivation nothing to catch it.

### Failure behavior

- No `door:` declared: today's grades. Fail open, the same philosophy as `MERGE_DANGER_NOT_EVALUATED`.
- `door:` with a value outside the closed set: enforced finding from the closed-set enforcer; the grade logic treats the plan as undeclared until corrected.
- Unresolved pin on a one-way shipped plan: FORCED at lint, and the ship transition is refused at the status command. Unresolved pin otherwise: advisory.
- A two-way claim the derived minimum contradicts is blocked at merge time by `MERGE_DANGER_DOWNGRADE`, wherever the merge gate runs. A one-way claim is never diff-contradicted; the derivation can only produce a minimum one-way, which confirms it (with the release-marker and `Data migration:` consistency checks that PYLON047 already applies to one-way lines).

### Manifest and ratchet interaction

- `manifests/rules.json` keeps PYLON087's default severity (`advisory`); the door condition lives in the checker and in the rule description. The manifest schema stays closed and unchanged.
- Ratchet movement, in order: adopting the release adds the pins as an ordinary new advisory rule (a rise that `pylos review ratchet --update` absorbs once); the door promotion later removes one-way findings from the counts again. Budget tightness, not gate greenness, is the reason to re-baseline at each step: skipping it leaves phantom advisory slack that later, unrelated advisories can silently fill.
- The flip side is a feature: stripping `door: one-way` from a shipped plan flips its pin finding back to advisory, the count rises above baseline, and PYLON042 blocks the push. The ratchet catches door removal after ship, which is the strongest answer to the author-side-trigger objection.

### Rejected alternatives

- Re-derive the door from the diff at ship time: the base ref may be gone post-merge, and it duplicates the merge-time derivation.
- Read the PR body through `gh` at ship time: a network call. The engine does no network.
- A data-declared evidence table: rejected already in the braces review; gate surfaces are hard-coded on purpose because a configurable list could exclude itself.
- Ratchet-coupled transition refusal (former open question 3): double-jeopardy once the promotion reaches the transition path, and it would couple a per-document verdict to a ledger-wide aggregate. The ratchet stays a budget reporter, never a transition veto.
- Declaration-rate ratios in `ratchet.json`: rejected on the no-consumer ground, not a blanket principle. Stored proof-coverage ratios are recomputed at every `--update` and track code resolution; a declaration rate would be a document fact that feeds nothing and goes stale.

## Milestones

1. `door:` key end to end: parser field on plan frontmatter, strict plan key-set entry, closed value set in the code table and `closed_sets` (rendered sorted for byte-stable regen), plan template line as a commented placeholder (`pylos new` scaffolds no key, so fresh plans stay in the undeclared population), manifest regen once, mirror test green.
2. PYLON087 promotion: pin check reaches the shared transition path with grade-aware refusal (FORCED blocks, advisory passes), promotion sets grade and severity together, schema-surface contradiction check reads the judged plan's own frontmatter, fail-first tests at lint and at the transition boundary in both directions (one-way refused exit 1; two-way and undeclared accepted exit 0), CHANGELOG entry stating the user-visible delta (one-way shipped plans with unresolved pins now exit 1; two-way and undeclared stay advisory at the rule's first-released default), and the USAGE.md attestation note for the direct-to-main residue.
3. Optional: PYLON045 (slice contract plus test surface) promotes for one-way slices. It already has a flag-driven promotion under `StrictProofs`, so both triggers unify into one promotion helper, tested alone and combined.
4. Optional: a `door_undeclared` nudge advisory, scoped to plans created after the feature ships (`created:` is available) so legacy shipped plans do not churn, plus a declaration-rate line in report output only.

## Resolved questions

1. Conditional grades and the spine: compatible. Precedent exists (`promoteStrictProofFindings` promotes PYLON040/045/046/082 under `StrictProofs`), the output vocabulary stays two-grade, and the catalog default plus manifest severity stay untouched. Hard caveat, accepted: the promotion trigger must be checker-verified (merge gate or the local contradiction check). An unverified author assertion as sole trigger would make the promotion decorative.
2. Direct-to-main gap: partially closed by the schema-surface contradiction check; the residue, including the unverified plan-key-versus-PR-body pairing on gated merges, is documented as attestation in USAGE.md.
3. Ratchet-coupled refusal: rejected, see alternatives.
