// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package install

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

var windowsDriveRe = regexp.MustCompile(`^[A-Za-z]:`)

// SelfUpdate applies a staged release to an installed pylos. The
// staged directory holds the new KB skeleton (with its
// manifests/product.json) plus the new binary at bin/pylos.
//
// Three-way drift per product file: unmodified files are replaced,
// user-modified files are never overwritten (the staged copy lands
// beside them as <file>.pylos-new unless force is set), and product
// files dropped from the new release are deleted only when
// unmodified. Agents guides (AGENTS.md at the root or inside a
// zone, including bin/ and extensions/) are the one carve-out: they
// are product domain, so the shipped copy always lands at the real
// path and the pre-write backup keeps the user's edit recoverable.
// User-layer files are never touched. Every replaced or removed
// file is backed up under _pylos-backup (the underscore prefix
// keeps backups outside every walker), and the binary is replaced
// last through an atomic rename.
type UpdateResult struct {
	Version    string
	Replaced   []string
	Drifted    []string
	Removed    []string
	KeptDirty  []string
	BackupDir  string
	DryRun     bool
	Force      bool
	BinaryNew  bool
	BinaryPath string
}

type stagedManifest struct {
	Version string            `json:"version"`
	Files   map[string]string `json:"files"`
	Binary  map[string]string `json:"binary_sha256,omitempty"`
}

type backupManifest struct {
	PreviousVersion string            `json:"previous_version"`
	TargetVersion   string            `json:"target_version"`
	BinaryPath      string            `json:"binary_path,omitempty"`
	BackedUp        map[string]string `json:"backed_up"`
	Modes           map[string]uint32 `json:"modes,omitempty"`
	Added           []string          `json:"added,omitempty"`
}

// RollbackResult describes the outcome of SelfUpdateRollback.
type RollbackResult struct {
	Version        string
	Restored       []string
	Removed        []string
	BinaryRestored bool
	BinaryPath     string
	BackupDir      string
	DryRun         bool
}

