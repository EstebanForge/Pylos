#!/usr/bin/env bash
# Wire test for the comparable path of scripts/release-parity.sh: fake
# lint binaries stand in for the downloaded previous release, so the
# keys extraction, the sorted diff, the partial-skip rule, and the
# CHANGELOG gate are all exercised before any release ships.
# Usage: scripts/release-parity-test.sh
set -euo pipefail
cd "$(dirname "$0")/.."
repo="$PWD"

# the release version and the rule ID its CHANGELOG entry names: the
# fixtures and the waiver must track the tree, or this test rots the
# moment version.go moves. An entry naming no rule (a prose or tooling
# release) is legitimate: the two cases that need an entry-named rule
# drop out, because parity would refuse any changed rule anyway.
ver="$(sed -n 's/^const Version = "\(.*\)"$/\1/p' cli/internal/version/version.go)"
[ -n "$ver" ] || { echo "cannot read version from cli/internal/version/version.go" >&2; exit 1; }
entry="$(grep -F -m1 -- "- ${ver}:" docs/CHANGELOG.md || true)"
[ -n "$entry" ] || { echo "docs/CHANGELOG.md has no ${ver} entry for the fixtures to reference" >&2; exit 1; }
doc_rule="$(printf '%s\n' "$entry" | { grep -oE 'PYLON0(xx|[0-9]{2})' || true; } | head -1)"
have_doc_rule=1
if [ -z "$doc_rule" ]; then
	have_doc_rule=0
	doc_rule="PYLON001"
	echo "release-parity-test: the ${ver} entry names no rule; documented-change cases skipped"
fi

# The not-named-rule fixtures must not assume any specific ID stays out
# of the entry (a parity-mandated edit can name an extra rule); derive
# the first two IDs the entry does not name.
undoc1=""; undoc2=""
for i in $(seq -w 1 99); do
	c="PYLON0$i"
	case "$entry" in *"$c"*) continue ;; esac
	if [ -z "$undoc1" ]; then undoc1="$c"; else undoc2="$c"; break; fi
done
[ -n "$undoc2" ] || { echo "no two unnamed PYLON rules available for fixtures" >&2; exit 1; }

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

mkfake() { # PATH EXIT-CODE JSON
	{
		echo '#!/usr/bin/env bash'
		echo "printf '%s\\n' '$3'"
		echo "exit $2"
	} > "$1"
	chmod +x "$1"
}

flat() { # RULE FILE -> single-finding JSON array
	printf '[{"rule_id":"%s","grade":"FORCED","file":"%s","line":1}]' "$1" "$2"
}
flat2() { # RULE1 FILE1 RULE2 FILE2 -> two-finding JSON array
	printf '[{"rule_id":"%s","grade":"FORCED","file":"%s","line":1},{"rule_id":"%s","grade":"FORCED","file":"%s","line":1}]' "$1" "$2" "$3" "$4"
}

# old-exit3: refuses every ledger (the structural-rename old release)
mkfake "$tmp/old-exit3" 3 '[]'

# old-pylon-era: parses --pylon only (the 1.1.0-1.2.x releases); the
# probe must land on the middle shape.
{
	echo '#!/usr/bin/env bash'
	echo 'dir=""; prev=""'
	echo 'for a in "$@"; do if [ "$prev" = "--pylon" ]; then dir="$a"; fi; prev="$a"; done'
	echo 'if [ -z "$dir" ]; then echo "unknown flag" >&2; exit 2; fi'
	echo "printf '%s\\n' '$(flat "$doc_rule" decisions/old.md)'"
	echo 'exit 0'
} > "$tmp/old-pylon-era"
chmod +x "$tmp/old-pylon-era"

# old-skip-pylos: refuses only the pylos/ ledger (the partial-skip case)
{
	echo '#!/usr/bin/env bash'
	echo 'dir=""; prev=""; ok=0'
	echo 'for a in "$@"; do if [ "$prev" = "--pylos" ]; then dir="$a"; ok=1; fi; prev="$a"; done'
	echo 'if [ "$ok" != 1 ]; then echo "unknown flag" >&2; exit 2; fi'
	echo 'if [ "$dir" = "pylos" ]; then exit 3; fi'
	echo "printf '%s\\n' '$(flat "$doc_rule" decisions/old.md)'"
	echo 'exit 0'
} > "$tmp/old-skip-pylos"
chmod +x "$tmp/old-skip-pylos"

