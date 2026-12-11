// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package resolve

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Kind identifies a contract entry type.
type Kind string

const (
	KindFile   Kind = "file"
	KindGlob   Kind = "glob"
	KindSymbol Kind = "symbol"
	KindRoute  Kind = "route"
	KindCLI    Kind = "cli"
	KindEvent  Kind = "event"
	KindSchema Kind = "schema"
	KindTLA    Kind = "tla"
	KindLean   Kind = "lean"
)

// Verdict is the deterministic resolution result for one contract entry.
type Verdict struct {
	Kind     Kind   `json:"kind"`
	ID       string `json:"id"`
	Resolved bool   `json:"resolved"`
	Detail   string `json:"detail,omitempty"`
}

// Resolver resolves a single contract kind against a project root.
type Resolver func(projectRoot, ref string, kind Kind, id string) Verdict

// RegistryOptions configures a resolver Registry.
type RegistryOptions struct {
	Extensions    []string
	ExtDir        string
	Ref           string
	AllowExternal bool
	CacheWorktree bool
}

type rootRefKey struct {
	root string
	ref  string
}

type rootRefRelKey struct {
	root string
	ref  string
	rel  string
}

type cachedFile struct {
	data []byte
	ok   bool
}

// Registry dispatches core kinds and opt-in drop-in extensions.
type Registry struct {
	enabledExtensions []string
	extDir            string
	ref               string
	allowExternal     bool
	cacheWorktree     bool
	kinds             map[Kind]Resolver

	mu        sync.RWMutex
	hasGit    map[string]bool
	refErrs   map[rootRefKey]string
	files     map[rootRefRelKey]cachedFile
	stats     map[rootRefRelKey]bool
	lsTree    map[rootRefKey][]string
	grepCache map[rootRefRelKey]string
}

// CoreKindDoc names a built-in contract kind and documents the id
// forms its resolver accepts; the vocabulary mirror carries both.
type CoreKindDoc struct {
	Name   string
	IDForm string
}

var coreKindDocs = []CoreKindDoc{
	{"file", "repo://<alias>/path/to/file or path/to/file"},
	{"glob", "repo://<alias>/path/**/*.ext or path/**/*.ext"},
	{"symbol", "path/to/file::SymbolName"},
	{"route", "METHOD /path/pattern"},
	{"cli", "command subcommand"},
	{"event", "event.name"},
	{"schema", "ModelOrTableName"},
	{"tla", "path/Spec.tla::InvariantName"},
	{"lean", "path/Proof.lean::theorem_name"},
}

// CoreKindDocs returns the built-in contract kinds with their id-form
// documentation, in canonical order. The resolver registry map stays
// the enforcement home; vocabulary manifest generation reads this list,
// and the rules-package test keeps the two from drifting.
func CoreKindDocs() []CoreKindDoc {
	out := make([]CoreKindDoc, len(coreKindDocs))
	copy(out, coreKindDocs)
	return out
}

// CoreKinds returns the built-in contract kind names in canonical order.
func CoreKinds() []string {
	names := make([]string, len(coreKindDocs))
	for i, k := range coreKindDocs {
		names[i] = k.Name
	}
	return names
}

// NewRegistry builds a resolver registry with external execution disabled by default.
func NewRegistry(enabledExtensions []string, extDir string) *Registry {
	return NewRegistryWithOptions(RegistryOptions{
		Extensions: enabledExtensions,
		ExtDir:     extDir,
	})
}

