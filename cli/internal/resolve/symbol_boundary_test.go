// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package resolve

import "testing"

// TestSymbolPresentWordBoundary pins the matcher the symbol resolver
// lives on: Get must not resolve inside GetString, so a symbol that
// appears only inside longer identifiers never resolves, and the
// boundaries are waived only when an end of the symbol is not a word
// byte (containsSymbol's documented rule).
func TestSymbolPresentWordBoundary(t *testing.T) {
	embedded := "xGetData := 1\nGetDataSuffix := 2\nprefixGetData := 3\nget_data_ext := 4\n"
	cases := []struct {
		name string
		body string
		sym  string
		want bool
	}{
		{"symbol inside a longer identifier", "xGetData := 1\n", "GetData", false},
		{"symbol as identifier suffix", "GetDataSuffix := 1\n", "GetData", false},
		{"symbol as identifier prefix", "prefixGetData := 1\n", "GetData", false},
		{"all embeddings at once", embedded, "GetData", false},
		{"snake symbol inside longer snake", embedded, "get_data", false},
		{"standalone call resolves", embedded + "y := GetData()\n", "GetData", true},
		{"standalone definition resolves", embedded + "func GetData() {}\n", "GetData", true},
		{"snake symbol standalone resolves", embedded + "get_data = load()\n", "get_data", true},
		// '*' ends the symbol with a non-word byte, so containsSymbol
		// waives the boundaries and matches anywhere
		{"non-word-ended symbol matches as substring", "x*pty := 1\n", "*pty", true},
		// QuoteMeta keeps regex metacharacters literal: a.b must not
		// match axb
		{"metachar symbol does not widen", "axb = 1\n", "a.b", false},
		{"metachar symbol matches literally", "call a.b()\n", "a.b", true},
		// digits and underscores are word bytes, so boundaries still apply
		{"digit-ended symbol inside longer identifier", "xGet1 := 1\n", "Get1", false},
		{"underscore-led symbol inside longer identifier", "_GetData := 1\n", "_Get", false},
		{"underscore-led symbol standalone", "_Get = load()\n", "_Get", true},
		// isWordByte is ASCII-only, so a non-ASCII end waives the
		// boundaries and the match lands inside longer names
		{"multibyte-ended symbol waives boundaries", "xcaféx := 1\n", "café", true},
		// the matcher is textual: occurrences in comments and strings
		// resolve by design; this documents the largest false-resolve class
		{"occurrence in a comment resolves", "// GetData\n", "GetData", true},
		{"occurrence in a string literal resolves", "msg := \"GetData\"\n", "GetData", true},
		// the exported SymbolPresent guards the empty symbol itself
		{"empty symbol never matches", embedded, "", false},
	}
	for _, tc := range cases {
		if got := SymbolPresent([]byte(tc.body), tc.sym); got != tc.want {
			t.Errorf("%s: SymbolPresent(%q, %q) = %v, want %v", tc.name, tc.body, tc.sym, got, tc.want)
		}
	}
}
