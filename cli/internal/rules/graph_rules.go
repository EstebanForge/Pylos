// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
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
	findings = append(findings, checkArchivedActiveStatus(docs)...)
	findings = append(findings, checkADRIndexDrift(docs)...)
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
		if hasPathSegment(d.rel, "archive") {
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

// hasPathSegment reports whether any slash-separated segment of rel
// equals want. Substring checks falsely exempt top-level paths: an
// archive/ dir at the root carries no leading slash.
func hasPathSegment(rel, want string) bool {
	for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
		if seg == want {
			return true
		}
	}
	return false
}

// terminalStatuses are the lifecycle endpoints across zones; a
// document that reached one is discoverable through its lifecycle, not
// through the link graph. A status only exempts in a zone whose closed
// vocabulary allows it (zoneTerminal), so the global set can never
// exempt a status the zone would reject at PYLON008.
var terminalStatuses = map[string]bool{
	"shipped": true, "abandoned": true, "superseded": true,
	"retired": true, "resolved": true, "withdrawn": true,
	"done": true, "wontfix": true, "deprecated": true,
}

// typeZone maps a document type to the zone whose status vocabulary
// governs it, so lifecycle judgments follow the type, not whatever
// folder the file sits in.
var typeZone = map[string]string{
	"decision": "decisions", "quirk": "quirks", "reference": "references",
	"runbook": "runbooks", "plan": "plans", "ticket": "tickets",
	"investigation": "investigations", "stories": "stories",
	"convention": "conventions", "package": "packages",
	"domain-entity": "domain", "configuration": "configuration",
	"user-guide": "references",
}

// zoneTerminal reports whether status is a terminal state the zone's
// closed vocabulary allows. Unknown zones exempt nothing: a folder the
// engine has no vocabulary for carries no lifecycle to ride.
func zoneTerminal(zone, status string) bool {
	allowed, known := allowedStatuses[zone]
	if !known || !slices.Contains(allowed, status) {
		return false
	}
	return terminalStatuses[status]
}

// zoneHasTerminal reports whether the zone offers any terminal status
// at all. Zones without one (quirks only ever say active) cannot close
// a document out, so PYLON088 must not demand the impossible.
func zoneHasTerminal(zone string) bool {
	allowed, known := allowedStatuses[zone]
	if !known {
		return false
	}
	for _, status := range allowed {
		if terminalStatuses[status] {
			return true
		}
	}
	return false
}

// anchorZones are the zones whose documents drive work, so an inbound
// link from one anchors a quirk to something an agent actually opens.
var anchorZones = map[string]bool{"packages": true, "plans": true, "decisions": true}

// workflowTypes ride the board or the lifecycle instead of the link
// graph; any type outside strict or workflow sets is malformed input,
// so the generic orphan check still applies to it.
var workflowTypes = map[string]bool{
	"plan": true, "proposal": true, "ticket": true,
	"investigation": true, "audit": true, "postmortem": true,
	"story": true, "package": true, "convention": true,
	"domain-entity": true, "configuration": true, "user-guide": true,
}