// NewRegistryWithOptions builds a resolver registry from opts.
func NewRegistryWithOptions(opts RegistryOptions) *Registry {
	r := &Registry{
		enabledExtensions: slices.Clone(opts.Extensions),
		extDir:            opts.ExtDir,
		ref:               opts.Ref,
		allowExternal:     opts.AllowExternal,
		cacheWorktree:     opts.CacheWorktree,
		hasGit:            make(map[string]bool),
		refErrs:           make(map[rootRefKey]string),
		files:             make(map[rootRefRelKey]cachedFile),
		stats:             make(map[rootRefRelKey]bool),
		lsTree:            make(map[rootRefKey][]string),
		grepCache:         make(map[rootRefRelKey]string),
	}
	r.kinds = map[Kind]Resolver{
		KindFile:   r.resolveFile,
		KindGlob:   r.resolveGlob,
		KindSymbol: r.resolveSymbol,
		KindRoute:  r.resolveRoute,
		KindCLI:    r.resolveCLI,
		KindEvent:  r.resolveEvent,
		KindSchema: r.resolveSchema,
		KindTLA:    r.resolveTLA,
		KindLean:   r.resolveLean,
	}
	for _, name := range opts.Extensions {
		if ext, ok := builtinExtensions[name]; ok {
			maps.Copy(r.kinds, ext)
		}
	}
	return r
}

// Resolve resolves kind+id against projectRoot.
func (r *Registry) Resolve(projectRoot string, kind Kind, id string) Verdict {
	if msg := r.refErr(projectRoot, r.ref); msg != "" {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: msg}
	}
	if fn, ok := r.kinds[kind]; ok {
		return fn(projectRoot, r.ref, kind, id)
	}
	if v, handled := r.tryExternalExtension(projectRoot, kind, id); handled {
		return v
	}
	return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "unknown or disabled contract kind"}
}

func (r *Registry) hasGitRepo(root string) bool {
	r.mu.RLock()
	v, ok := r.hasGit[root]
	r.mu.RUnlock()
	if ok {
		return v
	}
	v = hasGitRepo(root)
	r.mu.Lock()
	r.hasGit[root] = v
	r.mu.Unlock()
	return v
}

