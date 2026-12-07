// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallAgentsFlag(t *testing.T) {
	parent := t.TempDir()
	kbRoot := filepath.Join(parent, "pylos")
	if err := os.MkdirAll(filepath.Join(kbRoot, "manifests"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(kbRoot, "manifests", "pylos.yaml"), []byte("version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "init", "-b", "main", kbRoot)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	writeStubBinary(t, kbRoot)

	var code int
	out := captureInstallOutput(t, func() {
		code = run([]string{"install", "--agents", "--pylos", kbRoot})
	})
	if code != 0 {
		t.Fatalf("pylos install --agents exit %d\n%s", code, out)
	}
	if !strings.Contains(out, "created") {
		t.Fatalf("expected created output, got:\n%s", out)
	}

	got, err := os.ReadFile(filepath.Join(parent, "AGENTS.md"))
	if err != nil {
		t.Fatalf("read parent AGENTS.md: %v", err)
	}
	if !strings.Contains(string(got), "`./pylos/` is this project's Deterministic Architecture Record (map, plans, decisions, quirks, contracts).") {
		t.Fatalf("unexpected AGENTS.md content:\n%s", got)
	}

	// Second run is idempotent.
	out2 := captureInstallOutput(t, func() {
		code = run([]string{"install", "--agents", "--pylos", kbRoot})
	})
	if code != 0 {
		t.Fatalf("second pylos install --agents exit %d\n%s", code, out2)
	}
	if !strings.Contains(out2, "already references pylos/AGENTS.md") {
		t.Fatalf("expected idempotent skip message, got:\n%s", out2)
	}
}
