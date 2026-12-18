// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"testing"

	"github.com/estebanforge/pylos/cli/internal/report"
)

// STE100 governs prose. Symbol-only tokens and the structured sizing
// tails ledgers append to task bullets ("- dev 4 + qa 0 + review 1 =
// **5**") are data, not sentences, and must not count.
func TestCheckSTE100IgnoresSizingTailsAndSymbols(t *testing.T) {
	rel := "plans/x.md"

	cases := []struct {
		name string
		body string
		flag bool
	}{
		// 16 prose words + an 11-token sizing tail: flags while the
		// tail counts, passes once the tail is treated as data.
		{"sizing tail is not prose", "- Draft the full page map after the spike findings land in the conventions zone review - dev 4 + qa 0 + review 1 = **5**\n", false},
		// 19 words plus "= done": flags while symbols count (21).
		{"symbol-only tokens do not count", "- " + repWords(19) + " = done\n", false},
		{"tail with dense body still fits", "- T16 Agree target folder and delivery - dev 1 + qa 0 + review 2 = **3**\n", false},
		{"long prose still flags", "The system will never under any circumstances allow a request to bypass the configured permission boundary checks during startup, even when the request itself carries a valid internal token.\n", true},
		{"long bullet without tail still flags", "- " + repWords(21) + "\n", true},
		{"tail does not rescue long prose", "- T1 " + repWords(20) + " dev 4 + qa 0 + review 1 = **5**\n", true},
	}
	for _, tc := range cases {
		got := checkSTE100(rel, tc.body)
		if tc.flag && len(got) == 0 {
			t.Fatalf("%s: expected a finding, got none", tc.name)
		}
		if !tc.flag && len(got) != 0 {
			t.Fatalf("%s: expected no finding, got %v", tc.name, got)
		}
	}

	// The preview keeps the raw leading tokens (a bullet dash counts
	// in the head even though it is dropped from the word count), so
	// baseline keys recorded by older engines still match.
	flagged := checkSTE100(rel, "- "+repWords(20)+" = done\n")
	if len(flagged) != 1 {
		t.Fatalf("expected one finding for the 21-word bullet, got %d", len(flagged))
	}
	if want := "sentence exceeds 20 words under ASD-STE100: - word word word word word word word"; flagged[0].Message != want {
		t.Fatalf("preview drifted from the stable format:\n got: %s\nwant: %s", flagged[0].Message, want)
	}
}

// Wrapped prose measures as one paragraph: a line break inside a
// sentence never resets the count, or a model could launder a long
// sentence through reflow. A pure comment line is transparent (it
// carries no prose), while a blank line or a new bullet starts a
// fresh paragraph, so separate short sentences stay legal.
func TestSTE100WrappedLinesCountAsOneSentence(t *testing.T) {
	rel := "references/wrap.md"

	wrapped := repWords(10) + "\n" + repWords(10) + "\n" + repWords(10) + ".\n"
	flat := repWords(30) + ".\n"
	gotWrapped := checkSTE100(rel, wrapped)
	gotFlat := checkSTE100(rel, flat)
	if len(gotWrapped) != 1 || len(gotFlat) != 1 {
		t.Fatalf("a 30-word sentence must flag wrapped and flat alike, got %d and %d", len(gotWrapped), len(gotFlat))
	}
	if gotWrapped[0].Message != gotFlat[0].Message {
		t.Fatalf("wrap must not change the verdict:\n wrapped: %s\n flat: %s", gotWrapped[0].Message, gotFlat[0].Message)
	}
	if gotWrapped[0].Line != 1 {
		t.Fatalf("finding line = %d, want the sentence's first line 1", gotWrapped[0].Line)
	}

	cases := []struct {
		name  string
		body  string
		line  int
		flags bool
	}{
		// The bullet starts the paragraph and its continuation joins it.
		{"wrapped bullet joins its continuation", "- " + repWords(20) + "\n" + repWords(10) + ".\n", 1, true},
		{"adjacent bullets stay separate paragraphs", "- " + repWords(15) + ".\n- " + repWords(15) + ".\n", 0, false},
		{"blank line separates paragraphs", repWords(15) + ".\n\n" + repWords(15) + ".\n", 0, false},
		{"separate short sentences stay legal", repWords(10) + ".\n" + repWords(10) + ".\n" + repWords(10) + ".\n", 0, false},
		{"comment line does not break the sentence", repWords(12) + "\n<!-- note -->\n" + repWords(14) + ".\n", 1, true},
		{"sentence starting mid-run reports its own line", "Short lead sentence here.\n" + repWords(26) + ".\n", 2, true},
	}
	for _, tc := range cases {
		got := checkSTE100(rel, tc.body)
		if tc.flags && len(got) == 0 {
			t.Fatalf("%s: expected a finding, got none", tc.name)
		}
		if !tc.flags && len(got) != 0 {
			t.Fatalf("%s: expected no finding, got %v", tc.name, got)
		}
		if tc.flags && got[0].Line != tc.line {
			t.Fatalf("%s: finding line = %d, want %d", tc.name, got[0].Line, tc.line)
		}
	}
}

// PYLON006 blocks gates: catalog severity error, emission grade
// FORCED. The grade assertion pins emission against catalog drift.
func TestPYLON006IsForced(t *testing.T) {
	spec, ok := Catalog["PYLON006"]
	if !ok {
		t.Fatal("PYLON006 missing from the catalog")
	}
	if spec.Severity != "error" {
		t.Fatalf("PYLON006 severity = %s, want error", spec.Severity)
	}
	got := checkSTE100("references/x.md", repWords(26)+".\n")
	if len(got) != 1 {
		t.Fatalf("expected one finding, got %v", got)
	}
	if got[0].Grade != report.GradeForced || got[0].Severity != report.SeverityError {
		t.Fatalf("PYLON006 emission = %s/%s, want error/FORCED", got[0].Severity, got[0].Grade)
	}
}

func repWords(n int) string {
	s := ""
	for i := 0; i < n; i++ {
		s += "word "
	}
	return s[:len(s)-1]
}