func (r *Registry) refErr(root, ref string) string {
	if ref == "" {
		return ""
	}
	key := rootRefKey{root: root, ref: ref}
	r.mu.RLock()
	msg, ok := r.refErrs[key]
	r.mu.RUnlock()
	if ok {
		return msg
	}
	if strings.HasPrefix(ref, "-") {
		msg = "invalid ref " + ref
	} else if r.hasGitRepo(root) {
		if _, err := GitRun(root, nil, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err != nil {
			msg = "configured ref " + ref + " not resolvable"
		}
	}
	r.mu.Lock()
	r.refErrs[key] = msg
	r.mu.Unlock()
	return msg
}

func (r *Registry) refExists(root, ref string) bool {
	return ref != "" && r.refErr(root, ref) == ""
}

func (r *Registry) readProjectFile(root, ref, rel string) ([]byte, bool) {
	if !isSafeRelPath(rel) {
		return nil, false
	}
	useCache := ref != "" || r.cacheWorktree
	key := rootRefRelKey{root: root, ref: ref, rel: rel}
	if useCache {
		r.mu.RLock()
		cf, ok := r.files[key]
		r.mu.RUnlock()
		if ok {
			return cf.data, cf.ok
		}
	}
	var data []byte
	var found bool
	if ref != "" && r.hasGitRepo(root) && r.refExists(root, ref) {
		out, err := GitRun(root, nil, "show", ref+":./"+rel)
		if err == nil {
			data, found = out, true
		}
	} else {
		data, found = readWorktreeFile(root, rel)
	}
	if useCache {
		r.mu.Lock()
		r.files[key] = cachedFile{data: data, ok: found}
		r.mu.Unlock()
	}
	return data, found
}

func (r *Registry) statProjectFile(root, ref, rel string) bool {
	if !isSafeRelPath(rel) {
		return false
	}
	useCache := ref != "" || r.cacheWorktree
	key := rootRefRelKey{root: root, ref: ref, rel: rel}
	if useCache {
		r.mu.RLock()
		if cf, ok := r.files[key]; ok {
			r.mu.RUnlock()
			return cf.ok
		}
		v, ok := r.stats[key]
		r.mu.RUnlock()
		if ok {
			return v
		}
	}
	var v bool
	if ref != "" && r.hasGitRepo(root) && r.refExists(root, ref) {
		out, err := GitRun(root, nil, "cat-file", "-t", ref+":./"+rel)
		v = err == nil && strings.TrimSpace(string(out)) == "blob"
	} else {
		v = statWorktreeFile(root, rel)
	}
	if useCache {
		r.mu.Lock()
		r.stats[key] = v
		r.mu.Unlock()
	}
	return v
}

func (r *Registry) lsTreeFiles(root, ref string) ([]string, bool) {
	key := rootRefKey{root: root, ref: ref}
	r.mu.RLock()
	cached, ok := r.lsTree[key]
	r.mu.RUnlock()
	if ok {
		return cached, true
	}
	out, err := GitRun(root, nil, "ls-tree", "-r", "--name-only", "-z", ref)
	if err != nil {
		return nil, false
	}
	prefix := gitToplevelPrefix(root)
	parts := strings.Split(string(out), "\x00")
	files := make([]string, 0, len(parts))
	for _, line := range parts {
		line = strings.TrimSpace(line)
		if line != "" {
			files = append(files, strings.TrimPrefix(line, prefix))
		}
	}
	r.mu.Lock()
	r.lsTree[key] = files
	r.mu.Unlock()
	return files, true
}

func (r *Registry) grepTarget(root, ref, needle string) string {
	useCache := ref != "" || r.cacheWorktree
	key := rootRefRelKey{root: root, ref: ref, rel: needle}
	if useCache {
		r.mu.RLock()
		cached, ok := r.grepCache[key]
		r.mu.RUnlock()
		if ok {
			return cached
		}
	}
	var match string
	if ref != "" && r.hasGitRepo(root) {
		match = grepGitTarget(root, ref, needle)
	} else {
		match = grepProject(root, needle)
	}
	if useCache {
		r.mu.Lock()
		r.grepCache[key] = match
		r.mu.Unlock()
	}
	return match
}

// SupportsKind reports whether kind is handled by core or an enabled built-in extension.
func (r *Registry) SupportsKind(kind Kind) bool {
	_, ok := r.kinds[kind]
	return ok
}

// SafeJoin resolves rel inside root, rejecting traversal and escaping symlinks.
func SafeJoin(root, rel string) (string, bool) {
	if root == "" || !isSafeRelPath(rel) {
		return "", false
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", false
	}
	candidate := filepath.Clean(filepath.Join(absRoot, filepath.FromSlash(rel)))
	relCheck, err := filepath.Rel(absRoot, candidate)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return "", false
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return candidate, true
	}
	if realCand, err := filepath.EvalSymlinks(candidate); err == nil {
		r, err := filepath.Rel(realRoot, realCand)
		if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			return "", false
		}
	}
	return candidate, true
}

