// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/estebanforge/pylos/cli/internal/report"
	"github.com/estebanforge/pylos/cli/internal/resolve"
)

type corpusDoc struct {
	rel     string
	content string
	meta    resolve.DocMeta
}

func scanGraphRules(kbRoot string, docs []corpusDoc) []report.Finding {
	var findings []report.Finding
	findings = append(findings, checkOrphanDocs(kbRoot, docs)...)
	findings = append(findings, checkUnlinkedDomainTerms(docs)...)
	findings = append(findings, checkPackageDependencies(docs)...)
	findings = append(findings, checkPackageDepCycles(docs)...)
	findings = append(findings, checkSupersessionLinks(kbRoot, docs)...)
	return findings
}

// checkPackageDepCycles reports declared depends_on cycles. A cycle
// means no member can build or read before another, so the declared
// order the map promises is not total. Archived package docs define
// nothing, matching checkPackageDependencies, and unknown targets stay
// PYLON013's finding: they form no edges here. One advisory per cycle,
// on the lexicographically first member, so the baseline key names the
// whole cycle once instead of once per member.
func checkPackageDepCycles(docs []corpusDoc) []report.Finding {
	type owner struct {
		rel  string
		deps []string
	}
	owners := map[string]owner{}
	var order []string
	for _, d := range docs {
		if strings.Contains(d.rel, "/archive/") {
			continue
		}
		var fm resolve.PackageFrontMatter
		if !resolve.ParsePackageFrontMatter(d.content, &fm) || fm.Type != "package" {
			continue
		}
		name := fm.Package
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(d.rel), ".md")
		}
		if _, seen := owners[name]; seen {
			continue
		}
		deps := make([]string, 0, len(fm.DependsOn))
		seen := map[string]bool{}
		for _, dep := range fm.DependsOn {
			dep = strings.TrimSpace(dep)
			if dep == "" || seen[dep] {
				continue
			}
			seen[dep] = true
			deps = append(deps, dep)
		}
		slices.Sort(deps)
		owners[name] = owner{rel: d.rel, deps: deps}
		order = append(order, name)
	}
	slices.Sort(order)
	adj := map[string][]string{}
	for _, name := range order {
		for _, dep := range owners[name].deps {
			if _, live := owners[dep]; live {
				adj[name] = append(adj[name], dep)
			}
		}
	}

	// Tarjan SCC over the declared graph; sorted iteration keeps the
	// SCC grouping and finding order deterministic.
	index := 0
	idx := map[string]int{}
	low := map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	var sccs [][]string
	var strongconnect func(v string)
	strongconnect = func(v string) {
		idx[v] = index
		low[v] = index
		index++
		stack = append(stack, v)
		onStack[v] = true
		for _, w := range adj[v] {
			if _, seen := idx[w]; !seen {
				strongconnect(w)
				low[v] = min(low[v], low[w])
			} else if onStack[w] {
				low[v] = min(low[v], idx[w])
			}
		}
		if low[v] == idx[v] {
			var scc []string
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				scc = append(scc, w)
				if w == v {
					break
				}
			}
			sccs = append(sccs, scc)
		}
	}
	for _, name := range order {
		if _, seen := idx[name]; !seen {
			strongconnect(name)
		}
	}

	var out []report.Finding
	for _, scc := range sccs {
		slices.Sort(scc)
		cyclic := len(scc) > 1
		if !cyclic {
			// A lone node is a cycle only through itself.
			for _, dep := range adj[scc[0]] {
				if dep == scc[0] {
					cyclic = true
					break
				}
			}
		}
		if !cyclic {
			continue
		}
		msg := "depends_on cycle among: " + strings.Join(scc, ", ")
		if len(scc) == 1 {
			msg = "depends_on cycle: " + scc[0] + " depends on itself"
		}
		out = append(out, advisoryFinding("PYLON083", owners[scc[0]].rel, 1, msg))
	}
	return out
}

