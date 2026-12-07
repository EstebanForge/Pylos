// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillCommandWithoutLedger(t *testing.T) {
	bin, err := filepath.Abs(filepath.Join("..", "..", "..", "pylos", "bin", "pylos"))
	if err != nil {
		t.Fatalf("resolve binary: %v", err)
	}
	emptyDir := t.TempDir()

	for _, args := range [][]string{{"skill"}, {"skill", "list"}} {
		cmd := exec.Command(bin, args...)
		cmd.Dir = emptyDir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("pylos %v failed: %v\n%s", args, err, out)
		}
		got := string(out)
		if !strings.Contains(got, "first-time-setup") || !strings.Contains(got, "general-usage") {
			t.Fatalf("pylos %v unexpected output:\n%s", args, got)
		}
	}

	cmd := exec.Command(bin, "skill", "first-time-setup")
	cmd.Dir = emptyDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("pylos skill first-time-setup failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "# Pylos First-Time Setup") {
		t.Fatalf("unexpected first-time-setup output:\n%s", out)
	}

	cmd = exec.Command(bin, "skill", "general-usage")
	cmd.Dir = emptyDir
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("pylos skill general-usage failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "# Pylos General Usage") {
		t.Fatalf("unexpected general-usage output:\n%s", out)
	}

	bad := exec.Command(bin, "skill", "unknown-skill")
	bad.Dir = emptyDir
	if err := bad.Run(); err == nil {
		t.Fatalf("expected error for unknown skill")
	}
}
