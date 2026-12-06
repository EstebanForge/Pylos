// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The commit gate and lint must agree on every rule family a ledger
// can carry: what the gate blocks, lint must also report as FORCED,
// so a ledger can never pass one and die on the other. The gate side
// asserts exit 1 plus the family's rule ID in gate output; the lint
// side asserts the exact FORCED set, so the pair pins "same findings,
// same families" without parsing gate human output. Two families
// are gate-only by design and are pinned as exempt here: history rules
// (PYLON074-076) read commit-range state lint never sees, and the
// commit-in-transit check (PYLON073) reads index state, not corpus
// state. This table exists because that agreement broke once: review
// findings ran on a second unbaselined path and a ledger sailed
// through lint into a 24-FORCED commit block (2026-11-26).

func gateFamilyBase(t *testing.T, kb string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(kb, "manifests"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(kb, "manifests", "pylon.yaml"), []byte("version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", kb}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("config", "user.email", "t@example.com")
	git("config", "user.name", "t")
}

func gateFamilyWrite(t *testing.T, kb, rel, body string) {
	t.Helper()
	p := filepath.Join(kb, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func gateFamilyAddAll(t *testing.T, kb string) {
	t.Helper()
	out, err := exec.Command("git", "-C", kb, "add", "-Af", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("git add: %v: %s", err, out)
	}
}

func gateFamilyLintForced(t *testing.T, kb string) []string {
	t.Helper()
	code, out, _ := runPylon(t, kb, "lint", "--format", "json")
	if code != 0 && code != 1 {
		t.Fatalf("lint exit %d: %s", code, out)
	}
	var fs []struct {
		RuleID string `json:"rule_id"`
		Grade  string `json:"grade"`
	}
	if err := json.Unmarshal([]byte(out), &fs); err != nil {
		t.Fatalf("lint json: %v: %s", err, out)
	}
	var forced []string
	for _, f := range fs {
		if f.Grade == "FORCED" && !slices.Contains(forced, f.RuleID) {
			forced = append(forced, f.RuleID)
		}
	}
	slices.Sort(forced)
	return forced
}

func TestGateFamilyParity(t *testing.T) {
	cases := []struct {
		name     string
		build    func(t *testing.T, kb string)
		gateWant []string
		lintWant []string
	}{
		{
			name: "plan structure",
			build: func(t *testing.T, kb string) {
				gateFamilyBase(t, kb)
				gateFamilyWrite(t, kb, "proposals/docs-short.md", "---\ntitle: Short\ntype: plan\nstatus: proposed\ncreated: 2026-01-01\nupdated: 2026-01-01\nowners: [Pylons]\ntags: []\n---\n\n## Problem\n\nNothing works yet.\n")
				gateFamilyAddAll(t, kb)
			},
			gateWant: []string{"PYLON021"},
			lintWant: []string{"PYLON021"},
		},
		{
			name: "quirk review",
			build: func(t *testing.T, kb string) {
				gateFamilyBase(t, kb)
				gateFamilyWrite(t, kb, "quirks/q.md", "---\ntitle: q\ntype: quirk\nstatus: active\ncreated: 2026-01-01\nupdated: 2026-01-01\nowners: [Pylons]\ntags: []\npackage: \"\"\nsources: [nope/missing.go]\ncontracts: []\nguard: test\nguardrail: keep the guard valid\n---\n\n## Symptom\n\ns\n\n## Cause\n\nc\n\n## Resolution\n\nr\n")
				gateFamilyAddAll(t, kb)
			},
			gateWant: []string{"PYLON025"},
			lintWant: []string{"PYLON025"},
		},
		{
			// gate-only: history rules read index-vs-HEAD state
			name: "history immutability",
			build: func(t *testing.T, kb string) {
				gateFamilyBase(t, kb)
				gateFamilyWrite(t, kb, "decisions/D0001-use-sqlite.md", "---\ntitle: Use SQLite\ntype: decision\nstatus: accepted\ncreated: 2026-01-01\nupdated: 2026-01-01\nowners: [Pylons]\ndate: 2026-01-01\ndeciders: [Pylons]\nticket: []\nsupersedes: []\nartifact: \"\"\nlinks: []\ntags: []\n---\n\n# Use SQLite\n\nWe use SQLite for storage.\n")
				gateFamilyAddAll(t, kb)
				out, err := exec.Command("git", "-C", kb, "commit", "-qm", "init").CombinedOutput()
				if err != nil {
					t.Fatalf("git commit: %v: %s", err, out)
				}
				gateFamilyWrite(t, kb, "decisions/D0001-use-sqlite.md", "---\ntitle: Use SQLite\ntype: decision\nstatus: accepted\ncreated: 2026-01-01\nupdated: 2026-01-02\nowners: [Pylons]\ndate: 2026-01-01\ndeciders: [Pylons]\nticket: []\nsupersedes: []\nartifact: \"\"\nlinks: []\ntags: []\n---\n\n# Use SQLite\n\nWe use Postgres for storage.\n")
				gateFamilyAddAll(t, kb)
			},
			gateWant: []string{"PYLON074"},
			lintWant: nil,
		},
		{
			// gate-only: transit reads unstaged worktree state; the
			// ledger stays md-free so lint has nothing to say
			name: "commit in transit",
			build: func(t *testing.T, kb string) {
				gateFamilyBase(t, kb)
				gateFamilyAddAll(t, kb)
				out, err := exec.Command("git", "-C", kb, "commit", "-qm", "init").CombinedOutput()
				if err != nil {
					t.Fatalf("git commit: %v: %s", err, out)
				}
				f, err := os.OpenFile(filepath.Join(kb, "manifests", "pylon.yaml"), os.O_APPEND|os.O_WRONLY, 0o644)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := f.WriteString("# unstaged parity note\n"); err != nil {
					t.Fatal(err)
				}
				f.Close()
			},
			gateWant: []string{"PYLON073"},
			lintWant: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			kb := t.TempDir()
			tc.build(t, kb)

			code, out, _ := runPylon(t, kb, "gate", "pre-commit")
			if code != 1 {
				t.Fatalf("gate pre-commit must block, got exit %d:\n%s", code, out)
			}
			for _, rule := range tc.gateWant {
				if !strings.Contains(out, rule) {
					t.Fatalf("gate blocking set lacks %s:\n%s", rule, out)
				}
			}

			lintForced := gateFamilyLintForced(t, kb)
			if !slices.Equal(lintForced, tc.lintWant) {
				t.Fatalf("lint FORCED set = %v, want %v", lintForced, tc.lintWant)
			}
		})
	}
}
