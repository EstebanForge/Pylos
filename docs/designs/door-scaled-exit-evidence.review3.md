# Review 3: door-scaled exit evidence (proportionality), post-fix draft

Reviewer: fresh-context Design Critic Goldfish. Mode: REVIEW.
Baseline read: `docs/SPINE.md`, `AGENTS.md`, both prior reviews
(`door-scaled-exit-evidence.review.md`, `review2.md`), and the engine code this
design touches (`artifact_pin.go`, `artifact_pin_test.go`, `status_evidence.go`,
`status_command.go`, `cmd/pylos/main.go`, `lint.go`, `ratchet.go`,
`merge_danger.go`, `frontmatter_strict.go`, `vocabulary_manifest.go`,
`report/report.go`, `catalog.go`, `manifests/rules.json`,
`manifests/vocabulary.json`, `manifests/ratchet.json`, `docs/CHANGELOG.md`,
`pylos/templates/plan.md`). No Go toolchain exists in this environment, so test
results are verified by reading, not by running.

## Verdict

**REVISE (text-only) — one new major, five nits; every claimed fix confirmed.**
The emission-grade blocker is genuinely fixed: PYLON087 emits advisory at both
sites (`advFinding`, `artifact_pin.go:46,53`), the catalog and `rules.json` say
advisory, and a test asserts severity *and* grade (`assertPinAdvisory`,
`artifact_pin_test.go:62-80`, invoked in the fail-first test). The ordered
ratchet movement, the corrected DOWNGRADE direction, the door-stripping flip
side, the USAGE.md deliverable, and the sorted closed-set rendering are all now
in the document and all match the code. What remains: the design's central
implementation move — "moves the pin check into the shared evaluation path" —
collides with a latent property of the transition path it does not mention:
`ApplyStatus` refuses on any returned finding and the `status` command exits 1
on any returned finding, both grade-blind. Moving a scaled (advisory-default)
finding into that path makes every two-way and undeclared plan unshippable on
an advisory, contradicting the design's own failure table. One sentence and one
test fix it.

---

## Findings

### 1. Major — The shared path is grade-blind at the transition; an advisory pin finding would refuse the ship and exit 1

- **Affected scope**: Design sections "Where the door is read" and "Failure
  behavior" (third bullet); Milestone 2; `cli/internal/rules/status_command.go:115`
  (`if blockers := statusTransitionBlockers(...); len(blockers) > 0` → refuse),
  `cli/cmd/pylos/main.go:636-641` (`if len(findings) > 0` → render, exit 1),
  `ApplyStatus` contract comment ("Returned findings are blocking").
- **Finding**: The design says the pin check moves "into the shared evaluation
  path ... so a one-way shipped plan with an unresolved pin is FORCED at lint
  and refused by `pylos status <plan> shipped` alike," and "Unresolved pin
  otherwise: advisory." But the transition caller never looks at grade: any
  finding returned by `statusEvidenceFindings` refuses the move, and the
  command exits 1. Grade-blindness is invisible today only because every
  current emission in that path is `errFinding` (FORCED). Implement the
  mechanism as written — emit the pin finding through the shared path at its
  scaled grade — and a two-way or undeclared shipped plan with an unresolved
  pin becomes unshippable at the transition while `lint` says advisory, exit 0.
  That is the exact lint/transition drift the design set out to eliminate, in
  the opposite direction, and it contradicts the spine's ADVISORY-means-exit-0
  contract at a user-facing command.
- **Recommendation**: State the refusal semantics explicitly, either: (a) the
  transition refuses only on FORCED (severity `error`) findings — filter in
  `ApplyStatus`, whose "returned findings are blocking" comment becomes
  grade-dependent and must be rewritten — or (b) the shared helper returns the
  pin finding to the transition path only in its FORCED form, with the
  advisory instances emitted lint-side only. Add the complementary test
  Milestone 2 currently lacks: two-way or undeclared plan + unresolved pin →
  `pylos status <plan> shipped` **succeeds** (exit 0), while the one-way case
  is refused (exit 1). "Fail-first tests at the transition boundary" must name
  both directions.

### 2. Nit — The exit-code delta in Milestone 2's CHANGELOG bullet documents a migration no user can observe

- **Affected scope**: Milestone 2 (CHANGELOG deliverable); "Manifest and
  ratchet interaction" (first ratchet step); `docs/CHANGELOG.md` (PYLON087
  under "Unreleased", 2026-12-13), `cli/internal/version` (`Version = "1.6.0"`
  = latest tag).
