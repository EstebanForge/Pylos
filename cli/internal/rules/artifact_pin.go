// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"regexp"
	"strings"

	"github.com/estebanforge/pylos/cli/internal/report"
	"github.com/estebanforge/pylos/cli/internal/resolve"
)

// pinShape matches a standalone commit-shaped token: 7 to 40 hex
// characters containing at least one hex letter. Anything with
// separators, schemes, or extensions cites something other than a raw
// commit, and all-digit tokens are dates or ticket IDs far more often
// than they are the astronomically rare all-digit SHA, so they stay
// outside the rule.
var pinShape = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)

var pinHexLetter = regexp.MustCompile(`[a-fA-F]`)

func isCommitShaped(pin string) bool {
	return pinShape.MatchString(pin) && pinHexLetter.MatchString(pin)
}

// artifactPins walks shipped plans and checks commit-shaped artifact
// pins against the ledger repository: a shipped plan claims the work
// landed, so the cited commit must exist. Non-repositories and shallow
// clones cannot prove a pin dead and never fire.
func artifactPins(kbRoot string, docs []corpusDoc) []report.Finding {
	var out []report.Finding
	type candidate struct {
		doc  corpusDoc
		pins []string
	}
	var candidates []candidate
	for _, d := range docs {
		rootZone, _, _ := strings.Cut(d.rel, "/")
		if rootZone != "plans" || d.meta.Status != "shipped" {
			continue
		}
		var pins []string
		for _, pin := range d.meta.Artifact {
			pin = strings.TrimSpace(pin)
			if isCommitShaped(pin) {
				pins = append(pins, pin)
			}
		}
		if len(pins) > 0 {
			candidates = append(candidates, candidate{d, pins})
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	toplevel := pinToplevel(kbRoot)
	if toplevel == "" {
		return nil
	}
	if pinShallow(toplevel) {
		return nil
	}
	resolved := map[string]bool{}
	for _, c := range candidates {
		for _, pin := range c.pins {
			if ok, seen := resolved[pin]; seen {
				if !ok {
					out = append(out, advFinding("PYLON087", c.doc.rel, "artifact: pin "+pin+" does not resolve in the ledger repository"))
				}
				continue
			}
			_, err := resolve.GitRun(toplevel, nil, "rev-parse", "--verify", pin+"^{commit}")
			resolved[pin] = err == nil
			if err != nil {
				out = append(out, advFinding("PYLON087", c.doc.rel, "artifact: pin "+pin+" does not resolve in the ledger repository"))
			}
		}
	}
	return out
}

// pinToplevel returns the ledger repository's toplevel, or "" when the
// ledger does not live inside a git work tree.
func pinToplevel(kbRoot string) string {
	out, err := resolve.GitRun(kbRoot, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// pinShallow mirrors the staleness guard: only a definitive "false"
// proves history; older git echoing the flag back must skip the same
// way an error does.
func pinShallow(root string) bool {
	out, err := resolve.GitRun(root, nil, "rev-parse", "--is-shallow-repository")
	return err != nil || strings.TrimSpace(string(out)) != "false"
}
