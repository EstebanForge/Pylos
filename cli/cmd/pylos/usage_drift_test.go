// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Three surfaces describe the command set and they rot independently:
// docs/USAGE.md is the single dictionary, the usage const is the
// --help text, and the dispatch accepts what actually runs. A command
// on one surface but not the others is either dead documentation or a
// hidden command; both were found in the wild (a documented recommend
// command with no dispatch, gate prepare-commit-msg and manifest
// vocabulary missing from the const).

var fragRe = regexp.MustCompile("`([^`]+)`")
var plainWordRe = regexp.MustCompile(`^[a-z][a-z-]*$`)

// parseCmdFragment reads one `pylos ...` fragment into its command and
// literal subcommands. Alternation groups like [rules|packages] or
// <pre-commit|pre-push> split on |; segments holding <placeholders>
// are dropped; a bare word after the command is one subcommand.
func parseCmdFragment(frag string) (string, []string, bool) {
	fields := strings.Fields(frag)
	if len(fields) < 2 || fields[0] != "pylos" || strings.HasPrefix(fields[1], "-") {
		return "", nil, false
	}
	cmd := fields[1]
	var tok2 string
	if len(fields) >= 3 {
		// table rows escape pipes for markdown (pre-commit\|pre-push)
		tok2 = strings.ReplaceAll(fields[2], "\\", "")
	}
	var subs []string
	if len(fields) >= 3 {
		tok := tok2
		switch {
		case strings.HasPrefix(tok, "<") && !strings.Contains(tok, "|"):
			// pure placeholder argument, no subcommands
		case strings.ContainsAny(tok, "<>") || strings.Contains(tok, "|"):
			for _, seg := range strings.Split(strings.Trim(tok, "[]()<>"), "|") {
				if plainWordRe.MatchString(seg) {
					subs = append(subs, seg)
				}
			}
		case strings.HasPrefix(tok, "[") || strings.HasPrefix(tok, "("):
			for _, seg := range strings.Split(strings.Trim(tok, "[]()"), "|") {
				if plainWordRe.MatchString(seg) {
					subs = append(subs, seg)
				}
			}
		case plainWordRe.MatchString(tok):
			subs = append(subs, tok)
		}
	}
	return cmd, subs, true
}

// docCommandSet parses the command table in docs/USAGE.md.
func docCommandSet(t *testing.T) (map[string]bool, map[string]map[string]bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "USAGE.md"))
	if err != nil {
		t.Fatalf("read USAGE.md: %v", err)
	}
	cmds := map[string]bool{}
	subs := map[string]map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "| `pylos") {
			continue
		}
		for _, m := range fragRe.FindAllStringSubmatch(line, -1) {
			cmd, sub, ok := parseCmdFragment(m[1])
			if !ok {
				continue
			}
			cmds[cmd] = true
			if subs[cmd] == nil {
				subs[cmd] = map[string]bool{}
			}
			for _, s := range sub {
				subs[cmd][s] = true
			}
		}
	}
	return cmds, subs
}

// constCommandSet parses the usage const, the --help text.
func constCommandSet(t *testing.T) (map[string]bool, map[string]map[string]bool) {
	t.Helper()
	cmds := map[string]bool{}
	subs := map[string]map[string]bool{}
	for _, line := range strings.Split(usage, "\n") {
		// usage lines carry a two-space indent; the const's first line
		// is prose at column zero and must not parse as a command
		if !strings.HasPrefix(line, "  pylos ") {
			continue
		}
		cmd, sub, ok := parseCmdFragment(strings.TrimSpace(line))
		if !ok {
			continue
		}
		cmds[cmd] = true
		if subs[cmd] == nil {
			subs[cmd] = map[string]bool{}
		}
		for _, s := range sub {
			subs[cmd][s] = true
		}
	}
	return cmds, subs
}