mkfake "$tmp/old-a" 0 "$(flat "$undoc1" docs/a.md)"
mkfake "$tmp/new-b" 0 "$(flat "$undoc2" docs/b.md)"
# doc_rule is named in the current version's CHANGELOG entry, so a
# diff touching only it counts as documented.
mkfake "$tmp/old-doc" 0 "$(flat "$doc_rule" decisions/old.md)"
mkfake "$tmp/new-doc" 0 "$(flat "$doc_rule" decisions/new.md)"
mkfake "$tmp/new-same-doc" 0 "$(flat "$doc_rule" decisions/old.md)"

# expect NAME WANT_RC WANT_SUB OLD_BIN NEW_BIN [EXTRA_ENV_ASSIGNMENT]
expect() {
	local name="$1" want_rc="$2" want_sub="$3" old="$4" new="$5" extra="${6:-}"
	local out rc
	set +e
	# Cases define their own waiver state; an inherited PYLOS_PARITY_SKIP
	# from a release run would silently waive the fail-closed cases.
	out="$(env -u PYLOS_PARITY_SKIP -u PYLOS_PARITY_OLD_BIN -u PYLOS_PARITY_NEW_BIN \
		${extra:+"$extra"} PYLOS_PARITY_OLD_BIN="$old" PYLOS_PARITY_NEW_BIN="$new" \
		"$repo/scripts/release-parity.sh" 2>&1)"
	rc=$?
	set -e
	if [ "$rc" -ne "$want_rc" ]; then
		echo "FAIL $name: exit $rc, want $want_rc" >&2
		echo "$out" >&2
		exit 1
	fi
	case "$out" in
		*"$want_sub"*) echo "ok   $name" ;;
		*) echo "FAIL $name: output lacks '$want_sub'" >&2; echo "$out" >&2; exit 1 ;;
	esac
}

expect "identical answers pass" 0 "release parity ok: no answer changed" \
	"$tmp/old-doc" "$tmp/new-same-doc"

expect "pylon-era old release parses" 0 "release parity ok: no answer changed" \
	"$tmp/old-pylon-era" "$tmp/new-same-doc"

expect "undocumented change fails" 1 "does not name changed rule(s)" \
	"$tmp/old-a" "$tmp/new-b"

# $doc_rule is named in the current version's CHANGELOG entry, so this diff passes.
if [ "$have_doc_rule" = 1 ]; then
expect "documented change passes" 0 "changes documented in the ${ver} CHANGELOG entry" \
	"$tmp/old-doc" "$tmp/new-doc"
fi

# pylos/ answers change while examples/ledger stays clean: the shared
# diff must keep the pylos findings (a per-corpus overwrite here would
# falsely pass the gate)
{
	echo '#!/usr/bin/env bash'
	echo 'dir=""; prev=""'
	echo 'for a in "$@"; do if [ "$prev" = "--pylos" ]; then dir="$a"; fi; prev="$a"; done'
	echo 'if [ "$dir" = "pylos" ]; then'
	echo "  printf '%s\\n' '$(flat2 "$doc_rule" docs/a.md "$undoc1" docs/b.md)'"
	echo 'else'
	echo "  printf '%s\\n' '$(flat "$doc_rule" docs/a.md)'"
	echo 'fi'
	echo 'exit 0'
} > "$tmp/new-split-pylos"
chmod +x "$tmp/new-split-pylos"

expect "corpus disagreement is caught" 1 "does not name changed rule(s)" \
	"$tmp/old-doc" "$tmp/new-split-pylos"

# The old binary refuses pylos/ but reads the example ledger: the
# product-ledger skip must fail closed unless waived.
expect "partial skip fails closed" 1 "pylos/ could not be compared" \
	"$tmp/old-skip-pylos" "$tmp/new-same-doc"
expect "partial skip accepts the version-tied waiver" 0 "product-ledger skip waived" \
	"$tmp/old-skip-pylos" "$tmp/new-same-doc" "PYLOS_PARITY_SKIP=${ver}"

# A waiver pinned to another version must waive nothing.
expect "wrong-version waiver is ignored" 1 "pylos/ could not be compared" \
	"$tmp/old-skip-pylos" "$tmp/new-same-doc" "PYLOS_PARITY_SKIP=9.9.9"

# Nothing comparable at all: fail closed, waiver is the only exit.
expect "total skip fails closed" 1 "no corpus comparable" \
	"$tmp/old-exit3" "$tmp/new-same-doc"
expect "total skip accepts the waiver" 0 "waived by PYLOS_PARITY_SKIP=${ver}" \
	"$tmp/old-exit3" "$tmp/new-same-doc" "PYLOS_PARITY_SKIP=${ver}"

echo "release-parity-test: all cases pass"
