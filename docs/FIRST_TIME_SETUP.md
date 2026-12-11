---
title: "First-Time Setup"
type: meta
status: active
created: 2026-12-07
updated: 2026-12-07
---

# First-Time Setup

After `pylos init` or `scripts/install.sh`, an agent or maintainer can run the embedded CLI guide directly:

```bash
./bin/pylos skill first-time-setup
```

That command works even before a ledger exists. For daily ledger work after setup is complete, run:

```bash
./bin/pylos skill general-usage
```

## Setup sequence

1. Inspect the environment from inside the ledger root: run `./bin/pylos brief`, `./bin/pylos extensions list`, and `./bin/pylos doctor`.
2. Configure `manifests/pylos.yaml`: register code repositories under `projects:`, enable language resolvers under `extensions:`, and set `decision_prefix:`, `exclude:`, or `schemes:` as needed. See [pylos-yaml.md](../pylos/pylos-docs/pylos-yaml.md) and [adopting.md](../pylos/pylos-docs/adopting.md).
3. Regenerate manifests: run `./bin/pylos manifest rules`, `./bin/pylos manifest packages`, and `./bin/pylos manifest vocabulary`.
4. Populate `packages/<name>.md` manifests and migrate any existing docs into their target zones using `repo://<alias>/<path>` and `pylos://<path>` links.
5. Fix actionable `FORCED` findings, absorb accepted legacy debt once with `./bin/pylos lint --update-baseline`, and lock the advisory ratchet with `./bin/pylos review ratchet --update`.
6. Update `AGENTS.custom.md`, run `./bin/pylos install --agents` to add the parent workspace pointer, and run `./bin/pylos install --project <alias>` for each registered repository.
7. Verify with `./bin/pylos doctor`, `./bin/pylos brief`, and `./bin/pylos lint` (exit 0).
