package rules

import (
	"testing"

	"github.com/estebanforge/pylos/cli/internal/report"
)

func TestAdvisoryRatchetExcludesImportEdges(t *testing.T) {
	// PYLON043 moves with sibling repo state, not with the corpus:
	// it must stay out of the budget so a sibling edit cannot fail
	// the gate with zero corpus edits.
	if !clockDrivenRules["PYLON043"] {
		t.Fatal("PYLON043 must be excluded from the ratchet budget")
	}
}

func TestAdvisoryRatchetExcludesArtifactPins(t *testing.T) {
	// PYLON087 resolves against the git object database: a rebase,
	// squash-merge plus gc, or fresh clone kills a pin with zero
	// ledger edits, the same no-edit drift as the clock-driven rules.
	if !clockDrivenRules["PYLON087"] {
		t.Fatal("PYLON087 must be excluded from the ratchet budget")
	}
	counts := advisoryCounts([]report.Finding{
		{RuleID: "PYLON087", Severity: report.SeverityAdvisory, File: "plans/feature-x.md"},
	})
	if len(counts) != 0 {
		t.Fatalf("PYLON087 findings must not enter advisory counts, got %v", counts)
	}
}
