---
title: "Runbooks"
type: reference
status: active
---

# Runbooks

This folder holds operational procedures a human or agent executes end to end: release pipelines, CI bootstrap, migrations.

## Rules

- A runbook declares machine-checkable gates in frontmatter `contract.stable`, one per step whose failure must stop the procedure. PYLON084 advises when none exist.
- Gate ids are `kind: cli` with `components:` naming the project whose tree contains the command. A renamed recipe trips PYLON003 before an execution does.
- A `superseded` or `retired` runbook moves into `runbooks/archive/` via `pylos status`. Superseded runbooks are archived, not deleted.
- Prefer step bodies under ASD-STE100: short active-voice sentences, one gate per step.
- Machine state lives in Preconditions; keep per-release flow and one-time setup apart.

This file ships with Pylos and is overwritten on update. Do not edit it. Put your own instructions in AGENTS.custom.md instead; Pylos never overwrites that file.

Read the contents of @AGENTS.custom.md
