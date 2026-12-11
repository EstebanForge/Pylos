# Binaries (`bin/`)

Holds the compiled `pylos` binary. The installer and `self-update` place it here; a source checkout builds it with `go build -o ../pylos/bin/pylos ./cmd/pylos` from the engine's `cli/` directory.

## Rules

- Do not hand-edit files in this directory.
- Update the binary by running the installer again or `self-update`; it replaces the binary and keeps your ledger files.

This file ships with Pylos and is overwritten on update. Do not edit it. Put your own instructions in AGENTS.custom.md instead; Pylos never overwrites that file.

Read the contents of @AGENTS.custom.md
