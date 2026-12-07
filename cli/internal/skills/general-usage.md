---
name: general-usage
description: Daily workflow, rules, and CLI reference for working in an initialized Pylos ledger.
---

# Pylos General Usage

Use this workflow for every day-to-day task in a Pylos-mapped workspace. Run `./bin/pylos` from the ledger root (or pass `--pylos <path>`).

## Daily workflow

1. **Orient.** Run `./bin/pylos brief` and `./bin/pylos map` (or `./bin/pylos search "<query>"`) to find active plans, packages, and quirks for the area.
2. **Check ground before editing code.** Run `./bin/pylos check <paths...>` and `./bin/pylos context --preamble <paths...>`. Add `--plan <plan>` when working an accepted plan. Stop on any `FORCED` finding.
3. **Scaffold new documents.** Create records with `./bin/pylos new <type> <name>` (or from `templates/`) so zone placement, dates, and frontmatter stay valid.
4. **Update status via CLI.** Run `./bin/pylos status <doc-path> <new-status>` so transitions validate against `manifests/vocabulary.json` and archive moves rebase relative links.
5. **Gate before committing.** Run `./bin/pylos lint --changed` before committing and `./bin/pylos lint` before pushing. Fix every `FORCED` finding; review advisories.

## Core ledger rules

- **Source code is truth.** Verify every claim against the project's configured `ref:` branch in `manifests/pylos.yaml`.
- **URI schemes only.** Reference code with `repo://<alias>/<path>` and ledger docs with `pylos://<path>`. Never write local machine paths.
- **Typed contracts.** Every contract entry needs `kind` and `id`. Run `./bin/pylos extensions schema` to see enabled language kinds (`rust-item`, `ts-export`, `go-symbol`, etc.).
- **Decisions are immutable in meaning.** To change direction, create a new decision with `supersedes:` naming the old file and delete the old file in the same change.
- **Quirks are append-only.** Add new observations at the end of a quirk; never delete or reorder existing words.
- **ASD-STE100 prose.** Write active-voice, present-tense English. Keep procedural sentences under 20 words and descriptive sentences under 25 words.
- **Never hand-edit generated manifests.** Regenerate `rules.json`, `packages.json`, and `vocabulary.json` with `./bin/pylos manifest <name>`.

## Essential commands

| Need | Command |
|---|---|
| Workspace census | `./bin/pylos brief` |
| Collision check | `./bin/pylos check <paths...> [--plan <plan>]` |
| Architectural context | `./bin/pylos context <paths...> [--preamble]` |
| Full-text search | `./bin/pylos search "<query>"` |
| Explain a rule | `./bin/pylos explain <PYLON_ID>` |
| Lint ledger | `./bin/pylos lint [--changed]` |
| Health check | `./bin/pylos doctor` |
| Agent session loop | `./bin/pylos protocol agent` |
| Session retro | `./bin/pylos reflect` |
