---
title: "Pylos Docs Index"
type: meta
status: active
created: 2026-11-19
updated: 2026-11-27
---

# Pylos docs index

Documentation about Pylos and the `pylon` CLI. This folder is the source repository's manual; the reference pages that travel inside a ledger live in `pylon/pylon-docs/`.

- [FEATURES.md](FEATURES.md): feature guide: what each zone and command fixes, with the workflows and the exit codes; the command dictionary lives in USAGE.md.
- [INSTALL.md](INSTALL.md): how to install `pylon`, initialize a Pylos ledger, register projects, and wire git hooks or CI.
- [UPDATING.md](UPDATING.md): how to update an existing pylon to a new release: the piped installer, manual `self-update`, the three-way file merge, and drift review.
- [USAGE.md](USAGE.md): daily workflow, CLI command reference, contracts, and lifecycle rules.
- [EXTENSIONS.md](EXTENSIONS.md): how to enable built-in language extensions and author custom `pylon-ext-<name>` plugins.
- [SPINE.md](SPINE.md): design philosophy, zero-model determinism, and the closed agent loop.
- [CHANGELOG.md](CHANGELOG.md): release history and origin timeline.
- [benchmarks/](benchmarks/): dated latency receipts from `scripts/bench.sh`, the only accepted form of a performance claim.
- [../pylon/pylon-docs/pylon-yaml.md](../pylon/pylon-docs/pylon-yaml.md): schema and examples for `manifests/pylon.yaml`, the per-ledger configuration file (ships inside every ledger).
- [../pylon/pylon-docs/adopting.md](../pylon/pylon-docs/adopting.md): bringing a ledger that predates Pylos under the engine, knob by knob (ships inside every ledger).
- [../pylon/pylon-docs/parity-spec.md](../pylon/pylon-docs/parity-spec.md): the declarative parity spec: language profiles, machine declarations, and the machine discipline (ships inside every ledger).
