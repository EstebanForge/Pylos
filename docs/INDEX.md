---
title: "Pylos Docs Index"
type: meta
status: active
created: 2026-11-19
updated: 2026-12-08
---

# Pylos docs index

Documentation about Pylos and the `pylos` CLI. This folder is the source repository's manual; the reference pages that travel inside a ledger live in `pylos/pylos-docs/`.

- [FEATURES.md](FEATURES.md): feature guide: what each zone and command fixes, with the workflows and the exit codes; the command dictionary lives in USAGE.md.
- [INSTALL.md](INSTALL.md): how to install `pylos`, initialize a Pylos ledger, register projects, and wire git hooks or CI.
- [FIRST_TIME_SETUP.md](FIRST_TIME_SETUP.md): post-install setup sequence (`pylos skill first-time-setup`) for configuring `pylos.yaml`, migrating docs, baselining debt, and wiring hooks.
- [UPDATING.md](UPDATING.md): how to update an existing pylos to a new release: the piped installer, manual `self-update`, the three-way file merge, and drift review.
- [USAGE.md](USAGE.md): daily workflow, CLI command reference, contracts, and lifecycle rules.
- [EXTENSIONS.md](EXTENSIONS.md): how to enable built-in language extensions and author custom `pylos-ext-<name>` plugins.
- [SPINE.md](SPINE.md): design philosophy, zero-model determinism, and the closed agent loop.
- [CHANGELOG.md](CHANGELOG.md): release history and origin timeline.
- [benchmarks/](benchmarks/): dated latency receipts from `scripts/bench.sh`, the only accepted form of a performance claim.
- [../pylos/pylos-docs/installing.md](../pylos/pylos-docs/installing.md): where a ledger can live: the supported layouts for an existing workspace, monorepo, or single repository, with a directory tree per layout (ships inside every ledger).
- [../pylos/pylos-docs/pylos-yaml.md](../pylos/pylos-docs/pylos-yaml.md): schema and examples for `manifests/pylos.yaml`, the per-ledger configuration file (ships inside every ledger).
- [../pylos/pylos-docs/adopting.md](../pylos/pylos-docs/adopting.md): bringing a ledger that predates Pylos under the engine, knob by knob (ships inside every ledger).
- [../pylos/pylos-docs/parity-spec.md](../pylos/pylos-docs/parity-spec.md): the declarative parity spec: language profiles, machine declarations, and the machine discipline (ships inside every ledger).
