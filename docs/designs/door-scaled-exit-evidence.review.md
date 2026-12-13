# Review: door-scaled exit evidence (proportionality)

Reviewer: fresh-context Design Critic Goldfish. Mode: REVIEW.
Baseline read: `docs/SPINE.md`, `AGENTS.md`, and the engine code this design touches
(`merge_danger.go`, `artifact_pin.go`, `status_evidence.go`, `status_command.go`,
`lint.go`, `ratchet.go`, `frontmatter_strict.go`, `manifests/vocabulary.json`).

## Verdict

**REVISE before implementation.** The spine compliance is fundamentally sound: a
conditional grade has codebase precedent, the output vocabulary stays two-grade,
and the manifests stay untouched. But the mechanism section contains one factual
architecture error (the shared-chokepoint claim), one factually wrong
failure-behavior guarantee (PYLON008/PYLON064), and one overclaimed safety
guarantee (merge-gate coverage of direct-to-main). All are fixable without new
spine surface.

---

## Findings

### 1. Blocker — PYLON087 does not live in the shared chokepoint, so the promotion cannot stop the ship

- **Affected scope**: Design section "Where the door is read"; `cli/internal/rules/status_evidence.go`, `cli/internal/rules/artifact_pin.go`, `cli/internal/rules/status_command.go`.
- **Finding**: The design says `statusTransitionBlockers` and the lint pass "share `statusEvidenceFindings`, so scaling lands once and both callers inherit it." That is false for the one rule being scaled. PYLON087 is emitted by `artifactPins` (a separate corpus scan in `artifact_pin.go`), not by `statusEvidenceFindings` (which emits only PYLON009, PYLON065, PYLON031, PYLON010). The status transition path never evaluates artifact pins today. As written, a one-way shipped plan with an unresolved pin becomes FORCED in `lint` but `pylos status <plan> shipped` still succeeds — contradicting the design's own failure behavior: "an unresolved pin must stop the ship."
- **Recommendation**: Add the pin check to `statusEvidenceFindings` (or a shared promotion helper applied at both call sites) so the ship transition evaluates pins. Carry the existing fail-open skip semantics of `artifactPins` verbatim: non-repository and shallow-clone ledgers must skip, never fire. Add fail-first tests at the transition boundary, not only at lint.

### 2. Major — The failure-behavior bullet overclaims merge-gate coverage; the tamper-surface question is live

