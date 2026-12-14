// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func docFM(title, typ, status string) string {
	// Quirks carry required postmortem sections; a FORCED finding on the
	// same doc suppresses advisory output, so every fixture body stays
	// section-complete.
	return "---\ntitle: \"" + title + "\"\ntype: " + typ + "\nstatus: " + status + "\ncreated: 2026-01-01\nupdated: 2026-01-01\n---\n\n# " + title + "\n\n## Symptom\n\ns\n\n## Cause\n\nc\n\n## Resolution\n\nr\n"
}

func orphanFindings(t *testing.T, kb string, rule string) []string {
	t.Helper()
	var out []string
	for _, f := range findingsFor(t, kb, rule, LintOptions{HasCode: false}) {
		out = append(out, f.File+" | "+f.Message)
	}
	return out
}

// Quirk: the orphan scanner skipped every body link whose target carried
// a scheme, so the ledger-wide pylos:// index never satisfied PYLON004.
func TestRegression_PYLON004_PylosBodyLinkCounts(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "decisions/ADR0001-fix.md"), docFM("Fix", "decision", "accepted"))
	mustWrite(t, filepath.Join(kb, "references/adr-index.md"),
		"---\ntitle: \"ADR index\"\ntype: reference\nstatus: active\n---\n\nSee [ADR 0001](pylos://decisions/ADR0001-fix.md).\n")
	for _, got := range orphanFindings(t, kb, "PYLON004") {
		if strings.Contains(got, "decisions/ADR0001-fix.md") {
			t.Fatalf("indexed decision still flagged orphan: %s", got)
		}
	}
}

// Quirk: the archive exemption matched the substring "/archive/", so a
// top-level archive/ path never exempted its documents.
func TestRegression_PYLON004_TopLevelArchiveExempt(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "archive/BL0001-ticket.md"), docFM("Ticket", "ticket", "done"))
	for _, got := range orphanFindings(t, kb, "PYLON004") {
		if strings.Contains(got, "archive/BL0001-ticket.md") {
			t.Fatalf("archived ticket flagged orphan: %s", got)
		}
	}
}

func TestOrphanTypeAwareMessages(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "decisions/ADR0002-alone.md"), docFM("Alone", "decision", "accepted"))
	// Full quirk frontmatter: an incomplete quirk draws FORCED findings,
	// and forced findings on a doc suppress its advisory output.
	mustWrite(t, filepath.Join(kb, "quirks/q-unanchored.md"), "---\ntitle: \"Unanchored\"\ntype: quirk\nstatus: active\npackage: p\nguard: test\nsources: []\nai_authored_contributed: no\nvolume_pressure: none\n---\n\n## Symptom\n\ns\n\n## Cause\n\nc\n\n## Resolution\n\nr\n")
	mustWrite(t, filepath.Join(kb, "references/r-quiet.md"), docFM("Quiet", "reference", "active"))
	// The quirk has inbound flow, but only from references/, which no
	// work-driving document reads; the anchor zones are packages, plans,
	// and decisions. The linking doc itself stays a strict reference
	// with no inbound, so it is flagged too.
	mustWrite(t, filepath.Join(kb, "references/r-quirk-link.md"),
		"---\ntitle: \"Quirk link\"\ntype: reference\nstatus: active\n---\n\n[Unanchored](pylos://quirks/q-unanchored.md)\n")
	// Workflow-driven zones stay exempt regardless of inbound links.
	mustWrite(t, filepath.Join(kb, "plans/p-unlinked.md"), docFM("Unlinked plan", "plan", "accepted"))
	mustWrite(t, filepath.Join(kb, "tickets/t-open.md"), docFM("Open ticket", "ticket", "open"))

	got := orphanFindings(t, kb, "PYLON004")
	want := map[string]string{
		"decisions/ADR0002-alone.md": "decision has no inbound reference",
		"quirks/q-unanchored.md":     "quirk has no package, plan, or decision reference",
		"references/r-quiet.md":      "reference has no inbound reference",
	}
	for file, msg := range want {
		found := false
		for _, line := range got {
			if strings.Contains(line, file) {
				if !strings.Contains(line, msg) {
					t.Errorf("%s: message %q lacks type-aware path %q", file, line, msg)
				}
				found = true
			}
		}
		if !found {
			t.Errorf("%s: expected PYLON004, got %+v", file, got)
		}
	}
	for _, line := range got {
		for _, exempt := range []string{"plans/p-unlinked.md", "tickets/t-open.md"} {
			if strings.Contains(line, exempt) {
				t.Errorf("%s must stay exempt, flagged: %s", exempt, line)
			}
		}
	}
}

func TestOrphanTerminalStatusExempt(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "references/r-old.md"), docFM("Old", "reference", "retired"))
	mustWrite(t, filepath.Join(kb, "runbooks/rb-replaced.md"), docFM("Replaced", "runbook", "superseded"))
	mustWrite(t, filepath.Join(kb, "plans/p-done.md"), docFM("Done", "plan", "shipped"))
	if got := orphanFindings(t, kb, "PYLON004"); len(got) != 0 {
		t.Fatalf("terminal statuses must stay exempt: %+v", got)
	}
}

