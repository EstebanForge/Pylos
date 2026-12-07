// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package install

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var agentGuidanceFiles = []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md"}

// AgentsResult reports what EnsureAgentsGuidance did in the parent directory.
type AgentsResult struct {
	Path     string
	Created  bool
	Appended bool
	Skipped  bool
}

// AgentsGuidanceSnippet returns the minimal context pointer for a ledger directory name.
func AgentsGuidanceSnippet(ledgerName string) string {
	return fmt.Sprintf(
		"## Pylos\n\n`./%s/` is this project's Deterministic Architecture Record (map, plans, decisions, quirks, contracts). Read `./%s/AGENTS.md` before editing code, planning changes, or recording decisions. Run `./%s/bin/pylos skill first-time-setup` on a fresh ledger, or `./%s/bin/pylos skill general-usage` for daily work.\n",
		ledgerName,
		ledgerName,
		ledgerName,
		ledgerName,
	)
}

// EnsureAgentsGuidance creates AGENTS.md in the parent of kbRoot if none of
// AGENTS.md, CLAUDE.md, or GEMINI.md exist, or non-destructively appends the
// Pylos context pointer to the first existing file found.
func EnsureAgentsGuidance(kbRoot string) (AgentsResult, error) {
	var res AgentsResult

	absKB, err := filepath.Abs(kbRoot)
	if err != nil {
		return res, err
	}
	parentDir := filepath.Dir(absKB)
	ledgerName := filepath.Base(absKB)
	if parentDir == absKB || ledgerName == "." || ledgerName == "" {
		return res, fmt.Errorf("cannot resolve parent directory for %q", kbRoot)
	}

	var target string
	for _, name := range agentGuidanceFiles {
		candidate := filepath.Join(parentDir, name)
		info, statErr := os.Lstat(candidate)
		if statErr != nil {
			if os.IsNotExist(statErr) {
				continue
			}
			return res, statErr
		}
		if info.IsDir() {
			continue
		}
		target = candidate
		break
	}

	snippet := AgentsGuidanceSnippet(ledgerName)
	if target == "" {
		target = filepath.Join(parentDir, "AGENTS.md")
		if err := os.WriteFile(target, []byte(snippet), 0o644); err != nil {
			return res, err
		}
		res.Path = target
		res.Created = true
		return res, nil
	}

	existing, err := os.ReadFile(target)
	if err != nil {
		return res, err
	}
	content := string(existing)
	if strings.Contains(content, ledgerName+"/AGENTS.md") {
		res.Path = target
		res.Skipped = true
		return res, nil
	}

	var sep string
	switch {
	case len(content) == 0, strings.HasSuffix(content, "\n\n"):
		sep = ""
	case strings.HasSuffix(content, "\n"):
		sep = "\n"
	default:
		sep = "\n\n"
	}

	f, err := os.OpenFile(target, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return res, err
	}
	defer f.Close()

	if _, err := f.WriteString(sep + snippet); err != nil {
		return res, err
	}
	res.Path = target
	res.Appended = true
	return res, nil
}
