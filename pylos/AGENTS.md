# Pylos - Deterministic Architecture Record

Pylos stores shared architectural context, domain knowledge, and decisions. Keep documentation accurate or delete it. Source Code is Truth.

> Setting up a new or migrated ledger? Run `./bin/pylos skill first-time-setup`. Working day-to-day in an active ledger? Run `./bin/pylos skill general-usage` (or `./bin/pylos protocol agent` for the session loop).

## Zones

| Zone | Holds |
|---|---|
| `manifests/` | `pylos.yaml` (the knob surface: closed keys, unknown keys fail) plus generated `rules.json`, `packages.json`, `vocabulary.json`, `ratchet.json`, `baseline.json`. Never hand-edit the generated files. |
| `plans/` | Active and archived plans (`plans/archive/`). Accepted plans carry typed `contract:` entries checked against code. |
| `quirks/` | One trap per document: Symptom, Cause, Resolution. Bodies are append-only under the history law. |
| `decisions/` | Architecture decision records (`decisions/proposals/` for drafts). Superseded decisions are deleted in the successor's change; no archive. |
| `conventions/` | Enforced team conventions; `enforced` ones must carry `enforced_by:`. |
| `domain/` | Entity documents (`domain/entities/`) and machine state charts; the map the engine links and checks. |
| `packages/` | Package manifests: what each component does, `depends_on:`, protected globs, exposes. |
| `investigations/`, `proposals/`, `references/`, `tickets/`, `prompts/`, `skills/` | Working records and reusable material; each zone indexes itself in its `AGENTS.md`. An audit folder appears when the first audit lands. |
| `runbooks/` | Operational procedures a human or agent executes end to end; each declares machine-checkable gates in `contract.stable`. Superseded and retired entries archive in `runbooks/archive/`. |
| `stories/` | User-story sets: requested features as stories with buildable acceptance criteria, each mirroring a named upstream source (`source:`, `source_version:`, `source_updated:`; PYLON085). Superseded sets archive in `stories/archive/`. |
| `templates/` | Scaffold sources for `pylos new` and `pylos import`. |
| `protocols/` | Agent protocols rendered by `pylos protocol` (`agent`, `reflect`). |
| `extensions/` | Local resolver extensions; `_`-prefixed subfolders are scratch. |
| `pylos-docs/` | Product reference for authors: installing guide, pylos.yaml, parity spec, CI boundary, adopting guide. |

## Path Schemes

Pylos documents reference files with URI schemes, never machine paths.

| Scheme | Names | Behavior |
|---|---|---|
| `repo://<alias>/<path>` | Any file inside a project registered in `manifests/pylos.yaml` | Resolved against the project's base branch (`ref:` in `manifests/pylos.yaml` or package frontmatter, else `main`). |
| `repo://<alias>@<branch>/<path>` | In-flight code on a named branch | Naming only, never resolved against base branch. |
| `pylos://<path>` | Any Pylos document | Resolved relative to the Pylos root; a missing document fires `PYLON012`. |

## Rules

1. **Check before coding.** Run `pylos check <paths...>`, add `--plan <plan>` when you work that plan, or scan `plans/` for overlapping contracts.
2. **Use templates.** Scaffold new documents with `pylos new` or from `templates/`. Preserve frontmatter fields.
3. **Define typed contracts.** Contract entries require `kind` and `id`. Core kinds: `file`, `glob`, `symbol`, `route`, `cli`, `event`, `schema`, `tla`, `lean`. Enabled extensions in `manifests/pylos.yaml` add language kinds (`go-symbol`, `rust-item`, `ts-export`, `py-symbol`, `php-symbol`, `wp-hook`); `js-export`, and more; `pylos extensions schema` lists what your ledger enables.
4. **Keep decisions immutable in meaning.** A direction change means a new decision with `supersedes:` naming the old one, and the old file deleted in that same change. Controlled-language reflow is legal: every old word must survive, in order; deletions and reordering fire `PYLON074`.
5. **Keep quirks append-only.** Append new observations at the end. Sentence splits, link wraps, and new sections may carry the old words forward; removing or reordering them fires `PYLON075`.
6. **Change statuses with the command.** `pylos status <doc> <new-status>` validates the transition against the vocabulary and moves documents the vocabulary places elsewhere; hand-editing `status:` risks an illegal edge.
7. **Use Simplified Technical English (ASD-STE100).** Write direct technical English. Limit procedural sentences to 20 words and descriptive sentences to 25 words. Use active voice and present tense. Write the smallest text that carries the meaning, nothing else. Sentence limits measure each sentence across wrapped lines; a line break inside a sentence never resets the limit. The fix is several short sentences, not more lines.
8. **Use closed vocabularies.** Frontmatter `status:` accepts only the values listed in `manifests/vocabulary.json`.
9. **Honor check grades.** `FORCED` (exit 1) stops work. `ADVISORY` (exit 0) informs and lets work proceed.
10. **Underscore directories are not content.** Any directory whose name starts with `_` (for example `extensions/_examples/`) is example or scratch space; the CLI never lints, indexes, lists, or dispatches anything under it.

## CLI Commands

