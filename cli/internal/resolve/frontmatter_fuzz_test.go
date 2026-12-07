// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package resolve

import (
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// FuzzFrontMatter pins the invariants frontmatter parsing must hold on
// arbitrary input: pure determinism, normalized bodies, a reconstructing
// fence split, and the fail-closed contract (no parse may succeed while
// the YAML tree still carries anchors, aliases, merge keys, or custom
// tags). The seed corpus runs deterministically under go test; go test
// -fuzz FuzzFrontMatter extends it manually and never gates a release.
func FuzzFrontMatter(f *testing.F) {
	seeds := []string{
		"---\ntitle: x\ntype: quirk\n---\nbody text\n",
		"---\ntitle: &a x\n---\nbody\n",
		"---\ntitle: *a\n---\nbody\n",
		"---\n<<: *a\ntitle: x\n---\nbody\n",
		"---\ntitle: !custom x\n---\nbody\n",
		"---\ntitle: !!str x\ntype: quirk\n---\nbody\n",
		"\uFEFF---\r\ntitle: x\r\ntype: quirk\r\n---\r\nbody\r\n",
		"---\ntitle: x\n",
		"---\n- a\n- b\n---\n",
		"---",
		"---\ntitle: x\nmystery_key: 1\ntype: quirk\n---\nbody\n",
		"---\ntype: domain\nmachines:\n  - name: m\n    mystery_key: 1\n---\n",
		"plain body, no fences\n",
		"---\n---\n",
		"---\ntitle: <<\ntype: quirk\n---\nb\n",
		"---\ntitle: x\ntags: [<<]\ntype: quirk\n---\nb\n",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, content string) {
		front := ExtractFrontMatter(content)
		body := WithoutFrontMatter(content)

		if again := ExtractFrontMatter(content); again != front {
			t.Fatalf("ExtractFrontMatter is not deterministic")
		}
		if again := WithoutFrontMatter(content); again != body {
			t.Fatalf("WithoutFrontMatter is not deterministic")
		}

		var meta1, meta2 DocMeta
		ok1 := ParseDocMeta(content, &meta1)
		ok2 := ParseDocMeta(content, &meta2)
		if ok1 != ok2 {
			t.Fatalf("ParseDocMeta verdict is not deterministic")
		}
		if !slices.Equal(meta1.ParseErrors, meta2.ParseErrors) || !slices.Equal(meta1.Unknown, meta2.Unknown) {
			t.Fatalf("ParseDocMeta errors are not deterministic")
		}

		// a detected frontmatter must reconstruct the normalized
		// document from its two halves, up to trailing newlines
		if front != "" {
			contentNorm := strings.ReplaceAll(strings.TrimPrefix(content, "\uFEFF"), "\r\n", "\n")
			rebuilt := "---\n" + front + "\n---\n" + body
			if strings.TrimRight(rebuilt, "\n") != strings.TrimRight(contentNorm, "\n") {
				t.Fatalf("split lost content:\n front=%q\n body=%q\n content=%q", front, body, content)
			}
		}
		if front == "" && ok1 {
			t.Fatalf("ParseDocMeta accepted a document with no frontmatter")
		}

		// success implies a clean record and a structurally clean tree:
		// no anchors, aliases, merge keys, or custom tags anywhere
		if ok1 {
			if len(meta1.ParseErrors) != 0 {
				t.Fatalf("ParseDocMeta succeeded with errors: %v", meta1.ParseErrors)
			}
			assertStructurallyClean(t, front)
		}
		// a rejection with frontmatter must say why: a silent reject
		// would be invisible to every rule that reads the verdict
		if !ok1 && front != "" && len(meta1.ParseErrors) == 0 {
			t.Fatalf("ParseDocMeta rejected frontmatter without recording an error")
		}
	})
}

// assertStructurallyClean re-walks the parsed frontmatter tree with the
// rejection predicates mirrored from strictFrontMatter, so a regression
// that stops walking (or misses a node kind) fails here even though the
// input parsed. The predicates mirror, not copy: a plain scalar << is
// a legal value, so the merge check applies to mapping keys only.
func assertStructurallyClean(t *testing.T, front string) {
	t.Helper()
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(front), &root); err != nil || len(root.Content) == 0 {
		// unreachable from a successful parse: strictFrontMatter already
		// unmarshalled this exact string and needed a mapping root
		t.Fatalf("re-unmarshal diverged from the parse")
	}
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n == nil {
			return
		}
		if n.Kind == yaml.AliasNode {
			t.Fatalf("parse accepted an alias node")
		}
		if n.Anchor != "" {
			t.Fatalf("parse accepted an anchor %q", n.Anchor)
		}
		if strings.HasPrefix(n.Tag, "!") && !strings.HasPrefix(n.Tag, "!!") {
			t.Fatalf("parse accepted a custom tag %q", n.Tag)
		}
		switch n.Kind {
		case yaml.DocumentNode:
			if len(n.Content) > 0 {
				walk(n.Content[0])
			}
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				key, val := n.Content[i], n.Content[i+1]
				if key.Tag == "!!merge" {
					t.Fatalf("parse accepted a merge key")
				}
				walk(key)
				walk(val)
			}
		default:
			for _, c := range n.Content {
				walk(c)
			}
		}
	}
	walk(root.Content[0])
}
