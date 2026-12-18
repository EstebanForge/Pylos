// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/estebanforge/pylos/cli/internal/config"
	"github.com/estebanforge/pylos/cli/internal/report"
	"github.com/estebanforge/pylos/cli/internal/resolve"
)

// LintOptions controls corpus lint passes.
type LintOptions struct {
	HasCode       bool
	Fix           bool
	ChangedOnly   bool
	AllowExternal bool
	// HeadTS is the HEAD commit time (unix seconds) that anchors every
	// day-window verdict; 0 means no anchor (non-git ledger), so the
	// windows stay silent instead of judging against the wall clock.
	HeadTS       int64
	StrictProofs bool
	// Config optionally supplies a preloaded config for kbRoot; callers
	// reusing LintOptions across ledgers must leave it nil.
	Config *config.Config
}

var (
	mdLinkRe      = regexp.MustCompile(`\[[^\]]+\]\(([^)#\s]+)(?:#[^)]*)?\)`)
	inlineCodeRe  = regexp.MustCompile("`[^`]+`")
	machinePathRe = regexp.MustCompile(`(?:^|[\s(])(/(?:Users|home|var|etc|opt|tmp)/[^\s)]+|~/[^\s)]+|[A-Za-z]:\\[^\s)]+)`)
)

// isRootSkippedDir skips non-KB top-level directories without skipping nested folders of the same name.
// isNestedLedgerDir reports whether dirPath (a child of the ledger
// being walked) holds its own ledger manifest, making it a separate
// ledger: parent-ledger walks never enter it. The ledger root itself
// holds the manifest and is never a nested ledger.
func isNestedLedgerDir(kbRoot, dirPath string) bool {
	rel, err := filepath.Rel(kbRoot, dirPath)
	if err != nil || filepath.ToSlash(rel) == "." {
		return false
	}
	info, err := os.Stat(filepath.Join(dirPath, "manifests", "pylos.yaml"))
	return err == nil && info.Mode().IsRegular()
}

func isRootSkippedDir(kbRoot, dirPath string) bool {
	rel, err := filepath.Rel(kbRoot, dirPath)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	if rel == "." || strings.Contains(rel, "/") {
		return filepath.Base(dirPath) == ".git"
	}
	switch rel {
	case ".git", ".github", "cli", "bin", "templates", "manifests", "protocols", "extensions", "pylos-docs":
		return true
	default:
		return false
	}
}

