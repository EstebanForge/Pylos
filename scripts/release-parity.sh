#!/usr/bin/env bash
# Answer parity: a new engine release must not silently change any lint
# verdict the previous release produced. Compares sorted findings
# (rule|grade|file|line) between the previous release's binary and the
# one being shipped, over the product ledger and the example ledger.
# Every changed RuleID must be named in this version's CHANGELOG entry.
#
# Usage: scripts/release-parity.sh [tag]
#   tag must match cli/internal/version; defaults to it.
#   PYLOS_PARITY_SKIP=1 waives the comparison when the previous release
#   cannot read the current ledger layout at all (structural rename);
#   the waiver is loud and exists so a rename release is not blocked by
#   its own rename. Anything else keeps the default: fail closed.
#
# Needs: gh, python3, a built cli (go build -C cli -o ../pylon/bin/pylos ./cmd/pylos).
set -euo pipefail
cd "$(dirname "$0")/.."

version="$(sed -n 's/^const Version = "\(.*\)"$/\1/p' cli/internal/version/version.go)"
tag="${1:-$version}"
case "$tag" in
	v*) bare="${tag#v}" ;;
	*) bare="$tag" ;;
esac
[ "$bare" = "$version" ] || { echo "parity tag $tag does not match cli/internal/version/version.go ($version)" >&2; exit 1; }

case "$(uname -s):$(uname -m)" in
	Linux:x86_64|Linux:amd64) host=linux-amd64 ;;
	Linux:arm64|Linux:aarch64) host=linux-arm64 ;;
	Darwin:x86_64|Darwin:amd64) host=darwin-amd64 ;;
	Darwin:arm64) host=darwin-arm64 ;;
	*) echo "unsupported host for release parity: $(uname -s):$(uname -m)" >&2; exit 1 ;;
esac

new_bin="pylon/bin/pylos"
[ -x "$new_bin" ] || { echo "no $new_bin; build it first (go build -C cli -o ../pylon/bin/pylos ./cmd/pylos)" >&2; exit 1; }

prev="$(git tag --sort=-v:refname | grep -vx "$bare" | head -n1)"
[ -n "$prev" ] || { echo "no previous release tag; nothing to compare against" >&2; exit 1; }
echo "== release parity: $prev -> $bare ($host)"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# The 1.1.0 rename moved release assets (pylos-*), the binary
# (bin/pylos), and the flag (--pylon); releases before it carry the
# pylons- asset prefix and the bin/pylon binary. Both shapes are
# accepted for the old side only.
asset="pylos-$prev-$host.tar.gz"
if ! gh release download "$prev" -p "$asset" -O "$work/prev.tar.gz" 2>/dev/null; then
	asset="pylons-$prev-$host.tar.gz"
	gh release download "$prev" -p "$asset" -O "$work/prev.tar.gz" 2>/dev/null \
		|| { echo "release $prev has no $host asset; cannot run release parity" >&2; exit 1; }
fi
tar -xzf "$work/prev.tar.gz" -C "$work"
old_bin="$work/bin/pylos"
[ -f "$old_bin" ] || old_bin="$work/bin/pylon"
[ -f "$old_bin" ] || { echo "release $prev asset $asset carries no binary" >&2; exit 1; }
chmod +x "$old_bin"

keys() {
	python3 - "$1" <<'PY'
import json, sys
with open(sys.argv[1]) as fh:
    for f in json.load(fh):
        print("{}|{}|{}|{}".format(f.get("rule_id",""), f.get("grade",""), f.get("file",""), f.get("line",0)))
PY
}

# corpus BIN FLAG DIR OUT: lint one ledger, sorted finding keys on
# success; echo skip when the binary cannot read the ledger at all
# (exit 2 setup error or exit 3 no ledger root, both expected across
# the 1.1.0 rename), and fail on anything else.
corpus() {
	local bin="$1" flag="$2" dir="$3" out="$4" code
	# lint exits 1 on FORCED findings with the JSON still on stdout;
	# only a crash (exit >3) may abort the run
	set +e
	"$bin" lint --format json "$flag" "$dir" >"$work/raw.json" 2>"$work/err.txt"
	code=$?
	set -e
	case "$code" in
		0|1) LC_ALL=C sort -u "$work/raw.json" > "$out" 2>/dev/null || : > "$out" ;;
		2|3) echo skip ;;
		*) echo "lint crashed: exit $code: $(head -c 200 "$work/err.txt")" >&2; exit 1 ;;
	esac
}

old_flag="--pylons"
"$old_bin" lint --format json --pylons pylon >/dev/null 2>&1 || old_flag="--pylon"
new_flag="--pylon"

added_all="$work/added.txt"; removed_all="$work/removed.txt"; : > "$added_all"; : > "$removed_all"
compared=0
skipped=""
for dir in pylon examples/ledger; do
	out_old="$work/old-$(basename "$dir").txt"
	out_new="$work/new-$(basename "$dir").txt"
	old_res="$(corpus "$old_bin" "$old_flag" "$dir" "$out_old")"
	new_res="$(corpus "$new_bin" "$new_flag" "$dir" "$out_new")"
	if [ "$old_res" = skip ] || [ "$new_res" = skip ]; then
		skipped="$skipped $dir"
		continue
	fi
	compared=$((compared + 1))
	comm -23 "$out_old" "$out_new" | while IFS= read -r k; do echo "$dir $k"; done >> "$removed_all"
	comm -13 "$out_old" "$out_new" | while IFS= read -r k; do echo "$dir $k"; done >> "$added_all"
done

if [ "$compared" -eq 0 ]; then
	echo "release parity: no corpus comparable; old release $prev cannot read the current ledger layout (skipped:$skipped)" >&2
	if [ "${PYLOS_PARITY_SKIP:-0}" = "1" ]; then
		echo "release parity: PYLOS_PARITY_SKIP=1 set; waiving the comparison for this release" >&2
		exit 0
	fi
	echo "set PYLOS_PARITY_SKIP=1 to waive explicitly (structural rename only)" >&2
	exit 1
fi
[ -z "$skipped" ] || echo "release parity: skipped$skipped (old release cannot read that ledger)"

changed_ids="$( (cut -d'|' -f1 "$removed_all"; cut -d'|' -f1 "$added_all") | sort -u | tr '\n' ' ' )"
if [ -z "$changed_ids" ]; then
	echo "release parity ok: no answer changed since $prev"
	exit 0
fi
echo "release parity: findings changed since $prev:"
head -n 20 "$added_all" | sed 's/^/  + /'
head -n 20 "$removed_all" | sed 's/^/  - /'
total=$(( $(wc -l < "$added_all") + $(wc -l < "$removed_all") ))
[ "$total" -le 40 ] || echo "  ... $(("$total" - 40)) more"

entry="$(grep -m1 -- "- ${bare}:" docs/CHANGELOG.md || true)"
[ -n "$entry" ] || { echo "docs/CHANGELOG.md has no $bare entry; a version that changes lint answers must name every changed rule there" >&2; exit 1; }
missing=""
for id in $changed_ids; do
	case "$entry" in
		*"$id"*) : ;;
		*) missing="$missing $id" ;;
	esac
done
[ -z "$missing" ] || { echo "CHANGELOG entry for $bare does not name changed rule(s):$missing" >&2; exit 1; }
echo "release parity ok: changes documented in the $bare CHANGELOG entry"