func SelfUpdate(kbRoot, stagedDir string, force, dryRun bool) (UpdateResult, error) {
	var res UpdateResult
	res.Force = force
	res.DryRun = dryRun

	stagedData, err := os.ReadFile(filepath.Join(stagedDir, "manifests", "product.json"))
	if err != nil {
		return res, fmt.Errorf("staged release has no manifests/product.json: %w", err)
	}
	var newM stagedManifest
	if err := json.Unmarshal(stagedData, &newM); err != nil {
		return res, fmt.Errorf("staged manifests/product.json is unreadable: %w", err)
	}
	if newM.Version == "" || len(newM.Files) == 0 {
		return res, fmt.Errorf("staged manifests/product.json is empty")
	}
	res.Version = newM.Version
	// Error paths walk sorted keys: identical manifests must fail with
	// the same message on every run.
	stagedNames := slices.Sorted(maps.Keys(newM.Files))
	for _, rel := range stagedNames {
		if unsafeManifestPath(rel) {
			return res, fmt.Errorf("staged manifest has unsafe path %q", rel)
		}
		if !stagedKeyAcceptable(rel) {
			return res, fmt.Errorf("staged manifest key %q is outside the product layer", rel)
		}
	}

	// Fail closed before touching anything: every staged file must
	// match the release manifest.
	for _, rel := range stagedNames {
		want := newM.Files[rel]
		if st, err := os.Lstat(filepath.Join(stagedDir, filepath.FromSlash(rel))); err != nil || !st.Mode().IsRegular() {
			return res, fmt.Errorf("staged file %s is missing or not a regular file", rel)
		}
		data, err := os.ReadFile(filepath.Join(stagedDir, filepath.FromSlash(rel)))
		if err != nil {
			return res, fmt.Errorf("staged release missing %s", rel)
		}
		if sha256Hex(data) != want {
			return res, fmt.Errorf("staged file %s does not match the release manifest", rel)
		}
	}

	oldM := map[string]string{}
	if oldData, err := os.ReadFile(filepath.Join(kbRoot, "manifests", "product.json")); err == nil {
		var parsed stagedManifest
		if err := json.Unmarshal(oldData, &parsed); err != nil {
			return res, fmt.Errorf("installed manifests/product.json is unreadable: %w", err)
		}
		oldM = parsed.Files
		for _, rel := range slices.Sorted(maps.Keys(oldM)) {
			if unsafeManifestPath(rel) {
				return res, fmt.Errorf("installed manifest has unsafe path %q", rel)
			}
		}
	}

	diskHash := func(rel string) (string, bool) {
		// Lstat, not Stat: a symlink at a claimed path is user state
		// (the user pointed the name somewhere themselves), so it
		// drift-keeps like a directory instead of being replaced
		// through the link. The sentinel can never equal the empty
		// string (unrecorded keys) or a sha256, so the classification
		// falls through to drift instead of replace.
		st, err := os.Lstat(filepath.Join(kbRoot, filepath.FromSlash(rel)))
		if err != nil {
			if os.IsNotExist(err) {
				return "", false
			}
			return unreadableSentinel, true
		}
		if !st.Mode().IsRegular() {
			return unreadableSentinel, true
		}
		data, err := os.ReadFile(filepath.Join(kbRoot, filepath.FromSlash(rel)))
		if err != nil {
			return unreadableSentinel, true
		}
		return sha256Hex(data), true
	}

	names := stagedNames
	oldNames := slices.Sorted(maps.Keys(oldM))

	for _, rel := range names {
		if rel == "manifests/product.json" {
			continue
		}
		cur, exists := diskHash(rel)
		if exists && cur == newM.Files[rel] {
			continue
		}
		if isUserCompanion(rel) && exists {
			// Create-once, then user domain: init and the installer
			// place AGENTS.custom.md when it is absent; from that
			// moment the updater never rewrites, drifts, or backs it
			// up. A missing companion falls through to the fresh-add
			// path below, so new zones land theirs.
			continue
		}
		if isShippedAgentsGuide(rel) && exists && cur != unreadableSentinel {
			// Product domain: the shipped guide lands at the real path
			// every time. Drift-keeping here would strand the new
			// guide as .pylos-new while a stale guide keeps the name;
			// the pre-write backup preserves any user edit instead.
			// A directory at the claimed path is not a guide: it stays
			// user state and keeps the drift path below.
			res.Replaced = append(res.Replaced, rel)
			continue
		}
		if !exists || cur == oldM[rel] {
			res.Replaced = append(res.Replaced, rel)
			continue
		}
		if force {
			// Force pushes known product paths past user edits. A path
			// the binary does not know whose file already exists is
			// user state; force must not clobber it.
			if productOwnedPath(rel) {
				res.Replaced = append(res.Replaced, rel)
			} else {
				res.Drifted = append(res.Drifted, rel)
			}
			continue
		}
		if newM.Files[rel] == oldM[rel] {
			// The user edited this file and upstream did not change
			// it: the edit is current, leave the file alone.
			continue
		}
		res.Drifted = append(res.Drifted, rel)
	}
	for _, rel := range oldNames {
		if _, still := newM.Files[rel]; still {
			continue
		}
		if isUserCompanion(rel) {
			// Create-once holds for dropped zones too: a companion the
			// release stops shipping stays on disk, never deleted.
			continue
		}
		cur, exists := diskHash(rel)
		if exists && cur == oldM[rel] {
			res.Removed = append(res.Removed, rel)
		} else {
			res.KeptDirty = append(res.KeptDirty, rel)
		}
	}

	binName := "pylos"
	if runtime.GOOS == "windows" {
		binName = "pylos.exe"
	}
	res.BinaryPath = "bin/" + binName
	stagedBin := filepath.Join(stagedDir, "bin", binName)
	if _, err := os.Stat(stagedBin); err == nil {
		// A hostile release cannot swap an unpinned or unverified binary:
		// the manifest must pin this platform's hash before anything is
		// applied.
		platform := runtime.GOOS + "-" + runtime.GOARCH
		pin, ok := newM.Binary[platform]
		if !ok {
			return res, fmt.Errorf("staged release does not pin a binary for %s", platform)
		}
		bin, err := os.ReadFile(stagedBin)
		if err != nil {
			return res, err
		}
		if sha256Hex(bin) != pin {
			return res, fmt.Errorf("staged binary does not match the pinned %s hash", platform)
		}
		// An identical binary is not an update: report it only when
		// the installed bytes differ or the binary is missing.
		if cur, ok := diskHash(res.BinaryPath); !ok || cur != pin {
			res.BinaryNew = true
		}
	}

	if dryRun {
		return res, nil
	}

	// Pre-flight: every replacement and drift target needs a writable
	// file path. A directory sitting on a replacement target, or a
	// regular file where a parent directory is needed, aborts here
	// with the ledger untouched; without this the failure would land
	// mid-apply, after the backup is persisted and replaced files are
	// written. A directory at a drift target needs nothing: the
	// .pylos-new copy writes beside it.
	for _, rel := range res.Replaced {
		if st, err := os.Stat(filepath.Join(kbRoot, filepath.FromSlash(rel))); err == nil && st.IsDir() {
			return res, fmt.Errorf("cannot write %s: the path is a directory", rel)
		}
	}
	for _, rel := range append(slices.Clone(res.Replaced), res.Drifted...) {
		parent := filepath.Dir(filepath.Join(kbRoot, filepath.FromSlash(rel)))
		if st, err := os.Stat(parent); err == nil && !st.IsDir() {
			return res, fmt.Errorf("cannot create %s: %s is a regular file", rel, filepath.Dir(rel))
		}
	}

	backupRoot := ""
	nextBackup := func() string {
		// Same-version re-releases must not overwrite earlier backups.
		label := oldVersionLabel(kbRoot)
		root := filepath.Join(kbRoot, "_pylos-backup", label)
		for n := 2; ; n++ {
			if _, err := os.Stat(root); err == nil {
				root = filepath.Join(kbRoot, "_pylos-backup", fmt.Sprintf("%s-%d", label, n))
				continue
			}
			break
		}
		return root
	}
	bm := backupManifest{
		PreviousVersion: oldVersionLabel(kbRoot),
		TargetVersion:   newM.Version,
		BinaryPath:      res.BinaryPath,
		BackedUp:        map[string]string{},
		Modes:           map[string]uint32{},
	}
	recordBackup := func(rel string) error {
		if backupRoot == "" {
			backupRoot = nextBackup()
			res.BackupDir, _ = filepath.Rel(kbRoot, backupRoot)
		}
		hash, mode, err := backupFileWithMeta(kbRoot, backupRoot, rel)
		if err != nil {
			return err
		}
		bm.BackedUp[rel] = hash
		bm.Modes[rel] = uint32(mode)
		return nil
	}
	for _, rel := range res.Replaced {
		if _, exists := diskHash(rel); !exists {
			bm.Added = append(bm.Added, rel)
			continue
		}
		if err := recordBackup(rel); err != nil {
			return res, err
		}
	}
	for _, rel := range res.Removed {
		if err := recordBackup(rel); err != nil {
			return res, err
		}
	}
	if _, err := os.Stat(filepath.Join(kbRoot, "manifests", "product.json")); err == nil {
		if err := recordBackup("manifests/product.json"); err != nil {
			return res, err
		}
	} else {
		bm.Added = append(bm.Added, "manifests/product.json")
	}
	if res.BinaryNew {
		if _, exists := diskHash(res.BinaryPath); exists {
			if err := recordBackup(res.BinaryPath); err != nil {
				return res, err
			}
		} else {
			bm.Added = append(bm.Added, res.BinaryPath)
		}
	}
	// Persist the backup manifest and latest pointer before mutating
	// any target file so a partial update can still roll back.
	if backupRoot != "" {
		slices.Sort(bm.Added)
		manifestBytes, err := json.MarshalIndent(bm, "", "  ")
		if err != nil {
			return res, err
		}
		if err := atomicWrite(filepath.Join(backupRoot, "backup.json"), append(manifestBytes, '\n'), 0o644); err != nil {
			return res, err
		}
		latestName := filepath.Base(backupRoot)
		if err := atomicWrite(filepath.Join(kbRoot, "_pylos-backup", "latest"), []byte(latestName+"\n"), 0o644); err != nil {
			return res, err
		}
	}

	for _, rel := range res.Replaced {
		dst := filepath.Join(kbRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return res, err
		}
		srcPath := filepath.Join(stagedDir, filepath.FromSlash(rel))
		src, err := os.ReadFile(srcPath)
		if err != nil {
			return res, err
		}
		// Keep the staged file's permission bits: the example plugins
		// ship executable and a rebuild at 0644 breaks their dispatch.
		mode := os.FileMode(0o644)
		if info, err := os.Stat(srcPath); err == nil {
			mode = info.Mode().Perm()
		}
		if err := atomicWrite(dst, src, mode); err != nil {
			return res, err
		}
	}
	for _, rel := range res.Drifted {
		dst := filepath.Join(kbRoot, filepath.FromSlash(rel)+".pylos-new")
		src, err := os.ReadFile(filepath.Join(stagedDir, filepath.FromSlash(rel)))
		if err != nil {
			return res, err
		}
		if err := os.WriteFile(dst, src, 0o644); err != nil {
			return res, err
		}
	}
	for _, rel := range res.Removed {
		if err := os.Remove(filepath.Join(kbRoot, filepath.FromSlash(rel))); err != nil && !os.IsNotExist(err) {
			return res, err
		}
	}

	// The new manifest is the new truth: write it so the next update
	// compares against the hashes actually installed, not the ones
	// from the release two hops ago.
	if err := atomicWrite(filepath.Join(kbRoot, "manifests", "product.json"), stagedData, 0o644); err != nil {
		return res, err
	}

	// The binary goes last: everything else must be in place before
	// the tool that will run the next update is swapped.
	if res.BinaryNew {
		binName := "pylos"
		if runtime.GOOS == "windows" {
			binName = "pylos.exe"
		}
		bin, err := os.ReadFile(filepath.Join(stagedDir, "bin", binName))
		if err != nil {
			return res, err
		}
		dst := filepath.Join(kbRoot, "bin", binName)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return res, err
		}
		if err := atomicWrite(dst+".pylos-new", bin, 0o755); err != nil {
			return res, err
		}
		if err := os.Rename(dst+".pylos-new", dst); err != nil {
			return res, err
		}
	}
	return res, nil
}

