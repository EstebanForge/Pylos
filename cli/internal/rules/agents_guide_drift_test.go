// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/estebanforge/pylos/cli/internal/report"
)

func writeAgentsGuideFixture(t *testing.T, kb string) {
	t.Helper()
	mustWrite(t, filepath.Join(kb, "manifests", "pylos.yaml"), "version: 1\nprojects: {}\n")
	top := "# shipped rules\n"
	zone := "# shipped plan rules\n"
	mustWrite(t, filepath.Join(kb, "AGENTS.md"), top)
	mustWrite(t, filepath.Join(kb, "plans", "AGENTS.md"), zone)
	topHash := sha256.Sum256([]byte(top))
	zoneHash := sha256.Sum256([]byte(zone))
	manifest := map[string]any{
		"version": "1.0.0",
		"files": map[string]string{
			"AGENTS.md":                  hex.EncodeToString(topHash[:]),
			"plans/AGENTS.md":            hex.EncodeToString(zoneHash[:]),
			"bin/AGENTS.md":              hex.EncodeToString(topHash[:]),
			"manifests/not-a-guide.json": "deadbeef",
		},
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(kb, "manifests", "product.json"), string(raw)+"\n")
}

func agentsGuideFindings(findings []report.Finding) []report.Finding {
	var out []report.Finding
	for _, f := range findings {
		if f.RuleID == "PYLON086" {
			out = append(out, f)
		}
	}
	return out
}

// A modified agents guide is drift against the product layer: lint
// names it so the user moves the edit to AGENTS.custom.md before an
// update overwrites the file. Unmodified guides and ledgers without
// a product manifest stay silent.
func TestAgentsGuideModifiedFiresAdvisory(t *testing.T) {
	kb := t.TempDir()
	writeAgentsGuideFixture(t, kb)

	findings := agentsGuideFindings(Lint(kb, LintOptions{}))
	if len(findings) != 0 {
		t.Fatalf("unmodified guides must stay silent, got %v", findings)
	}

	mustWrite(t, filepath.Join(kb, "AGENTS.md"), "# my local rules\n")
	findings = agentsGuideFindings(Lint(kb, LintOptions{}))
	if len(findings) != 1 {
		t.Fatalf("modified AGENTS.md must fire once, got %v", findings)
	}
	f := findings[0]
	if f.File != "AGENTS.md" {
		t.Errorf("finding file = %s, want AGENTS.md", f.File)
	}
	if f.Severity != report.SeverityAdvisory || f.Grade != report.GradeAdvisory {
		t.Errorf("grade = %s/%s, want advisory", f.Severity, f.Grade)
	}

	mustWrite(t, filepath.Join(kb, "plans", "AGENTS.md"), "# my plan rules\n")
	findings = agentsGuideFindings(Lint(kb, LintOptions{}))
	if len(findings) != 2 {
		t.Fatalf("both modified guides must fire, got %v", findings)
	}
	files := []string{findings[0].File, findings[1].File}
	slices.Sort(files)
	if files[0] != "AGENTS.md" || files[1] != "plans/AGENTS.md" {
		t.Errorf("finding files = %v, want AGENTS.md and plans/AGENTS.md", files)
	}
}

// A missing product manifest cannot judge anything: source ledgers
// and pre-manifest installs must stay silent rather than fail.
func TestAgentsGuideWithoutProductManifestStaysSilent(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "manifests", "pylos.yaml"), "version: 1\nprojects: {}\n")
	mustWrite(t, filepath.Join(kb, "AGENTS.md"), "# whatever\n")
	if findings := agentsGuideFindings(Lint(kb, LintOptions{})); len(findings) != 0 {
		t.Fatalf("no product.json must stay silent, got %v", findings)
	}
}
