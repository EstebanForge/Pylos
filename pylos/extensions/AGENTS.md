# Extensions (`extensions/`)

This directory holds drop-in `pylos-ext-<name>` executables consumed by the `pylos` CLI.

## Rules

- Name executables `pylos-ext-<name>` and mark them executable (`chmod +x`).
- Follow the v1 JSON stdin/stdout contract in `../manifests/extensions.json`.
- Enable each extension in `../manifests/pylos.yaml` under `extensions:` (globally or per project).
- Inspect active and available extensions with `../bin/pylos extensions list`.

This file ships with Pylos and is overwritten on update. Do not edit it. Put your own instructions in AGENTS.custom.md instead; Pylos never overwrites that file.

Read the contents of @AGENTS.custom.md
