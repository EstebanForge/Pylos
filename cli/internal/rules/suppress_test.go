// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Inline suppression: an advisory rule in the closed suppressible
// set may be silenced by a reason-carrying marker comment. FORCED
// rules never enter the set: a gate finding always stands, marker or
// not. Line findings take the marker on their line; document findings
// take any marker in the doc. A marker without a reason, or naming a
// rule outside the set, suppresses nothing, so a typo can never hide
// a finding.
func suppressSentence(with string) string {
	sentence := strings.TrimSuffix(strings.Repeat("filler ", 26), " ") + "."
	return "---\ntitle: Probe\ntype: reference\nstatus: active\n---\n\n# Probe\n\n" + sentence + with + "\n"
}

func TestSuppressLineFindings(t *testing.T) {
	longSentence := suppressSentence("")
	if len(strings.Fields(strings.TrimSuffix(strings.TrimSuffix(longSentence, "."), "\n"))) < 26 {
		t.Fatalf("fixture sentence must exceed the limit")
	}
	cases := []struct {
		name    string
		body    string
		flagged bool
	}{
		{"forced_rule_marker_suppresses_nothing", suppressSentence(" <!-- pylos-suppress: PYLON006 quoted contract language -->"), true},
		{"missing_reason_suppresses_nothing", suppressSentence(" <!-- pylos-suppress: PYLON006 -->"), true},
		{"non_suppressible_rule_ignored", suppressSentence(" <!-- pylos-suppress: PYLON062 cannot silence a gate rule -->"), true},
		{"unknown_rule_ignored", suppressSentence(" <!-- pylos-suppress: PYLON999 no such rule -->"), true},
		{"bare_sentence_flags", longSentence, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			kb := t.TempDir()
			mustWrite(t, filepath.Join(kb, "manifests", "pylos.yaml"), "version: 1\nschemes: []\n")
			mustWrite(t, filepath.Join(kb, "references", "probe.md"), tc.body)
			flagged := false
			for _, f := range Lint(kb, LintOptions{}) {
				if f.RuleID == "PYLON006" {
					flagged = true
				}
			}
			if flagged != tc.flagged {
				t.Fatalf("expected flagged=%v, got %v", tc.flagged, flagged)
			}
		})
	}
}

// PYLON006 is FORCED, so no marker silences it: not the marker on
// the finding's own line, and certainly not one elsewhere. Line-1
// findings also carry the coordinate where doc-level findings sit.
func TestSuppressLine1SurvivesForeignMarker(t *testing.T) {
	sentence := strings.TrimSuffix(strings.Repeat("filler ", 26), " ") + "."
	probe := "---\ntitle: Probe\ntype: reference\nstatus: active\n---\n" + sentence + "\n<!-- pylos-suppress: PYLON006 quoted contract language -->\n"
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "manifests", "pylos.yaml"), "version: 1\nschemes: []\n")
	mustWrite(t, filepath.Join(kb, "references", "probe.md"), probe)
	flagged := false
	for _, f := range Lint(kb, LintOptions{}) {
		if f.RuleID == "PYLON006" {
			flagged = true
		}
	}
	if !flagged {
		t.Fatal("a marker on another line must not silence a line-1 sentence finding")
	}
}

// A marker inside a fence or inline code quotes the syntax; it
// suppresses nothing.
func TestSuppressQuotedMarkersIgnored(t *testing.T) {
	probe := "---\ntitle: Probe\ntype: reference\nstatus: active\n---\n\n- repo://proj/src/gone.php\n\n```\n<!-- pylos-suppress: PYLON071 quoted syntax in a fence -->\n```\n\n- `<!-- pylos-suppress: PYLON071 quoted syntax in code -->`\n"
	root := t.TempDir()
	stalenessProject(t, filepath.Join(root, "proj"))
	ledger := stalenessLedger(t, root, "../proj", map[string]string{
		"references/probe.md": probe,
	})
	flagged := false
	for _, f := range ReviewReferenceStaleness(ledger, true) {
		if f.RuleID == "PYLON071" {
			flagged = true
		}
	}
	if !flagged {
		t.Fatal("a marker quoted in a fence or inline code must suppress nothing")
	}
}