func TestArchivedDocActiveStatusFires(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "archive/BL0002-open.md"), docFM("Open", "ticket", "open"))
	mustWrite(t, filepath.Join(kb, "archive/BL0003-done.md"), docFM("Done", "ticket", "done"))
	got := orphanFindings(t, kb, "PYLON088")
	if len(got) != 1 || !strings.Contains(got[0], "archive/BL0002-open.md") || !strings.Contains(got[0], "open") {
		t.Fatalf("want one PYLON088 on the open archived ticket, got %+v", got)
	}
}

func TestADRIndexDrift(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "decisions/ADR0003-here.md"), docFM("Here", "decision", "accepted"))
	mustWrite(t, filepath.Join(kb, "references/adr-index.md"),
		"---\ntitle: \"ADR index\"\ntype: reference\nstatus: active\n---\n\n[Gone](pylos://decisions/ADR0002-gone.md)\n")
	got := orphanFindings(t, kb, "PYLON089")
	if len(got) != 2 {
		t.Fatalf("want missing-entry and dead-link findings, got %+v", got)
	}
	joined := strings.Join(got, "\n")
	if !strings.Contains(joined, "decisions/ADR0003-here.md") || !strings.Contains(joined, "decisions/ADR0002-gone.md") {
		t.Fatalf("findings must name both sides of the drift: %s", joined)
	}

	// A complete index stays silent; a ledger without an index is not
	// forced to grow one (PYLON004 covers discoverability there).
	mustWrite(t, filepath.Join(kb, "references/adr-index.md"),
		"---\ntitle: \"ADR index\"\ntype: reference\nstatus: active\n---\n\n[Here](pylos://decisions/ADR0003-here.md)\n")
	if got := orphanFindings(t, kb, "PYLON089"); len(got) != 0 {
		t.Fatalf("complete index must stay silent: %+v", got)
	}
}

func TestStalenessZoneKnob(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "manifests/pylos.yaml"), "version: 1\nstaleness_zones:\n  references: 30\n")
	mustWrite(t, filepath.Join(kb, "references/r-stale.md"),
		"---\ntitle: \"Stale\"\ntype: reference\nstatus: active\ncreated: 2020-01-01\nupdated: 2020-01-01\n---\n\nBody.\n")
	head := time.Now().Unix()
	var got []string
	for _, f := range Lint(kb, LintOptions{HasCode: false, HeadTS: head}) {
		if f.RuleID == "PYLON015" {
			got = append(got, f.File+" | "+f.Message)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0], "references/r-stale.md") {
		t.Fatalf("configured zone staleness must fire on references/, got %+v", got)
	}

	// The zone list is closed; an unknown zone is a config error, not a
	// silently disabled check.
	mustWrite(t, filepath.Join(kb, "manifests/pylos.yaml"), "version: 1\nstaleness_zones:\n  quirks: 30\n")
	errFound := false
	for _, f := range Lint(kb, LintOptions{HasCode: false, HeadTS: head}) {
		if f.RuleID == "PYLON001" && strings.Contains(f.Message, "staleness_zones") {
			errFound = true
		}
	}
	if !errFound {
		t.Fatal("unknown staleness_zones zone must fail the manifest")
	}

	// No knob: references staleness stays silent (package docs keep the
	// default 90-day window).
	mustWrite(t, filepath.Join(kb, "manifests/pylos.yaml"), "version: 1\n")
	if got := orphanFindings(t, kb, "PYLON015"); len(got) != 0 {
		t.Fatalf("staleness must stay opt-in per zone: %+v", got)
	}
}

func TestOrphanQuirkAnchoredByVerifiedBy(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, kb+"/quirks/q-wired.md", "---\ntitle: \"Wired\"\ntype: quirk\nstatus: active\npackage: p\nguard: test\nsources: []\nai_authored_contributed: no\nvolume_pressure: none\nverified_by: repo://svc/main.go::Run\n---\n\n## Symptom\n\ns\n\n## Cause\n\nc\n\n## Resolution\n\nr\n")
	if got := orphanFindings(t, kb, "PYLON004"); len(got) != 0 {
		t.Fatalf("a quirk wired into a test via verified_by stays anchored: %+v", got)
	}
}

func TestOrphanCompanionLinksCount(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "manifests/pylos.yaml"), "version: 1\n")
	mustWrite(t, filepath.Join(kb, "references/r-noted.md"), docFM("Noted", "reference", "active"))
	// The companion is user domain: never corpus, never policed, but
	// its links are the zone index the user built.
	mustWrite(t, filepath.Join(kb, "references/AGENTS.custom.md"), "# My notes\n\nRead [Noted](pylos://references/r-noted.md) first.\n")
	if got := orphanFindings(t, kb, "PYLON004"); len(got) != 0 {
		t.Fatalf("companion links must count as inbound navigation: %+v", got)
	}
}

