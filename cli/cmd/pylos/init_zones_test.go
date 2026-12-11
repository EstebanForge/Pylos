package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Every top-level doc zone ships an AGENTS.md entry point, so a fresh
// KB indexes cleanly from the first document.
func TestInitSeedsZoneAgentGuides(t *testing.T) {
	dir := t.TempDir()
	if code := cmdInit(dir); code != 0 {
		t.Fatalf("cmdInit exit = %d", code)
	}
	// AGENTS.custom.md is the create-once companion beside every
	// guide: placed empty when absent, then user domain. First-time
	// setup edits it, so init must create the root one and one per
	// seeded zone guide, all empty.
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.custom.md")); err != nil {
		t.Errorf("AGENTS.custom.md missing: %v", err)
	}
	for _, zone := range []string{
		"packages", "proposals", "plans", "decisions", "quirks",
		"domain", "investigations", "references", "tickets",
		"prompts", "skills", "conventions", "runbooks", "stories",
	} {
		if _, err := os.Stat(filepath.Join(dir, zone, "AGENTS.md")); err != nil {
			t.Errorf("%s/AGENTS.md missing: %v", zone, err)
		}
		data, err := os.ReadFile(filepath.Join(dir, zone, "AGENTS.custom.md"))
		if err != nil {
			t.Errorf("%s/AGENTS.custom.md missing: %v", zone, err)
		} else if len(data) != 0 {
			t.Errorf("%s/AGENTS.custom.md = %q, want empty", zone, data)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "AGENTS.custom.md"))
	if err != nil {
		t.Errorf("AGENTS.custom.md unreadable: %v", err)
	} else if len(data) != 0 {
		t.Errorf("AGENTS.custom.md = %q, want empty", data)
	}
}