// The sizing tail must still strip when the line ends in an HTML
// comment: the comment replacement leaves a trailing space, so the
// stripped line needs a trim before the tail matches.
func TestSTE100SizingTailWithTrailingComment(t *testing.T) {
	line := "- " + strings.TrimSuffix(strings.Repeat("word ", 16), " ") + " dev 2 + qa 3 = PY-123 <!-- reviewer note -->"
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "manifests", "pylos.yaml"), "version: 1\nschemes: []\n")
	mustWrite(t, filepath.Join(kb, "references", "probe.md"), "---\ntitle: Probe\ntype: reference\nstatus: active\n---\n\n"+line+"\n")
	for _, f := range Lint(kb, LintOptions{}) {
		if f.RuleID == "PYLON006" {
			t.Fatalf("sizing tail must strip past a trailing comment: %+v", f)
		}
	}
}

// The marker comment must not count toward the sentence limit: a
// comment is not prose, with or without a marker inside. The comment
// sits inside the sentence, so the raw word count crosses the limit
// only while comments count.
func TestSTE100IgnoresHTMLComments(t *testing.T) {
	line := strings.TrimSuffix(strings.Repeat("filler ", 24), " ") + " <!-- reviewer note --> end."
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "manifests", "pylos.yaml"), "version: 1\nschemes: []\n")
	mustWrite(t, filepath.Join(kb, "references", "probe.md"), "---\ntitle: Probe\ntype: reference\nstatus: active\n---\n\n# Probe\n\n"+line+"\n")
	for _, f := range Lint(kb, LintOptions{}) {
		if f.RuleID == "PYLON006" {
			t.Fatalf("comment text must not count toward the sentence limit: %+v", f)
		}
	}
}

// Document findings (line 1) take any valid marker in the doc body.
func TestSuppressDocFindings(t *testing.T) {
	build := func(marker string) string {
		probe := "---\ntitle: Probe\ntype: reference\nstatus: active\n---\n\n# Probe\n\n- repo://proj/src/gone.php\n"
		if marker != "" {
			probe = strings.TrimSuffix(probe, "\n") + "\n" + marker + "\n"
		}
		return probe
	}
	cases := []struct {
		name    string
		marker  string
		flagged bool
	}{
		{"valid_marker_suppresses", "<!-- pylos-suppress: PYLON071 history doc keeps the dead path on purpose -->", false},
		{"missing_reason_suppresses_nothing", "<!-- pylos-suppress: PYLON071 -->", true},
		{"non_suppressible_rule_ignored", "<!-- pylos-suppress: PYLON013 not this one -->", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			stalenessProject(t, filepath.Join(root, "proj"))
			ledger := stalenessLedger(t, root, "../proj", map[string]string{
				"references/probe.md": build(tc.marker),
			})
			flagged := false
			for _, f := range ReviewReferenceStaleness(ledger, true) {
				if f.RuleID == "PYLON071" {
					flagged = true
				}
			}
			if flagged != tc.flagged {
				t.Fatalf("expected flagged=%v, got %v", tc.flagged, flagged)
			}
		})
	}
}

// The gate path (Lint --changed) applies the same suppression.
func TestSuppressDocFindingsChangedOnly(t *testing.T) {
	probe := "---\ntitle: Probe\ntype: reference\nstatus: active\n---\n\n# Probe\n\n- repo://proj/src/gone.php\n\n<!-- pylos-suppress: PYLON071 keeps the removed endpoint documented -->\n"
	root := t.TempDir()
	stalenessProject(t, filepath.Join(root, "proj"))
	ledger := stalenessLedger(t, root, "../proj", map[string]string{
		"references/probe.md": probe,
	})
	// The gate mode lints staged files, and the pass rides there.
	stager := exec.Command("git", "init", "-q", "-b", "main")
	stager.Dir = ledger
	if out, err := stager.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	adder := exec.Command("git", "add", "-Af", "references/probe.md")
	adder.Dir = ledger
	if out, err := adder.CombinedOutput(); err != nil {
		t.Fatalf("git add: %v: %s", err, out)
	}
	for _, f := range Lint(ledger, LintOptions{ChangedOnly: true}) {
		if f.RuleID == "PYLON071" {
			t.Fatalf("valid doc marker must suppress the gate-path finding: %+v", f)
		}
	}
}
