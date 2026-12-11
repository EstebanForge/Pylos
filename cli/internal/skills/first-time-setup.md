---
name: first-time-setup
description: Configure a fresh or migrated Pylos ledger, register code repositories, enable language extensions, absorb legacy debt, and wire git hooks.
---

# Pylos First-Time Setup

Run these steps once after `pylos init` or `scripts/install.sh`. Execute every `./bin/pylos` command from inside the ledger root (or pass `--pylos <path>`).

## 1. Inspect the environment

Run these read-only checks before editing configuration:

```bash
./bin/pylos brief
./bin/pylos extensions list
./bin/pylos doctor
```

**Done when:** you know the installed binary version, available language extensions, and current project count.

## 2. Configure `manifests/pylos.yaml`

Open `manifests/pylos.yaml` and `pylos-docs/pylos-yaml.md`. Top-level keys are closed; unknown keys fail validation.

- **Projects:** register every code repository under `projects:` with `path:`, `repo:`, `ref:`, and `tier:`.
- **Extensions:** enable language resolvers (`rust`, `typescript`, `go`, `php`, `python`, etc.) globally under `extensions:` and per project under `projects.<alias>.extensions:`.
- **Decision prefix:** set `decision_prefix:` (default `D`) if existing ADRs use another prefix such as `ADR` or `A`.
- **Exclusions:** add `exclude:` globs for generated, vendored, or spike source trees inside the ledger.
- **Schemes:** declare custom URI schemes under `schemes:` if existing documents link outside `repo://` and `pylos://`.

**Done when:** every tracked repository and language extension is declared in `manifests/pylos.yaml`.

## 3. Regenerate manifests

Never hand-edit generated JSON manifests. Regenerate them from configuration and package docs:

```bash
./bin/pylos manifest rules
./bin/pylos manifest packages
./bin/pylos manifest vocabulary
```

**Done when:** all three commands exit 0 without drift warnings.

## 4. Populate initial docs and package maps

- **Packages:** create one `packages/<name>.md` (`type: package`) for every crate, app, or service you track. Link dependencies via `depends_on:` and list owned paths.
- **Migrating existing docs:**
  - Check allowed `status:` values and per-type frontmatter keys in `manifests/vocabulary.json`.
  - Place ADRs in `decisions/` using `<decision_prefix>NNNN-<slug>.md` (only `proposed` or `accepted` are valid; move or rewrite superseded records).
  - Prefix active plans in `plans/` with `feature-`, `refactor-`, `chore-`, `docs-`, or `perf-`.
  - Prefix investigations in `investigations/` with `YYYY-MM-DD-<slug>.md` and include `## Root Cause` and `## Resolution` when closed.
  - Replace local machine paths with `repo://<alias>/<path>` and `pylos://<path>`.
  - Exclude secrets or internal-only notes if the ledger will be public.
  - Update any moved-doc links left behind in the code repository (`README.md`, `AGENTS.md`, `justfile`).

**Done when:** all migrated docs sit in their target zones with valid frontmatter and URI links.

## 5. Absorb legacy debt and set the ratchet

Fix actionable `FORCED` findings first. If migrated documents carry accepted legacy debt, record the baseline once and lock the advisory ratchet:

```bash
./bin/pylos lint --update-baseline
./bin/pylos review ratchet --update
```

**Done when:** `./bin/pylos lint` exits 0.

## 6. Customize `AGENTS.custom.md` and wire hooks

1. Update `AGENTS.custom.md` with project-specific zones, URI prefixes, and local conventions.
2. Wire parent workspace guidance and code-repo pre-commit gates:

```bash
./bin/pylos install --agents
./bin/pylos install --project <alias>
```

Repeat `--project <alias>` for each registered repository.

**Done when:** `./bin/pylos doctor` and `./bin/pylos brief` report the expected projects, extensions, and clean health, and `./bin/pylos lint` exits 0.