- **Finding**: The parenthetical "(two-way and undeclared plans move from the
  pre-fix FORCED emission to advisory)" describes a delta that never shipped:
  PYLON087 is unreleased, so no user ever ran the FORCED emission. The
  user-visible delta of Milestone 2 runs the other way — one-way shipped plans
  move advisory → FORCED (exit 0 → 1), a tightening. Writing the stated
  parenthetical into the changelog documents internal history while omitting
  the real change. The ratchet section's first step ("the emission-grade fix
  moves pins into the advisory counts") carries the same development-history
  framing: every ledger adopting the next release sees the pins arrive
  advisory as an ordinary new-rule rise, absorbed by the same one-time
  `--update`. Harmless mechanically, but the attribution will confuse the
  release-notes reader.
- **Recommendation**: Rewrite the parenthetical: "one-way shipped plans with
  unresolved pins now exit 1; two-way and undeclared stay advisory at the
  rule's first-released default." Optionally reword the ratchet step as
  new-rule adoption.

### 3. Nit — "The finding grade is FORCED" is not the exit path; severity must move too

- **Affected scope**: "Grade scaling" bullet 1; Milestone 2;
  `report/report.go:50-57` (`HasBlocking` keys on `Severity == error`),
  `cmd/pylos/main.go:1136-1138` (exit 1 via `HasBlocking`),
  `lint.go:268-276` (precedent sets both fields).
- **Finding**: Grade is the display vocabulary; the lint exit code reads
  severity. A promotion that sets only `Grade = FORCED` renders FORCED and
  exits 0. The precedent the design cites sets both (`promoteStrictProofFindings`
  writes `Grade = FORCED` **and** `Severity = "error"`), so following precedent
  is sufficient — but the design never says so, and the two fields are easy to
  conflate.
- **Recommendation**: One clause in Milestone 2: the promotion follows the
  `promoteStrictProofFindings` pattern (grade and severity together), since
  `HasBlocking` keys on severity.

### 4. Nit — The contradiction check cannot reuse `schemaContractSurfaces` verbatim; the corpus table excludes shipped plans

- **Affected scope**: "Who owns the trigger" (direct-to-main bullet);
  Milestone 2; `merge_danger.go` (`schemaContractSurfaces` filters
  `pf.Status != "accepted" && pf.Status != "in-progress"`).
- **Finding**: The check's statement is correct — "The plan's own frontmatter
  proves the contradiction." But the only existing implementation of
  "the merge gate's own rule" walks the corpus and skips shipped plans by
  status filter, so it can never see the surface of the shipped plan under
  judgment. An implementer reaching for the existing helper produces a
  plausible-looking check that silently fires only on *other* plans' surfaces
  and skips exactly the target population.
- **Recommendation**: One sentence in Milestone 2: the check reads the judged
  plan's own `contract.stable` directly; the corpus helper is the wrong tool
  here (status filter excludes shipped plans).

### 5. Nit — "`pylos new` scaffolds it" leaves the scaffolded value unspecified, and every option has a cost

- **Affected scope**: Milestone 1; `pylos/templates/plan.md` (current template
  has no `door:` line); Milestone 4 (`door_undeclared` nudge population).
- **Finding**: `door: ""` is outside the closed set, so the new enforcer fires
  on every fresh plan. `door: two-way` births every plan declared-permissive
  and hollows out Milestone 4's nudge population (nudge targets
  created-after-ship plans; a scaffolded `two-way` makes them all declared).
  Omitting the key contradicts "scaffolds it." The design must pick and own
  one.
- **Recommendation**: Either scaffold no key (a commented placeholder line) —
  making "scaffolds the line" precise — or scaffold a value explicitly and
  record which population that removes from the undeclared side.

### 6. Nit — The ratchet.json rejection rationale sits beside an existing stored ratio in the same file

- **Affected scope**: "Rejected alternatives" (last bullet);
  `ratchet.go:260-266` (`writeRatchetBaseline` persists `proof_coverage`),
  `pylos/manifests/ratchet.json:5-15` (`contract_ratio`, `machine_ratio`,
  `formal_ratio`).
- **Finding**: "A computed document fact in the baseline violates the spine's
  manifest principle" is too broad: `ratchet.json` already stores
  proof-coverage ratios computed from plan frontmatter and code resolution.
  The rejection is right on the merits — a declaration rate would be pure
  frontmatter bookkeeping that feeds nothing and goes stale — but the blanket
  principle claim contradicts existing practice in the very file under
  discussion, which invites the "why not store ours too" argument.
- **Recommendation**: Narrow the rationale: stored proof coverage is
  recomputed at every `--update` and tracks code resolution; a declaration
  rate would be a document fact with no consumer. Or drop the principle
  citation and reject on the no-consumer ground alone.

---