// Lint runs deterministic checks across all markdown files in kbRoot.
func Lint(kbRoot string, opts LintOptions) []report.Finding {
	kbRoot = resolve.EvalRoot(kbRoot)
	opts = resolveHeadTS(kbRoot, opts)
	// Every PYLON064 surface (lint, both gates) flows through here, so
	// the ledger's own templates extend the key registry once per run.
	_ = resolve.LoadLedgerTemplates(kbRoot)
	var cfg config.Config
	if opts.Config != nil {
		cfg = *opts.Config
	} else {
		var err error
		cfg, err = config.Load(kbRoot)
		if err != nil {
			return []report.Finding{{
				RuleID:   "PYLON001",
				Severity: report.SeverityError,
				Grade:    report.GradeForced,
				File:     "manifests/pylos.yaml",
				Message:  "invalid manifests/pylos.yaml: " + err.Error(),
			}}
		}
	}
	decisionNameRe, err := regexp.Compile(`^` + regexp.QuoteMeta(cfg.DecisionPrefixOrDefault()) + `\d{4}-.+\.md$`)
	if err != nil {
		return []report.Finding{{
			RuleID:   "PYLON001",
			Severity: report.SeverityError,
			Grade:    report.GradeForced,
			File:     "manifests/pylos.yaml",
			Message:  "invalid decision_prefix in manifests/pylos.yaml: " + err.Error(),
		}}
	}

	var changedSet map[string]bool
	if opts.ChangedOnly {
		var stagedErr error
		changedSet, stagedErr = stagedMarkdownFiles(kbRoot)
		if stagedErr != nil {
			return []report.Finding{{
				RuleID:   "PYLON001",
				Severity: report.SeverityError,
				Grade:    report.GradeForced,
				File:     "manifests/pylos.yaml",
				Message:  "failed to read staged git files: " + stagedErr.Error(),
			}}
		}
	}

	var findings []report.Finding
	var docs []corpusDoc
	var rawDocs []corpusDoc
	var junk []string
	var regPool *registryPool
	if opts.HasCode {
		regPool = newRegistryPool(filepath.Join(kbRoot, "extensions"), opts.AllowExternal)
	}
	_ = filepath.WalkDir(kbRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			rel, relErr := filepath.Rel(kbRoot, p)
			if relErr != nil || rel == "." {
				rel = kbRoot
			}
			findings = append(findings, errFinding("PYLON001", filepath.ToSlash(rel), 1, "unreadable path: "+err.Error()))
			return nil
		}
		if d.IsDir() {
			if isRootSkippedDir(kbRoot, p) || strings.HasPrefix(d.Name(), "_") || isNestedLedgerDir(kbRoot, p) {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(d.Name()) != ".md" {
			return nil
		}
		rel, err := filepath.Rel(kbRoot, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		// Excluded paths are outside the engine entirely: never
		// linted, never graph docs.
		excluded := false
		for _, pat := range cfg.Exclude {
			if resolve.MatchGlob(pat, rel) {
				excluded = true
				break
			}
		}
		if excluded {
			return nil
		}
		if strings.HasPrefix(d.Name(), "._") {
			junk = append(junk, rel)
			return nil
		}
		// lstat type: a doc symlink pointing outside the KB is never read.
		if !d.Type().IsRegular() {
			return nil
		}
		if changedSet != nil && !changedSet[rel] {
			return nil
		}
		// Root-level docs and prompts/skills skip strict frontmatter/STE scans.
		if !strings.Contains(rel, "/") || strings.HasPrefix(rel, "prompts/") || strings.HasPrefix(rel, "skills/") {
			return nil
		}
		// Agents-guide companions are user domain: the ledger's
		// document rules never police the user's free-form instructions.
		if strings.HasSuffix(rel, "/AGENTS.custom.md") {
			return nil
		}

		content, readErr := readBounded(p)
		if readErr != nil {
			findings = append(findings, errFinding("PYLON001", rel, 1, "unreadable document: "+readErr.Error()))
			return nil
		}
		if opts.Fix {
			if moved, rebased := tryFixFolderMismatch(kbRoot, rel, content); moved != "" {
				rel = moved
				content = rebased
				p = filepath.Join(kbRoot, filepath.FromSlash(rel))
			}
			if fixed, changed := fixBrokenRelativeLinks(kbRoot, rel, content); changed {
				if err := os.WriteFile(p, []byte(fixed), 0o644); err == nil {
					content = fixed
				}
			}
		}
		var meta resolve.DocMeta
		metaOK := resolve.ParseDocMeta(content, &meta)
		findings = append(findings, lintDocWithMeta(kbRoot, rel, content, meta, metaOK, cfg, opts, regPool, decisionNameRe)...)
		// Raw content rides along even when frontmatter fails strict
		// parsing: the secret scan reads bodies, not metadata.
		rawDocs = append(rawDocs, corpusDoc{rel: rel, content: content})
		if metaOK {
			docs = append(docs, corpusDoc{rel: rel, content: content, meta: meta})
		}
		return nil
	})

	if len(junk) > 0 {
		covered := IgnoredByGit(kbRoot, junk)
		for _, j := range junk {
			if !covered[j] {
				findings = append(findings, errFinding("PYLON001", j, 1, "AppleDouble junk not covered by .gitignore; add ._ to .gitignore"))
			}
		}
	}

	if !opts.ChangedOnly {
		findings = append(findings, scanGraphRules(kbRoot, docs)...)
	} else {
		findings = append(findings, scanReferenceStaleness(kbRoot, rawDocs, cfg)...)
	}
	findings = append(findings, scanPlanAndQuirkRules(kbRoot, docs, cfg, opts)...)
	findings = append(findings, scanLifecycleRules(kbRoot, docs, cfg, opts.HasCode, opts.HeadTS)...)
	findings = append(findings, scanContractClaims(docs)...)
	findings = append(findings, scanAliasClaims(docs)...)
	if !opts.ChangedOnly {
		findings = append(findings, scanInvalidationSweep(docs)...)
	}
	findings = append(findings, scanMachineDeclarations(docs)...)
	findings = append(findings, scanSecrets(rawDocs)...)
	findings = append(findings, scanAgentsGuideDrift(kbRoot)...)
	if opts.HasCode {
		findings = append(findings, lintImportBoundaries(kbRoot, cfg, changedSet)...)
	}
	if opts.HasCode {
		findings = append(findings, scanMachineFormalProofsWithPool(kbRoot, cfg, docs, opts.AllowExternal, regPool)...)
	}
	if opts.HasCode {
		if !opts.ChangedOnly {
			findings = append(findings, lintParityWithDocs(kbRoot, cfg, opts.AllowExternal, docs)...)
		} else {
			findings = append(findings, lintParity(kbRoot, cfg, opts.AllowExternal)...)
		}
	}
	if opts.StrictProofs || cfg.StrictProofs {
		findings = append(findings, scanMachineStrictProofs(docs)...)
		promoteStrictProofFindings(findings)
	}
	return applySuppressions(findings, rawDocs)
}

func promoteStrictProofFindings(findings []report.Finding) {
	for i := range findings {
		switch findings[i].RuleID {
		case "PYLON040", "PYLON045", "PYLON046", "PYLON082":
			findings[i].Grade = report.GradeForced
			findings[i].Severity = "error"
		}
	}
}

func scanMachineStrictProofs(docs []corpusDoc) []report.Finding {
	var out []report.Finding
	for _, d := range docs {
		if d.meta.Type != "domain-entity" || len(d.meta.Machines) == 0 {
			continue
		}
		for _, m := range d.meta.Machines {
			if len(m.VerifiedBy) == 0 && len(m.FalsifiedBy) == 0 {
				out = append(out, errFinding("PYLON040", d.rel, 1,
					"machine "+m.Machine+" carries no verified_by: or falsified_by: proof pointer"))
			}
		}
	}
	return out
}

type registryKey struct {
	extDir        string
	ref           string
	exts          string
	allowExternal bool
}

type registryPool struct {
	mu            sync.Mutex
	extDir        string
	allowExternal bool
	m             map[registryKey]*resolve.Registry
}

func newRegistryPool(extDir string, allowExternal bool) *registryPool {
	return &registryPool{
		extDir:        extDir,
		allowExternal: allowExternal,
		m:             make(map[registryKey]*resolve.Registry),
	}
}

func (p *registryPool) get(exts []string, ref string) *resolve.Registry {
	key := registryKey{
		extDir:        p.extDir,
		ref:           ref,
		exts:          strings.Join(exts, ","),
		allowExternal: p.allowExternal,
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if reg, ok := p.m[key]; ok {
		return reg
	}
	reg := resolve.NewRegistryWithOptions(resolve.RegistryOptions{
		Extensions:    exts,
		ExtDir:        p.extDir,
		Ref:           ref,
		AllowExternal: p.allowExternal,
		CacheWorktree: true,
	})
	p.m[key] = reg
	return reg
}

func scanMachineFormalProofs(kbRoot string, cfg config.Config, docs []corpusDoc, allowExternal bool) []report.Finding {
	return scanMachineFormalProofsWithPool(kbRoot, cfg, docs, allowExternal, newRegistryPool(filepath.Join(kbRoot, "extensions"), allowExternal))
}

func scanMachineFormalProofsWithPool(kbRoot string, cfg config.Config, docs []corpusDoc, allowExternal bool, pool *registryPool) []report.Finding {
	if pool == nil {
		pool = newRegistryPool(filepath.Join(kbRoot, "extensions"), allowExternal)
	}
	var out []report.Finding
	for _, d := range docs {
		if d.meta.Type != "domain-entity" || len(d.meta.Machines) == 0 {
			continue
		}
		for _, m := range d.meta.Machines {
			for _, field := range []struct {
				name string
				vals resolve.StringOrList
			}{
				{"verified_by", m.VerifiedBy},
				{"falsified_by", m.FalsifiedBy},
			} {
				for _, ref := range field.vals {
					kind, isFormal := formalProofKind(ref)
					if !isFormal {
						continue
					}
					_, projRoot, exts, baseRef, _ := resolveProjectTarget(kbRoot, ref, d.meta.Components, cfg)
					if projRoot == "" {
						out = append(out, errFinding("PYLON035", d.rel, 1,
							"machine "+m.Machine+": "+field.name+" target did not resolve: "+ref))
						continue
					}
					reg := pool.get(exts, baseRef)
					if v := reg.Resolve(projRoot, kind, ref); !v.Resolved {
						out = append(out, errFinding("PYLON035", d.rel, 1,
							"machine "+m.Machine+": "+field.name+" target did not resolve: "+ref))
					}
				}
			}
		}
	}
	return out
}

func formalProofKind(ref string) (resolve.Kind, bool) {
	filePart, _, ok := strings.Cut(strings.TrimSpace(ref), "::")
	if !ok {
		return "", false
	}
	low := strings.ToLower(filePart)
	switch {
	case strings.HasSuffix(low, ".tla"):
		return resolve.KindTLA, true
	case strings.HasSuffix(low, ".lean"):
		return resolve.KindLean, true
	default:
		return "", false
	}
}

// maxDocBytes caps one corpus read; a runaway doc cannot exhaust memory.
const maxDocBytes = 4 * 1024 * 1024

// scanContractClaims keeps one owner per contract id. Package exposes
// entries are the map's ownership surface: a second non-pending claim
// on the same kind+id makes resolution ambiguous, the same class of
// defect as duplicate machine transitions.
func scanContractClaims(docs []corpusDoc) []report.Finding {
	type claim struct {
		file string
	}
	seen := map[string]claim{}
	var out []report.Finding
	for _, d := range docs {
		if strings.Contains(d.rel, "/archive/") {
			continue
		}
		var pkg resolve.PackageFrontMatter
		if !resolve.ParsePackageFrontMatter(d.content, &pkg) || pkg.Type != "package" {
			continue
		}
		for _, entry := range pkg.Exposes {
			if isBoolTrue(entry["pending"]) {
				continue
			}
			kindStr, _ := entry["kind"].(string)
			idStr, _ := entry["id"].(string)
			if kindStr == "" || idStr == "" {
				continue
			}
			key := kindStr + " " + idStr
			first, dup := seen[key]
			if !dup {
				seen[key] = claim{file: d.rel}
				continue
			}
			out = append(out, errFinding("PYLON067", d.rel, 1, "contract claim "+key+" duplicated; first claim: "+first.file))
		}
	}
	return out
}

// scanAliasClaims keeps one owner per entity surface form. The canonical
// name and the declared aliases are the identity surface agents search
// by; a second live claimant makes the name ambiguous the same way a
// duplicated contract id does. Claims key case-insensitively, archived
// entity docs are history, and only entity docs claim the name space.
func scanAliasClaims(docs []corpusDoc) []report.Finding {
	type claim struct{ file string }
	seen := map[string]claim{}
	var out []report.Finding
	for _, d := range docs {
		// The same dead set the invalidation sweep uses: history stops
		// owning its name, so a successor claims the form without a
		// FORCED collision against a renamed-out predecessor.
		if strings.Contains(d.rel, "/archive/") || d.meta.Status == "superseded" {
			continue
		}
		if d.meta.Type != "domain-entity" {
			continue
		}
		forms := append([]string{d.meta.Title}, d.meta.Aliases...)
		for _, form := range forms {
			form = strings.TrimSpace(form)
			if form == "" {
				continue
			}
			key := strings.ToLower(form)
			first, dup := seen[key]
			if !dup {
				seen[key] = claim{file: d.rel}
				continue
			}
			// A doc repeating its own canonical name in its alias list
			// restates one claim, not a second owner.
			if first.file == d.rel {
				continue
			}
			out = append(out, errFinding("PYLON068", d.rel, 1, "entity name \""+form+"\" also claimed by "+first.file))
		}
	}
	return out
}

// scanInvalidationSweep walks explicit edges one hop. A live record
// still linking to, or depending on, a dead record (superseded status,
// superseded by another document, or archived) keeps serving the dead
// premise to every agent that follows the edge. Prose mentions are not
// edges, and transitive closure stays out: one dead premise would flood
// the chain and hide the doc to fix first.
func scanInvalidationSweep(docs []corpusDoc) []report.Finding {
	// pylos is the only scheme the engine resolves; declared schemes
	// are grammar-check-only by the pylos.yaml contract, so a legacy
	// URI must never become a sweep edge.
	ledgerScheme := map[string]bool{"pylos": true}
	deadRel := map[string]string{}
	byRel := map[string]corpusDoc{}
	stemRels := map[string][]string{}
	pkgNameRels := map[string][]string{}
	live := map[string]bool{}
	for _, d := range docs {
		byRel[d.rel] = d
		stemRels[strings.TrimSuffix(filepath.Base(d.rel), ".md")] = append(stemRels[strings.TrimSuffix(filepath.Base(d.rel), ".md")], d.rel)
		var fm resolve.PackageFrontMatter
		if resolve.ParsePackageFrontMatter(d.content, &fm) && fm.Type == "package" {
			name := fm.Package
			if name == "" {
				name = strings.TrimSuffix(filepath.Base(d.rel), ".md")
			}
			pkgNameRels[name] = append(pkgNameRels[name], d.rel)
		}
		switch {
		case strings.Contains(d.rel, "/archive/"):
			deadRel[d.rel] = "archived"
		case d.meta.Status == "superseded":
			deadRel[d.rel] = "status superseded"
		default:
			live[d.rel] = true
		}
	}
	// A package name with both a live and an archived holder resolves
	// to the live one: the archived copy is history, and archive-then-
	// recreate is the normal lifecycle, not a dead premise.
	pkgLive := map[string]string{}
	pkgDead := map[string]string{}
	for name, rels := range pkgNameRels {
		for _, rel := range rels {
			if live[rel] {
				pkgLive[name] = rel
				break
			}
		}
		if _, hasLive := pkgLive[name]; !hasLive {
			pkgDead[name] = rels[0]
		}
	}
	// resolveRef maps one frontmatter reference (a links entry, a
	// supersedes filename, a scheme URI) onto the
	// corpus path it names. Only ledger schemes (declared plus pylos)
	// resolve; fragments and queries strip; candidates: doc-dir
	// relative, the doc's archive sibling, the parent directory (a
	// pre-archive-move spelling), ledger-root relative, then the bare
	// stem when it names exactly one doc.
	resolveRef := func(ref, fromRel string) (string, bool) {
		p := strings.TrimSpace(ref)
		if p == "" {
			return "", false
		}
		if i := strings.Index(p, "://"); i >= 0 {
			if !ledgerScheme[strings.ToLower(p[:i])] {
				return "", false
			}
			p = p[i+3:]
		}
		if i := strings.IndexAny(p, "#?"); i >= 0 {
			p = p[:i]
		}
		p = strings.TrimPrefix(p, "/")
		if p == "" {
			return "", false
		}
		fromDir := filepath.ToSlash(filepath.Dir(fromRel))
		cands := []string{
			filepath.ToSlash(filepath.Join(fromDir, p)),
			filepath.ToSlash(filepath.Join(fromDir, "archive", p)),
			filepath.ToSlash(filepath.Join(filepath.Dir(fromDir), p)),
			filepath.ToSlash(p),
		}
		// The path's own .md spelling beats any stem guess: an
		// extensionless path stays a path even when its last segment
		// names other docs.
		for _, base := range []string{
			filepath.ToSlash(filepath.Join(fromDir, p)),
			filepath.ToSlash(filepath.Join(fromDir, "archive", p)),
			filepath.ToSlash(filepath.Join(filepath.Dir(fromDir), p)),
			filepath.ToSlash(p),
		} {
			cands = append(cands, base+".md")
		}
		// A bare token (no slash, no suffix) may name a doc by stem,
		// but only when exactly one doc holds that stem.
		if !strings.Contains(p, "/") && !strings.HasSuffix(p, ".md") && len(stemRels[p]) == 1 {
			cands = append(cands, stemRels[p][0])
		}
		for _, c := range cands {
			if _, ok := byRel[c]; ok {
				return c, true
			}
		}
		return "", false
	}
	var out []report.Finding
	for _, d := range docs {
		if !live[d.rel] {
			continue
		}
		var held []string
		heldSeen := map[string]bool{}
		hold := func(name, rel string) {
			if heldSeen[rel] {
				return
			}
			heldSeen[rel] = true
			held = append(held, name+" ("+deadRel[rel]+")")
		}
		for _, l := range d.meta.Links {
			if rel, ok := resolveRef(l, d.rel); ok {
				if _, dead := deadRel[rel]; dead {
					hold(rel, rel)
				}
			}
		}
		var fm resolve.PackageFrontMatter
		if resolve.ParsePackageFrontMatter(d.content, &fm) && fm.Type == "package" {
			for _, dep := range fm.DependsOn {
				dep = strings.TrimSpace(dep)
				if _, isLive := pkgLive[dep]; isLive {
					continue
				}
				if rel, isDead := pkgDead[dep]; isDead {
					if _, dead := deadRel[rel]; dead {
						hold(dep, rel)
					}
				}
			}
		}
		if len(held) > 0 {
			out = append(out, advisoryFinding("PYLON069", d.rel, 1, "still holds dead premise: "+strings.Join(held, "; ")))
		}
	}
	// supersededSet is the computed inverse of the supersedes graph: a
	// doc is superseded when a LIVE doc names it in supersedes (a dead
	// successor that was itself reverted must not kill its reinstated
	// predecessor), and a doc never supersedes itself. The inverse is
	// derived, never stored in frontmatter.
	supersededSet := map[string]string{}
	for _, d := range docs {
		if !live[d.rel] {
			continue
		}
		for _, e := range d.meta.Supersedes {
			rel, resolved := resolveRef(e, d.rel)
			if resolved && rel != d.rel {
				supersededSet[rel] = d.rel
			}
		}
	}
	for _, d := range docs {
		if successor, isSuperseded := supersededSet[d.rel]; isSuperseded && !strings.Contains(d.rel, "/archive/") {
			if d.meta.Type == "decision" {
				out = append(out, advisoryFinding("PYLON066", d.rel, 1,
					"superseded by "+successor+" but still lives in the tree; delete it in the successor's change, git keeps the history"))
				continue
			}
			out = append(out, advisoryFinding("PYLON066", d.rel, 1, "superseded by "+successor+" but still lives outside an archive folder; recall keeps serving the dead conclusion"))
		}
	}
	return out
}

func readBounded(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxDocBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxDocBytes {
		return "", fmt.Errorf("document exceeds %d bytes", maxDocBytes)
	}
	return string(data), nil
}

func stagedMarkdownFiles(kbRoot string) (map[string]bool, error) {
	// --relative keeps paths ledger-relative: a ledger inside a repo
	// subdirectory otherwise matches nothing staged.
	out, err := resolve.GitRun(kbRoot, nil, "diff", "--cached", "--name-only", "--diff-filter=ACMR", "--relative")
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool)
	for _, line := range strings.Split(string(out), "\n") {
		line = filepath.ToSlash(strings.TrimSpace(line))
		if strings.HasSuffix(line, ".md") {
			set[line] = true
		}
	}
	return set, nil
}

func tryFixFolderMismatch(kbRoot, rel, content string) (string, string) {
	var meta resolve.DocMeta
	if !resolve.ParseDocMeta(content, &meta) {
		return "", content
	}
	rootZone, _, _ := strings.Cut(rel, "/")
	switch {
	case rootZone == "plans" && (meta.Status == "shipped" || meta.Status == "abandoned"):
	case rootZone == "tickets" && (meta.Status == "done" || meta.Status == "wontfix"):
	default:
		return "", content
	}
	dstRel := archiveToZone(kbRoot, rel, rootZone)
	if dstRel == "" {
		return "", content
	}
	rebased := rebaseRelativeLinksOnMove(kbRoot, rel, dstRel, content)
	if rebased != content {
		dst := filepath.Join(kbRoot, filepath.FromSlash(dstRel))
		if err := os.WriteFile(dst, []byte(rebased), 0o644); err == nil {
			return dstRel, rebased
		}
	}
	return dstRel, content
}

func archiveToZone(kbRoot, rel, rootZone string) string {
	if strings.Contains(rel, "/archive/") {
		return ""
	}
	dstRel := filepath.ToSlash(filepath.Join(rootZone, "archive", filepath.Base(rel)))
	src := filepath.Join(kbRoot, filepath.FromSlash(rel))
	dst := filepath.Join(kbRoot, filepath.FromSlash(dstRel))
	if _, err := os.Stat(dst); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err == nil {
			if err := os.Rename(src, dst); err == nil {
				return dstRel
			}
		}
	}
	return ""
}