// MatchGlob matches target against pattern, supporting ** across path segments.
// Trailing /** requires at least one segment under it (a/** never matches bare a).
func MatchGlob(pattern, target string) bool {
	pattern = filepath.ToSlash(strings.TrimPrefix(filepath.Clean(pattern), "/"))
	target = filepath.ToSlash(strings.TrimPrefix(filepath.Clean(target), "/"))
	if pattern == "" || pattern == "." {
		return false
	}
	if !strings.Contains(pattern, "**") && !strings.Contains(pattern, "[") {
		if !strings.ContainsAny(pattern, "*?\\") {
			return pattern == target
		}
		ok, err := path.Match(pattern, target)
		return err == nil && ok
	}
	if strings.HasSuffix(pattern, "/**") && len(pattern) > 3 {
		prefix := pattern[:len(pattern)-2] // includes trailing "/"
		if !strings.Contains(prefix, "**") && !strings.ContainsAny(prefix, "*?[\\") {
			return strings.HasPrefix(target, prefix) && len(target) > len(prefix)
		}
	}
	patSegs := strings.Split(pattern, "/")
	tgtSegs := strings.Split(target, "/")
	memo := make(map[[2]int]bool)
	var m func(pi, ti int) bool
	m = func(pi, ti int) bool {
		key := [2]int{pi, ti}
		if v, ok := memo[key]; ok {
			return v
		}
		var res bool
		if pi == len(patSegs) {
			res = ti == len(tgtSegs)
		} else if patSegs[pi] == "**" {
			litBefore := false
			for k := 0; k < pi; k++ {
				if patSegs[k] != "**" {
					litBefore = true
					break
				}
			}
			if pi == len(patSegs)-1 {
				// a/** covers a's contents only; bare ** covers everything.
				if litBefore {
					res = ti < len(tgtSegs)
				} else {
					res = true
				}
			} else {
				res = false
				for i := ti; i <= len(tgtSegs); i++ {
					if m(pi+1, i) {
						res = true
						break
					}
				}
			}
		} else if ti == len(tgtSegs) {
			res = false
		} else {
			ok, err := filepath.Match(patSegs[pi], tgtSegs[ti])
			if err != nil || !ok {
				res = false
			} else {
				res = m(pi+1, ti+1)
			}
		}
		memo[key] = res
		return res
	}
	return m(0, 0)
}

// gitCallTimeout bounds each git subprocess so a wedged checkout (locked
// index, hung NFS mount) cannot freeze gate hooks or installers.
const gitCallTimeout = 10 * time.Second

const (
	maxGrepFileBytes    = 2 * 1024 * 1024
	maxProjectFileBytes = 4 * 1024 * 1024
)

// GitRun runs git -C <dir> with args and returns stdout.
func GitRun(dir string, stdin io.Reader, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitCallTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Stdin = stdin
	// A grandchild holding the stdout pipe must not block ReadAll forever.
	cmd.WaitDelay = time.Second
	return cmd.Output()
}

// refErr reports why a configured ref is unusable, or "" when it resolves.
// A configured-but-missing ref must fail closed, never fall back to the
// working tree silently.
func refErr(root, ref string) string {
	if ref == "" {
		return ""
	}
	if strings.HasPrefix(ref, "-") {
		return "invalid ref " + ref
	}
	if !hasGitRepo(root) {
		// Worktree-only project: there is no git to fail closed on.
		return ""
	}
	if _, err := GitRun(root, nil, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err != nil {
		return "configured ref " + ref + " not resolvable"
	}
	return ""
}

// ReadProjectFile reads rel from git ref when ref != "" and root is a git repo,
// otherwise safely from the working tree.
// MaxProjectFileBytes is the per-file read cap; content past it is
// truncated, so a miss there proves nothing about a symbol.
func MaxProjectFileBytes() int { return maxProjectFileBytes }

func ReadProjectFile(root, ref, rel string) ([]byte, bool) {
	if !isSafeRelPath(rel) {
		return nil, false
	}
	if ref != "" && hasGitRepo(root) {
		if refExists(root, ref) {
			out, err := GitRun(root, nil, "show", ref+":./"+rel)
			if err != nil {
				return nil, false
			}
			return out, true
		}
	}
	return readWorktreeFile(root, rel)
}

func readWorktreeFile(root, rel string) ([]byte, bool) {
	target, ok := SafeJoin(root, rel)
	if !ok {
		return nil, false
	}
	f, err := os.Open(target)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(f, maxProjectFileBytes))
	if err != nil {
		return nil, false
	}
	return data, true
}

// StatProjectFile reports whether rel exists in git ref (when applicable) or working tree.
func StatProjectFile(root, ref, rel string) bool {
	if !isSafeRelPath(rel) {
		return false
	}
	if ref != "" && hasGitRepo(root) && refExists(root, ref) {
		out, err := GitRun(root, nil, "cat-file", "-t", ref+":./"+rel)
		return err == nil && strings.TrimSpace(string(out)) == "blob"
	}
	return statWorktreeFile(root, rel)
}

