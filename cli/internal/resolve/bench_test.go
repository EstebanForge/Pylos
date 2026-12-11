// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package resolve

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const benchDecisionDoc = `---
id: PYLON-0001
type: decision
title: Use deterministic contract resolution
status: accepted
date: 2026-01-15
tags:
  - architecture
  - engine
links:
  - packages/engine.md
  - decisions/PYLON-0002-cache.md
---
# Decision

Use deterministic contract resolution across all registered projects.

See [engine](packages/engine.md) for details.
`

const benchPackageDoc = `---
id: engine
type: package
title: Engine package
status: active
date: 2026-01-15
project: app
tags:
  - core
links:
  - decisions/PYLON-0001-deterministic.md
exposes:
  - kind: symbol
    id: pkg/core.go::RunEngine
    stable: true
  - kind: route
    id: GET /v1/health
    stable: true
  - kind: file
    id: pkg/core.go
    stable: true
depends_on:
  - packages/shared.md
---
# Engine

Core package documentation.
`

func BenchmarkParseDocMeta(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		var meta DocMeta
		if !ParseDocMeta(benchDecisionDoc, &meta) {
			b.Fatal("expected valid doc meta")
		}
	}
}

func BenchmarkParsePackageFrontMatter(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		var pkg PackageFrontMatter
		if !ParsePackageFrontMatter(benchPackageDoc, &pkg) {
			b.Fatal("expected valid package frontmatter")
		}
	}
}

func BenchmarkMatchGlobSimple(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if !MatchGlob("plans/*.md", "plans/feature-x.md") {
			b.Fatal("expected match")
		}
		if MatchGlob("plans/*.md", "decisions/PYLON-0001-a.md") {
			b.Fatal("unexpected match")
		}
	}
}

func BenchmarkMatchGlobDoubleStar(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if !MatchGlob("packages/**/internal/*.go", "packages/a/b/c/internal/foo.go") {
			b.Fatal("expected match")
		}
		if MatchGlob("packages/**/internal/*.go", "packages/a/b/c/other/foo.go") {
			b.Fatal("unexpected match")
		}
	}
}

func BenchmarkBM25IndexAndQuery(b *testing.B) {
	docs := make([]BM25Doc, 250)
	for i := range docs {
		docs[i] = BM25Doc{
			ID: fmt.Sprintf("decisions/DEC-%04d-topic.md", i),
			Text: fmt.Sprintf(
				"Decision %d about deterministic contract resolution, package boundaries, route parity, state machines, and ledger validation in project-%d. "+
					"It covers symbol checks, file globs, and YAML frontmatter parsing.",
				i, i%10,
			),
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		idx := NewBM25Index(docs)
		hits := idx.Search("deterministic contract resolution route parity", 10)
		if len(hits) == 0 {
			b.Fatal("expected hits")
		}
	}
}

func BenchmarkBM25SearchOnly(b *testing.B) {
	docs := make([]BM25Doc, 500)
	for i := range docs {
		docs[i] = BM25Doc{
			ID: fmt.Sprintf("decisions/DEC-%04d-topic.md", i),
			Text: fmt.Sprintf(
				"Decision %d about deterministic contract resolution, package boundaries, route parity, state machines, and ledger validation in project-%d. "+
					"It covers symbol checks, file globs, and YAML frontmatter parsing.",
				i, i%10,
			),
		}
	}
	idx := NewBM25Index(docs)
	b.ReportAllocs()
	for b.Loop() {
		hits := idx.Search("deterministic contract resolution route parity", 10)
		if len(hits) == 0 {
			b.Fatal("expected hits")
		}
	}
}

func BenchmarkRegistryResolveWorktree(b *testing.B) {
	proj := b.TempDir()
	for i := range 60 {
		dir := filepath.Join(proj, fmt.Sprintf("pkg%d", i/10))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			b.Fatal(err)
		}
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("package pkg%d\n\n", i/10))
		for j := range 20 {
			sb.WriteString(fmt.Sprintf("func Func_%d_%d() {}\n", i, j))
		}
		if i == 59 {
			sb.WriteString("func HandleHealth() { _ = \"/v1/health\" }\n")
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("file%d.go", i)), []byte(sb.String()), 0o644); err != nil {
			b.Fatal(err)
		}
	}

	b.ReportAllocs()
	for b.Loop() {
		reg := NewRegistry(nil, "")
		if v := reg.Resolve(proj, KindSymbol, "pkg5/file59.go::HandleHealth"); !v.Resolved {
			b.Fatalf("symbol not resolved: %+v", v)
		}
		if v := reg.Resolve(proj, KindRoute, "GET /v1/health"); !v.Resolved {
			b.Fatalf("route not resolved: %+v", v)
		}
		if v := reg.Resolve(proj, KindFile, "pkg0/file0.go"); !v.Resolved {
			b.Fatalf("file not resolved: %+v", v)
		}
		if v := reg.Resolve(proj, KindGlob, "pkg5/*.go"); !v.Resolved {
			b.Fatalf("glob not resolved: %+v", v)
		}
	}
}
