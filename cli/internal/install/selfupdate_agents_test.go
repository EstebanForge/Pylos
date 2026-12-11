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

// Agents guides are product domain: a user-modified AGENTS.md never
// holds the release hostage as drift. The shipped copy always lands
// at the real path; the backup keeps the user's content recoverable
// and rollback can restore it.
func TestSelfUpdateAgentsGuidesAlwaysReplace(t *testing.T) {
	kb := t.TempDir()
	buildInstalled(t, kb, "1.0.0")
	userTop := "# my local rules\n"
	userZone := "# my plan rules\n"
	write(t, filepath.Join(kb, "AGENTS.md"), userTop)
	write(t, filepath.Join(kb, "plans", "AGENTS.md"), userZone)
	staged := t.TempDir()
	shippedTop := "# shipped rules v2\n"
	shippedZone := "# shipped plan rules v2\n"
	buildStaged(t, staged, "1.1.0", func(dir string) {
		write(t, filepath.Join(dir, "AGENTS.md"), shippedTop)
		write(t, filepath.Join(dir, "plans", "AGENTS.md"), shippedZone)
	})

	res, err := SelfUpdate(kb, staged, false, false)
	if err != nil {
		t.Fatalf("SelfUpdate: %v", err)
	}
	for _, tc := range []struct{ rel, want string }{
		{"AGENTS.md", shippedTop},
		{"plans/AGENTS.md", shippedZone},
	} {
		if !slices.Contains(res.Replaced, tc.rel) {
			t.Errorf("Replaced missing %s (got %v)", tc.rel, res.Replaced)
		}
		if slices.Contains(res.Drifted, tc.rel) {
			t.Errorf("Drifted holds %s; agents guides never drift", tc.rel)
		}
		if got := readInstalled(t, kb, tc.rel); got != tc.want {
			t.Errorf("%s = %q, want shipped content %q", tc.rel, got, tc.want)
		}
		if _, err := os.Lstat(filepath.Join(kb, filepath.FromSlash(tc.rel)+".pylos-new")); !os.IsNotExist(err) {
			t.Errorf("%s must not keep a .pylos-new copy", tc.rel)
		}
	}

	// The user's edits survive in the backup, and rollback restores
	// them.
	latest := strings.TrimSpace(readInstalled(t, kb, filepath.Join("_pylos-backup", "latest")))
	bmBytes := readInstalled(t, kb, filepath.Join("_pylos-backup", latest, "backup.json"))
	var bm backupManifest
	if err := json.Unmarshal([]byte(bmBytes), &bm); err != nil {
		t.Fatalf("backup.json: %v", err)
	}
	if got := bm.BackedUp["AGENTS.md"]; got != sha256Hex([]byte(userTop)) {
		t.Errorf("backup hash for AGENTS.md = %s, want the user edit's hash", got)
	}
	rolled, err := SelfUpdateRollback(kb, false)
	if err != nil {
		t.Fatalf("SelfUpdateRollback: %v", err)
	}
	for _, rel := range []string{"AGENTS.md", "plans/AGENTS.md"} {
		if !slices.Contains(rolled.Restored, rel) {
			t.Errorf("rollback Restored missing %s (got %v)", rel, rolled.Restored)
		}
	}
	if got := readInstalled(t, kb, "AGENTS.md"); got != userTop {
		t.Errorf("rollback AGENTS.md = %q, want the user edit back", got)
	}
}

// A dry run reports the same classification the apply will make, so
// users can see agents-guide replacement before it happens.
func TestSelfUpdateAgentsGuidesDryRunClassifiesReplace(t *testing.T) {
	kb := t.TempDir()
	buildInstalled(t, kb, "1.0.0")
	write(t, filepath.Join(kb, "AGENTS.md"), "# my local rules\n")
	staged := t.TempDir()
	buildStaged(t, staged, "1.1.0", func(dir string) {
		write(t, filepath.Join(dir, "AGENTS.md"), "# shipped rules v2\n")
	})
	res, err := SelfUpdate(kb, staged, false, true)
	if err != nil {
		t.Fatalf("SelfUpdate dry run: %v", err)
	}
	if !slices.Contains(res.Replaced, "AGENTS.md") {
		t.Errorf("dry-run Replaced missing AGENTS.md (got %v)", res.Replaced)
	}
	if slices.Contains(res.Drifted, "AGENTS.md") {
		t.Errorf("dry-run Drifted holds AGENTS.md")
	}
}

