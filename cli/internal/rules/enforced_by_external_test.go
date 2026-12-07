// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"path/filepath"
	"testing"
)

// enforced_by: may point at any file of a registered project,
// including the dot-directory rule files of external checkers
// (.semguard/rules/*.dl) and CI workflows (.github/workflows/*.yml).
// The ledger proves the pointed-at file exists; the repo's CI runs it
// (ROADMAP non-goal: no rule-engine execution). A pointer at a missing
// external file still fails FORCED.
func TestEnforcedByExternalCheckerFiles(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "app")
	kb := filepath.Join(root, "kb")
	mustWriteFile(t, filepath.Join(repo, ".semguard", "rules", "no-cycle.dl"), "% modules do not depend on each other in a cycle\nfound(x) :- edge(x, y), edge(y, x).\n")
	mustWriteFile(t, filepath.Join(repo, ".github", "workflows", "checks.yml"), "on: push\njobs: {}\n")
	conv := func(slug, enforcedBy string) string {
		return "---\ntitle: T\ntype: convention\nslug: " + slug + "\nlevel: MUST\nstatus: enforced\ncreated: 2026-01-01\nupdated: 2026-01-01\nowners: [Team]\nticket: []\napplies_to: [all]\nenforced_by: [" + enforcedBy + "]\nsupersedes: []\nartifact: \"\"\nanti_patterns: []\ndescription: d\ntags: [conventions]\n---\n\n## Rule\n\nR.\n\n## Rationale\n\nW.\n"
	}
	mustWriteFile(t, filepath.Join(kb, "manifests", "pylos.yaml"), "version: 1\nprojects:\n  app:\n    path: ../app\n")
	mustWriteFile(t, filepath.Join(kb, "conventions", "AGENTS.md"), "# Conventions\n")
	mustWriteFile(t, filepath.Join(kb, "conventions", "external.md"), conv("conv.ext.rule", "repo://app/.semguard/rules/no-cycle.dl, repo://app/.github/workflows/checks.yml"))
	mustWriteFile(t, filepath.Join(kb, "conventions", "dead-external.md"), conv("conv.ext.dead", "repo://app/.semguard/rules/missing.dl"))

	findings := Lint(kb, LintOptions{HasCode: true, HeadTS: 1767225600 + 40*86400})
	flagged := map[string]bool{}
	for _, f := range findings {
		if f.RuleID == "PYLON077" {
			flagged[f.File] = true
		}
	}
	if flagged["conventions/external.md"] {
		t.Fatalf("external checker rule files and CI workflows are valid enforcement pointers: %+v", findings)
	}
	if !flagged["conventions/dead-external.md"] {
		t.Fatal("a missing external rule file must still fail PYLON077")
	}
}
