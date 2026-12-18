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

// The measured paragraph must mirror what renders, or the FORCED rule
// creates either an evasion path or false positives it cannot pardon:
// a comment hides its own words but not the visible sentence after it,
// structure boundaries end a paragraph, abbreviations do not split
// sentences, and only the first sentence of a list item is procedural.
func TestSTE100CommentDoesNotHideTrailingProse(t *testing.T) {
	got := checkSTE100("quirks/x.md", "<!-- note to self --> "+repWords(26)+".\n")
	if len(got) != 1 {
		t.Fatalf("comment prefix must not hide the visible sentence, got %v", got)
	}
}

func TestSTE100PureCommentLinesAreInvisible(t *testing.T) {
	got := checkSTE100("quirks/x.md", "<!-- "+repWords(40)+" -->\n")
	if len(got) != 0 {
		t.Fatalf("comment-only words render as nothing and must not count, got %v", got)
	}
}

func TestSTE100MultilineCommentBlockIsInvisible(t *testing.T) {
	body := "<!--\n" + repWords(30) + "\nstill inside the comment\n-->\n\n" + repWords(10) + ".\n"
	if got := checkSTE100("quirks/x.md", body); len(got) != 0 {
		t.Fatalf("a spanning comment block must not count or split prose, got %v", got)
	}
	reopened := "<!-- starts a block\n--> " + repWords(26) + ".\n"
	if got := checkSTE100("quirks/x.md", reopened); len(got) != 1 {
		t.Fatalf("prose after the comment close must be measured, got %v", got)
	}
}

func TestSTE100AbbreviationsDoNotSplitSentences(t *testing.T) {
	body := "Use e.g. the config map i.e. the parsed form vs. the raw bytes " + repWords(20) + ".\n"
	if got := checkSTE100("quirks/x.md", body); len(got) != 1 {
		t.Fatalf("abbreviation dots must not reset the sentence, got %v", got)
	}
}

func TestSTE100StructureEndsParagraph(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"horizontal rule", repWords(15) + " here\n---\n" + repWords(15) + " more\n"},
		{"label lines", "Dev note: dev owns the wiring and owns the failure modes\nQA note: qa owns the scripted checks and the release gate\nOwner note: the platform lead owns the whole cycle\n"},
		{"tilde fence", "~~~\n" + repWords(30) + "\n~~~\n"},
		{"html block", "<div class=\"x\">\n" + repWords(30) + "\n</div>\n"},
	}
	for _, tc := range cases {
		if got := checkSTE100("quirks/x.md", tc.body); len(got) != 0 {
			t.Fatalf("%s: structure must end the measured paragraph, got %v", tc.name, got)
		}
	}
}

func TestSTE100LabelRunIsStillMeasured(t *testing.T) {
	got := checkSTE100("quirks/x.md", "Dev note: "+repWords(30)+".\n")
	if len(got) != 1 {
		t.Fatalf("a label does not exempt its run from measurement, got %v", got)
	}
}

func TestSTE100BulletContinuationUsesDescriptiveCap(t *testing.T) {
	got := checkSTE100("plans/x.md", "- Short step.\n"+repWords(22)+".\n")
	if len(got) != 0 {
		t.Fatalf("continuation sentences of a list item are descriptive (25), got %v", got)
	}
	if got := checkSTE100("plans/x.md", "- Short step.\n"+repWords(26)+".\n"); len(got) != 1 {
		t.Fatalf("the descriptive cap still applies past 25, got %v", got)
	}
}

// A sentence boundary is terminal punctuation (. ? !) followed by any
// run of closing quotes or parens, then whitespace. A period glued
// inside a closing quote or paren is still a boundary, and "? " / "! "
// end sentences; a quoted abbreviation ("e.g.") never splits.
func TestSTE100TerminalPunctuationEndsSentences(t *testing.T) {
	rel := "investigations/x.md"

	cases := []struct {
		name string
		body string
		flag bool
	}{
		// 10 + 16 words: each half compliant, the quote-glued run is 26.
		{"quote close ends sentence", "The monitor can surface \"needs re-registration\" instead of \"auth failed.\" Rotate the keys every ninety days without exception across every single environment and region we operate\n", false},
		// 12 + 14 words, glued to 26 while the question mark holds.
		{"question ends sentence", "Is this the complete list of every supported option field and mode? Or only the subset that ships in the free tier of the product today\n", false},
		// 15 + 13 words, glued to 28 while the bang holds.
		{"exclamation ends sentence", "The nightly sync finished on time for once and nobody had to intervene at all! That alone justifies keeping the retry budget small for the whole season here\n", false},
		// 12 + 15 words: period outside the paren.
		{"paren close ends sentence", "The verification ran through the whole matrix of cases (see the appendix). It passed everywhere across the entire fleet without one retry or a single flake detected\n", false},
		// 12 + 15 words: period inside the paren, closer after it.
		{"period inside paren close ends sentence", "The verification ran through the whole matrix of cases (see the appendix.) It passed everywhere across the entire fleet without one retry or a single flake detected\n", false},
		// Quote and bang together: 12 + 14 words, glued to 26.
		{"question in quotes ends sentence", "\"Why?\" He asked the same question about every collector that ships today and got no useful answer from anyone on the whole platform team\n", false},
		// The quoted abbreviation must not split, so the repWords tail is
		// a separate sentence that flags on its own.
		{"quoted abbreviation does not split", "He cited the \"e.g.\" list. " + repWords(26) + "\n", true},
		// A word ending in a paren-close is not an abbreviation stem:
		// the dot sits outside the closer, so this must split or the
		// 7 + 18 word halves glue into a 25-word list sentence.
		{"paren close after word does not glue", "- Sampling: ~100 KB/10 min measured (this includes idle tunnel noise of ~40 KB/10 min). Then the meter resets and the tunnel noise floor drops well below anything a user could notice\n", false},
		// A genuine abbreviation inside closing quotes still merges.
		{"quoted abbreviation still merges", "- The floor is the \"min.\" value of the range and several more words follow to carry this sentence past the twenty word cap here\n", true},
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
}
