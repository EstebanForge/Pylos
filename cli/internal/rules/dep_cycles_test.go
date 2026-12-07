// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/estebanforge/pylos/cli/internal/report"
)

// Depends_on cycles: no package can build or read before another, so a
// declared cycle is a map defect. One advisory per cycle, on the
// lexicographically first member, naming every member sorted.
func TestDepCycleDetects(t *testing.T) {
	write := func(kb, rel, name string, deps []string) {
		t.Helper()
		fm := "---\ntitle: \"" + strings.ToUpper(name[:1]) + strings.TrimSpace(name[1:]) + "\"\ntype: package\nstatus: active\ntier: core\npackage: " + name + "\ncomponents: []\n"
		if len(deps) > 0 {
			fm += "depends_on: [" + strings.Join(deps, ", ") + "]\n"
		} else {
			fm += "depends_on: []\n"
		}
		fm += "---\n\n# " + name + "\n"
		mustWrite(t, filepath.Join(kb, rel), fm)
	}
	t.Run("two_node_cycle", func(t *testing.T) {
		kb := t.TempDir()
		mustWrite(t, filepath.Join(kb, "manifests", "pylos.yaml"), "version: 1\nschemes: []\n")
		write(kb, filepath.Join("packages", "a.md"), "a", []string{"b"})
		write(kb, filepath.Join("packages", "b.md"), "b", []string{"a"})
		findings := Lint(kb, LintOptions{})
		var got []string
		for _, f := range findings {
			if f.RuleID != "PYLON083" {
				continue
			}
			if f.Grade != report.GradeAdvisory {
				t.Fatalf("PYLON083 must stay advisory, got %+v", f)
			}
			got = append(got, f.File+": "+f.Message)
		}
		if len(got) != 1 {
			t.Fatalf("expected exactly one PYLON083 finding for a<->b, got %v (all: %+v)", got, findings)
		}
		if !strings.Contains(got[0], "a") || !strings.Contains(got[0], "b") {
			t.Fatalf("cycle finding must name both members, got %q", got[0])
		}
	})
	t.Run("chain_has_no_cycle", func(t *testing.T) {
		kb := t.TempDir()
		mustWrite(t, filepath.Join(kb, "manifests", "pylos.yaml"), "version: 1\nschemes: []\n")
		write(kb, filepath.Join("packages", "a.md"), "a", []string{"b"})
		write(kb, filepath.Join("packages", "b.md"), "b", []string{"c"})
		write(kb, filepath.Join("packages", "c.md"), "c", nil)
		for _, f := range Lint(kb, LintOptions{}) {
			if f.RuleID == "PYLON083" {
				t.Fatalf("chain must not flag a cycle: %+v", f)
			}
		}
	})
	t.Run("self_loop", func(t *testing.T) {
		kb := t.TempDir()
		mustWrite(t, filepath.Join(kb, "manifests", "pylos.yaml"), "version: 1\nschemes: []\n")
		write(kb, filepath.Join("packages", "a.md"), "a", []string{"a"})
		got := []string{}
		for _, f := range Lint(kb, LintOptions{}) {
			if f.RuleID == "PYLON083" {
				got = append(got, f.File+": "+f.Message)
			}
		}
		if len(got) != 1 {
			t.Fatalf("expected one self-loop finding, got %v", got)
		}
	})
	t.Run("three_node_cycle_named_whole", func(t *testing.T) {
		kb := t.TempDir()
		mustWrite(t, filepath.Join(kb, "manifests", "pylos.yaml"), "version: 1\nschemes: []\n")
		write(kb, filepath.Join("packages", "a.md"), "a", []string{"b"})
		write(kb, filepath.Join("packages", "b.md"), "b", []string{"c"})
		write(kb, filepath.Join("packages", "c.md"), "c", []string{"a"})
		for _, f := range Lint(kb, LintOptions{}) {
			if f.RuleID == "PYLON083" {
				for _, m := range []string{"a", "b", "c"} {
					if !strings.Contains(f.Message, m) {
						t.Fatalf("cycle finding must name every member, got %q", f.Message)
					}
				}
				return
			}
		}
		t.Fatal("expected one PYLON083 finding for the three-node cycle")
	})
	t.Run("unknown_dep_is_no_cycle", func(t *testing.T) {
		kb := t.TempDir()
		mustWrite(t, filepath.Join(kb, "manifests", "pylos.yaml"), "version: 1\nschemes: []\n")
		write(kb, filepath.Join("packages", "a.md"), "a", []string{"ghost"})
		for _, f := range Lint(kb, LintOptions{}) {
			if f.RuleID == "PYLON083" {
				t.Fatalf("unknown dep must not flag a cycle: %+v", f)
			}
		}
	})
	t.Run("archived_member_breaks_cycle", func(t *testing.T) {
		kb := t.TempDir()
		mustWrite(t, filepath.Join(kb, "manifests", "pylos.yaml"), "version: 1\nschemes: []\n")
		write(kb, filepath.Join("packages", "a.md"), "a", []string{"b"})
		write(kb, filepath.Join("packages", "b.md"), "b", []string{"old"})
		write(kb, filepath.Join("packages", "archive", "old.md"), "old", []string{"a"})
		for _, f := range Lint(kb, LintOptions{}) {
			if f.RuleID == "PYLON083" {
				t.Fatalf("archived docs define nothing, no cycle may fire: %+v", f)
			}
		}
	})
}