func TestOrphanQuirkAnchoredByPackageAndSources(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, kb+"/packages/svc.md", "---\ntitle: Svc\ntype: package\nstatus: active\npackage: svc\n---\n\n# Svc\n")
	wired := "---\ntitle: \"Wired\"\ntype: quirk\nstatus: active\npackage: svc\nsources: [repo://svc/main.go::Run]\nai_authored_contributed: no\nvolume_pressure: none\n---\n\n## Symptom\n\ns\n\n## Cause\n\nc\n\n## Resolution\n\nr\n"
	mustWrite(t, kb+"/quirks/q-context.md", wired)
	if got := orphanFindings(t, kb, "PYLON004"); len(got) != 0 {
		t.Fatalf("a quirk naming a live package plus sources is context-delivered: %+v", got)
	}
	// Without sources there is no context path; the finding stays.
	unwired := strings.Replace(wired, "sources: [repo://svc/main.go::Run]\n", "sources: []\n", 1)
	mustWrite(t, kb+"/quirks/q-unwired.md", unwired)
	got := orphanFindings(t, kb, "PYLON004")
	if len(got) != 1 || !strings.Contains(got[0], "quirks/q-unwired.md") {
		t.Fatalf("package without sources must stay flagged: %+v", got)
	}
}

func TestOrphanDeadSourceCannotAnchor(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, kb+"/manifests/pylos.yaml", "version: 1\n")
	mustWrite(t, kb+"/plans/archive/p-dead.md", "---\ntitle: \"Dead\"\ntype: plan\nstatus: shipped\n---\n\n[Quirk](pylos://quirks/q-orphan.md)\n")
	mustWrite(t, kb+"/quirks/q-orphan.md", "---\ntitle: \"Orphan\"\ntype: quirk\nstatus: active\npackage: p\nsources: []\nai_authored_contributed: no\nvolume_pressure: none\n---\n\n## Symptom\n\ns\n\n## Cause\n\nc\n\n## Resolution\n\nr\n")
	got := orphanFindings(t, kb, "PYLON004")
	if len(got) != 1 || !strings.Contains(got[0], "quirks/q-orphan.md") {
		t.Fatalf("a link from an archived shipped plan must not anchor: %+v", got)
	}
}

func TestArchivedQuirkNeverImpossibleDemand(t *testing.T) {
	kb := t.TempDir()
	// The quirks vocabulary has no terminal status; the archive
	// location must be the accepted close-out.
	mustWrite(t, kb+"/quirks/archive/q-old.md", "---\ntitle: \"Old\"\ntype: quirk\nstatus: active\n---\n\nx\n")
	if got := orphanFindings(t, kb, "PYLON088"); len(got) != 0 {
		t.Fatalf("archived quirk must not draw an unsatisfiable status demand: %+v", got)
	}
}

func TestADRIndexIgnoresProposals(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, kb+"/decisions/ADR0001-real.md", docFM("Real", "decision", "accepted"))
	mustWrite(t, kb+"/decisions/proposals/D-draft.md", "---\ntitle: \"Draft\"\ntype: decision\nstatus: proposed\n---\n\nDraft.\n")
	mustWrite(t, kb+"/references/adr-index.md", "---\ntitle: \"Index\"\ntype: reference\nstatus: active\n---\n\n[Real](pylos://decisions/ADR0001-real.md)\n")
	if got := orphanFindings(t, kb, "PYLON089"); len(got) != 0 {
		t.Fatalf("proposals must stay outside the index contract: %+v", got)
	}
}

func TestOrphanTerminalStatusIsPerZone(t *testing.T) {
	kb := t.TempDir()
	// done is terminal for tickets, not for references: the references
	// vocabulary never allows it, so it cannot exempt the doc here.
	mustWrite(t, kb+"/references/r-done.md", docFM("Done", "reference", "done"))
	got := orphanFindings(t, kb, "PYLON004")
	if len(got) != 1 || !strings.Contains(got[0], "references/r-done.md") {
		t.Fatalf("a status the zone forbids must not exempt the document: %+v", got)
	}
}

func TestZoneStalenessFixNeverBumps(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "manifests/pylos.yaml"), "version: 1\nstaleness_zones:\n  references: 30\n")
	body := "---\ntitle: \"Stale\"\ntype: reference\nstatus: active\ncreated: 2020-01-01\nupdated: 2020-01-01\n---\n\nBody.\n"
	mustWrite(t, filepath.Join(kb, "references/r-stale.md"), body)
	head := time.Now().Unix()
	CheckStaleness(kb, "", true, head, map[string]int{"references": 30})
	after, err := os.ReadFile(filepath.Join(kb, "references/r-stale.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != body {
		t.Fatal("zone staleness must never rewrite updated: on --fix")
	}
}
