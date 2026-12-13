// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"path/filepath"
	"strings"
	"testing"
)

// Quirk: quirks/2026-12-13-status-prefix-regex-meta.md
// The status command compiled the decision-name regex from the raw
// configured prefix; lint quotes it. A prefix with regexp metacharacters
// made MustCompile panic on every decisions transition.
func TestRegression_PYLON010_StatusPrefixRegexMeta(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "manifests/pylos.yaml"), "version: 1\ndecision_prefix: \"DEC(\"\n")
	mustWrite(t, filepath.Join(kb, "decisions", "DEC(0001-ok.md"),
		"---\ntitle: D\ntype: decision\nstatus: proposed\ncreated: 2026-12-13\nupdated: 2026-12-13\nowners: [o]\nlinks: []\ndescription: d\ntags: [d]\n---\n\n# D\n")

	_, blockers, err := ApplyStatus(kb, "decisions/DEC(0001-ok.md", "accepted", "DEC(")
	if err != nil {
		t.Fatalf("ApplyStatus error: %v", err)
	}
	for _, f := range blockers {
		if f.RuleID == "PYLON010" {
			t.Fatalf("unexpected PYLON010 for literal prefix: %+v", f)
		}
	}
}

// The status command refuses exactly the states the linter flags: the
// shipped-artifact obligation must fire on both paths from one source.
func TestStatusBlockersMatchLint(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "manifests/pylos.yaml"), "version: 1\n")
	mustWrite(t, filepath.Join(kb, "plans", "feature-pin-check.md"),
		"---\ntitle: P\ntype: plan\nstatus: in-progress\ncreated: 2026-12-13\nupdated: 2026-12-13\nowners: [o]\nlinks: []\ndescription: d\ntags: [d]\n---\n\n# P\n")

	_, blockers, err := ApplyStatus(kb, "plans/feature-pin-check.md", "shipped", "D")
	if err != nil {
		t.Fatalf("ApplyStatus error: %v", err)
	}
	found := false
	for _, f := range blockers {
		if f.RuleID == "PYLON009" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected PYLON009 among transition blockers, got %+v", blockers)
	}
}

// A misplaced archive doc (lint flags the location but ApplyStatus does not
// check it) must still owe PYLON065 evidence at the path the move produces,
// not be waved through by the source-path archive guard.
func TestStatusBlockers_EvaluateAtTargetPath(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "manifests/pylos.yaml"), "version: 1\n")
	mustWrite(t, filepath.Join(kb, "plans", "archive", "misplaced-plan.md"),
		"---\ntitle: P\ntype: plan\nstatus: accepted\ncreated: 2026-12-13\nupdated: 2026-12-13\nowners: [o]\nlinks: []\ndescription: d\ntags: [d]\n---\n\n# P\n")

	_, blockers, err := ApplyStatus(kb, "plans/archive/misplaced-plan.md", "paused", "D")
	if err != nil {
		t.Fatalf("ApplyStatus error: %v", err)
	}
	found := false
	for _, f := range blockers {
		if f.RuleID == "PYLON065" && strings.Contains(f.File, "misplaced-plan.md") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected PYLON065 blocking the archive-exit move, got %+v", blockers)
	}
}

// ApplyStatus validates the new status against the zone set only, never the
// transitions table (PYLON076 catches illegal edges at commit), so the
// evidence check is the only command-time refusal for an archive exit.
func TestStatusBlockers_ArchiveExitShippedRefused(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "manifests/pylos.yaml"), "version: 1\n")
	mustWrite(t, filepath.Join(kb, "plans", "archive", "done-plan.md"),
		"---\ntitle: P\ntype: plan\nstatus: shipped\ncreated: 2026-12-13\nupdated: 2026-12-13\nowners: [o]\nlinks: []\ndescription: d\ntags: [d]\nartifact: abc1234\n---\n\n# P\n")

	_, blockers, err := ApplyStatus(kb, "plans/archive/done-plan.md", "paused", "D")
	if err != nil {
		t.Fatalf("ApplyStatus error: %v", err)
	}
	found := false
	for _, f := range blockers {
		if f.RuleID == "PYLON065" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected PYLON065 blocking the archive exit, got %+v", blockers)
	}
}