// scanAgentsGuideDrift compares the ledger's agents guides against
// the hashes recorded in manifests/product.json. A guide that differs
// from the shipped release content is drift against the product
// layer: updates replace it, so the edit should move to
// AGENTS.custom.md. A missing manifest cannot judge anything (source
// checkouts and pre-manifest installs stay silent); a corrupt one is
// the updater's loud failure, not this pass's.
func scanAgentsGuideDrift(kbRoot string) []report.Finding {
	raw, err := os.ReadFile(filepath.Join(kbRoot, "manifests", "product.json"))
	if err != nil {
		return nil
	}
	var manifest struct {
		Files map[string]string `json:"files"`
	}
	if json.Unmarshal(raw, &manifest) != nil {
		return nil
	}
	var findings []report.Finding
	for _, rel := range slices.Sorted(maps.Keys(manifest.Files)) {
		if rel != "AGENTS.md" && !strings.HasSuffix(rel, "/AGENTS.md") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(kbRoot, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) == manifest.Files[rel] {
			continue
		}
		findings = append(findings, advisoryFinding("PYLON086", rel, 1,
			"differs from the shipped release content; updates overwrite this file"))
	}
	return findings
}

func lintDocWithMeta(kbRoot, rel, content string, meta resolve.DocMeta, metaOK bool, cfg config.Config, opts LintOptions, pool *registryPool, decisionNameRe *regexp.Regexp) []report.Finding {
	var out []report.Finding
	if !metaOK || strings.TrimSpace(meta.Title) == "" || strings.TrimSpace(meta.Type) == "" {
		msg := "missing or invalid frontmatter (requires title and type)"
		if len(meta.ParseErrors) > 0 {
			msg = "invalid frontmatter: " + meta.ParseErrors[0]
		}
		out = append(out, errFinding("PYLON001", rel, 1, msg))
		return out
	}
	if len(meta.Unknown) > 0 {
		out = append(out, advisoryFinding("PYLON064", rel, 1,
			"unknown frontmatter keys for type "+meta.Type+": "+strings.Join(meta.Unknown, ", ")))
	}

	// Zone entry guides (AGENTS.md / README.md) are reference docs, not zone lifecycle items.
	base := filepath.Base(rel)
	if exemptDocName(base) {
		return out
	}

	rootZone, _, _ := strings.Cut(rel, "/")
	if allowed, knownRoot := allowedStatuses[rootZone]; knownRoot {
		if !slices.Contains(allowed, meta.Status) {
			out = append(out, errFinding("PYLON008", rel, 1, "unknown status "+meta.Status+" for "+rootZone+"/"))
		} else if !statusMatchesFolder(rootZone, rel, meta.Status) {
			out = append(out, errFinding("PYLON007", rel, 1, "status "+meta.Status+" does not match folder "+rel))
		}
	}

	if findings := statusEvidenceFindings(rootZone, rel, rel, meta, content, meta.Status, cfg.DecisionPrefixOrDefault(), decisionNameRe); len(findings) > 0 {
		out = append(out, findings...)
	}

	// A runbook's value is an execution someone can re-run later. A
	// runbook with no machine-checkable gate rots silently: nothing
	// proves its commands still exist. External entries skip code
	// checks, so they prove nothing and never satisfy the rule. Emitted
	// outside HasCode: the shape rule needs no project on disk.
	if meta.Type == "runbook" {
		var pf resolve.PlanFrontMatter
		if resolve.ParsePlanFrontMatter(content, &pf) {
			gates := 0
			for _, entry := range pf.Contract.Stable {
				if !isBoolTrue(entry["external"]) {
					gates++
				}
			}
			if gates == 0 {
				out = append(out, advisoryFinding("PYLON084", rel, 1, "runbook carries no machine-checkable gate"))
			}
		}
	}

	if meta.Type == "stories" {
		var missing []string
		if strings.TrimSpace(meta.Source) == "" {
			missing = append(missing, "source")
		}
		if strings.TrimSpace(meta.SourceVersion) == "" {
			missing = append(missing, "source_version")
		}
		if strings.TrimSpace(meta.SourceUpdated) == "" {
			missing = append(missing, "source_updated")
		}
		if len(missing) > 0 {
			out = append(out, advisoryFinding("PYLON085", rel, 1,
				"story set carries no complete provenance: missing "+strings.Join(missing, ", ")))
		}
	}

	body := resolve.WithoutFrontMatter(content)
	out = append(out, checkBodyLines(cfg.Schemes, kbRoot, rel, body)...)

	if opts.HasCode {
		out = append(out, checkContractsWithPool(kbRoot, rel, content, meta.Type, cfg, opts.AllowExternal, pool)...)
	}
	return out
}

