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
	pinPlanStatus(t, kb, name, artifact, "shipped")
}

func pinPlanStatus(t *testing.T, kb, name, artifact, status string) {
	t.Helper()
	dir := filepath.Join(kb, "plans", "archive")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(dir, name),
		"---\ntitle: P\ntype: plan\nstatus: "+status+"\ncreated: 2026-12-13\nupdated: 2026-12-13\nowners: [o]\nartifact: "+artifact+"\nlinks: []\ndescription: d\ntags: [d]\n---\n\n# P\n")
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
	var pin *report.Finding
	for _, f := range Lint(kb, LintOptions{}) {
		if f.RuleID == "PYLON087" {
			ff := f
			pin = &ff
			break
		}
	}
	if pin == nil {
		t.Fatal("expected a PYLON087 finding to grade-check")
	}
	if pin.Severity != report.SeverityAdvisory || pin.Grade != report.GradeAdvisory {
		t.Fatalf("PYLON087 must stay advisory, got severity %s grade %s", pin.Severity, pin.Grade)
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

// Boundary and shape table: the rule fires only on 7-40 char tokens
// carrying at least one hex letter; all-digit tokens are dates and
// ticket IDs far more often than the astronomically rare all-digit SHA.
func TestPYLON087_PinShapeBoundaries(t *testing.T) {
	cases := []struct {
		pin   string
		fires bool
	}{
		{"abc1234", true}, // 7 chars, letter: shortest pin
		{"abc1234567890123456789012345678901234567", true}, // 40 chars
		{"abc123", false}, // 6 chars: too short
		{"abc12345678901234567890123456789012345678", false}, // 41 chars: too long
		{"20261213", false},  // all digits: a date, not a SHA
		{"20261213ab", true}, // digits plus letters
	}
	for _, tc := range cases {
		kb, _ := pinLedger(t)
		pinPlan(t, kb, "feature-shape.md", tc.pin)
		if got := hasPinFinding(kb); got != tc.fires {
			t.Errorf("pin %q: fires=%v, want %v", tc.pin, got, tc.fires)
		}
	}
}

// The same dead pin across two plans reports once per plan, and the
// memoized resolution runs git only once per pin.
func TestPYLON087_MemoizesDeadPinAcrossPlans(t *testing.T) {
	kb, _ := pinLedger(t)
	pinPlan(t, kb, "feature-one.md", "deadbeef0")
	pinPlan(t, kb, "feature-two.md", "deadbeef0")
	findings := 0
	for _, f := range Lint(kb, LintOptions{}) {
		if f.RuleID == "PYLON087" {
			findings++
		}
	}
	if findings != 2 {
		t.Fatalf("expected one finding per plan, got %d", findings)
	}
}

// A non-shipped plan claims nothing landed, so a dead pin is none of
// the rule's business.
func TestPYLON087_SkipsNonShippedPlans(t *testing.T) {
	kb, _ := pinLedger(t)
	pinPlanStatus(t, kb, "feature-wip.md", "deadbeef0", "in-progress")
	if hasPinFinding(kb) {
		t.Fatal("in-progress plan with a dead pin must not fire")
	}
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
