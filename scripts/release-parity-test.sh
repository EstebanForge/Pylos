#!/usr/bin/env bash
# Wire test for the comparable path of scripts/release-parity.sh: fake
# lint binaries stand in for the downloaded previous release, so the
# keys extraction, the sorted diff, the partial-skip rule, and the
# CHANGELOG gate are all exercised before any release ships.
# Usage: scripts/release-parity-test.sh
set -euo pipefail
cd "$(dirname "$0")/.."
repo="$PWD"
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

# old-exit3: refuses every ledger (the structural-rename old release)
mkfake "$tmp/old-exit3" 3 '[]'

# old-skip-pylon: refuses only the pylon/ ledger (the partial-skip case)
{
	echo '#!/usr/bin/env bash'
	echo 'dir=""; prev=""'
	echo 'for a in "$@"; do if [ "$prev" = "--pylon" ]; then dir="$a"; fi; prev="$a"; done'
	echo 'if [ "$dir" = "pylon" ]; then exit 3; fi'
	echo "printf '%s\\n' '$(flat PYLON0xx decisions/old.md)'"
	echo 'exit 0'
} > "$tmp/old-skip-pylon"
chmod +x "$tmp/old-skip-pylon"

mkfake "$tmp/old-a" 0 "$(flat PYLON001 docs/a.md)"
mkfake "$tmp/new-b" 0 "$(flat PYLON002 docs/b.md)"
# PYLON0xx is the one rule ID the 1.1.0 entry names verbatim
# ("keeping PYLON0xx rule IDs unchanged"), so it stands in for a
# documented change.
mkfake "$tmp/old-pxx" 0 "$(flat PYLON0xx decisions/old.md)"
mkfake "$tmp/new-pxx" 0 "$(flat PYLON0xx decisions/new.md)"
mkfake "$tmp/new-same-pxx" 0 "$(flat PYLON0xx decisions/old.md)"

# expect NAME WANT_RC WANT_SUB OLD_BIN NEW_BIN [EXTRA_ENV_ASSIGNMENT]
expect() {
	local name="$1" want_rc="$2" want_sub="$3" old="$4" new="$5" extra="${6:-}"
	local out rc
	set +e
	out="$(env ${extra:+"$extra"} PYLOS_PARITY_OLD_BIN="$old" PYLOS_PARITY_NEW_BIN="$new" "$repo/scripts/release-parity.sh" 2>&1)"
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
	"$tmp/old-pxx" "$tmp/new-same-pxx"

expect "undocumented change fails" 1 "does not name changed rule(s)" \
	"$tmp/old-a" "$tmp/new-b"

# PYLON0xx is named in the 1.1.0 CHANGELOG entry, so this diff passes.
expect "documented change passes" 0 "changes documented in the 1.1.0 CHANGELOG entry" \
	"$tmp/old-pxx" "$tmp/new-pxx"

# The old binary refuses pylon/ but reads the example ledger: the
# product-ledger skip must fail closed unless waived.
expect "partial skip fails closed" 1 "pylon/ could not be compared" \
	"$tmp/old-skip-pylon" "$tmp/new-same-pxx"
expect "partial skip accepts the version-tied waiver" 0 "product-ledger skip waived" \
	"$tmp/old-skip-pylon" "$tmp/new-same-pxx" "PYLOS_PARITY_SKIP=1.1.0"

# A waiver pinned to another version must waive nothing.
expect "wrong-version waiver is ignored" 1 "pylon/ could not be compared" \
	"$tmp/old-skip-pylon" "$tmp/new-same-pxx" "PYLOS_PARITY_SKIP=9.9.9"

# Nothing comparable at all: fail closed, waiver is the only exit.
expect "total skip fails closed" 1 "no corpus comparable" \
	"$tmp/old-exit3" "$tmp/new-same-pxx"
expect "total skip accepts the waiver" 0 "waived by PYLOS_PARITY_SKIP=1.1.0" \
	"$tmp/old-exit3" "$tmp/new-same-pxx" "PYLOS_PARITY_SKIP=1.1.0"

echo "release-parity-test: all cases pass"
