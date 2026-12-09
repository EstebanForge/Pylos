# Proposal: built-in `runbook` doc type

Status: reviewed; peer review adopted 2026-12-09 (reviewer: Claude, session 6f32c590). Origin: the Baluard 0.17.4 release (2026-12-09) carried a 300-line release runbook as `type: reference`. Runbooks differ from references in one operational way: a stale reference misleads, a stale runbook breaks a live execution. The concept recurs (CI pipelines, release flows, migration procedures), so it ships as a built-in type.

## What a runbook is

An ordered operational procedure a human or agent executes end to end: one-time machine state, variants, numbered steps, and per-step gates whose exit 0 proves the step. Examples: a release pipeline, a CI bootstrap, a data migration.

## Design

### 1. Type registry (engine)

- `runbook` joins `TemplateKeys` (cli/internal/resolve/frontmatter_strict.go) with keys:
  `title, type, status, created, updated, owners, ticket, applies_to, artifact, components, description, tags, contract`
- `components` is required in practice: contract ids resolve against a registered project reached by `repo://` id or `components:` mapping.
- `contract` reuses the plan block shape (`stable: []`, `unstable: []`, `editing: []`). `stable` entries carry the machine-checkable gates. A working gate entry names a project and a command whose last word greps inside that project's tree, for example `kind: cli, id: "just release-publish", components: [baluard]`.
- The closed-payload gate (`closedPayloadErrors`, frontmatter_strict.go) accepts `plan` or `runbook`, so a typo in a contract entry key fails closed instead of passing silently.
- Resolution is type-agnostic: `checkContracts` resolves any doc's `contract.stable` via PYLON003. Verified in source.

### 2. Zone: `runbooks/` (full zone plumbing)

`cmd/pylos/new.go` `newDocTypes` gains `{typ: "runbook", template: "runbook", dir: "runbooks", status: "active"}`.

The reviewer corrected the rationale: `user-guide` is not a zone precedent (it carries no zone plumbing and its docs are status-untracked), and `configuration` is a subdir. The zone decision stands on its own merits: the product owner declares pipeline and CI runbooks are expected demand; a status-tracked lifecycle with archive handling and a first-class home is real value; the touchpoint list is complete and mechanical. Full checklist adopted (see the reviewer's B-list): allowedStatuses, statusMatchesFolder archive case, statusZoneOrder + transitions, scaffoldDirs, install docZones + productKeepers, doctor zoneBlurbs, product skeleton (runbooks/AGENTS.md, runbooks/archive/.gitkeep), init/product/selfupdate test lists, mirror tests.

Lifecycle: `active -> superseded | retired`; both terminal; superseded and retired move to `runbooks/archive/`. Transitions copy the references edges exactly. Superseded runbooks are archived, not deleted (conventions rule, not the decisions rule). `lint --fix` does not auto-move runbooks (consistent with references and investigations).

### 3. Shape rule (new pylon)

- **PYLON084 `runbook_no_gates` (advisory)**: a `type: runbook` doc carrying zero non-external `contract.stable` entries. Nudges authors to bind at least one machine-checkable command so recipe renames trip PYLON003 instead of tripping an execution. Emitted from the frontmatter pass, outside the `opts.HasCode` gate. External entries never count (they skip resolution, so they prove nothing).
- No body-shape lint. The template carries the shape (Overview / Variants / Machine state / Steps with gates / Traps / Teardown); STE and link rules already apply.

### 4. Contract command extension

`pylos contract <path>` accepts `type: plan` or `type: runbook`. The strict-proof block (`checkPlanEvidenceAndFalsifiers`, `checkSlicePlan`, `checkScenarioCoverage`) stays wrapped in `pf.Type == "plan"`. Without `strict_proofs` the command runs the base `checkContracts` pass for both types. Runbook gates do not appear in plan proof-coverage ratchets (`ratchet.go` is plan-only). The plan structure review (`checkPlanStructure`, PYLON020/021) stays plan-only.

### 5. Scaffolding and vocabulary mirror

- `pylos/templates/runbook.md` ships in the product skeleton. `templates/` is lint-skipped, so the template is hand-checked against STE and the key registry.
- `pylos manifest vocabulary` and `pylos manifest rules` regenerate the mirrors; byte-stable check after each.
- `pylos new runbook <slug> "<title>"` works via the newDocTypes entry.

### 6. Docs and dogfood

- cli/docs/vocabulary.md, docs/USAGE.md (`pylos new` types, `pylos contract` wording), docs/FEATURES.md section, docs/CHANGELOG.md entry; AGENTS.md zone lists (root, cli, pylos) and README.
- Dogfood lives in `examples/ledger/runbooks/release.md`, not in `pylos/`: the product ledger has no registered projects (its gates could not resolve), and `pylos/` ships verbatim to every user. The example ledger's `svc` project resolves a `kind: cli` gate.

### 7. Tests (test-first)

- TemplateKeys registry: runbook present; ledger-template union unaffected.
- Closed payload: a typo key in a runbook contract entry fails closed.
- PYLON003: a bare `cli` id with no `components` and no `repo://` fails with the project-target reason.
- PYLON084 fires advisory on a gateless runbook, silent with one non-external stable gate, silent when the only entry is `external: true`.
- `pylos contract` accepts runbook; strict block stays plan-only; non-plan non-runbook still rejected.
- Status folder rules: superseded/retired require `runbooks/archive/`; `pylos status` moves the file.
- `pylos new runbook`: lands in `runbooks/` with status `active`, passes lint on birth.
- Vocabulary mirror regen byte-stable; product build finds the new zone docs.

### 8. Migration path for existing ledgers

Early adoption needs no ledger-local template: an unknown doc type falls back to the union of all known frontmatter keys, and `contract` plus `applies_to` are already in that union. A `type: runbook` doc in `references/` lints today on any recent binary, minus closed-payload validation. After an engine upgrade, move the doc to `runbooks/` for the tracked lifecycle. Baluard's release doc is the first consumer.