// TestSelfUpdateCompanionIsCreateOnce: AGENTS.custom.md ships out of
// the box, but from the moment it exists it is user domain. The
// updater never rewrites, drifts, or backs up an existing companion,
// whatever the release carries for it.
func TestSelfUpdateCompanionIsCreateOnce(t *testing.T) {
	kb, staged := t.TempDir(), t.TempDir()
	buildInstalled(t, kb, "1.0.0")
	userFill := "# my custom rules\n"
	write(t, filepath.Join(kb, "AGENTS.custom.md"), userFill)
	buildStaged(t, staged, "1.1.0", func(dir string) {
		write(t, filepath.Join(dir, "AGENTS.md"), "# shipped rules v2\n")
		// Upstream changed the companion too: still not a reason to
		// touch the user's copy.
		write(t, filepath.Join(dir, "AGENTS.custom.md"), "# companion v2\n")
	})

	res, err := SelfUpdate(kb, staged, false, false)
	if err != nil {
		t.Fatalf("SelfUpdate: %v", err)
	}
	for _, list := range [][]string{res.Replaced, res.Drifted} {
		if slices.Contains(list, "AGENTS.custom.md") {
			t.Errorf("an existing companion must appear in no write list, got Replaced=%v Drifted=%v", res.Replaced, res.Drifted)
		}
	}
	if len(res.Drifted) != 0 {
		t.Errorf("Drifted = %v; a filled companion must not report drift", res.Drifted)
	}
	if got := readInstalled(t, kb, "AGENTS.custom.md"); got != userFill {
		t.Errorf("companion = %q, want the user content untouched", got)
	}
	if _, err := os.Lstat(filepath.Join(kb, "AGENTS.custom.md.pylos-new")); !os.IsNotExist(err) {
		t.Error("the staged companion must not land as .pylos-new beside the user copy")
	}
	latest := strings.TrimSpace(readInstalled(t, kb, filepath.Join("_pylos-backup", "latest")))
	var bm backupManifest
	if err := json.Unmarshal([]byte(readInstalled(t, kb, filepath.Join("_pylos-backup", latest, "backup.json"))), &bm); err != nil {
		t.Fatalf("backup.json: %v", err)
	}
	if _, backed := bm.BackedUp["AGENTS.custom.md"]; backed {
		t.Error("the companion must not be backed up; the updater never read it")
	}
}

// TestSelfUpdateNewZoneCompanionCreatedAndSurvivesRollback: a release
// that ships a new zone lands its guide and its companion. Rollback
// removes the added guide but never deletes the companion, whatever
// the user wrote into it after the update.
func TestSelfUpdateNewZoneCompanionCreatedAndSurvivesRollback(t *testing.T) {
	kb, staged := t.TempDir(), t.TempDir()
	buildInstalled(t, kb, "1.0.0")
	guideSHA := stagedFile(t, staged, "newzone/AGENTS.md", "# newzone guide\n")
	companionSHA := stagedFile(t, staged, "newzone/AGENTS.custom.md", "")
	writeStagedManifest(t, staged, "1.1.0", map[string]string{
		"newzone/AGENTS.md":        guideSHA,
		"newzone/AGENTS.custom.md": companionSHA,
	}, nil)

	res, err := SelfUpdate(kb, staged, false, false)
	if err != nil {
		t.Fatalf("SelfUpdate: %v", err)
	}
	for _, rel := range []string{"newzone/AGENTS.md", "newzone/AGENTS.custom.md"} {
		if !slices.Contains(res.Replaced, rel) {
			t.Fatalf("Replaced missing %s (got %v)", rel, res.Replaced)
		}
	}
	if got := readInstalled(t, kb, "newzone/AGENTS.custom.md"); got != "" {
		t.Fatalf("new-zone companion = %q, want empty", got)
	}

	userFill := "my newzone notes\n"
	write(t, filepath.Join(kb, "newzone", "AGENTS.custom.md"), userFill)
	rolled, err := SelfUpdateRollback(kb, false)
	if err != nil {
		t.Fatalf("SelfUpdateRollback: %v", err)
	}
	if !slices.Contains(rolled.Removed, "newzone/AGENTS.md") {
		t.Errorf("rollback Removed missing newzone/AGENTS.md (got %v)", rolled.Removed)
	}
	if slices.Contains(rolled.Removed, "newzone/AGENTS.custom.md") {
		t.Error("rollback must never delete a companion")
	}
	if _, err := os.Stat(filepath.Join(kb, "newzone", "AGENTS.md")); !os.IsNotExist(err) {
		t.Error("the added guide must be gone after rollback")
	}
	if got := readInstalled(t, kb, "newzone/AGENTS.custom.md"); got != userFill {
		t.Errorf("companion = %q, want the user content intact", got)
	}
}

