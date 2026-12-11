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
	// AGENTS.custom.md is the user-editable companion the shipped
	// AGENTS.md points at; first-time setup edits it, so init must
	// create it.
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
	}
}