var allowedStatuses = map[string][]string{
	"proposals":      {"proposed"},
	"plans":          {"proposed", "accepted", "in-progress", "paused", "shipped", "abandoned"},
	"conventions":    {"proposed", "accepted", "enforced", "superseded"},
	"decisions":      {"proposed", "accepted"},
	"investigations": {"active", "resolved", "abandoned", "superseded", "withdrawn", "retired"},
	"packages":       {"active", "deprecated", "retired"},
	"references":     {"active", "superseded", "retired"},
	"runbooks":       {"active", "superseded", "retired"},
	"stories":        {"draft", "published", "superseded"},
	"quirks":         {"active"},
	"domain":         {"proposed", "accepted", "changed"},
	"tickets":        {"open", "in-progress", "blocked", "done", "wontfix"},
}

func statusMatchesFolder(rootZone, rel, status string) bool {
	inArchive := strings.Contains(rel, "/archive/")
	inProposals := rootZone == "proposals" || strings.Contains(rel, "/proposals/")
	switch rootZone {
	case "plans":
		switch status {
		case "proposed":
			return inProposals
		case "shipped", "abandoned":
			return inArchive
		default:
			return !inArchive && !inProposals
		}
	case "decisions":
		switch status {
		case "proposed":
			return inProposals
		default:
			return !inArchive && !inProposals
		}
	case "conventions":
		switch status {
		case "proposed":
			return inProposals
		case "superseded":
			return inArchive
		default:
			return !inArchive && !inProposals
		}
	case "investigations":
		switch status {
		case "resolved", "abandoned", "superseded", "withdrawn", "retired":
			return inArchive
		default:
			return !inArchive
		}
	case "packages":
		if status == "retired" {
			return inArchive
		}
		return !inArchive
	case "runbooks":
		if status == "superseded" || status == "retired" {
			return inArchive
		}
		return !inArchive
	case "tickets":
		if status == "done" || status == "wontfix" {
			return inArchive
		}
		return !inArchive
	case "stories":
		if status == "superseded" {
			return inArchive
		}
		return !inArchive && !inProposals
	default:
		return true
	}
}