- **Affected scope**: Design section "Failure behavior", third bullet; Open question 2; comparison against the rejected configurable gate-surface list.
- **Finding**: The design asserts "A one-way claim the diff contradicts is already blocked at merge time by `MERGE_DANGER_DOWNGRADE`, before any ship transition can scale off it." Open question 2 in the same document concedes the exception: direct-to-main ships skip the merge gate entirely. So in that workflow the declared door is pure author attestation. Combined with the fail-open undeclared path, the promotion is dodgeable by omission or by an unverified `two-way` claim. The design rejected a data-declared evidence table because "a configurable list could exclude itself"; `door:` is a per-document configuration with the same self-exclusion property wherever the diff check never runs. The internal contradiction (a safety bullet contradicted by the design's own open question) must be resolved before implementation.
- **Recommendation**: Do not resurrect the rejected ship-time diff re-derivation; the base-ref objection stands. Instead add a local contradiction check that needs no git and no network: a shipped plan whose `contract.stable` declares a `schema`-kind `repo://` surface and that declares `door: two-way` is self-contradictory under the merge gate's own rule (a schema surface is the minimum one-way trigger — `deriveMergeDanger` already treats it so). The plan's frontmatter records the surface; the ledger's own data proves the contradiction. This is closed, deterministic, and closes most of the direct-to-main hole. If the team instead accepts the gap, rewrite the failure-behavior bullet to say "attested door, cross-checked only where the merge gate runs," and record that in `USAGE.md`.

### 3. Major — "Closed vocabulary rejects it at PYLON008/PYLON064" is factually wrong; invalid values fail open silently

- **Affected scope**: Design section "Failure behavior", second bullet; `catalog.go` (PYLON008, PYLON064), `lint.go` PYLON064 emission, `resolve/frontmatter_strict.go`.
- **Finding**: PYLON008 is `unknown_status` — it validates `status:` values only and will never see `door:`. PYLON064 fires only when a key is *unknown for the type* (`meta.Unknown`). Once `door` is declared in the plan key set, `door: sideways` is a known key with an unvalidated value: no rule fires, and the grade logic treats it as undeclared. The claimed rejection path does not exist.
- **Recommendation**: Declare a `door` closed set in `manifests/vocabulary.json` `closed_sets` — the mechanism already exists (see `ai_authored_contributed` with `enforced_by: PYLON041`). Reuse the code-side `mergeDangerDoors` table as the enforced truth so the plan frontmatter vocabulary and the PR-body vocabulary cannot drift. Add an enforcing rule ID (new PYLON, or extend the closed-set enforcer) and a fail-first test for the invalid-value case.

### 4. Major — Open question 1: confirm, with one hard caveat about who owns the trigger

- **Affected scope**: Open question 1; `lint.go` `promoteStrictProofFindings`; `report/report.go` grade constants.
- **Finding**: The design's position is correct and has precedent. The spine constrains the *output* vocabulary, not the inputs to grading: `promoteStrictProofFindings` already promotes PYLON040/045/046/082 to FORCED under `StrictProofs`. Grades describe findings; the catalog stores the default; output stays in {FORCED, ADVISORY}, which the JSON output schema test enforces. Given local input, the verdict is reproducible.
- **The caveat**: the existing promotion is checker-side (a CLI flag or the operator's `pylos.yaml`). The door is author-side frontmatter owned by the document under judgment. Confirm open question 1 only insofar as the promotion trigger is verified by a checker-side control — the merge gate, or the local schema-surface contradiction check from Finding 2. An unverified author assertion as the sole trigger would make the promotion decorative: honest authors are FORCED, dishonest or direct-to-main authors sail through at advisory.

### 5. Major — The ratchet interaction is described with the wrong direction and the wrong consequence

- **Affected scope**: Design section "Manifest and ratchet interaction"; `ratchet.go` (`RunRatchet`, `advisoryCounts`, PYLON042).
- **Finding**: Promotion moves a finding out of the advisory counts, so per-zone totals *drop*. `RunRatchet` fires PYLON042 only on rises; the gate stays green without any re-baseline. The stated reason for the mandatory `--update` ("first promotion re-baselines") is therefore not gate greenness — it is budget tightness: skipping it leaves phantom advisory slack that future, unrelated advisories can silently fill. State the real reason, or the step will be skipped as optional once someone observes the gate is green without it.
- **Also state the protective flip side**: a later removal of `door: one-way` from a promoted plan flips the finding back to advisory, the count rises above baseline, and PYLON042 blocks — the ratchet catches door-stripping after ship. That is a feature; write it down.

### 6. Major — Milestone 4's ratio line risks violating "computed, never stored"

- **Affected scope**: Milestone 4, second bullet; spine principle 7; `manifests/ratchet.json`.
- **Finding**: If the declaration-rate ratio is written into `ratchet.json` by `--update`, it stores a fact about documents computed at check time — a direct violation of spine principle 7 — and it changes a generated manifest's schema. A report line on stdout is fine; a baseline field is not.
- **Recommendation**: Keep the ratio in report output only, never in the baseline. Also note the `door_undeclared` nudge advisory raises advisory counts in every zone on adoption (standard ratchet regression cost, one `--update` absorbs it) and fires on every legacy shipped plan; consider scoping it to plans created after the feature ships (`created:` is available), or accept the one-time churn explicitly in the milestone.

### 7. Nit — Milestone 1 omits the two code surfaces that make `door:` real

- **Affected scope**: Milestone 1; `resolve/frontmatter.go` (`DocMeta`/`PlanFrontMatter`), `resolve/frontmatter_strict.go` plan key set.
- **Finding**: "Vocabulary entry, plan template line, manifest regen, `pylos new` scaffolds it" is not sufficient. The parser needs a `Door` field or the value is dropped at parse time, and the strict plan key set must add `door` or every scaffolded plan trips PYLON064. The vocabulary manifest is generated from code tables, so the strict table and the vocabulary table must move in the same change or the mirror test drifts.
- **Recommendation**: List the parser field and the strict-table entry in milestone 1, regen once, and verify the mirror test stays green.

### 8. Nit — Milestone 3 creates a second promotion authority over PYLON045

- **Affected scope**: Milestone 3; `promoteStrictProofFindings`.
- **Finding**: PYLON045 already has a flag-driven promotion under `StrictProofs`. A door-driven promotion adds a second trigger for the same rule. Both set FORCED and are idempotent today, but two authorities invite an inconsistent test matrix.
- **Recommendation**: If milestone 3 proceeds, unify into one promotion helper with both triggers, and test each trigger alone and combined.

### 9. Open question 3 verdict: reject the ratchet-coupled transition refusal

- **Affected scope**: Open question 3.
- **Finding**: It is double-jeopardy — once Finding 1's fix lands, the promoted FORCED already blocks the same pin at the same transition. Worse, it couples a per-document verdict to a ledger-wide aggregate that unrelated documents can move, so the transition outcome would depend on `ratchet.json` state rather than local input. That weakens the determinism story the design otherwise defends well.
- **Recommendation**: Keep the ratchet a budget reporter, not a transition veto. The promotion in the transition path is the stop; the ratchet ratio line (milestone 4, report-only) is the visibility.

---

## Focus-point verification

1. **Conditional grades vs the two-grade spine (open question 1)**: Confirmed, with the ownership caveat in Finding 4. Precedent exists (`promoteStrictProofFindings`); output stays two-grade; the catalog default and the manifest severity are untouched.
2. **Direct-to-main gap (open question 2)**: Real and currently unmitigated; the failure-behavior bullet contradicts it (Finding 2). Close it with the local schema-surface contradiction check or document the gap as attestation.
3. **Grade scaling as tamper surface**: The mechanism is a per-document configuration and can exclude itself exactly where the diff check never runs (Finding 2). Unlike the rejected configurable gate-surface list, it has an independent diff check at merge time — but only there. The local contradiction check restores an independent, closed-vocabulary cross-check the engine owns.
4. **Milestones vs manifest byte-stability**: Nothing in milestones 1–2 breaks byte-stability, provided the catalog description and vocabulary edits go through the designed regen flow and the mirror test verifies it. The design is right to keep the door condition out of `rules.json` — a data-declared grade override in the manifest would be the rejected configurable-list surface again. Watch items: milestone 4's ratio-in-baseline (Finding 6) and milestone 3's second promotion path (Finding 8). The `closed_sets` addition must land in code tables first and regen once, same as every vocabulary change.

## Determinism check

No model calls, no network: the door is local frontmatter; pin resolution is local `git rev-parse`; the promotion is a pure function of local input. Same ledger, same repository state, same verdict. Pin resolution is already repository-state-dependent (shallow clone, gc) — the design inherits that, adds nothing new. Exit-code contract preserved: promotion sets severity `error`, so exit 1 on the FORCED path, 0 on advisory, unchanged elsewhere.
