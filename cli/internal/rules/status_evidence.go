// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/estebanforge/pylos/cli/internal/report"
	"github.com/estebanforge/pylos/cli/internal/resolve"
)

// statusEvidenceFindings evaluates the closing obligations a document
// owes in the given status. Lint passes the doc's current status with
// evalRel equal to rel; ApplyStatus passes the prospective status with
// evalRel set to StatusTargetPath, because a move out of archive/ must
// be judged at where the file lands, not where it came from. One
// source, so the command refuses exactly when the linter would flag
// the resulting state.
func statusEvidenceFindings(rootZone, rel, evalRel string, meta resolve.DocMeta, content, status, decisionPrefix string, decisionNameRe *regexp.Regexp) []report.Finding {
	var out []report.Finding
	if rootZone == "plans" && status == "shipped" && !meta.Artifact.NonEmpty() {
		out = append(out, errFinding("PYLON009", rel, 1, "shipped plan must declare artifact:"))
	}
	if rootZone == "plans" && status == "paused" && !strings.Contains(evalRel, "/archive/") &&
		!strings.Contains(content, "## State") {
		out = append(out, errFinding("PYLON065", rel, 1, "paused plan must include ## State naming the resume point"))
	}
	if rootZone == "investigations" && meta.Type != "audit" && (status == "resolved" || status == "abandoned") &&
		(!strings.Contains(content, "## Root Cause") || !strings.Contains(content, "## Resolution")) {
		out = append(out, errFinding("PYLON031", rel, 1, "closed investigation must include ## Root Cause and ## Resolution"))
	}
	if rootZone == "decisions" && status == "accepted" && !decisionNameRe.MatchString(filepath.Base(evalRel)) {
		out = append(out, errFinding("PYLON010", rel, 1, "accepted decision must be named "+decisionPrefix+"NNNN-slug.md"))
	}
	return out
}
