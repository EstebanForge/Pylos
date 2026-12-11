// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"path/filepath"
	"testing"
)

func storiesDoc(status, provenance string) string {
	return `---
title: "Roster stories"
type: stories
status: ` + status + `
created: 2026-12-11
updated: 2026-12-11
owners: [Wicket]
` + provenance + `tags: [stories]
---

# Roster stories

Requested features as user stories.
`
}

var fullProvenance = "source: \"https://example.com/stories\"\nsource_version: \"1.2\"\nsource_updated: 2026-11-19\n"

func TestStoriesProvenanceAdvisory(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "manifests/pylos.yaml"), "version: 1\n")
	mustWrite(t, filepath.Join(kb, "stories/roster.md"), storiesDoc("draft", ""))
	findings := findingsFor(t, kb, "PYLON085", LintOptions{})
	if len(findings) != 1 {
		t.Fatalf("a story set without provenance must fire PYLON085 once, got %+v", findings)
	}
}

func TestStoriesProvenanceComplete(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "manifests/pylos.yaml"), "version: 1\n")
	mustWrite(t, filepath.Join(kb, "stories/roster.md"), storiesDoc("draft", fullProvenance))
	if findings := findingsFor(t, kb, "PYLON085", LintOptions{}); len(findings) != 0 {
		t.Fatalf("a provenance-complete story set must not fire PYLON085, got %+v", findings)
	}
}

func TestStoriesProvenanceOtherTypesUntouched(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "manifests/pylos.yaml"), "version: 1\n")
	mustWrite(t, filepath.Join(kb, "references/ops.md"), `---
title: "Ops"
type: reference
status: active
created: 2026-12-11
updated: 2026-12-11
owners: [Wicket]
tags: []
---

# Ops
`)
	if findings := findingsFor(t, kb, "PYLON085", LintOptions{}); len(findings) != 0 {
		t.Fatalf("PYLON085 must only check type stories, got %+v", findings)
	}
}

func TestStoriesStatusFolderRules(t *testing.T) {
	kb := t.TempDir()
	mustWrite(t, filepath.Join(kb, "manifests/pylos.yaml"), "version: 1\n")
	mustWrite(t, filepath.Join(kb, "stories/draft-set.md"), storiesDoc("draft", fullProvenance))
	mustWrite(t, filepath.Join(kb, "stories/published-set.md"), storiesDoc("published", fullProvenance))
	mustWrite(t, filepath.Join(kb, "stories/old-set.md"), storiesDoc("superseded", fullProvenance))
	mustWrite(t, filepath.Join(kb, "stories/archive/old-set.md"), storiesDoc("superseded", fullProvenance))
	mustWrite(t, filepath.Join(kb, "stories/bogus.md"), storiesDoc("retired", fullProvenance))

	if findings := findingsFor(t, kb, "PYLON007", LintOptions{}); len(findings) != 1 {
		t.Fatalf("superseded at stories/ root must fire PYLON007 once, got %+v", findings)
	}
	if findings := findingsFor(t, kb, "PYLON008", LintOptions{}); len(findings) != 1 {
		t.Fatalf("retired is outside the stories vocabulary and must fire PYLON008 once, got %+v", findings)
	}
}

func TestStoriesVocabularyEntry(t *testing.T) {
	manifest := BuildVocabularyManifest()
	statuses, ok := manifest.Status["stories"]
	if !ok {
		t.Fatalf("stories missing from vocabulary manifest status zones")
	}
	if len(statuses) != 3 || statuses[0] != "draft" || statuses[1] != "published" || statuses[2] != "superseded" {
		t.Fatalf("stories statuses: got %+v, want draft, published, superseded", statuses)
	}
	transitions, ok := manifest.Transitions["stories"]
	if !ok {
		t.Fatalf("stories missing from vocabulary manifest transitions")
	}
	want := map[string][]string{
		"draft":      {"published", "superseded"},
		"published":  {"superseded"},
		"superseded": {},
	}
	for from, edges := range want {
		got, ok := transitions.edges[from]
		if !ok {
			t.Fatalf("stories transitions missing %q", from)
		}
		if len(got) != len(edges) {
			t.Fatalf("stories transitions %q: got %+v, want %+v", from, got, edges)
		}
		for _, e := range edges {
			found := false
			for _, g := range got {
				if g == e {
					found = true
				}
			}
			if !found {
				t.Fatalf("stories transitions %q: %q missing from %+v", from, e, got)
			}
		}
	}
}