func statWorktreeFile(root, rel string) bool {
	target, ok := SafeJoin(root, rel)
	if !ok {
		return false
	}
	info, err := os.Stat(target)
	return err == nil && info.Mode().IsRegular()
}

// hasGitRepo reports whether root sits inside a git worktree. Git
// resolves upward, so a project registered at a subdirectory (a
// crate inside a workspace repo) is still a git project and keeps
// its configured ref.
func hasGitRepo(root string) bool {
	root = filepath.Clean(root)
	for {
		if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(root)
		if parent == root {
			return false
		}
		root = parent
	}
}

// gitToplevelPrefix returns the project root's path relative to the
// repo toplevel with a trailing slash ("" at the toplevel), so
// toplevel-relative ls-tree lines can be compared with
// project-relative globs.
func gitToplevelPrefix(root string) string {
	out, err := GitRun(root, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	rel, err := filepath.Rel(strings.TrimSpace(string(out)), root)
	if err != nil || rel == "." {
		return ""
	}
	return filepath.ToSlash(rel) + "/"
}

func refExists(root, ref string) bool {
	return ref != "" && refErr(root, ref) == ""
}

func (r *Registry) resolveFile(projectRoot, ref string, kind Kind, id string) Verdict {
	rel, ok := stripRepoPrefix(id)
	if !ok || !r.statProjectFile(projectRoot, ref, rel) {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "file not found"}
	}
	return Verdict{Kind: kind, ID: id, Resolved: true, Detail: rel}
}

func (r *Registry) resolveGlob(projectRoot, ref string, kind Kind, id string) Verdict {
	relPat, ok := stripRepoPrefix(id)
	if !ok {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "invalid glob path"}
	}
	if ref != "" && r.hasGitRepo(projectRoot) && r.refExists(projectRoot, ref) {
		if files, ok := r.lsTreeFiles(projectRoot, ref); ok {
			for _, f := range files {
				if MatchGlob(relPat, f) {
					return Verdict{Kind: kind, ID: id, Resolved: true, Detail: f}
				}
			}
			return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "glob matched zero files"}
		}
	}

	found := ""
	_ = filepath.WalkDir(projectRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			base := d.Name()
			if base == ".git" || base == "node_modules" || base == "target" || base == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, relErr := filepath.Rel(projectRoot, p)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if MatchGlob(relPat, rel) {
			found = rel
			return fs.SkipAll
		}
		return nil
	})
	if found != "" {
		return Verdict{Kind: kind, ID: id, Resolved: true, Detail: found}
	}
	return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "glob matched zero files"}
}

func (r *Registry) resolveSymbol(projectRoot, ref string, kind Kind, id string) Verdict {
	filePart, sym, ok := strings.Cut(id, "::")
	if !ok || filePart == "" || sym == "" {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "expected <file>::<symbol>"}
	}
	rel, ok := stripRepoPrefix(filePart)
	if !ok {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "invalid file path"}
	}
	data, ok := r.readProjectFile(projectRoot, ref, rel)
	if !ok {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "file not found"}
	}
	if containsSymbol(data, sym) {
		return Verdict{Kind: kind, ID: id, Resolved: true, Detail: rel}
	}
	return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "symbol not found in file"}
}

// containsSymbol matches sym on word boundaries so Get does not resolve
// inside GetString; boundaries apply only when both ends are word chars.
func containsSymbol(data []byte, sym string) bool {
	if sym == "" {
		// the exported SymbolPresent has no upstream empty guard; an
		// empty pattern would match every byte boundary
		return false
	}
	needle := []byte(sym)
	needBoundaries := isWordByte(sym[0]) && isWordByte(sym[len(sym)-1])
	if !needBoundaries {
		return bytes.Contains(data, needle)
	}
	n := len(needle)
	for off := 0; off <= len(data)-n; {
		idx := bytes.Index(data[off:], needle)
		if idx < 0 {
			return false
		}
		pos := off + idx
		leftOK := pos == 0 || !isWordByte(data[pos-1])
		rightOK := pos+n == len(data) || !isWordByte(data[pos+n])
		if leftOK && rightOK {
			return true
		}
		off = pos + 1
	}
	return false
}

