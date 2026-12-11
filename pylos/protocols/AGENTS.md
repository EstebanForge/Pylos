# CLI Protocol Templates

This directory is consumed directly by the `pylos` CLI (`pylos protocol <name>`, `pylos reflect`).

## Rules

- Edit `.md` files here only to customize the Go `text/template` protocols rendered by `pylos`.
- Preserve template variables (`{{.Root}}`, `{{.Bin}}`, `{{.Extensions}}`, `{{.Projects}}`).
- If a file is removed from this directory, `pylos` falls back to its compiled-in default in `cli/templates/`.

This file ships with Pylos and is overwritten on update. Do not edit it. Put your own instructions in AGENTS.custom.md instead; Pylos never overwrites that file.

Read the contents of @AGENTS.custom.md