- `pylos lint [--changed] [--doc-only] [--fix] [--update-baseline] [--allow-external-extensions] [--format=human|json|sarif]` - judge the ledger, or the staged docs, against every rule. Advisories exit 0; FORCED findings exit 1.
- `pylos contract <plan> [--format=human|json|sarif]` - resolve one plan's typed contracts against real code.
- `pylos check <paths...> [--plan <plan>] [--stop-block] [--format=human|json|sarif]` - ground-check specific paths before editing them. `--plan` holds that active plan as yours.
- `pylos brief [--budget <lines>] [--format=human|json]` - one-line orientation: root, projects, extensions, doc count.
- `pylos context <paths...> [--plan <plan>] [--preamble] [--format=human|json]` - load the docs and contracts that surround given paths.
- `pylos context --diff-since <ref> [--manifest]` - list surfaces whose code moved since a ref but whose docs did not.
- `pylos context --graph <package> [--depth N]` - compare a package's actual import graph against its declared `depends_on`.
- `pylos context --slice <plan> [--format=human|json]` - render the slice of the map one plan touches.
- `pylos staleness [--package <pkg>] [--fix]` - find documents past their zone's age gate.
- `pylos status <doc-path> <new-status> [--format=human|json]` - apply a legal status transition; moves documents the vocabulary places elsewhere.
- `pylos machine export <entity> --format tla [--out <path>]` - export a domain machine's state chart as a deterministic TLA+ skeleton.
- `pylos review plan <path>` - judge one plan's structure and contract entries.
- `pylos review postmortem [path] [--check-sources]` - judge quirk postmortems and verify their cited sources.
- `pylos review staleness [--package <pkg>] [--fix]` - the staleness pass as a review lens.
- `pylos review ratchet [--update]` - block when advisory counts rise above the recorded baseline.
- `pylos review rework [--window <period>] [--package <pkg>]` - measure fix and refactor churn over feat-changed paths.
- `pylos review trends [--window <period>] [--package <pkg>]` - reconstruct rule counts over ledger history.
- `pylos review history [--base <ref>]` - enforce the history rules (`PYLON074`, `PYLON075`, `PYLON076`) over a commit range.
- `pylos review merge-danger --body <file|-> [--base <ref>]` - validate a PR body's declared merge door against the derived blast radius.
- `pylos review release-surface --pinned-releases <dir> [--base <ref>]` - compare pinned release surfaces against HEAD.
- `pylos review gate-surface [--base <ref>]` - flag edits to the gates themselves.
- `pylos review annotations --from <file|-> [--path-prefix <p>]` - convert findings into GitHub check annotations for CI.
- `pylos harvest pr --diff <patch|-> [--metadata <json>]` - extract symbol and quirk candidates from a merged PR's diff.
- `pylos sync [--detached]` - fetch origin in the background and fast-forward when the tree is clean.
- `pylos review-brief <plan> [--stdout] [--base <ref>] [--validate <file> | --validate-resolutions <file>]` - generate a reviewer packet for a plan.
- `pylos protocol [list|<name>] [--template <path>]` - render an agent protocol (`reflect` is the hygiene pass; `agent` is the session loop).
- `pylos skill [list|first-time-setup|general-usage]` - print an embedded agent skill for first-time setup or daily ledger work.
- `pylos reflect [--template <path>]` - run the hygiene reflection protocol.
- `pylos extensions [list|schema]` - list enabled language extensions and their contract kinds.
- `pylos map [--type <t>] [--package <p>] [--tag <t>] [--status <s>] [--folder <dir>] [--query <q>] [--limit <n>] [--all]` - find documents by zone, status, or query.
- `pylos search <query> [--limit <n>] [--all]` - full-text query over the indexed ledger.
- `pylos gate pre-commit|pre-push` - the commit and push gates, callable directly; the shipped hooks exec these.
- `pylos gate code-pre-commit [--project <alias>]` - the code-repo gate: checks staged paths in a mapped repository against the ledger.
- `pylos manifest [rules|packages|product] [--check]` - write or verify the generated manifest schemas.
- `pylos doctor [--fix]` - health-check the ledger and its wiring.
- `pylos receipt [--last N] [--command <name>]` - print the serve-time audit trail, if the ledger opted in.
- `pylos self-update --from <dir> [--dry-run] [--force]` - apply a staged release, protecting user edits.
- `pylos self-update --rollback [--dry-run]` - restore the previous release from its backup.
- `pylos explain <rule_id>` - print one rule's semantics and fix hint.
- `pylos import <file.md>... [--type <t>] [--name <kebab>] [--profile okf] [--write]` - ingest outside documents as typed ledger drafts.
- `pylos install [--force]` - wire the gate hooks into this ledger's git repository.
- `pylos install --project <alias> [--force]` - wire a mapped code repository to this ledger: shim, local `core.hooksPath`, and `git config pylos.root`.
- `pylos init [dir]` - scaffold a fresh Pylos.
- `pylos new <type> <name> [--title <t>] [--number]` - create a typed document from the ledger's own template.

## Exit codes

0 clean or advisory-only, 1 blocking findings, 2 usage error, 3 no ledger root.

This file ships with Pylos and is overwritten on update. Do not edit it. Put your own instructions in AGENTS.custom.md instead; Pylos never overwrites that file.

Read the contents of @AGENTS.custom.md