// SymbolPresent reports the word-boundary match the symbol resolver
// uses, exported so staleness can prove history with the same rule
// that proves the present.
func SymbolPresent(data []byte, sym string) bool { return containsSymbol(data, sym) }

func (r *Registry) resolveTLA(projectRoot, ref string, kind Kind, id string) Verdict {
	return r.resolveFormalRef(projectRoot, ref, kind, id, ".tla", func(sym string) string {
		return `(?m)^[ \t]*(?:(?:THEOREM|LEMMA|COROLLARY)[ \t]+)?` + regexp.QuoteMeta(sym) + `[ \t]*(?:\([^)]*\))?[ \t]*==`
	})
}

func (r *Registry) resolveLean(projectRoot, ref string, kind Kind, id string) Verdict {
	return r.resolveFormalRef(projectRoot, ref, kind, id, ".lean", func(sym string) string {
		return `(?m)^[ \t]*(?:@\[[^\]]+\][ \t]*)*(?:(?:private|protected|noncomputable|partial|unsafe)[ \t]+)*(?:theorem|lemma|def|abbrev|inductive|structure|axiom|opaque|class)[ \t]+` + regexp.QuoteMeta(sym) + `\b`
	})
}

func (r *Registry) resolveFormalRef(projectRoot, ref string, kind Kind, id, wantExt string, patternFn func(string) string) Verdict {
	filePart, sym, ok := strings.Cut(id, "::")
	if !ok || filePart == "" || sym == "" {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "expected <file>::<name>"}
	}
	rel, ok := stripRepoPrefix(filePart)
	if !ok {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "invalid file path"}
	}
	if !strings.HasSuffix(strings.ToLower(rel), wantExt) {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "expected " + wantExt + " file"}
	}
	data, ok := r.readProjectFile(projectRoot, ref, rel)
	if !ok {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "file not found"}
	}
	if !bytes.Contains(data, []byte(sym)) {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "formal symbol not found in file"}
	}
	re, err := regexp.Compile(patternFn(sym))
	if err != nil || !re.Match(data) {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "formal symbol not found in file"}
	}
	return Verdict{Kind: kind, ID: id, Resolved: true, Detail: rel}
}

func isWordByte(b byte) bool {
	return b == '_' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func (r *Registry) resolveRoute(projectRoot, ref string, kind Kind, id string) Verdict {
	parts := strings.Fields(id)
	if len(parts) < 2 {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "expected METHOD /path"}
	}
	path := parts[1]
	if match := r.grepTarget(projectRoot, ref, path); match != "" {
		return Verdict{Kind: kind, ID: id, Resolved: true, Detail: match}
	}
	// WordPress registers routes as register_rest_route($namespace, '/path'):
	// the public path concatenates namespace and registered path, so the
	// code carries only the second argument. When the leading namespace
	// segments name a real namespace literal in the project, strip up to
	// two leading segments and retry before calling the route unresolved.
	segs := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(segs) > 2 {
		ns := segs[0] + "/" + segs[1]
		if r.grepTarget(projectRoot, ref, ns) != "" {
			for i := 1; i <= 2; i++ {
				candidate := "/" + strings.Join(segs[i:], "/")
				if match := r.grepTarget(projectRoot, ref, candidate); match != "" {
					return Verdict{Kind: kind, ID: id, Resolved: true, Detail: match}
				}
			}
			// Declarative route tables carry the leaf path quoted, without
			// a leading slash. Accept the last segment only when it appears
			// quoted inside a project PHP file.
			quoted := `['"]` + regexp.QuoteMeta(segs[len(segs)-1]) + `['"]`
			if match := grepTargetRegex(projectRoot, ref, map[string]bool{".php": true}, quoted); match != "" {
				return Verdict{Kind: kind, ID: id, Resolved: true, Detail: match}
			}
		}
	}
	return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "route path not found"}
}