// SelfUpdateRollback restores product files and the pylos binary from
// the latest _pylos-backup manifest, deleting files added by the
// update. Fails closed when the backup or its hashes are missing or
// corrupt.
func SelfUpdateRollback(kbRoot string, dryRun bool) (RollbackResult, error) {
	var res RollbackResult
	res.DryRun = dryRun

	latestBytes, err := os.ReadFile(filepath.Join(kbRoot, "_pylos-backup", "latest"))
	if err != nil {
		return res, fmt.Errorf("no self-update backup available: %w", err)
	}
	latestName := strings.TrimSpace(string(latestBytes))
	if unsafeManifestPath(latestName) || strings.Contains(latestName, "/") {
		return res, fmt.Errorf("corrupt backup pointer %q", latestName)
	}
	backupRoot := filepath.Join(kbRoot, "_pylos-backup", latestName)
	res.BackupDir = filepath.ToSlash(filepath.Join("_pylos-backup", latestName))

	manifestBytes, err := os.ReadFile(filepath.Join(backupRoot, "backup.json"))
	if err != nil {
		return res, fmt.Errorf("missing backup manifest: %w", err)
	}
	var bm backupManifest
	if err := json.Unmarshal(manifestBytes, &bm); err != nil {
		return res, fmt.Errorf("corrupt backup manifest: %w", err)
	}
	if len(bm.BackedUp) == 0 && len(bm.Added) == 0 {
		return res, fmt.Errorf("empty backup manifest")
	}
	if bm.BinaryPath != "" && bm.BinaryPath != "bin/pylos" && bm.BinaryPath != "bin/pylos.exe" {
		return res, fmt.Errorf("unsafe backup binary path %q", bm.BinaryPath)
	}
	res.Version = bm.PreviousVersion
	res.BinaryPath = bm.BinaryPath

	for _, rel := range slices.Sorted(maps.Keys(bm.BackedUp)) {
		if unsafeManifestPath(rel) || (!stagedKeyAcceptable(rel) && rel != bm.BinaryPath) {
			return res, fmt.Errorf("unsafe backup path %q", rel)
		}
		p := filepath.Join(backupRoot, filepath.FromSlash(rel))
		st, err := os.Lstat(p)
		if err != nil || !st.Mode().IsRegular() {
			return res, fmt.Errorf("missing backup file %s", rel)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return res, fmt.Errorf("read backup file %s: %w", rel, err)
		}
		if sha256Hex(data) != bm.BackedUp[rel] {
			return res, fmt.Errorf("backup file %s failed sha256 verification", rel)
		}
		if rel == bm.BinaryPath && bm.BinaryPath != "" {
			res.BinaryRestored = true
		} else {
			res.Restored = append(res.Restored, rel)
		}
	}
	for _, rel := range bm.Added {
		if unsafeManifestPath(rel) || (!stagedKeyAcceptable(rel) && rel != bm.BinaryPath) {
			return res, fmt.Errorf("unsafe added path %q", rel)
		}
		if isUserCompanion(rel) {
			// User domain from the moment it lands: a companion the
			// update created and the user then filled must survive
			// rollback with its content.
			continue
		}
		res.Removed = append(res.Removed, rel)
	}
	slices.Sort(res.Removed)

	if dryRun {
		return res, nil
	}

	for _, rel := range res.Restored {
		src := filepath.Join(backupRoot, filepath.FromSlash(rel))
		data, err := os.ReadFile(src)
		if err != nil {
			return res, err
		}
		dst := filepath.Join(kbRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return res, err
		}
		mode := os.FileMode(0o644)
		if m, ok := bm.Modes[rel]; ok && m != 0 {
			mode = os.FileMode(m)
		}
		if err := atomicWrite(dst, data, mode); err != nil {
			return res, err
		}
	}
	for _, rel := range res.Removed {
		if err := os.Remove(filepath.Join(kbRoot, filepath.FromSlash(rel))); err != nil && !os.IsNotExist(err) {
			return res, err
		}
	}
	if res.BinaryRestored {
		src := filepath.Join(backupRoot, filepath.FromSlash(bm.BinaryPath))
		bin, err := os.ReadFile(src)
		if err != nil {
			return res, err
		}
		dst := filepath.Join(kbRoot, filepath.FromSlash(bm.BinaryPath))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return res, err
		}
		if err := atomicWrite(dst+".pylos-new", bin, 0o755); err != nil {
			return res, err
		}
		if err := os.Rename(dst+".pylos-new", dst); err != nil {
			return res, err
		}
	}
	_ = os.Remove(filepath.Join(kbRoot, "_pylos-backup", "latest"))
	return res, nil
}