func checkBodyLines(schemes []string, kbRoot, rel, body string) []report.Finding {
	return checkBodyLinesWithFlags(schemes, kbRoot, rel, body, true, true, true)
}

func checkMarkdownLinks(schemes []string, kbRoot, rel, body string) []report.Finding {
	return checkBodyLinesWithFlags(schemes, kbRoot, rel, body, true, false, false)
}

func checkMachinePaths(rel, body string) []report.Finding {
	return checkBodyLinesWithFlags(nil, "", rel, body, false, true, false)
}

func checkSTE100(rel, body string) []report.Finding {
	return checkBodyLinesWithFlags(nil, "", rel, body, false, false, true)
}

func checkBodyLinesWithFlags(schemes []string, kbRoot, rel, body string, doLinks, doPaths, doSTE bool) []report.Finding {
	var linksOut, pathsOut, steOut []report.Finding
	var dir string
	if doLinks {
		dir = filepath.Dir(filepath.Join(kbRoot, filepath.FromSlash(rel)))
	}
	inFence := false
	inSTEComment := false
	inSTEHTML := false
	var steRuns []proseRun
	var cur *proseRun
	closeRun := func() {
		if cur != nil {
			steRuns = append(steRuns, *cur)
			cur = nil
		}
	}
	for idx, rest, hasMore := 0, body, true; hasMore; idx++ {
		var line string
		line, rest, hasMore = strings.Cut(rest, "\n")
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			inFence = !inFence
			closeRun()
			continue
		}
		if inFence {
			continue
		}
		if doLinks && strings.Contains(line, "](") {
			for _, m := range mdLinkRe.FindAllStringSubmatch(line, -1) {
				target := m[1]
				if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "mailto:") {
					continue
				}
				if scheme, uriRest, ok := strings.Cut(target, "://"); ok {
					if !slices.Contains(schemes, scheme) && scheme != "pylos" {
						continue
					}
					// The ledger's own scheme is engine-owned: the path
					// must be well formed AND the document must exist under
					// the ledger root, so renamed entities break loudly
					// instead of rotting silently. Extra declared schemes
					// stay grammar-only: their resolution semantics are
					// the ledger's, not the engine's.
					if !wellFormedURIPath(uriRest) {
						linksOut = append(linksOut, errFinding("PYLON012", rel, idx+1, "malformed "+scheme+" link: "+target))
						continue
					}
					if scheme != "pylos" {
						continue
					}
					if _, err := os.Stat(filepath.Join(kbRoot, filepath.FromSlash(uriRest))); err != nil {
						linksOut = append(linksOut, errFinding("PYLON012", rel, idx+1, "broken pylos:// link: "+target))
					}
					continue
				}
				resolved := filepath.Clean(filepath.Join(dir, filepath.FromSlash(target)))
				if _, err := os.Stat(resolved); err != nil {
					linksOut = append(linksOut, errFinding("PYLON012", rel, idx+1, "broken internal link: "+target))
				}
			}
		}
		if doPaths && (strings.ContainsRune(line, '/') || strings.ContainsRune(line, '\\')) {
			stripped := line
			if strings.ContainsRune(line, '`') {
				stripped = inlineCodeRe.ReplaceAllString(line, " ")
			}
			if m := machinePathRe.FindStringSubmatch(stripped); len(m) > 1 {
				pathsOut = append(pathsOut, errFinding("PYLON033", rel, idx+1, "raw machine path "+m[1]+" (use repo:// or pylos://)"))
			}
		}
		if doSTE {
			if inSTEComment {
				if i := strings.Index(trim, "-->"); i >= 0 {
					inSTEComment = false
					trim = strings.TrimSpace(trim[i+3:])
					if trim == "" {
						continue
					}
				} else {
					continue
				}
			}
			if inSTEHTML {
				if trim == "" || strings.HasPrefix(trim, "</") {
					inSTEHTML = false
				}
				continue
			}
			if strings.HasPrefix(trim, "<!--") && !strings.Contains(trim, "-->") {
				// An unclosed comment hides its words in every renderer,
				// so the scan hides them too until the block closes.
				inSTEComment = true
				continue
			}
			if steHRRe.MatchString(trim) {
				cur = collectProseLine(cur, &steRuns, "", idx+1)
				continue
			}
			if steHTMLRe.MatchString(trim) {
				inSTEHTML = true
				cur = collectProseLine(cur, &steRuns, "", idx+1)
				continue
			}
			cur = collectProseLine(cur, &steRuns, trim, idx+1)
		}
	}
	closeRun()
	for i := range steRuns {
		steOut = measureProseRun(rel, &steRuns[i], steOut)
	}
	if len(pathsOut) == 0 && len(steOut) == 0 {
		return linksOut
	}
	if len(linksOut) == 0 && len(steOut) == 0 {
		return pathsOut
	}
	if len(linksOut) == 0 && len(pathsOut) == 0 {
		return steOut
	}
	out := make([]report.Finding, 0, len(linksOut)+len(pathsOut)+len(steOut))
	out = append(out, linksOut...)
	out = append(out, pathsOut...)
	out = append(out, steOut...)
	return out
}

