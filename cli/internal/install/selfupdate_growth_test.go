// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package install

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Releases grow the product layer (stories/ shipped in 1.3.0 while
// installed binaries knew nothing of it). The running binary cannot
// hold the full allowlist, so staged keys are judged by shape: zone
// guides and archive keepers apply, ledger state refuses. These tests
// pin that growth contract.

// stagedGrowthRelease materializes a full staged release that carries
// a zone the installed spec has never shipped, plus the manifest keys
// for it. BuildProductManifest cannot emit those keys (its zone list
// is compiled), so they are added to the manifest by hand, exactly
// what a newer release binary would produce.
func stagedGrowthRelease(t *testing.T, dir, version string) {
	t.Helper()
	buildStaged(t, dir, version, func(d string) {
		write(t, filepath.Join(d, "mdps", "AGENTS.md"), "# mdps\n")
		write(t, filepath.Join(d, "mdps", "archive", ".gitkeep"), "")
		// A changed product file gives the rollback test something
		// that must come back.
		write(t, filepath.Join(d, "quirks", "AGENTS.md"), "# quirks v2\n")
	})
	manifestPath := filepath.Join(dir, "manifests", "product.json")
	m, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var pm ProductManifest
	if err := json.Unmarshal(m, &pm); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"mdps/AGENTS.md", "mdps/archive/.gitkeep"} {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		pm.Files[rel] = sha256Hex(data)
	}
	out, err := json.Marshal(pm)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSelfUpdateRefusesLedgerStateKeys: shape alone never claims
// ledger state. These keys must hard-fail before anything moves, and
// the ledger must be byte-identical after the refusal.
func TestSelfUpdateRefusesLedgerStateKeys(t *testing.T) {
	for _, rel := range []string{
		"manifests/pylos.yaml",
		"manifests/baseline.json",
		"manifests/ratchet.json",
		"manifests/extensions.json",
		"manifests/packages.json",
		// AGENTS.custom.md used to sit on this list as pure ledger
		// state; it now ships as a create-once companion and its
		// protection is the updater carve-out instead of the refusal.
		// But the companion name grants nothing: only the shipped
		// paths are companions, so a companion-shaped key anywhere
		// else is still ledger state.
		".git/AGENTS.custom.md",
		"manifests/AGENTS.custom.md",
		".githooks/AGENTS.custom.md",
		"_pylos-backup/1.0.0/AGENTS.custom.md",
		"a/b/AGENTS.custom.md",
		"plans/mine.md",
		"decisions/adr-0001.md",
		"bin/pylos-linux-amd64",
	} {
		t.Run(rel, func(t *testing.T) {
			kb, staged := t.TempDir(), t.TempDir()
			buildInstalled(t, kb, "1.0.0")
			before, err := os.ReadFile(filepath.Join(kb, "manifests", "product.json"))
			if err != nil {
				t.Fatal(err)
			}
			sha := stagedFile(t, staged, rel, "hostile\n")
			writeStagedManifest(t, staged, "9.9.9", map[string]string{rel: sha}, nil)

			if _, err := SelfUpdate(kb, staged, false, false); err == nil || !strings.Contains(err.Error(), "outside the product layer") {
				t.Fatalf("ledger state key %s must be rejected, got: %v", rel, err)
			}
			requireNoFile(t, kb, rel)
			after, err := os.ReadFile(filepath.Join(kb, "manifests", "product.json"))
			if err != nil {
				t.Fatal(err)
			}
			if string(before) != string(after) {
				t.Errorf("a rejected release must not touch the ledger: manifests/product.json changed")
			}
		})
	}
}

// TestSelfUpdateAppliesUnshippedZone replays the 1.2.8 -> 1.3.0
// failure: a staged release carrying a zone the installed binary has
// never shipped must apply, keep the untouched layer, and swap the
// pinned binary.
func TestSelfUpdateAppliesUnshippedZone(t *testing.T) {
	kb, staged := t.TempDir(), t.TempDir()
	buildInstalled(t, kb, "1.0.0")
	stagedGrowthRelease(t, staged, "1.1.0")

	res, err := SelfUpdate(kb, staged, false, false)
	if err != nil {
		t.Fatalf("an unshipped zone must apply, got: %v", err)
	}
	for _, rel := range []string{"mdps/AGENTS.md", "mdps/archive/.gitkeep"} {
		found := false
		for _, r := range res.Replaced {
			if r == rel {
				found = true
			}
		}
		if !found {
			t.Errorf("%s not reported as replaced", rel)
		}
		if _, err := os.Stat(filepath.Join(kb, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s missing after apply: %v", rel, err)
		}
	}
	// The full staged release replaces the layer, it never deletes it.
	for _, rel := range []string{"templates/plan.md", "protocols/agent.md", "quirks/AGENTS.md"} {
		if _, err := os.Stat(filepath.Join(kb, filepath.FromSlash(rel))); err != nil {
			t.Errorf("known product file %s must survive the growth apply: %v", rel, err)
		}
	}
	for _, r := range res.Removed {
		if strings.HasPrefix(r, "mdps/") {
			t.Errorf("growth keys must not be removed: %s", r)
		}
	}
	if !res.BinaryNew {
		t.Error("the staged release pins a binary; it must be swapped")
	}
}

// TestSelfUpdateDryRunGrowth: a growth release previews the
// replacements without writing anything.
func TestSelfUpdateDryRunGrowth(t *testing.T) {
	kb, staged := t.TempDir(), t.TempDir()
	buildInstalled(t, kb, "1.0.0")
	stagedGrowthRelease(t, staged, "1.1.0")

	res, err := SelfUpdate(kb, staged, false, true)
	if err != nil {
		t.Fatalf("dry run must not fail on a growth release: %v", err)
	}
	replaced := map[string]bool{}
	for _, r := range res.Replaced {
		replaced[r] = true
	}
	for _, rel := range []string{"mdps/AGENTS.md", "mdps/archive/.gitkeep"} {
		if !replaced[rel] {
			t.Errorf("dry run must preview %s as replaced", rel)
		}
	}
	requireNoFile(t, kb, "mdps/AGENTS.md")
	requireNoFile(t, kb, "_pylos-backup/latest")
}

// TestSelfUpdateRollbackAfterGrowth: apply is not atomic, so the
// rollback path must accept the same keys apply accepted. A failed
// growth apply must not strand the ledger with a closed recovery
// path.
func TestSelfUpdateRollbackAfterGrowth(t *testing.T) {
	kb, staged := t.TempDir(), t.TempDir()
	buildInstalled(t, kb, "1.0.0")
	stagedGrowthRelease(t, staged, "1.1.0")

	if _, err := SelfUpdate(kb, staged, false, false); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if body, err := os.ReadFile(filepath.Join(kb, "quirks", "AGENTS.md")); err != nil || string(body) != "# quirks v2\n" {
		t.Fatalf("apply must land the changed product file, got %q (%v)", body, err)
	}
	rb, err := SelfUpdateRollback(kb, false)
	if err != nil {
		t.Fatalf("rollback must accept growth keys, got: %v", err)
	}
	requireNoFile(t, kb, "mdps/AGENTS.md")
	requireNoFile(t, kb, "mdps/archive/.gitkeep")
	if body, err := os.ReadFile(filepath.Join(kb, "quirks", "AGENTS.md")); err != nil || string(body) != "# quirks\n" {
		t.Fatalf("replaced product file must restore, got %q (%v)", body, err)
	}
	if body, err := os.ReadFile(filepath.Join(kb, "manifests", "product.json")); err != nil || !strings.Contains(string(body), `"1.0.0"`) {
		t.Fatalf("rollback must restore the previous manifest, got %q (%v)", body, err)
	}
	if !rb.BinaryRestored {
		t.Error("rollback must restore the swapped binary")
	}
}

// TestSelfUpdateForceKeepsShapeOnlyUserFile: --force forces known
// product paths past drift, but a file it has never shipped belongs
// to the user, whatever its name. Force must drift-keep it.
func TestSelfUpdateForceKeepsShapeOnlyUserFile(t *testing.T) {
	kb, staged := t.TempDir(), t.TempDir()
	buildInstalled(t, kb, "1.0.0")
	write(t, filepath.Join(kb, "my-notes", "AGENTS.md"), "# my notes\n")

	sha := stagedFile(t, staged, "my-notes/AGENTS.md", "# staged notes\n")
	writeStagedManifest(t, staged, "9.9.9", map[string]string{
		"my-notes/AGENTS.md": sha,
	}, nil)

	res, err := SelfUpdate(kb, staged, true, false)
	if err != nil {
		t.Fatalf("SelfUpdate: %v", err)
	}
	found := false
	for _, r := range res.Drifted {
		if r == "my-notes/AGENTS.md" {
			found = true
		}
	}
	if !found {
		t.Fatal("force must not overwrite a file the layer never shipped")
	}
	if body, err := os.ReadFile(filepath.Join(kb, "my-notes", "AGENTS.md")); err != nil || string(body) != "# my notes\n" {
		t.Fatalf("user guide must survive force, got %q (%v)", body, err)
	}
	if _, err := os.Stat(filepath.Join(kb, "my-notes", "AGENTS.md.pylos-new")); err != nil {
		t.Fatalf("staged copy must land beside the user file: %v", err)
	}
}

// TestSelfUpdateDriftKeepsUnknownZoneGuide: a structural match over a
// user directory degrades to drift, not overwrite. The user file
// stays; the staged copy lands beside it as .pylos-new.
func TestSelfUpdateDriftKeepsUnknownZoneGuide(t *testing.T) {
	kb, staged := t.TempDir(), t.TempDir()
	buildInstalled(t, kb, "1.0.0")
	write(t, filepath.Join(kb, "my-notes", "AGENTS.md"), "# my notes\n")

	sha := stagedFile(t, staged, "my-notes/AGENTS.md", "# staged notes\n")
	writeStagedManifest(t, staged, "9.9.9", map[string]string{
		"my-notes/AGENTS.md": sha,
	}, nil)

	res, err := SelfUpdate(kb, staged, false, false)
	if err != nil {
		t.Fatalf("SelfUpdate: %v", err)
	}
	found := false
	for _, r := range res.Drifted {
		if r == "my-notes/AGENTS.md" {
			found = true
		}
	}
	if !found {
		t.Fatal("the claimed user guide must drift, not replace")
	}
	if body, err := os.ReadFile(filepath.Join(kb, "my-notes", "AGENTS.md")); err != nil || string(body) != "# my notes\n" {
		t.Fatalf("user guide must survive untouched, got %q (%v)", body, err)
	}
	if _, err := os.Stat(filepath.Join(kb, "my-notes", "AGENTS.md.pylos-new")); err != nil {
		t.Fatalf("staged copy must land beside the user file: %v", err)
	}
}

// TestSelfUpdateDriftKeepsUnreadableTarget: a directory sitting at a
// claimed path is user state diskHash cannot read. It must drift, be
// reported as such, and never be overwritten or backed up as a file.
func TestSelfUpdateDriftKeepsUnreadableTarget(t *testing.T) {
	kb, staged := t.TempDir(), t.TempDir()
	buildInstalled(t, kb, "1.0.0")
	// A directory defeats ReadFile for every user, including root;
	// a chmod 000 file would not, under root.
	if err := os.MkdirAll(filepath.Join(kb, "mdps", "AGENTS.md"), 0o755); err != nil {
		t.Fatal(err)
	}

	sha := stagedFile(t, staged, "mdps/AGENTS.md", "# staged mdps\n")
	writeStagedManifest(t, staged, "9.9.9", map[string]string{
		"mdps/AGENTS.md": sha,
	}, nil)

	res, err := SelfUpdate(kb, staged, false, false)
	if err != nil {
		t.Fatalf("an unreadable target must drift, not abort: %v", err)
	}
	drifted := false
	for _, r := range res.Drifted {
		if r == "mdps/AGENTS.md" {
			drifted = true
		}
	}
	if !drifted {
		t.Fatal("an unreadable target must drift, not replace")
	}
	if st, err := os.Stat(filepath.Join(kb, "mdps", "AGENTS.md")); err != nil || !st.IsDir() {
		t.Fatalf("the directory must survive untouched: %v", err)
	}
	if _, err := os.Stat(filepath.Join(kb, "mdps", "AGENTS.md.pylos-new")); err != nil {
		t.Fatalf("staged copy must land beside the directory: %v", err)
	}
}

// TestSelfUpdateAbortsCleanlyWhenZonePathIsFile: a regular file
// where a zone directory is needed must abort before anything is
// written, leaving the ledger byte-identical. Stat classifies the
// target as unreadable, so without the pre-flight check the drift
// write would fail mid-apply with Replaced files already on disk.
func TestSelfUpdateAbortsCleanlyWhenZonePathIsFile(t *testing.T) {
	kb, staged := t.TempDir(), t.TempDir()
	buildInstalled(t, kb, "1.0.0")
	write(t, filepath.Join(kb, "mdps"), "# i am a file, not a directory\n")
	before, err := os.ReadFile(filepath.Join(kb, "manifests", "product.json"))
	if err != nil {
		t.Fatal(err)
	}

	sha := stagedFile(t, staged, "mdps/AGENTS.md", "# staged mdps\n")
	writeStagedManifest(t, staged, "9.9.9", map[string]string{
		"mdps/AGENTS.md": sha,
	}, nil)

	if _, err := SelfUpdate(kb, staged, false, false); err == nil || !strings.Contains(err.Error(), "mdps") {
		t.Fatalf("a file blocking a zone directory must abort naming the path, got: %v", err)
	}
	after, err := os.ReadFile(filepath.Join(kb, "manifests", "product.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("an aborted apply must not touch the ledger")
	}
	if body, err := os.ReadFile(filepath.Join(kb, "mdps")); err != nil || string(body) != "# i am a file, not a directory\n" {
		t.Fatalf("the blocking file must survive, got %q (%v)", body, err)
	}
	requireNoFile(t, kb, "_pylos-backup/latest")
}

// TestSelfUpdateAbortsCleanlyWhenKnownPathIsDir: force over a
// directory sitting at a known product path fails closed before any
// mutation, leaving no partial backup behind.
func TestSelfUpdateAbortsCleanlyWhenKnownPathIsDir(t *testing.T) {
	kb, staged := t.TempDir(), t.TempDir()
	buildInstalled(t, kb, "1.0.0")
	if err := os.Remove(filepath.Join(kb, "quirks", "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(kb, "quirks", "AGENTS.md"), 0o755); err != nil {
		t.Fatal(err)
	}

	sha := stagedFile(t, staged, "quirks/AGENTS.md", "# staged quirks\n")
	writeStagedManifest(t, staged, "9.9.9", map[string]string{
		"quirks/AGENTS.md": sha,
	}, nil)

	if _, err := SelfUpdate(kb, staged, true, false); err == nil {
		t.Fatal("force over a directory at a known path must fail closed")
	}
	if st, err := os.Stat(filepath.Join(kb, "quirks", "AGENTS.md")); err != nil || !st.IsDir() {
		t.Fatalf("the directory must survive: %v", err)
	}
	if _, err := os.Stat(filepath.Join(kb, "_pylos-backup")); !os.IsNotExist(err) {
		t.Error("no backup may be created for an aborted apply")
	}
}

// TestStagedKeyAcceptableShapeTable pins the shape contract directly,
// including the segment traps a plain string split would let through.
func TestStagedKeyAcceptableShapeTable(t *testing.T) {
	accept := []string{
		"stories/AGENTS.md",           // growth zone guide
		"stories/archive/.gitkeep",    // growth keeper
		"mdps/AGENTS.md",              // unknown zone
		"templates/plan.md",           // known tree, fast path
		"AGENTS.md",                   // known exact file
		"extensions/_examples/x/keep", // known tree
	}
	refuse := []string{
		"manifests/pylos.yaml",    // ledger knobs
		"manifests/AGENTS.md",     // infra guide, not product
		"bin/x/.gitkeep",          // bin is not zone-shaped
		"extensions/e/.gitkeep",   // user extension dirs are not zone-shaped
		"_pylos-backup/AGENTS.md", // updater state
		".git/AGENTS.md",          // dot dirs are never zones
		"./AGENTS.md",             // . segment must not pass the depth rule
		"./x/.gitkeep",
		"a/./b/.gitkeep",
		"x/.gitkeep",                        // 2-segment keeper: not a shape
		"a/b/c/.gitkeep",                    // 4-segment keeper: not a shape
		"plans/mine.md",                     // zone content
		"x/agents.md",                       // exact name only
		"AGENTS.md/extra",                   // trailing segments
		"a/",                                // empty segment
		"/AGENTS.md",                        // absolute
		"a\\b/AGENTS.md",                    // backslash
		"C:/x/AGENTS.md",                    // windows drive
		"templates/../manifests/pylos.yaml", // traversal must fail on its own
	}
	for _, rel := range accept {
		if !stagedKeyAcceptable(rel) {
			t.Errorf("stagedKeyAcceptable(%q) = false, want true", rel)
		}
	}
	for _, rel := range refuse {
		if stagedKeyAcceptable(rel) {
			t.Errorf("stagedKeyAcceptable(%q) = true, want false", rel)
		}
	}
	for _, rel := range []string{"Manifests/AGENTS.md", "BIN/x/.gitkeep", "_PYLOS-BACKUP/AGENTS.md"} {
		if stagedShapeAcceptable(rel) {
			t.Errorf("stagedShapeAcceptable(%q) = true on a case variant, want false", rel)
		}
	}
}

// TestBuildProductManifestKeysSatisfyShape: a release-side tripwire.
// Every manifest key outside the exact files and product trees must
// pass the growth shapes on its own, so a future keeper or zone
// layout change fails here, in the dev checkout, instead of failing
// self-update on an old installed binary. The negative probes prove
// the check can fail.
func TestBuildProductManifestKeysSatisfyShape(t *testing.T) {
	root := t.TempDir()
	writeProductTree(t, root)
	m, err := BuildProductManifest(root, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	inTree := func(rel string) bool {
		for _, tr := range productTrees {
			if strings.HasPrefix(rel, tr+"/") {
				return true
			}
		}
		return false
	}
	checked := 0
	for rel := range m.Files {
		if rel == "manifests/product.json" || slices.Contains(productExactFiles, rel) || inTree(rel) {
			continue
		}
		if !stagedShapeAcceptable(rel) {
			t.Errorf("release key %q fails the growth shapes; an older binary would reject it; extend the shapes with the layer change", rel)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("the tripwire checked nothing; the layer shape drifted")
	}
	for _, bad := range []string{"extensions/archive/.gitkeep", "bin/zones/AGENTS.md", "manifests/newzone/AGENTS.md"} {
		if stagedShapeAcceptable(bad) {
			t.Errorf("stagedShapeAcceptable(%q) = true, want false", bad)
		}
	}
}
