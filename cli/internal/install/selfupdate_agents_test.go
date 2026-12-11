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
