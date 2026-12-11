#!/usr/bin/env bash
# Answer parity: a new engine release must not silently change any lint
# verdict the previous release produced. Compares sorted findings
# (rule|grade|file|line) between the previous release's binary and the
# one being shipped, over the product ledger and the example ledger.
# Every changed RuleID must be named in this version's CHANGELOG entry.
#
# Usage: scripts/release-parity.sh [tag]
#   tag must match cli/internal/version; defaults to it.
#
# Waiver: PYLOS_PARITY_SKIP=$tag waives the comparison when the old
# release cannot read the current ledger layout at all (structural
# rename) or when the product ledger itself is skipped; the waiver is
# version-tied so it cannot be left exported, and anything else keeps
# the default: fail closed.
#
# Baseline override: PYLOS_PARITY_OLD_BIN / PYLOS_PARITY_NEW_BIN point
# at explicit binaries (the redteam --spock BIN convention). When
# PYLOS_PARITY_OLD_BIN is set, no release download and no flag probe
# run; the new binary is expected to understand --pylos.
#
# Needs: gh (unless PYLOS_PARITY_OLD_BIN is set), python3, a built cli
# (go build -C cli -o ../pylos/bin/pylos ./cmd/pylos).
# The comparable path is tested by scripts/release-parity-test.sh.
set -euo pipefail
cd "$(dirname "$0")/.."

# scratch dir for the parity run; global so the EXIT trap can clean it
# after main has returned
work=""

# keys FILE: one rule|grade|file|line line per lint finding. Malformed
# JSON must abort (pipefail), never produce an empty corpus.
keys() {
	python3 - "$1" <<'PY'
import json, sys
with open(sys.argv[1]) as fh:
    for f in json.load(fh):
        print("{}|{}|{}|{}".format(f.get("rule_id",""), f.get("grade",""), f.get("file",""), f.get("line",0)))
PY
}

# corpus BIN FLAG DIR RAW ERR OUT: lint one ledger and write sorted
# finding keys to OUT. Lint exits 1 on FORCED findings with the JSON
# still on stdout; exit 2 (setup error) or 3 (no ledger root) means
# this binary cannot read this ledger (expected across a structural
# rename) and echoes skip; anything else is a crash and aborts.
corpus() {
	local bin="$1" flag="$2" dir="$3" raw="$4" err="$5" out="$6" code
	set +e
	"$bin" lint --format json "$flag" "$dir" >"$raw" 2>"$err"
	code=$?
	set -e
	case "$code" in
		0|1) keys "$raw" | LC_ALL=C sort -u > "$out" ;;
		2|3) echo skip ;;
		*) echo "lint crashed: exit $code: $(head -c 200 "$err")" >&2; exit 1 ;;
	esac
}

# detect_old_flag BIN: probe which ledger flag this binary parses. Only
# a usage error (exit 2) proves the flag is unknown; lint exits 0/1/3
# for other reasons and all of them mean it parsed. Three shapes across
# history: --pylons (pre-1.1.0), --pylon (1.1.0 through 1.2.x),
# --pylos (the pylos/ rename onward).
detect_old_flag() {
	local probe flag="--pylons"
	set +e
	"$1" lint --format json --pylons pylos >/dev/null 2>&1
	probe=$?
	if [ "$probe" -eq 2 ]; then
		flag="--pylon"
		"$1" lint --format json --pylon pylos >/dev/null 2>&1
		probe=$?
	fi
	if [ "$probe" -eq 2 ]; then
		flag="--pylos"
	fi
	set -e
	printf '%s' "$flag"
}