// isShippedAgentsGuide reports whether rel names an agents guide a
// release actually ships: the root guide, the bin/ and extensions/
// guides, or a doc-zone guide. A guide-shaped path in any other
// directory is user territory and keeps the drift path.
func isShippedAgentsGuide(rel string) bool {
	if rel == "AGENTS.md" || rel == "bin/AGENTS.md" || rel == "extensions/AGENTS.md" {
		return true
	}
	for _, z := range docZones {
		if rel == z+"/AGENTS.md" {
			return true
		}
	}
	return false
}

func oldVersionLabel(kbRoot string) string {
	data, err := os.ReadFile(filepath.Join(kbRoot, "manifests", "product.json"))
	if err == nil {
		var m stagedManifest
		if json.Unmarshal(data, &m) == nil && m.Version != "" {
			return m.Version
		}
	}
	return "unknown"
}

func backupFileWithMeta(kbRoot, backupRoot, rel string) (string, os.FileMode, error) {
	src := filepath.Join(kbRoot, filepath.FromSlash(rel))
	data, err := os.ReadFile(src)
	if err != nil {
		return "", 0, err
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(src); err == nil {
		mode = info.Mode().Perm()
	}
	dst := filepath.Join(backupRoot, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", 0, err
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		return "", 0, err
	}
	return sha256Hex(data), mode, nil
}

func atomicWrite(dst string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".pylos-update-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, mode); err != nil {
		return err
	}
	return os.Rename(name, dst)
}