// proseRun is one measured paragraph: consecutive prose lines joined
// with single spaces. Each segment remembers the body line its text
// came from, so a finding names the line where its sentence starts.
type proseRun struct {
	segments []proseSegment
	joined   strings.Builder
	listRun  bool
}

type proseSegment struct {
	offset int
	line   int
}

func (r *proseRun) appendLine(cleaned string, line int) {
	if r.joined.Len() > 0 {
		r.joined.WriteByte(' ')
	}
	r.segments = append(r.segments, proseSegment{offset: r.joined.Len(), line: line})
	r.joined.WriteString(cleaned)
}

func (r *proseRun) lineAt(offset int) int {
	seg := r.segments[0]
	for _, s := range r.segments {
		if s.offset > offset {
			break
		}
		seg = s
	}
	return seg.line
}

// listStartRe marks a line that begins a list item: -, *, +, or a
// numbered marker. A list item always opens a fresh measured
// paragraph, so adjacent bullets never merge into one sentence.
var listStartRe = regexp.MustCompile(`^[-*+]\s|^\d+[.)]\s`)

// steLabelRe marks a `Label: value` line. House style writes those
// without terminal periods, so each one opens its own measured
// paragraph instead of gluing into the surrounding prose.
var steLabelRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 .'-]{0,30}: `)

// steHRRe and steHTMLRe end a measured paragraph: a thematic break
// and raw HTML blocks render as structure, not prose.
var steHRRe = regexp.MustCompile(`^(-{3,}|\*{3,}|_{3,})$`)
var steHTMLRe = regexp.MustCompile(`^</?[a-zA-Z]`)

