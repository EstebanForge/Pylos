package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The installed pylos always lives inside its ledger (pylos/bin/pylos),
// so when the cwd walk finds nothing the binary's own home names the
// ledger. This makes `pylos/bin/pylos brief` work from the parent
// project root, which is how the README tells users to run it.
func TestRootFromBinaryResolvesLedgerBesideBinary(t *testing.T) {
	ledger := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ledger, "manifests"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ledger, "manifests", "pylos.yaml"),
		[]byte("version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	binDir := filepath.Join(ledger, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "pylos"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := rootFromBinary(filepath.Join(binDir, "pylos")); got != ledger {
		t.Fatalf("rootFromBinary = %q, want %q", got, ledger)
	}
}

func TestRootFromBinaryRejectsNonLedgerHome(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(home, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "pylos"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := rootFromBinary(filepath.Join(binDir, "pylos")); got != "" {
		t.Fatalf("rootFromBinary = %q, want empty", got)
	}
}