// checkOrphanDocs reports documents whose type promises discoverability
// the link graph does not deliver. Strict types: decisions must be
// indexed or linked, quirks must be anchored by a package, plan, or
// decision (references-only flow hides the trap from the work that
// needs it), references and runbooks need any inbound link. Workflow
// zones (plans, tickets, investigations, proposals) ride the board and
// the lifecycle; packages/, conventions/, and domain/ define the graph
// as hubs and link targets instead of riding it.
func checkOrphanDocs(kbRoot string, docs []corpusDoc) []report.Finding {
	linkedFrom := make(map[string]map[string]bool)
	addEdge := func(src, target string) {
		if linkedFrom[target] == nil {
			linkedFrom[target] = map[string]bool{}
		}
		linkedFrom[target][src] = true
	}
	// Seed links from root README.md and AGENTS.md plus all docs.
	scanLinksFrom := func(srcDir, baseDir, content string) {
		for _, m := range mdLinkRe.FindAllStringSubmatch(content, -1) {
			target := m[1]
			if strings.Contains(target, "://") {
				// pylos:// is the ledger's own addressing scheme; it
				// links inside the corpus exactly like a relative path.
				if u, ok := resolve.ParseURI(target); ok && u.Scheme == "pylos" {
					addEdge(srcDir, u.Path)
				}
				continue
			}
			abs := filepath.Clean(filepath.Join(baseDir, filepath.FromSlash(target)))
			if rel, err := filepath.Rel(kbRoot, abs); err == nil {
				addEdge(srcDir, filepath.ToSlash(rel))
			}
		}
	}
	for _, rootDoc := range []string{"README.md", "AGENTS.md"} {
		if raw, err := os.ReadFile(filepath.Join(kbRoot, rootDoc)); err == nil {
			scanLinksFrom("", kbRoot, string(raw))
		}
	}
	// Zone companions are the user-owned zone indexes; the walk keeps
	// them out of the corpus and the rules never police them, but the
	// links the user wrote there are navigation and count as inbound.
	companions, _ := filepath.Glob(filepath.Join(kbRoot, "AGENTS.custom.md"))
	zoneCompanions, _ := filepath.Glob(filepath.Join(kbRoot, "*", "AGENTS.custom.md"))
	companions = append(companions, zoneCompanions...)
	sort.Strings(companions)
	for _, c := range companions {
		if raw, err := os.ReadFile(c); err == nil {
			rel, _ := filepath.Rel(kbRoot, c)
			scanLinksFrom(filepath.ToSlash(rel), filepath.Dir(c), string(raw))
		}
	}
	for _, d := range docs {
		// The source is the document rel, so quirk anchoring can tell
		// which zone the inbound link came from.
		scanLinksFrom(d.rel, filepath.Dir(filepath.Join(kbRoot, filepath.FromSlash(d.rel))), d.content)
		for _, l := range d.meta.Links {
			if u, ok := resolve.ParseURI(l); ok && u.Scheme == "pylos" {
				addEdge(d.rel, u.Path)
			} else {
				addEdge(d.rel, strings.TrimPrefix(l, "./"))
			}
		}
	}

	missingMsg := map[string]string{
		"decision":  "decision has no inbound reference; index it in references/adr-index.md or link it where its context lives",
		"quirk":     "quirk has no package, plan, or decision reference",
		"reference": "reference has no inbound reference",
		"runbook":   "runbook has no inbound reference",
	}

	docByRel := make(map[string]*corpusDoc, len(docs))
	pkgNames := map[string]bool{}
	for i := range docs {
		d := &docs[i]
		docByRel[d.rel] = d
		if d.meta.Type == "package" && strings.HasPrefix(d.rel, "packages/") && !hasPathSegment(d.rel, "archive") {
			var fm resolve.PackageFrontMatter
			if resolve.ParsePackageFrontMatter(d.content, &fm) && fm.Package != "" {
				pkgNames[fm.Package] = true
			}
			pkgNames[strings.TrimSuffix(filepath.Base(d.rel), ".md")] = true
		}
	}

	var out []report.Finding
	for _, d := range docs {
		if exemptDocName(filepath.Base(d.rel)) || hasPathSegment(d.rel, "archive") {
			continue
		}
		zone, _, _ := strings.Cut(filepath.ToSlash(d.rel), "/")
		if zone == d.rel {
			zone = ""
		}
		switch zone {
		case "packages", "conventions", "domain":
			continue
		}
		tz, typed := typeZone[d.meta.Type]
		if typed && zoneTerminal(tz, d.meta.Status) {
			continue
		}
		msg, strict := missingMsg[d.meta.Type]
		if !strict {
			if workflowTypes[d.meta.Type] {
				continue
			}
			msg = "document has no inbound reference and carries type \"" + d.meta.Type + "\" outside the known types"
		}
		sources := linkedFrom[d.rel]
		if d.meta.Type == "quirk" {
			// pylos context delivers a quirk that names a live package
			// and the source files it guards, so that wiring anchors it
			// the same way an inbound link from the work would.
			anchored := quirkWiredToWork(d.content) ||
				(d.meta.Package != "" && len(d.meta.Sources) > 0 && pkgNames[d.meta.Package])
			for src := range sources {
				if srcDoc, ok := docByRel[src]; ok {
					sz, _, _ := strings.Cut(src, "/")
					if hasPathSegment(src, "archive") || (typed && zoneTerminal(sz, srcDoc.meta.Status)) {
						continue // a dead document cannot anchor anything
					}
				}
				srcZone, _, _ := strings.Cut(src, "/")
				if src == srcZone {
					srcZone = ""
				}
				if srcZone == "" || anchorZones[srcZone] {
					anchored = true
					break
				}
			}
			if anchored {
				continue
			}
		} else if len(sources) > 0 {
			continue
		}
		out = append(out, report.Finding{
			RuleID:   "PYLON004",
			Severity: report.SeverityAdvisory,
			Grade:    report.GradeAdvisory,
			File:     d.rel,
			Line:     1,
			Message:  msg,
		})
	}
	return out
}