// collectProseLine folds one body line into the measured paragraph.
// Consecutive prose lines join into one run so a sentence wrapped
// across lines still measures whole: reflow never shortens a
// sentence. Blank lines, headings, and tables end a run; a pure
// comment line is transparent; a line that starts a list item opens a
// fresh paragraph so adjacent bullets never merge.
func collectProseLine(cur *proseRun, runs *[]proseRun, trim string, line int) *proseRun {
	flush := func() *proseRun {
		if cur != nil {
			*runs = append(*runs, *cur)
		}
		return nil
	}
	if trim == "" || strings.HasPrefix(trim, "#") || strings.HasPrefix(trim, "|") {
		return flush()
	}
	cleaned := cleanSTELine(trim)
	if cleaned == "" {
		// A line that renders as nothing (a pure comment or a pure
		// sizing tail) is transparent: it neither closes nor extends
		// the measured paragraph.
		return cur
	}
	if steLabelRe.MatchString(trim) {
		cur = flush()
	}
	if cur != nil && !listStartRe.MatchString(trim) {
		cur.appendLine(cleaned, line)
		return cur
	}
	next := &proseRun{listRun: listStartRe.MatchString(trim)}
	next.appendLine(cleaned, line)
	return next
}

// cleanSTELine strips the non-prose parts of one line before it joins
// a measured paragraph: inline HTML comments, inline code spans, and
// the structured sizing tails task bullets carry.
func cleanSTELine(trim string) string {
	cleaned := trim
	if strings.Contains(cleaned, "<!--") {
		cleaned = strings.TrimSpace(htmlCommentRe.ReplaceAllString(cleaned, " "))
	}
	if strings.ContainsRune(cleaned, '`') {
		cleaned = inlineCodeRe.ReplaceAllString(cleaned, "code")
	}
	if strings.ContainsRune(cleaned, '=') {
		cleaned = sizingTailRe.ReplaceAllString(cleaned, "")
	}
	return cleaned
}

// measureProseRun splits the joined paragraph into sentences and
// reports each overlong sentence at the body line where it starts.
// ASD-STE100 caps: 20 words per procedural sentence, 25 descriptive.
// steAbbrev holds the abbreviation dots that never split a sentence.
// Closed set, so the split stays deterministic; a false keep only
// merges two sentences, which counts conservatively.
var steAbbrev = map[string]bool{
	"e.g": true, "i.e": true, "etc": true, "vs": true, "cf": true,
	"approx": true, "dept": true, "est": true, "min": true, "max": true,
	"vol": true, "fig": true, "dr": true, "mr": true, "mrs": true,
	"ms": true, "prof": true, "st": true, "jr": true, "sr": true,
}

func endsWithAbbrev(sentence string, closed bool) bool {
	fields := strings.Fields(sentence)
	if len(fields) == 0 {
		return false
	}
	w := fields[len(fields)-1]
	// Closers ride on the field only when this boundary consumed them:
	// "e.g -> e.g. A word + closer with the dot outside (min). is not
	// an abbreviation, so it keeps its closer.
	if closed {
		w = strings.Trim(w, steClosers)
	}
	return steAbbrev[strings.TrimSuffix(strings.ToLower(w), ".")]
}

// steClosers holds the closing quote and paren characters allowed
// between a sentence terminal and the following space. Closed set.
const steClosers = "\"'”’)]}"

// nextSentence cuts the next sentence from rest at the first boundary:
// terminal punctuation (. ? !), then zero or more closing quotes or
// parens, then a space. A terminal with no following space ends the
// run, so the whole remainder is the final sentence. closed reports
// whether closers were consumed after the terminal.
func nextSentence(rest string) (sentence, tail string, more, closed bool) {
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if c != '.' && c != '?' && c != '!' {
			continue
		}
		after := strings.TrimLeft(rest[i+1:], steClosers)
		closed := len(after) < len(rest)-i-1
		if after == "" || after[0] != ' ' {
			continue
		}
		return rest[:i], after[1:], true, closed
	}
	return rest, "", false, false
}

func measureProseRun(rel string, run *proseRun, out []report.Finding) []report.Finding {
	text := run.joined.String()
	for rest, more := text, true; more; {
		start := len(text) - len(rest)
		var sentence string
		var closed bool
		sentence, rest, more, closed = nextSentence(rest)
		for more && endsWithAbbrev(sentence, closed) {
			var nxt string
			var nclosed bool
			nxt, rest, more, nclosed = nextSentence(rest)
			sentence += ". " + nxt
			closed = nclosed
		}
		// A list item is one procedure step, so its first sentence uses
		// the procedural cap; continuation sentences are descriptive.
		limit := 25
		if run.listRun && start == 0 {
			limit = 20
		}
		if len(nonSymbolTokens(sentence)) <= limit {
			continue
		}
		// The preview keeps raw tokens so the message, and therefore
		// every baseline key built from it, stays stable across
		// counter changes.
		head := strings.Fields(sentence)
		if len(head) > 8 {
			head = head[:8]
		}
		out = append(out, errFinding("PYLON006", rel, run.lineAt(start), "sentence exceeds "+strconv.Itoa(limit)+" words under ASD-STE100: "+strings.Join(head, " ")))
		break
	}
	return out
}

// wellFormedURIPath judges the path half of scheme://path: non-empty,
// no leading slash, and no .. traversal segment.
func wellFormedURIPath(rest string) bool {
	if rest == "" || strings.HasPrefix(rest, "/") {
		return false
	}
	for _, seg := range strings.Split(rest, "/") {
		if seg == ".." {
			return false
		}
	}
	return true
}

// sizingTailRe matches the structured effort annotation ledgers append
// to task bullets ("- dev 4 + qa 0 + review 1 = **5**"). It is sizing
// data, not prose, so the sentence counter must not see it.
var sizingTailRe = regexp.MustCompile(`(?:^|\s)(?:dev|qa|review)\s+\d+(?:\s*\+\s*(?:dev|qa|review)\s+\d+)+\s*=\s*\S+$`)