// unsafeManifestPath reports a release-manifest key that must never
// be joined onto the KB root: absolute paths, parent or current
// segments, Windows drive forms, and backslashes can all escape or
// dodge the shape rules.
func unsafeManifestPath(rel string) bool {
	if rel == "" || strings.Contains(rel, "\\") {
		return true
	}
	clean := filepath.FromSlash(rel)
	if filepath.IsAbs(clean) || windowsDriveRe.MatchString(clean) {
		return true
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "." || seg == ".." || seg == "" {
			return true
		}
	}
	return false
}

// shapeDeniedTops are top-level directories a shape-only match may
// never write into. Ledger and updater infrastructure lives there.
// The filename pin (AGENTS.md, .gitkeep) plus this set is what keeps
// ledger state unclaimable; names are matched lower-cased so
// case-insensitive filesystems cannot dodge the set.
var shapeDeniedTops = map[string]bool{
	"manifests":     true,
	"bin":           true,
	"extensions":    true,
	"_pylos-backup": true,
}

// unreadableSentinel stands in for a hash diskHash could not take
// (a directory, a permission wall). It is chosen to never equal the
// empty string or any hex digest, so it can never match an
// unrecorded key or a recorded release hash.
const unreadableSentinel = "?unreadable"

// stagedShapeAcceptable reports whether a key passes the growth
// shapes alone: a zone guide or an archive keeper outside the
// infrastructure tops. It knows nothing about the compiled layer,
// which is what the release-side tripwire asserts against.
func stagedShapeAcceptable(rel string) bool {
	if unsafeManifestPath(rel) {
		return false
	}
	parts := strings.Split(rel, "/")
	top := strings.ToLower(parts[0])
	if shapeDeniedTops[top] || strings.HasPrefix(top, ".") {
		return false
	}
	if len(parts) == 2 && (parts[1] == "AGENTS.md" || parts[1] == "AGENTS.custom.md") {
		return true
	}
	return len(parts) == 3 && parts[2] == ".gitkeep"
}

// stagedKeyAcceptable judges a staged manifest key: known product
// paths stay on the fast path; unknown keys must pass the growth
// shapes. Releases grow the layer (a new zone ships), so the running
// binary cannot hold the full allowlist. A wrong structural match
// still degrades to the drift backstop: an existing file with
// foreign content is never replaced outside --force over known
// paths, and an unrecorded file drift-keeps as .pylos-new.
func stagedKeyAcceptable(rel string) bool {
	if unsafeManifestPath(rel) {
		return false
	}
	if productOwnedPath(rel) {
		return true
	}
	return stagedShapeAcceptable(rel)
}