// quirkWiredToWork reports whether the quirk carries a proof pointer.
// PYLON078 forces guard: test quirks to keep that pointer resolving, so
// the gate polices the target while this check only asks that one
// exists: a wired quirk is anchored to the work even when no document
// links it.
func quirkWiredToWork(content string) bool {
	var qg struct {
		VerifiedBy string `yaml:"verified_by"`
		Guardrail  string `yaml:"guardrail"`
	}
	parseYAMLFrontMatter(content, &qg)
	return strings.TrimSpace(qg.VerifiedBy) != "" || strings.TrimSpace(qg.Guardrail) != ""
}

// checkArchivedActiveStatus catches live work parked in an archive dir:
// an archived document with a non-terminal status is either forgotten
// or misplaced, and the lifecycle no longer carries it.
func checkArchivedActiveStatus(docs []corpusDoc) []report.Finding {
	var out []report.Finding
	for _, d := range docs {
		if !hasPathSegment(d.rel, "archive") || d.meta.Status == "" {
			continue
		}
		tz, typed := typeZone[d.meta.Type]
		if !typed || zoneTerminal(tz, d.meta.Status) || !zoneHasTerminal(tz) {
			// A zone with no terminal status (quirks only ever say
			// active) closes nothing out; the archive location is the
			// close-out, and demanding a status it cannot carry would
			// make the finding unsatisfiable.
			continue
		}
		out = append(out, report.Finding{
			RuleID:   "PYLON088",
			Severity: report.SeverityAdvisory,
			Grade:    report.GradeAdvisory,
			File:     d.rel,
			Line:     1,
			Message:  fmt.Sprintf("archived document carries active status %q; close it out or move it back", d.meta.Status),
		})
	}
	return out
}

// checkADRIndexDrift keeps the optional ADR index honest in both
// directions: every accepted decision must appear, and every decisions/
// link in the index must resolve. One finding per drifting file, so the
// ratchet count tracks drift growth. Proposals stay out: they are
// drafts, not numbered records.
func checkADRIndexDrift(docs []corpusDoc) []report.Finding {
	var idx *corpusDoc
	decisions := map[string]bool{}
	for i := range docs {
		d := &docs[i]
		if d.rel == "references/adr-index.md" {
			idx = d
		}
		if d.meta.Type == "decision" && strings.HasPrefix(d.rel, "decisions/") &&
			!strings.HasPrefix(d.rel, "decisions/proposals/") && d.meta.Status != "proposed" {
			decisions[d.rel] = true
		}
	}
	if idx == nil || len(decisions) == 0 {
		return nil
	}
	linked := map[string]bool{}
	for _, m := range mdLinkRe.FindAllStringSubmatch(idx.content, -1) {
		target := m[1]
		if strings.Contains(target, "://") {
			if u, ok := resolve.ParseURI(target); ok && u.Scheme == "pylos" {
				linked[u.Path] = true
			}
			continue
		}
		abs := filepath.Clean(filepath.Join(filepath.Dir("references/adr-index.md"), filepath.FromSlash(target)))
		linked[filepath.ToSlash(abs)] = true
	}
	var missing, dead []string
	for _, rel := range slices.Sorted(maps.Keys(decisions)) {
		if !linked[rel] {
			missing = append(missing, rel)
		}
	}
	for _, rel := range slices.Sorted(maps.Keys(linked)) {
		if strings.HasPrefix(rel, "decisions/") && !decisions[rel] {
			dead = append(dead, rel)
		}
	}
	var out []report.Finding
	add := func(msg string) {
		out = append(out, report.Finding{
			RuleID:   "PYLON089",
			Severity: report.SeverityAdvisory,
			Grade:    report.GradeAdvisory,
			File:     idx.rel,
			Line:     1,
			Message:  msg,
		})
	}
	for _, rel := range missing {
		add("adr-index is missing decision " + rel)
	}
	for _, rel := range dead {
		add("adr-index links missing decision " + rel)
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
		if strings.HasPrefix(d.rel, "domain/") || hasPathSegment(d.rel, "archive") {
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
		if hasPathSegment(d.rel, "archive") {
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
