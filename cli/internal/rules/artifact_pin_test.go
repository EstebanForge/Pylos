// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/estebanforge/pylos/cli/internal/report"
)

// pinLedger builds a git-tracked ledger with one commit and returns
// its root plus that commit SHA.
func pinLedger(t *testing.T) (string, string) {
	t.Helper()
	kb := t.TempDir()
	if err := os.MkdirAll(filepath.Join(kb, "manifests"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(kb, "manifests", "pylos.yaml"), "version: 1\n")
	git := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = kb
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	git("add", "-A")
	git("commit", "-qm", "init")
	return kb, git("rev-parse", "HEAD")
}

func pinPlan(t *testing.T, kb, name, artifact string) {
	t.Helper()
	dir := filepath.Join(kb, "plans", "archive")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(dir, name),
		"---\ntitle: P\ntype: plan\nstatus: shipped\ncreated: 2026-12-13\nupdated: 2026-12-13\nowners: [o]\nartifact: "+artifact+"\nlinks: []\ndescription: d\ntags: [d]\n---\n\n# P\n")
}

func hasPinFinding(kb string) bool {
	for _, f := range Lint(kb, LintOptions{}) {
		if f.RuleID == "PYLON087" {
			return true
		}
	}
	return false
}

// The catalog grades PYLON087 advisory; the emission must match, or a
// shape drift turns every unresolved pin into a gate-stopping error.
func assertPinAdvisory(t *testing.T, kb string) {
	t.Helper()
	for _, f := range Lint(kb, LintOptions{}) {
		if f.RuleID == "PYLON087" {
			if f.Severity != report.SeverityAdvisory || f.Grade != report.GradeAdvisory {
				t.Fatalf("PYLON087 must stay advisory, got severity %s grade %s", f.Severity, f.Grade)
			}
			return
		}
	}
}

func TestPYLON087_FiresOnUnresolvablePin(t *testing.T) {
	kb, _ := pinLedger(t)
	pinPlan(t, kb, "feature-dead-pin.md", "deadbeef0")
	if !hasPinFinding(kb) {
		t.Fatal("expected PYLON087 on a commit-shaped pin that does not resolve")
	}
	assertPinAdvisory(t, kb)
}

func TestPYLON087_RealSHAAndNonHexPass(t *testing.T) {
	kb, head := pinLedger(t)
	pinPlan(t, kb, "feature-real-pin.md", head)
	if hasPinFinding(kb) {
		t.Fatal("PYLON087 must not fire on the ledger repo's own HEAD SHA")
	}
	pinPlan(t, kb, "feature-prose-pin.md", "PR #42")
	if hasPinFinding(kb) {
		t.Fatal("PYLON087 must not fire on non-commit-shaped artifact values")
	}
}

func TestPYLON087_ListFormChecksEachPin(t *testing.T) {
	kb, head := pinLedger(t)
	pinPlan(t, kb, "feature-list-pin.md", "["+head+", deadbeef1]")
	if !hasPinFinding(kb) {
		t.Fatal("expected PYLON087 for the unresolvable pin in a list-form artifact")
	}
}

func TestPYLON087_NonRepoSkips(t *testing.T) {
	kb := t.TempDir()
	if err := os.MkdirAll(filepath.Join(kb, "manifests"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(kb, "manifests", "pylos.yaml"), "version: 1\n")
	pinPlan(t, kb, "feature-norepo-pin.md", "deadbeef2")
	if hasPinFinding(kb) {
		t.Fatal("a ledger outside a git repository proves nothing; PYLON087 must skip")
	}
}

func TestPYLON087_ShallowCloneSkips(t *testing.T) {
	kb, _ := pinLedger(t)
	shallow := filepath.Join(t.TempDir(), "shallow")
	cmd := exec.Command("git", "clone", "-q", "--depth", "1", "file://"+kb, shallow)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("shallow clone unavailable: %v: %s", err, out)
	}
	pinPlan(t, shallow, "feature-shallow-pin.md", "deadbeef3")
	if hasPinFinding(shallow) {
		t.Fatal("a shallow clone cannot prove a pin dead; PYLON087 must skip")
	}
}