## Focus-point confirmation (all six claimed fixes verified against code)

1. **Emission-grade fix (commit a5b9794)** — Confirmed. Both PYLON087 sites
   call `advFinding` (`artifact_pin.go:46,53`; severity advisory, grade
   advisory per `lint.go:1242-1251`). Catalog `Severity: "advisory"`
   (`catalog.go:102`), `rules.json:563-567` advisory. The grade assertion
   exists and is invoked inside the fail-first test (`assertPinAdvisory`
   checks `Severity` **and** `Grade`, `artifact_pin_test.go:62-80`, called at
   line 80). "The advisory default below is the real starting state" is true
   of the tree.
2. **Ordered ratchet movement (rise, absorb, drop)** — Confirmed and
   mechanically correct. `advisoryCounts` counts `Severity == advisory` and
   PYLON087 is not in `clockDrivenRules` (`ratchet.go:55,320`), so pins enter
   the counts; `RunRatchet` fires PYLON042 only on `counts[key] > base`
   (`ratchet.go:114`) and drops pass silently; the budget-tightness reason for
   `--update` is stated. Ordering (rise → absorb once → promotion removes
   one-way findings) matches the mechanism. Attribution nit only (Finding 2).
3. **Corrected DOWNGRADE direction** — Confirmed. `deriveMergeDanger` blocks
   `MERGE_DANGER_DOWNGRADE` only when the author line says two-way over a
   derived one-way diff (`merge_danger.go:175-181`); a one-way line over the
   derived minimum gets advisory `MERGE_DANGER_DERIVED`; one-way lines are
   consistency-checked via release marker or `Data migration:` pairing
   (`validateOneWayConsistency`). Failure bullet 4 now states exactly what the
   code does.
4. **Door-stripping flip side** — Confirmed and written down as the
   author-side-trigger answer. Stripping `door: one-way` flips the finding
   back to advisory, the count rises above baseline, and PYLON042 (severity
   error, grade FORCED, `ratchet.go:287-296`) blocks; `gate pre-push` runs the
   ratchet once a baseline exists (`gate.go:279-290`). Shipped plans live in
   `plans/archive/` and are linted — the pin tests plant fixtures there and
   `Lint` fires — so the flip side works post-archive.
5. **USAGE.md deliverable in Milestone 2** — Confirmed. The attestation note
   for the direct-to-main residue is now a named deliverable, matching the two
   promises in "Who owns the trigger" and resolved question 2.
6. **Sorted closed-set rendering** — Confirmed and genuinely required.
   `mergeDangerDoors` is a `map[string]bool` (`merge_danger.go:32`);
   `closedSetMap` marshals sets and values in declaration order, not sorted
   (`vocabulary_manifest.go:206-216`), so values must pass through
   `slices.Sorted` for byte-stable regen. The mirror test exists
   (`TestVocabularyMirrorMatchesEngine`, `manifest_mirror_test.go:20`).

## Carry-forward topology claims (unchanged, re-verified)

- `statusEvidenceFindings` emits PYLON009, PYLON065, PYLON031, PYLON010 only
  (`status_evidence.go:23-34`); `statusTransitionBlockers` is exactly that
  call (`status_command.go:66-69`); `artifactPins` is reachable only from the
  lint corpus pass (`doc_lifecycle_rules.go:90`). The design's "today they do
  not share it" premise is accurate.
- `promoteStrictProofFindings` promotes PYLON040/045/046/082 (`lint.go:268-276`).
- The plan strict key set lacks `door` (`frontmatter_strict.go:28`) — the
  Milestone 1 entry is real and needed.
- The `closed_sets` mechanism exists with the `ai_authored_contributed` /
  `enforced_by: PYLON041` precedent (`vocabulary.json:486-495`); the
  `closedSets` declaration table lives in code (`vocabulary_manifest.go:50-51`),
  same package as `mergeDangerDoors` — one table can genuinely feed both.
- Fail-open skips: `pinToplevel` (non-repo → skip) and `pinShallow`
  (only definitive "false" proves history) carry the semantics the design
  promises verbatim.
- Exit codes: `renderFindings` exits 1 via `HasBlocking` (severity-keyed),
  0 otherwise; the `status` command exits 1 on any returned finding
  (Finding 1).

## Determinism check

Unchanged and sound: no model calls, no network; the door is local
frontmatter; the contradiction check is a pure function of the plan's own
frontmatter; pin resolution is local `git rev-parse` with inherited
repository-state dependence and fail-open skips; output stays two-grade. The
two grade-path caveats above (transition refusal semantics, severity vs grade)
are specification gaps, not determinism risks: both fixes are pure functions
of local input.
