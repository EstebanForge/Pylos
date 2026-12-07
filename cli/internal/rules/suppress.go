// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"regexp"
	"strings"

	"github.com/estebanforge/pylos/cli/internal/report"
	"github.com/estebanforge/pylos/cli/internal/resolve"
)

// htmlCommentRe strips inline HTML comments from prose scans: a
// comment is not prose, and the suppression marker rides in one.
var htmlCommentRe = regexp.MustCompile(`<!--.*?-->`)

// suppressibleRules is the closed set of advisory rules a ledger doc
// may silence inline with a reason-carrying marker. FORCED rules and
// gate surfaces never enter the set: the marker is an authoring escape
// hatch for taste-level advisories, never a gate bypass.
var suppressibleRules = map[string]bool{
	"PYLON006": true, // ste100_violation: deliberate long quotes
	"PYLON071": true, // stale_reference: docs keeping dead names on purpose
}

// ruleDocScoped names the suppressible rules whose findings are
// document-level: one marker covers the whole doc, references the
// author never saw included. Every other suppressible rule is
// line-scoped, marker on the finding's own line.
var ruleDocScoped = map[string]bool{
	"PYLON071": true,
}

// suppressMarkerRe matches one suppression marker comment:
// `<!-- pylos-suppress: PYLON0xx reason -->`. The reason is mandatory
// in the shape, and the rule must also be in suppressibleRules.
var suppressMarkerRe = regexp.MustCompile(`<!--\s*pylos-suppress:\s*(PYLON\d{3})\s+([^>]+?)\s*-->`)

// suppressionSet carries one document's valid markers. Line findings
// are suppressed by the marker on their line; document findings by
// any marker in the doc. Coordinates are body-relative, matching the
// line numbers the body scans report.
type suppressionSet struct {
	lines map[int]map[string]bool
	doc   map[string]bool
}

func parseSuppressions(body string) suppressionSet {
	s := suppressionSet{lines: map[int]map[string]bool{}, doc: map[string]bool{}}
	inFence := false
	for i, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		// A marker inside inline code quotes the syntax; it is not
		// a marker.
		for _, m := range suppressMarkerRe.FindAllStringSubmatch(inlineCodeRe.ReplaceAllString(line, " "), -1) {
			rule, reason := m[1], strings.TrimSpace(m[2])
			if !suppressibleRules[rule] || reason == "" {
				continue
			}
			s.doc[rule] = true
			if s.lines[i+1] == nil {
				s.lines[i+1] = map[string]bool{}
			}
			s.lines[i+1][rule] = true
		}
	}
	return s
}

// applySuppressions drops findings the corpus silenced with a valid
// marker. Anything else — a missing reason, an ineligible rule, a
// FORCED grade, a typo — stands, so a broken marker can never hide a
// finding silently.
func applySuppressions(findings []report.Finding, rawDocs []corpusDoc) []report.Finding {
	marks := make(map[string]suppressionSet, len(rawDocs))
	for _, d := range rawDocs {
		marks[d.rel] = parseSuppressions(resolve.WithoutFrontMatter(d.content))
	}
	var out []report.Finding
	for _, f := range findings {
		if m, ok := marks[f.File]; ok && suppressedBy(f, m) {
			continue
		}
		out = append(out, f)
	}
	return out
}

func suppressedBy(f report.Finding, m suppressionSet) bool {
	if !suppressibleRules[f.RuleID] || f.Grade != report.GradeAdvisory {
		return false
	}
	if ruleDocScoped[f.RuleID] {
		return m.doc[f.RuleID]
	}
	return m.lines[f.Line][f.RuleID]
}
