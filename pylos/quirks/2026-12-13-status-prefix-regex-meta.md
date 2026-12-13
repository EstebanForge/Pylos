---
title: "Troubleshooting: status command panicked on decision prefix with regexp metacharacters"
type: quirk
status: active
created: 2026-12-13
updated: 2026-12-13
owners:
  - Pylos
package: ""
description: "pylos status on a decisions doc compiled the decision-name regex from the raw configured prefix; lint quotes it. A prefix like DEC( panicked MustCompile on every decisions transition."
sources: []
contracts: []
guard: "test"
guardrail: ""
verified_by: "repo://pylos/cli/internal/rules/status_evidence_test.go::TestRegression_PYLON010_StatusPrefixRegexMeta"
links: []
ai_authored_contributed: ""
volume_pressure: ""
tags: [troubleshooting]
---

# Troubleshooting: status command panicked on decision prefix with regexp metacharacters

## Symptom

`pylos status decisions/D0001-x.md accepted` crashed with a regexp compile panic when `decision_prefix:` in `manifests/pylos.yaml` contains regexp metacharacters such as `(`. Lint handled the same prefix fine.

## Cause

Lint compiled the decision-name regex through `regexp.QuoteMeta`, but the status command compiled it from the raw prefix string. Two copies of the same predicate had drifted: only one got the escaping fix.

## Resolution

1. Both paths now share one evidence function (`statusEvidenceFindings`); the status command quotes the prefix the same way lint does.
2. When a predicate exists in both lint and a mutating command, extract one shared function instead of copying the checks.