// TestSelfUpdateSymlinkedGuideDrifts: a guide the user replaced with
// a symlink is user state, not a stale guide. It drift-keeps like a
// directory would; the update must never destroy the link.
func TestSelfUpdateSymlinkedGuideDrifts(t *testing.T) {
	kb, staged := t.TempDir(), t.TempDir()
	buildInstalled(t, kb, "1.0.0")
	write(t, filepath.Join(kb, "my-link-target.md"), "# target\n")
	if err := os.Remove(filepath.Join(kb, "plans", "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(kb, "my-link-target.md"), filepath.Join(kb, "plans", "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	buildStaged(t, staged, "1.1.0", func(dir string) {
		write(t, filepath.Join(dir, "plans", "AGENTS.md"), "# shipped plans v2\n")
	})

	res, err := SelfUpdate(kb, staged, false, false)
	if err != nil {
		t.Fatalf("SelfUpdate: %v", err)
	}
	if !slices.Contains(res.Drifted, "plans/AGENTS.md") {
		t.Fatalf("Drifted = %v; a symlinked guide must drift, not replace", res.Drifted)
	}
	st, err := os.Lstat(filepath.Join(kb, "plans", "AGENTS.md"))
	if err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the symlink must survive the update")
	}
	if body, err := os.ReadFile(filepath.Join(kb, "plans", "AGENTS.md")); err != nil || string(body) != "# target\n" {
		t.Errorf("the link target must be untouched, got %q (%v)", body, err)
	}
	if body, err := os.ReadFile(filepath.Join(kb, "plans", "AGENTS.md.pylos-new")); err != nil || string(body) != "# shipped plans v2\n" {
		t.Errorf("the staged guide must land as .pylos-new, got %q (%v)", body, err)
	}
}

// TestSelfUpdateCompanionEdgeCases: the create-once contract holds
// for every shape a companion can take on disk, and for a release
// that stops shipping it.
func TestSelfUpdateCompanionEdgeCases(t *testing.T) {
	t.Run("directory at the companion path is skipped", func(t *testing.T) {
		kb, staged := t.TempDir(), t.TempDir()
		buildInstalled(t, kb, "1.0.0")
		if err := os.Remove(filepath.Join(kb, "plans", "AGENTS.custom.md")); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(kb, "plans", "AGENTS.custom.md"), 0o755); err != nil {
			t.Fatal(err)
		}
		buildStaged(t, staged, "1.1.0", func(dir string) {
			write(t, filepath.Join(dir, "AGENTS.md"), "# shipped rules v2\n")
		})
		res, err := SelfUpdate(kb, staged, false, false)
		if err != nil {
			t.Fatalf("SelfUpdate: %v", err)
		}
		for _, list := range [][]string{res.Replaced, res.Drifted} {
			if slices.Contains(list, "plans/AGENTS.custom.md") {
				t.Errorf("companion directory must appear in no write list, got Replaced=%v Drifted=%v", res.Replaced, res.Drifted)
			}
		}
		if st, err := os.Stat(filepath.Join(kb, "plans", "AGENTS.custom.md")); err != nil || !st.IsDir() {
			t.Error("the companion directory must survive untouched")
		}
	})

	t.Run("force aborts on a directory at a guide path", func(t *testing.T) {
		kb, staged := t.TempDir(), t.TempDir()
		buildInstalled(t, kb, "1.0.0")
		if err := os.Remove(filepath.Join(kb, "plans", "AGENTS.md")); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(kb, "plans", "AGENTS.md"), 0o755); err != nil {
			t.Fatal(err)
		}
		buildStaged(t, staged, "1.1.0", nil)
		if _, err := SelfUpdate(kb, staged, true, false); err == nil || !strings.Contains(err.Error(), "the path is a directory") {
			t.Fatalf("force at a directory guide path must abort in pre-flight, got: %v", err)
		}
	})

	t.Run("companion dropped from a release survives", func(t *testing.T) {
		kb, staged := t.TempDir(), t.TempDir()
		buildInstalled(t, kb, "1.0.0")
		// Staged 1.1.0 without the plans companion: build the full tree,
		// then drop the key from the release manifest so the installed
		// copy looks dropped. Pristine on disk, so the removal loop
		// would delete it if the create-once contract did not hold there
		// too.
		buildStaged(t, staged, "1.1.0", nil)
		mpath := filepath.Join(staged, "manifests", "product.json")
		var sm stagedManifest
		if err := json.Unmarshal([]byte(readInstalled(t, staged, "manifests/product.json")), &sm); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(staged, "plans", "AGENTS.custom.md")); err != nil {
			t.Fatal(err)
		}
		delete(sm.Files, "plans/AGENTS.custom.md")
		data, err := json.Marshal(sm)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(mpath, data, 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := SelfUpdate(kb, staged, false, false)
		if err != nil {
			t.Fatalf("SelfUpdate: %v", err)
		}
		if slices.Contains(res.Removed, "plans/AGENTS.custom.md") {
			t.Error("a dropped companion must never be deleted")
		}
		if _, err := os.Stat(filepath.Join(kb, "plans", "AGENTS.custom.md")); err != nil {
			t.Errorf("the dropped companion must stay on disk: %v", err)
		}
	})
}
