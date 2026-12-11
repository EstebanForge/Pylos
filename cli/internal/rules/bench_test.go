// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupBenchLedger(b *testing.B, numDocs int) (kbRoot string) {
	b.Helper()
	root := b.TempDir()
	kbRoot = filepath.Join(root, "ledger")
	projRoot := filepath.Join(root, "app")

	for _, dir := range []string{
		filepath.Join(kbRoot, "manifests"),
		filepath.Join(kbRoot, "decisions"),
		filepath.Join(kbRoot, "packages"),
		filepath.Join(kbRoot, "plans"),
		filepath.Join(kbRoot, "quirks"),
		filepath.Join(kbRoot, "domain"),
		filepath.Join(projRoot, "pkg"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			b.Fatal(err)
		}
	}

	manifest := `version: 1
decision_prefix: DEC
projects:
  app:
    path: ../app
exclude:
  - _scratch/**
  - "*.tmp.md"
`
	if err := os.WriteFile(filepath.Join(kbRoot, "manifests", "pylos.yaml"), []byte(manifest), 0o644); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projRoot, "go.mod"), []byte("module example.com/app\n\ngo 1.27\n"), 0o644); err != nil {
		b.Fatal(err)
	}

	var src strings.Builder
	src.WriteString("package pkg\n\n")
	for i := range 30 {
		src.WriteString(fmt.Sprintf("func ServiceFunc%d() {}\n", i))
	}
	src.WriteString("const HealthRoute = \"/v1/health\"\n")
	if err := os.WriteFile(filepath.Join(projRoot, "pkg", "service.go"), []byte(src.String()), 0o644); err != nil {
		b.Fatal(err)
	}

	pkgDoc := `---
id: app-core
type: package
title: App Core
status: active
date: 2026-01-15
project: app
links:
  - decisions/DEC-0000-base.md
exposes:
  - kind: symbol
    id: pkg/service.go::ServiceFunc0
    stable: true
  - kind: symbol
    id: pkg/service.go::ServiceFunc1
    stable: true
  - kind: route
    id: GET /v1/health
    stable: true
  - kind: file
    id: pkg/service.go
    stable: true
---
# App Core

Core package for the app.
`
	if err := os.WriteFile(filepath.Join(kbRoot, "packages", "app-core.md"), []byte(pkgDoc), 0o644); err != nil {
		b.Fatal(err)
	}

	for i := range numDocs {
		doc := fmt.Sprintf(`---
id: DEC-%04d
type: decision
title: Decision %d on service behavior
status: accepted
date: 2026-01-15
tags:
  - service
links:
  - packages/app-core.md
---
# Decision %d

The service uses deterministic checks.
See [App Core](../packages/app-core.md) for the exposed contract.
`, i, i, i)
		name := fmt.Sprintf("DEC-%04d-base.md", i)
		if i > 0 {
			name = fmt.Sprintf("DEC-%04d-topic.md", i)
		}
		if err := os.WriteFile(filepath.Join(kbRoot, "decisions", name), []byte(doc), 0o644); err != nil {
			b.Fatal(err)
		}
	}

	return kbRoot
}

func BenchmarkLintNoCode(b *testing.B) {
	kbRoot := setupBenchLedger(b, 150)
	opts := LintOptions{HasCode: false}
	b.ReportAllocs()
	for b.Loop() {
		_ = Lint(kbRoot, opts)
	}
}

func BenchmarkLintWithCode(b *testing.B) {
	kbRoot := setupBenchLedger(b, 150)
	opts := LintOptions{HasCode: true}
	b.ReportAllocs()
	for b.Loop() {
		_ = Lint(kbRoot, opts)
	}
}
