// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureAgentsGuidance(t *testing.T) {
	t.Run("creates AGENTS.md when none exist", func(t *testing.T) {
		parent := t.TempDir()
		kbRoot := filepath.Join(parent, "pylos")
		if err := os.MkdirAll(kbRoot, 0o755); err != nil {
			t.Fatal(err)
		}

		res, err := EnsureAgentsGuidance(kbRoot)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Created || res.Appended || res.Skipped {
			t.Fatalf("unexpected result flags: %+v", res)
		}
		wantPath := filepath.Join(parent, "AGENTS.md")
		if res.Path != wantPath {
			t.Fatalf("got path %q, want %q", res.Path, wantPath)
		}

		got, err := os.ReadFile(wantPath)
		if err != nil {
			t.Fatal(err)
		}
		want := "## Pylos\n\n`./pylos/` is this project's Deterministic Architecture Record (map, plans, decisions, quirks, contracts). Read `./pylos/AGENTS.md` before editing code, planning changes, or recording decisions. Run `./pylos/bin/pylos skill first-time-setup` on a fresh ledger, or `./pylos/bin/pylos skill general-usage` for daily work.\n"
		if string(got) != want {
			t.Fatalf("got content:\n%q\nwant:\n%q", string(got), want)
		}
	})

	t.Run("priority order AGENTS.md > CLAUDE.md > GEMINI.md", func(t *testing.T) {
		cases := []struct {
			name     string
			existing []string
			wantFile string
		}{
			{
				name:     "prefers AGENTS.md over CLAUDE.md and GEMINI.md",
				existing: []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md"},
				wantFile: "AGENTS.md",
			},
			{
				name:     "prefers CLAUDE.md over GEMINI.md",
				existing: []string{"CLAUDE.md", "GEMINI.md"},
				wantFile: "CLAUDE.md",
			},
			{
				name:     "uses GEMINI.md when only it exists",
				existing: []string{"GEMINI.md"},
				wantFile: "GEMINI.md",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				parent := t.TempDir()
				kbRoot := filepath.Join(parent, "my-kb")
				if err := os.MkdirAll(kbRoot, 0o755); err != nil {
					t.Fatal(err)
				}
				for _, f := range tc.existing {
					if err := os.WriteFile(filepath.Join(parent, f), []byte("# Existing"), 0o644); err != nil {
						t.Fatal(err)
					}
				}

				res, err := EnsureAgentsGuidance(kbRoot)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if !res.Appended || res.Created || res.Skipped {
					t.Fatalf("unexpected result flags: %+v", res)
				}
				wantPath := filepath.Join(parent, tc.wantFile)
				if res.Path != wantPath {
					t.Fatalf("got path %q, want %q", res.Path, wantPath)
				}

				got, err := os.ReadFile(wantPath)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasPrefix(string(got), "# Existing\n\n## Pylos\n\n`./my-kb/`") {
					t.Fatalf("unexpected appended content:\n%q", string(got))
				}
				if !strings.Contains(string(got), "`./my-kb/AGENTS.md`") {
					t.Fatalf("missing ledger AGENTS.md reference:\n%q", string(got))
				}
			})
		}
	})

	t.Run("idempotent when pointer already exists", func(t *testing.T) {
		parent := t.TempDir()
		kbRoot := filepath.Join(parent, "pylos")
		if err := os.MkdirAll(kbRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		claudePath := filepath.Join(parent, "CLAUDE.md")
		initial := "# Project\n\nSee ./pylos/AGENTS.md for details.\n"
		if err := os.WriteFile(claudePath, []byte(initial), 0o644); err != nil {
			t.Fatal(err)
		}

		res, err := EnsureAgentsGuidance(kbRoot)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Skipped || res.Created || res.Appended {
			t.Fatalf("unexpected result flags: %+v", res)
		}
		got, err := os.ReadFile(claudePath)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != initial {
			t.Fatalf("file was modified on idempotent run:\n%q", string(got))
		}
	})

	t.Run("normalizes trailing newlines when appending", func(t *testing.T) {
		for _, suffix := range []string{"", "\n", "\n\n"} {
			parent := t.TempDir()
			kbRoot := filepath.Join(parent, "pylos")
			if err := os.MkdirAll(kbRoot, 0o755); err != nil {
				t.Fatal(err)
			}
			agentsPath := filepath.Join(parent, "AGENTS.md")
			if err := os.WriteFile(agentsPath, []byte("# Title"+suffix), 0o644); err != nil {
				t.Fatal(err)
			}

			if _, err := EnsureAgentsGuidance(kbRoot); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			got, err := os.ReadFile(agentsPath)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(string(got), "# Title\n\n## Pylos\n") {
				t.Fatalf("suffix %q produced:\n%q", suffix, string(got))
			}
		}
	})
}
