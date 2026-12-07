// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package skills

import (
	"slices"
	"strings"
	"testing"
)

func TestListAndGetEmbeddedSkills(t *testing.T) {
	names := List()
	want := []string{"first-time-setup", "general-usage"}
	if !slices.Equal(names, want) {
		t.Fatalf("List() = %v, want %v", names, want)
	}

	setup, err := Get("first-time-setup")
	if err != nil {
		t.Fatalf("Get(first-time-setup) failed: %v", err)
	}
	for _, marker := range []string{"# Pylos First-Time Setup", "manifests/pylos.yaml", "pylos lint --update-baseline", "pylos install --project"} {
		if !strings.Contains(setup, marker) {
			t.Errorf("first-time-setup missing %q", marker)
		}
	}

	usage, err := Get("general-usage")
	if err != nil {
		t.Fatalf("Get(general-usage) failed: %v", err)
	}
	for _, marker := range []string{"# Pylos General Usage", "pylos check", "pylos status", "repo://"} {
		if !strings.Contains(usage, marker) {
			t.Errorf("general-usage missing %q", marker)
		}
	}
}

func TestGetRejectsInvalidOrUnknownSkill(t *testing.T) {
	for _, bad := range []string{"", "../etc/passwd", "a/b", "nonexistent"} {
		if _, err := Get(bad); err == nil {
			t.Errorf("Get(%q) succeeded, expected error", bad)
		}
	}
}