func (r *Registry) resolveCLI(projectRoot, ref string, kind Kind, id string) Verdict {
	fields := strings.Fields(id)
	if len(fields) == 0 {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "empty cli command"}
	}
	if match := r.grepTarget(projectRoot, ref, fields[len(fields)-1]); match != "" {
		return Verdict{Kind: kind, ID: id, Resolved: true, Detail: match}
	}
	return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "cli command not found"}
}

func (r *Registry) resolveEvent(projectRoot, ref string, kind Kind, id string) Verdict {
	if id == "" {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "empty event name"}
	}
	if match := r.grepTarget(projectRoot, ref, id); match != "" {
		return Verdict{Kind: kind, ID: id, Resolved: true, Detail: match}
	}
	return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "event not found"}
}

func (r *Registry) resolveSchema(projectRoot, ref string, kind Kind, id string) Verdict {
	if id == "" {
		return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "empty schema name"}
	}
	if match := r.grepTarget(projectRoot, ref, id); match != "" {
		return Verdict{Kind: kind, ID: id, Resolved: true, Detail: match}
	}
	return Verdict{Kind: kind, ID: id, Resolved: false, Detail: "schema not found"}
}

// grepTarget searches the configured ref via git grep so route/cli/event/schema
// contracts honor repo:// base refs instead of silently reading the worktree.
// grepTargetRegex is grepTarget with a regex and a filename-extension
// allowlist on the worktree path; the ref path runs git grep -E with
// the same pattern, scoped to the same file set the walk reads. The
// pattern must be engine-neutral (POSIX ERE that RE2 also accepts) and
// the walk matches it line by line, so both engines judge the same
// lines; the git-glob excludes mirror the walk's skip list at every
// depth.
func grepTargetRegex(root, ref string, exts map[string]bool, pattern string) string {
	lineRe := regexp.MustCompile(pattern)
	root = EvalRoot(root)
	if ref != "" && hasGitRepo(root) {
		args := []string{"grep", "-I", "-m", "1", "-E", "-e", pattern, ref, "--"}
		if len(exts) > 0 {
			for _, ext := range slices.Sorted(maps.Keys(exts)) {
				args = append(args, "*"+ext)
			}
		}
		args = append(args,
			":(glob,exclude)**/vendor/**",
			":(glob,exclude)**/node_modules/**",
			":(glob,exclude)**/target/**",
			":(glob,exclude)**/_*/**")
		out, err := GitRun(root, nil, args...)
		if err != nil {
			return ""
		}
		line := strings.TrimSpace(string(out))
		if idx := strings.Index(line, ref+":"); idx >= 0 {
			rest := line[idx+len(ref)+1:]
			if end := strings.IndexByte(rest, ':'); end > 0 {
				return rest[:end]
			}
		}
		return ""
	}
	var found string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			base := d.Name()
			if base == ".git" || base == "node_modules" || base == "target" || base == "vendor" || strings.HasPrefix(base, "_") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if exts != nil && !exts[strings.ToLower(filepath.Ext(p))] {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > maxGrepFileBytes {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		data, err := io.ReadAll(io.LimitReader(f, maxGrepFileBytes+1))
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			return nil
		}
		matched := false
		for rest := data; len(rest) > 0; {
			line := rest
			if nl := bytes.IndexByte(rest, '\n'); nl >= 0 {
				line = rest[:nl]
				rest = rest[nl+1:]
			} else {
				rest = nil
			}
			if lineRe.Match(line) {
				matched = true
				break
			}
		}
		if matched {
			rel, relErr := filepath.Rel(root, p)
			if relErr != nil {
				found = p
			} else {
				found = filepath.ToSlash(rel)
			}
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// EvalRoot follows a symlinked project root: WalkDir does not follow a
// root symlink, so the whole tree would read as absent.
func EvalRoot(root string) string {
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		return resolved
	}
	return root
}

// ResolveExisting walks path one component at a time, following symlinks
// and popping .. against the resolved parent on disk. EvalSymlinks alone
// cannot serve here: it pre-cleans, collapsing .. against the lexical
// text, so real/link/../src resolves to real/src even when the OS lands
// elsewhere. A missing tail resolves to its future real path: the deepest
// existing prefix is evaluated and the remaining segments re-appended
// lexically against it. Returns path unchanged when a component cannot
// be resolved.
func ResolveExisting(path string) string {
	parts := strings.Split(filepath.ToSlash(path), "/")
	abs := strings.HasPrefix(path, "/")
	resolved := ""
	if abs {
		resolved = "/"
	}
	for i := 0; i < len(parts); i++ {
		seg := parts[i]
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			if resolved != "" {
				resolved = filepath.Dir(resolved)
			}
			continue
		}
		next := filepath.Join(resolved, seg)
		linked := false
		for d := 0; d < 8; d++ {
			fi, err := os.Lstat(next)
			if err != nil {
				// Missing: the rest stays lexical against the real prefix.
				return filepath.Join(resolved, strings.Join(parts[i:], "/"))
			}
			if fi.Mode()&os.ModeSymlink == 0 {
				linked = true
				break
			}
			dst, err := os.Readlink(next)
			if err != nil {
				return path
			}
			if filepath.IsAbs(filepath.FromSlash(dst)) {
				next = filepath.FromSlash(dst)
			} else {
				next = filepath.Join(filepath.Dir(next), filepath.FromSlash(dst))
			}
		}
		if !linked {
			return path
		}
		resolved = next
	}
	if resolved == "" {
		return path
	}
	return resolved
}

func grepTarget(root, ref, needle string) string {
	if ref != "" && hasGitRepo(root) {
		return grepGitTarget(root, ref, needle)
	}
	return grepProject(root, needle)
}

func grepGitTarget(root, ref, needle string) string {
	out, err := GitRun(root, nil, "grep", "-I", "--fixed-strings", "-m", "1",
		"-e", needle, ref, "--",
		":(glob,exclude)**/vendor/**", ":(glob,exclude)**/node_modules/**",
		":(glob,exclude)**/target/**", ":(glob,exclude)**/_*/**")
	if err != nil {
		return ""
	}
	// Output lines look like <ref>:<path>:<line>:<text>.
	line := strings.TrimSpace(string(out))
	if idx := strings.Index(line, ref+":"); idx >= 0 {
		rest := line[idx+len(ref)+1:]
		if end := strings.IndexByte(rest, ':'); end > 0 {
			return rest[:end]
		}
	}
	return ""
}

func stripRepoPrefix(raw string) (string, bool) {
	if strings.Contains(raw, "://") {
		u, ok := ParseURI(raw)
		if !ok || u.Scheme != "repo" {
			return "", false
		}
		return u.Path, true
	}
	clean := strings.TrimPrefix(raw, "/")
	if !isSafeRelPath(clean) {
		return "", false
	}
	return clean, true
}

func grepProject(root, needle string) string {
	if root == "" || needle == "" {
		return ""
	}
	root = EvalRoot(root)
	needleBytes := []byte(needle)
	var found string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			base := d.Name()
			if base == ".git" || base == "node_modules" || base == "target" || base == "vendor" || strings.HasPrefix(base, "_") {
				return filepath.SkipDir
			}
			return nil
		}
		// lstat type: a symlink or FIFO must never be opened for reading.
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > maxGrepFileBytes {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		data, err := io.ReadAll(io.LimitReader(f, maxGrepFileBytes+1))
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			return nil
		}
		if bytes.Contains(data, needleBytes) {
			rel, relErr := filepath.Rel(root, p)
			if relErr != nil {
				found = p
			} else {
				found = filepath.ToSlash(rel)
			}
			return fs.SkipAll
		}
		return nil
	})
	return found
}
