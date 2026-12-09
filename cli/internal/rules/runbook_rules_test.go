// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/estebanforge/pylos/cli/internal/report"
)

func runbookKB(t *testing.T) string {
	t.Helper()
	kb := t.TempDir()
	proj := t.TempDir()
	mustWrite(t, filepath.Join(proj, "justfile"), "release-publish:\n\t./scripts/release.sh\n")
	mustWrite(t, filepath.Join(kb, "manifests/pylos.yaml"), "version: 1\nprojects:\n  svc:\n    path: "+proj+"\n    ref: main\n")
	// An incoming link so the runbook never fires the orphan advisory.
	mustWrite(t, filepath.Join(kb, "references/ops.md"), `---
title: "Ops"
type: reference
status: active
created: 2026-11-26
updated: 2026-11-26
owners: [Pylons]
tags: []
---

# Ops

Run [the release flow](pylos://runbooks/release.md).
`)
	return kb
}

func runbookDoc(contractBlock string) string {
	return `---
title: "Release"
type: runbook
status: active
created: 2026-11-26
updated: 2026-11-26
owners: [Pylons]
components: [svc]
` + contractBlock + `tags: []
---

# Release

Ship the service.
`
}

func findingsFor(t *testing.T, kb string, ruleID string, opts LintOptions) []report.Finding {
	t.Helper()
	var out []report.Finding
	for _, f := range Lint(kb, opts) {
		if f.RuleID == ruleID {
			out = append(out, f)
		}
	}
	return out
}

func TestRunbookNoGatesAdvisory(t *testing.T) {
	kb := runbookKB(t)
	mustWrite(t, filepath.Join(kb, "runbooks/release.md"), runbookDoc(""))

	findings := findingsFor(t, kb, "PYLON084", LintOptions{})
	if len(findings) != 1 {
		t.Fatalf("a gateless runbook must fire PYLON084 once, got %+v", findings)
	}

	// An external-only gate skips resolution, so it proves nothing.
	mustWrite(t, filepath.Join(kb, "runbooks/release.md"), runbookDoc("contract:\n  stable:\n    - kind: cli\n      id: \"just release-publish\"\n      external: true\n"))
	findings = findingsFor(t, kb, "PYLON084", LintOptions{})
	if len(findings) != 1 {
		t.Fatalf("an external-only gate must still fire PYLON084, got %+v", findings)
	}

	// A non-external gate that resolves satisfies the rule.
	mustWrite(t, filepath.Join(kb, "runbooks/release.md"), runbookDoc("contract:\n  stable:\n    - kind: cli\n      id: \"just release-publish\"\n"))
	findings = findingsFor(t, kb, "PYLON084", LintOptions{HasCode: true})
	if len(findings) != 0 {
		t.Fatalf("a resolvable gate must satisfy PYLON084, got %+v", findings)
	}
}

func TestRunbookContractResolution(t *testing.T) {
	kb := runbookKB(t)

	// No components and no repo:// scheme: the id cannot name a
	// project, so PYLON003 fires with the target reason.
	mustWrite(t, filepath.Join(kb, "runbooks/release.md"), `---
title: "Release"
type: runbook
status: active
created: 2026-11-26
updated: 2026-11-26
owners: [Pylons]
tags: []
contract:
  stable:
    - kind: cli
      id: "just release-publish"
---

# Release

Ship the service.
`)
	findings := findingsFor(t, kb, "PYLON003", LintOptions{HasCode: true})
	if len(findings) != 1 {
		t.Fatalf("a bare cli id without components must fail PYLON003, got %+v", findings)
	}

	// components binds the project: the last word of the id greps in
	// the project tree, so the gate resolves.
	mustWrite(t, filepath.Join(kb, "runbooks/release.md"), runbookDoc("contract:\n  stable:\n    - kind: cli\n      id: \"just release-publish\"\n"))
	findings = findingsFor(t, kb, "PYLON003", LintOptions{HasCode: true})
	if len(findings) != 0 {
		t.Fatalf("a components-bound cli gate must resolve, got %+v", findings)
	}
}

func TestRunbookStatusFolderRules(t *testing.T) {
	kb := runbookKB(t)

	// active in runbooks/ is fine.
	mustWrite(t, filepath.Join(kb, "runbooks/release.md"), runbookDoc(""))
	findings := findingsFor(t, kb, "PYLON008", LintOptions{})
	if len(findings) != 0 {
		t.Fatalf("active runbook must pass PYLON008, got %+v", findings)
	}

	// superseded must live in runbooks/archive/.
	mustWrite(t, filepath.Join(kb, "runbooks/release.md"), `---
title: "Release"
type: runbook
status: superseded
created: 2026-11-26
updated: 2026-11-26
owners: [Pylons]
tags: []
---

# Release

Ship the service.
`)
	findings = findingsFor(t, kb, "PYLON007", LintOptions{})
	if len(findings) != 1 {
		t.Fatalf("a superseded runbook outside archive/ must fire PYLON007, got %+v", findings)
	}

	// ...and pass inside archive/.
	os.Remove(filepath.Join(kb, "runbooks/release.md"))
	mustWrite(t, filepath.Join(kb, "runbooks/archive/release.md"), `---
title: "Release"
type: runbook
status: superseded
created: 2026-11-26
updated: 2026-11-26
owners: [Pylons]
tags: []
---

# Release

Ship the service.
`)
	findings = findingsFor(t, kb, "PYLON007", LintOptions{})
	if len(findings) != 0 {
		t.Fatalf("an archived superseded runbook must pass, got %+v", findings)
	}
}