main() {
	local version tag bare host new_bin prev
	version="$(sed -n 's/^const Version = "\(.*\)"$/\1/p' cli/internal/version/version.go)"
	tag="${1:-$version}"
	case "$tag" in
		v*) bare="${tag#v}" ;;
		*) bare="$tag" ;;
	esac
	if [ "$bare" != "$version" ]; then
		echo "parity tag $tag does not match cli/internal/version/version.go ($version)" >&2
		exit 1
	fi

	case "$(uname -s):$(uname -m)" in
		Linux:x86_64|Linux:amd64) host=linux-amd64 ;;
		Linux:arm64|Linux:aarch64) host=linux-arm64 ;;
		Darwin:x86_64|Darwin:amd64) host=darwin-amd64 ;;
		Darwin:arm64) host=darwin-arm64 ;;
		*) echo "unsupported host for release parity: $(uname -s):$(uname -m)" >&2; exit 1 ;;
	esac

	new_bin="${PYLOS_PARITY_NEW_BIN:-pylos/bin/pylos}"
	if [ ! -x "$new_bin" ]; then
		echo "no executable $new_bin; build it first (go build -C cli -o ../pylos/bin/pylos ./cmd/pylos)" >&2
		exit 1
	fi

	local old_bin old_flag new_flag skipped compared waived
	work="$(mktemp -d)"
	trap 'rm -rf "$work"' EXIT

	if [ -n "${PYLOS_PARITY_OLD_BIN:-}" ]; then
		old_bin="$PYLOS_PARITY_OLD_BIN"
		old_flag="$(detect_old_flag "$old_bin")"
	else
		prev="$(git tag --sort=-v:refname | grep -vx "$bare" | head -n1)"
		if [ -z "$prev" ]; then
			echo "no previous release tag; nothing to compare against" >&2
			exit 1
		fi
		echo "== release parity: $prev -> $bare ($host)"
		# The 1.1.0 rename moved release assets (pylos-*), the binary
		# (bin/pylos), and the flag (--pylos); releases before it carry
		# the pylons- asset prefix and the bin/pylos binary. Both shapes
		# are accepted for the old side only.
		local asset
		asset="pylos-$prev-$host.zip"
		if gh release download "$prev" -p "$asset" -O "$work/prev.zip" 2>/dev/null; then
			unzip -q "$work/prev.zip" -d "$work"
		else
			asset="pylos-$prev-$host.tar.gz"
			if ! gh release download "$prev" -p "$asset" -O "$work/prev.tar.gz" 2>/dev/null; then
				asset="pylons-$prev-$host.tar.gz"
				gh release download "$prev" -p "$asset" -O "$work/prev.tar.gz" 2>/dev/null \
					|| { echo "release $prev has no $host asset; cannot run release parity" >&2; exit 1; }
			fi
			tar -xzf "$work/prev.tar.gz" -C "$work"
		fi
		old_bin="$work/bin/pylos"
		if [ ! -f "$old_bin" ]; then
			old_bin="$work/bin/pylos"
		fi
		if [ ! -f "$old_bin" ]; then
			echo "release $prev asset $asset carries no binary" >&2
			exit 1
		fi
		chmod +x "$old_bin"
		old_flag="$(detect_old_flag "$old_bin")"
	fi
	new_flag="--pylos"

	local added_all removed_all out_old out_new old_res new_res dir
	added_all="$work/added.txt"; removed_all="$work/removed.txt"
	: > "$added_all"; : > "$removed_all"
	skipped=""
	compared=0
	for dir in pylos examples/ledger; do
		out_old="$work/${dir//\//_}.old.txt"
		out_new="$work/${dir//\//_}.new.txt"
		old_res="$(corpus "$old_bin" "$old_flag" "$dir" "$work/old.raw.json" "$work/old.raw.err" "$out_old")"
		new_res="$(corpus "$new_bin" "$new_flag" "$dir" "$work/new.raw.json" "$work/new.raw.err" "$out_new")"
		if [ "$old_res" = skip ] || [ "$new_res" = skip ]; then
			skipped="$skipped $dir"
			continue
		fi
		compared=$((compared + 1))
		# append: each corpus adds its diff to the shared set; writing
		# with > here would let the last corpus erase the others
		LC_ALL=C comm -23 "$out_old" "$out_new" >> "$removed_all"
		LC_ALL=C comm -13 "$out_old" "$out_new" >> "$added_all"
	done

	waived=false
	if [ "${PYLOS_PARITY_SKIP:-}" = "$bare" ]; then
		waived=true
	fi

	if [ "$compared" -eq 0 ]; then
		echo "release parity: no corpus comparable; the old release cannot read the current ledger layout (skipped:$skipped)" >&2
		if $waived; then
			echo "release parity: waived by PYLOS_PARITY_SKIP=$bare for this release" >&2
			exit 0
		fi
		echo "set PYLOS_PARITY_SKIP=$bare to waive explicitly (structural rename only)" >&2
		exit 1
	fi
	if [ -n "$skipped" ]; then
		echo "release parity: skipped$skipped (the old release cannot read that ledger)"
	fi
	case "$skipped" in
		*" pylos"*)
			# the product ledger is the comparison that matters; an
			# examples-only pass must say so under the waiver or fail
			if $waived; then
				echo "release parity: product-ledger skip waived by PYLOS_PARITY_SKIP=$bare" >&2
			else
				echo "release parity: pylos/ could not be compared; set PYLOS_PARITY_SKIP=$bare to waive explicitly" >&2
				exit 1
			fi
			;;
	esac

	local changed_ids entry missing total id
	changed_ids="$( (cut -d'|' -f1 "$removed_all"; cut -d'|' -f1 "$added_all") | sort -u | tr '\n' ' ' )"
	if [ -z "$changed_ids" ]; then
		echo "release parity ok: no answer changed"
		exit 0
	fi
	echo "release parity: findings changed:"
	head -n 20 "$added_all" | sed 's/^/  + /'
	head -n 20 "$removed_all" | sed 's/^/  - /'
	total=$(( $(wc -l < "$added_all") + $(wc -l < "$removed_all") ))
	if [ "$total" -gt 40 ]; then
		echo "  ... $((total - 40)) more"
	fi

	# -F: the version string carries regex dots; match it literally.
	entry="$(grep -F -m1 -- "- ${bare}:" docs/CHANGELOG.md || true)"
	if [ -z "$entry" ]; then
		echo "docs/CHANGELOG.md has no $bare entry; a version that changes lint answers must name every changed rule there" >&2
		exit 1
	fi
	missing=""
	for id in $changed_ids; do
		case "$entry" in
			*"$id"*) : ;;
			*) missing="$missing $id" ;;
		esac
	done
	if [ -n "$missing" ]; then
		echo "CHANGELOG entry for $bare does not name changed rule(s):$missing" >&2
		exit 1
	fi
	echo "release parity ok: changes documented in the $bare CHANGELOG entry"
}

if [ "${BASH_SOURCE[0]}" = "$0" ]; then
	main "$@"
fi