func checkOrphanDocs(kbRoot string, docs []corpusDoc) []report.Finding {
	linked := make(map[string]bool)
	// Seed links from root README.md and AGENTS.md plus all docs.
	scanLinksFrom := func(baseDir, content string) {
		for _, m := range mdLinkRe.FindAllStringSubmatch(content, -1) {
			target := m[1]
			if strings.Contains(target, "://") {
				continue
			}
			abs := filepath.Clean(filepath.Join(baseDir, filepath.FromSlash(target)))
			if rel, err := filepath.Rel(kbRoot, abs); err == nil {
				linked[filepath.ToSlash(rel)] = true
			}
		}
	}
	for _, rootDoc := range []string{"README.md", "AGENTS.md"} {
		if raw, err := os.ReadFile(filepath.Join(kbRoot, rootDoc)); err == nil {
			scanLinksFrom(kbRoot, string(raw))
		}
	}
	for _, d := range docs {
		scanLinksFrom(filepath.Dir(filepath.Join(kbRoot, filepath.FromSlash(d.rel))), d.content)
		for _, l := range d.meta.Links {
			if u, ok := resolve.ParseURI(l); ok && u.Scheme == "pylos" {
				linked[u.Path] = true
			} else {
				linked[strings.TrimPrefix(l, "./")] = true
			}
		}
	}

	var out []report.Finding
	for _, d := range docs {
		base := filepath.Base(d.rel)
		if base == "README.md" || base == "AGENTS.md" || strings.Contains(d.rel, "/archive/") {
			continue
		}
		if strings.HasPrefix(d.rel, "packages/") || strings.HasPrefix(d.rel, "conventions/") || strings.HasPrefix(d.rel, "domain/") {
			continue
		}
		if !linked[d.rel] {
			out = append(out, report.Finding{
				RuleID:   "PYLON004",
				Severity: report.SeverityAdvisory,
				Grade:    report.GradeAdvisory,
				File:     d.rel,
				Line:     1,
				Message:  "orphan document: no incoming markdown or frontmatter link",
			})
		}
	}
	return out
}

func checkUnlinkedDomainTerms(docs []corpusDoc) []report.Finding {
	var terms []struct {
		title string
		rel   string
	}
	for _, d := range docs {
		if strings.HasPrefix(d.rel, "domain/") && d.meta.Title != "" {
			terms = append(terms, struct {
				title string
				rel   string
			}{title: d.meta.Title, rel: d.rel})
		}
	}
	if len(terms) == 0 {
		return nil
	}

	var out []report.Finding
	for _, d := range docs {
		if strings.HasPrefix(d.rel, "domain/") || strings.Contains(d.rel, "/archive/") {
			continue
		}
		body := resolve.WithoutFrontMatter(d.content)
		for _, term := range terms {
			if len(term.title) < 4 {
				continue
			}
			if strings.Contains(body, term.title) && !strings.Contains(body, "["+term.title+"]") && !strings.Contains(body, filepath.Base(term.rel)) {
				out = append(out, report.Finding{
					RuleID:   "PYLON005",
					Severity: report.SeverityAdvisory,
					Grade:    report.GradeAdvisory,
					File:     d.rel,
					Line:     1,
					Message:  "unlinked domain term " + term.title + " (link to " + term.rel + ")",
				})
			}
		}
	}
	return out
}

func checkPackageDependencies(docs []corpusDoc) []report.Finding {
	known := make(map[string]bool)
	var pkgs []struct {
		rel string
		fm  resolve.PackageFrontMatter
	}
	for _, d := range docs {
		// Package maps live in any zone (packages/, packages-standalone/);
		// archived ones define nothing.
		if strings.Contains(d.rel, "/archive/") {
			continue
		}
		var fm resolve.PackageFrontMatter
		if resolve.ParsePackageFrontMatter(d.content, &fm) && fm.Type == "package" {
			name := fm.Package
			if name == "" {
				name = strings.TrimSuffix(filepath.Base(d.rel), ".md")
			}
			known[name] = true
			pkgs = append(pkgs, struct {
				rel string
				fm  resolve.PackageFrontMatter
			}{rel: d.rel, fm: fm})
		}
	}

	var out []report.Finding
	for _, p := range pkgs {
		for _, dep := range p.fm.DependsOn {
			if !known[dep] {
				out = append(out, errFinding("PYLON013", p.rel, 1, "depends_on references unknown package: "+dep))
			}
		}
	}
	return out
}

func checkSupersessionLinks(kbRoot string, docs []corpusDoc) []report.Finding {
	var out []report.Finding
	for _, d := range docs {
		// An accepted decision's predecessor is deleted in the successor's
		// change, so its supersedes target legitimately no longer exists;
		// only a proposal must still name a live doc.
		if d.meta.Type == "decision" && d.meta.Status != "proposed" {
			continue
		}
		dir := filepath.Dir(filepath.Join(kbRoot, filepath.FromSlash(d.rel)))
		for _, sup := range d.meta.Supersedes {
			sup = strings.TrimSpace(sup)
			if sup == "" {
				continue
			}
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(sup))); err == nil {
				continue
			}
			if _, err := os.Stat(filepath.Join(dir, "archive", filepath.FromSlash(sup))); err == nil {
				continue
			}
			if _, err := os.Stat(filepath.Join(kbRoot, filepath.FromSlash(sup))); err == nil {
				continue
			}
			out = append(out, errFinding("PYLON019", d.rel, 1, "supersedes target not found: "+sup))
		}
	}
	return out
}