// dispatchCommandSet extracts the top-level command set from main.go:
// every case of the dispatch switch plus every `if cmd == "..."` branch.
func dispatchCommandSet(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	src := string(raw)
	lintIdx := strings.Index(src, "\tcase \"lint\":")
	if lintIdx < 0 {
		t.Fatal("dispatch marker `case \"lint\":` not found in main.go")
	}
	start := strings.LastIndex(src[:lintIdx], "\tswitch cmd {")
	endRel := strings.Index(src[lintIdx:], "unknown command %s")
	if start < 0 || endRel < 0 {
		t.Fatal("dispatch switch boundaries not found in main.go")
	}
	region := src[start : lintIdx+endRel]
	set := map[string]bool{}
	caseRe := regexp.MustCompile(`(?m)^\tcase ([^:]+):`)
	nameRe := regexp.MustCompile(`"([a-z][a-z-]*)"`)
	for _, m := range caseRe.FindAllStringSubmatch(region, -1) {
		// multi-name cases (case "a", "b":) contribute every literal
		for _, n := range nameRe.FindAllStringSubmatch(m[1], -1) {
			set[n[1]] = true
		}
	}
	ifRe := regexp.MustCompile(`(?m)^\tif cmd == "([a-z][a-z-]*)`)
	for _, m := range ifRe.FindAllStringSubmatch(src, -1) {
		set[m[1]] = true
	}
	return set
}

func diffSets(got, want map[string]bool) []string {
	var out []string
	for k := range got {
		if !want[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func diffSubs(docSubs, constSubs map[string]map[string]bool) []string {
	var out []string
	parents := map[string]bool{}
	for p := range docSubs {
		parents[p] = true
	}
	for p := range constSubs {
		parents[p] = true
	}
	for _, p := range sortedKeys(parents) {
		extra := diffSets(docSubs[p], constSubs[p])
		missing := diffSets(constSubs[p], docSubs[p])
		for _, s := range extra {
			out = append(out, p+" "+s+" documented, not in const")
		}
		for _, s := range missing {
			out = append(out, p+" "+s+" in const, not documented")
		}
	}
	sort.Strings(out)
	return out
}

func TestUsageDocMatchesUsageConst(t *testing.T) {
	doc, docSubs := docCommandSet(t)
	konst, constSubs := constCommandSet(t)
	if d := diffSets(doc, konst); len(d) > 0 {
		t.Errorf("commands documented but missing from usage const: %v", d)
	}
	if d := diffSets(konst, doc); len(d) > 0 {
		t.Errorf("usage const commands missing from USAGE.md: %v", d)
	}
	for _, d := range diffSubs(docSubs, constSubs) {
		t.Errorf("subcommand drift: %s", d)
	}
}

func TestUsageDocMatchesDispatch(t *testing.T) {
	doc, _ := docCommandSet(t)
	disp := dispatchCommandSet(t)
	if d := diffSets(doc, disp); len(d) > 0 {
		t.Errorf("commands documented but not dispatched: %v", d)
	}
	if d := diffSets(disp, doc); len(d) > 0 {
		t.Errorf("dispatched commands missing from USAGE.md: %v", d)
	}
}

// Every documented command must reach the dispatcher: a run that
// answers "unknown command" means the dictionary advertises a ghost.
// Each run gets a throwaway cwd so stateful commands (init, install)
// write there, never into the package tree.
func TestDocumentedCommandsRun(t *testing.T) {
	bin, err := filepath.Abs(filepath.Join("..", "..", "..", "pylon", "bin", "pylos"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(bin); err != nil {
		t.Fatalf("built binary missing at %s (build it first): %v", bin, err)
	}
	doc, _ := docCommandSet(t)
	var ghosts []string
	for _, cmd := range sortedKeys(doc) {
		proc := exec.Command(bin, cmd)
		proc.Dir = t.TempDir()
		out, err := proc.CombinedOutput()
		if err != nil && strings.Contains(string(out), "unknown command") {
			ghosts = append(ghosts, cmd)
		}
	}
	if len(ghosts) > 0 {
		t.Errorf("documented commands rejected by the dispatcher: %v", ghosts)
	}
}