func hasLetterOrDigit(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// nonSymbolTokens keeps only tokens that carry a letter or a digit, so
// separators like "+" and "=" never inflate the word count.
func nonSymbolTokens(sentence string) []string {
	fields := strings.Fields(sentence)
	kept := fields[:0]
	for _, w := range fields {
		if hasLetterOrDigit(w) {
			kept = append(kept, w)
		}
	}
	return kept
}

func checkContracts(kbRoot, rel, content string, cfg config.Config, allowExternal bool) []report.Finding {
	return checkContractsWithPool(kbRoot, rel, content, "", cfg, allowExternal, nil)
}

func checkContractsWithPool(kbRoot, rel, content, docType string, cfg config.Config, allowExternal bool, pool *registryPool) []report.Finding {
	if pool == nil {
		pool = newRegistryPool(filepath.Join(kbRoot, "extensions"), allowExternal)
	}
	var out []report.Finding

	if docType != "package" && strings.Contains(content, "contract") {
		var pf resolve.PlanFrontMatter
		if resolve.ParsePlanFrontMatter(content, &pf) && len(pf.Contract.Stable) > 0 {
			for _, entry := range pf.Contract.Stable {
				if isBoolTrue(entry["external"]) {
					continue
				}
				kindStr, _ := entry["kind"].(string)
				idStr, _ := entry["id"].(string)
				projAlias, projRoot, exts, ref, reason := resolveProjectTarget(kbRoot, idStr, pf.Components, cfg)
				if projRoot == "" {
					if reason != "" {
						out = append(out, errFinding("PYLON003", rel, 1, "unresolved contract "+kindStr+" "+idStr+": "+reason))
					}
					continue
				}
				_ = projAlias
				reg := pool.get(exts, ref)
				v := reg.Resolve(projRoot, resolve.Kind(kindStr), idStr)
				if !v.Resolved {
					out = append(out, errFinding("PYLON003", rel, 1, "unresolved contract "+kindStr+" "+idStr+": "+v.Detail))
				}
			}
		}
	}

	if (docType == "" || docType == "package") && strings.Contains(content, "exposes:") {
		var pkg resolve.PackageFrontMatter
		if resolve.ParsePackageFrontMatter(content, &pkg) && pkg.Type == "package" && len(pkg.Exposes) > 0 {
			for _, entry := range pkg.Exposes {
				if isBoolTrue(entry["pending"]) || isBoolTrue(entry["external"]) {
					continue
				}
				kindStr, _ := entry["kind"].(string)
				idStr, _ := entry["id"].(string)
				_, projRoot, exts, ref, reason := resolveProjectTarget(kbRoot, idStr, []string{pkg.Package}, cfg)
				if projRoot == "" {
					if reason != "" {
						out = append(out, errFinding("PYLON003", rel, 1, "unresolved exposes "+kindStr+" "+idStr+": "+reason))
					}
					continue
				}
				if pkg.Ref != "" {
					ref = pkg.Ref
				}
				reg := pool.get(exts, ref)
				v := reg.Resolve(projRoot, resolve.Kind(kindStr), idStr)
				if !v.Resolved {
					out = append(out, errFinding("PYLON003", rel, 1, "unresolved exposes "+kindStr+" "+idStr+": "+v.Detail))
				}
			}
		}
	}
	return out
}

func resolveProjectTarget(kbRoot, id string, components []string, cfg config.Config) (alias, root string, exts []string, ref, reason string) {
	if strings.Contains(id, "://") {
		u, ok := resolve.ParseURI(id)
		if !ok || u.Scheme != "repo" {
			return "", "", nil, "", "invalid repo:// URI"
		}
		p := cfg.ProjectPath(kbRoot, u.Alias)
		if p == "" {
			return u.Alias, "", nil, "", "unregistered project alias " + u.Alias
		}
		if _, err := os.Stat(p); err != nil {
			return u.Alias, "", nil, "", "project checkout missing at " + p
		}
		return u.Alias, p, cfg.ProjectExtensions(u.Alias), cfg.ProjectRef(u.Alias), ""
	}
	for _, comp := range components {
		if p := cfg.ProjectPath(kbRoot, comp); p != "" {
			if _, err := os.Stat(p); err != nil {
				return comp, "", nil, "", "project checkout missing at " + p
			}
			return comp, p, cfg.ProjectExtensions(comp), cfg.ProjectRef(comp), ""
		}
	}
	// Unmatched contracts must not skip silently: a typo in components:
	// would otherwise disable the whole contract.
	if len(components) > 0 {
		return "", "", nil, "", "components do not map to a registered project"
	}
	return "", "", nil, "", "no project: use repo:// or set components:"
}

func isBoolTrue(v any) bool {
	b, ok := v.(bool)
	return ok && b
}

// IgnoredByGit returns the subset of rels covered by the repository's
// ignore rules, per `git check-ignore`. Paths outside a git repository or
// with no matching rule are reported as not ignored.
func IgnoredByGit(kbRoot string, rels []string) map[string]bool {
	if len(rels) == 0 {
		return nil
	}
	out, err := resolve.GitRun(kbRoot, strings.NewReader(strings.Join(rels, "\n")), "check-ignore", "--stdin")
	ignored := make(map[string]bool)
	for _, line := range strings.Split(string(out), "\n") {
		line = filepath.ToSlash(strings.TrimSpace(line))
		if line != "" {
			ignored[line] = true
		}
	}
	if err != nil {
		if _, ok := err.(*exec.ExitError); !ok {
			return nil
		}
	}
	return ignored
}

func advFinding(ruleID, file string, msg string) report.Finding {
	return report.Finding{
		RuleID:   ruleID,
		Severity: report.SeverityAdvisory,
		Grade:    report.GradeAdvisory,
		File:     file,
		Line:     1,
		Message:  msg,
	}
}

func errFinding(ruleID, file string, line int, msg string) report.Finding {
	return report.Finding{
		RuleID:   ruleID,
		Severity: report.SeverityError,
		Grade:    report.GradeForced,
		File:     file,
		Line:     line,
		Message:  msg,
	}
}

// advisoryFinding mirrors errFinding at advisory grade.
func advisoryFinding(ruleID, file string, line int, msg string) report.Finding {
	return report.Finding{
		RuleID:   ruleID,
		Severity: report.SeverityAdvisory,
		Grade:    report.GradeAdvisory,
		File:     file,
		Line:     line,
		Message:  msg,
	}
}

// headCommitTS returns the HEAD commit time (unix seconds) for the
// ledger's git repo, or 0 when the ledger is not a git repo. It is the
// only clock every day-window verdict may read, so a FORCED result
// never depends on when the command ran.
func headCommitTS(kbRoot string) int64 {
	out, err := resolve.GitRun(kbRoot, nil, "show", "-s", "--format=%ct", "HEAD")
	if err != nil {
		return 0
	}
	ts, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0
	}
	return ts
}

// HeadCommitTS is the exported anchor query for CLI review commands
// that run outside Lint: the same clock every window verdict reads.
func HeadCommitTS(kbRoot string) int64 { return headCommitTS(kbRoot) }

// resolveHeadTS fills in an unset anchor from the ledger's git repo so
// gate, CLI, and ratchet callers share one source of truth.
func resolveHeadTS(kbRoot string, opts LintOptions) LintOptions {
	if opts.HeadTS == 0 {
		opts.HeadTS = headCommitTS(kbRoot)
	}
	return opts
}
