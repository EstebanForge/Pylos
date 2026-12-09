#!/usr/bin/env bash
# Local release: gate, cross-build optimized binaries, pack the pylos
# skeleton, checksum, sign, publish. Mirrors pi-couch/scripts/release.sh.
# Usage: scripts/release.sh [tag]  (tag must match cli/internal/version)
set -euo pipefail
cd "$(dirname "$0")/.."

version="$(sed -n 's/^const Version = "\(.*\)"$/\1/p' cli/internal/version/version.go)"
tag="${1:-$version}"
case "$tag" in
	v*) bare="${tag#v}" ;;
	*) bare="$tag" ;;
esac
if [ "$bare" != "$version" ]; then
	echo "tag $tag does not match cli/internal/version/version.go ($version)" >&2
	exit 1
fi
# Everything is bare semver: the tag, the asset names, the download
# URLs. A v-form argument is accepted and forced to bare.
tag="$bare"
repo_root="$PWD"

# The skeleton is built from HEAD and the tag points at a remote
# commit, so only a pushed, clean tree may release.
[ -z "$(git status --porcelain)" ] || { echo "working tree not clean; commit or stash first" >&2; exit 1; }
git fetch -q origin
head_sha="$(git rev-parse HEAD)"
origin_sha="$(git rev-parse origin/main)"
[ "$head_sha" = "$origin_sha" ] || { echo "HEAD ($head_sha) is not origin/main ($origin_sha); push first" >&2; exit 1; }

# Gates: format, vet, tests, lint, junk. AppleDouble stubs inside a
# tarball are a known hazard on this tree. bsdtar must not embed them.
[ -z "$(gofmt -l cli)" ] || { echo "gofmt needed:"; gofmt -l cli; exit 1; }
# Build first: the cmd-level tests exec the release binary, so vet and
# test gate the same binary the release ships.
go build -C cli -o ../pylos/bin/pylos ./cmd/pylos
(cd cli && go vet ./... && go test ./... -count=1)
./pylos/bin/pylos lint --pylos pylos >/dev/null
# Wire-level gates: the shipped hooks must pass on the product ledger
# itself, not just the lint pass they wrap.
./pylos/bin/pylos gate pre-commit --pylos pylos >/dev/null
./pylos/bin/pylos gate pre-push --pylos pylos >/dev/null
# Answer parity: no lint verdict may silently change since the
# previous release; every changed rule must be named in the CHANGELOG.
scripts/release-parity.sh "$tag"
scripts/release-parity-test.sh
junk="$(find . -name '._*' -not -path './.git/*' -print | head -n1)"
[ -z "$junk" ] || { echo "AppleDouble junk present: $junk; sweep before releasing" >&2; exit 1; }
export COPYFILE_DISABLE=1

# Optimized cross-build: CGO off, trimpath, strip symbol and DWARF
# tables (-s -w). No UPX: AV false positives hurt adoption.
targets="linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64"

rm -rf dist
mkdir -p dist
pins=()
for pair in $targets; do
	os=${pair%/*}
	arch=${pair#*/}
	name="pylos-$os-$arch"
	echo "== build $name"
	CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -C cli -trimpath -ldflags "-s -w" -o "../dist/pylos.tmp" ./cmd/pylos
	mkdir -p "dist/$name/bin"
	mv dist/pylos.tmp "dist/$name/bin/pylos"
	exe="bin/pylos"
	if [ "$os" = windows ]; then
		mv "dist/$name/bin/pylos" "dist/$name/bin/pylos.exe"
		exe="bin/pylos.exe"
	fi
	pins+=("$os-$arch=$PWD/dist/$name/$exe")
	cp pylos/LICENSE pylos/NOTICE "dist/$name/"
	cp pylos/bin/THIRD_PARTY_NOTICES "dist/$name/bin/"
done

# Developer ID sign the darwin slices before anything packs them: the
# installer zips, the product manifest pins, and the notarized universal
# all bind to the signed bytes.
DIST_DIR=dist ./scripts/sign-release.sh

for pair in $targets; do
	os=${pair%/*}
	arch=${pair#*/}
	name="pylos-$os-$arch"
	(cd "dist/$name" && zip -q -rX "../pylos-$tag-$os-$arch.zip" bin LICENSE NOTICE)
done

# Universal darwin zip: the lipo-merged, re-signed fat binary submitted to
# Apple notary and shipped as provenance next to the installer zips. It
# needs the per-target darwin binaries, so this runs before their dirs go.
DIST_DIR=dist VERSION="$tag" ./scripts/notarize-release.sh

# Smoke test the host platform's artifact: correct version, runs.
case "$(uname -s):$(uname -m)" in
	Linux:x86_64|Linux:amd64) host=linux-amd64 ;;
	Linux:arm64|Linux:aarch64) host=linux-arm64 ;;
	Darwin:x86_64|Darwin:amd64) host=darwin-amd64 ;;
	Darwin:arm64) host=darwin-arm64 ;;
	*) host="" ;;
esac
if [ -n "$host" ]; then
	smoke="$(mktemp -d)"
	unzip -q "dist/pylos-$tag-$host.zip" -d "$smoke"
	got="$("$smoke/bin/pylos" --version)"
	[ "$got" = "pylos $version" ] || { echo "smoke test failed: '$got'" >&2; exit 1; }
	rm -rf "$smoke"
	echo "== smoke ok ($host)"
fi

# Skeleton from tracked content only: the pylos/ tree IS the ledger
# payload, archived verbatim so what install.sh places in a fresh
# ledger is exactly what this folder holds. cli/, scripts/, the
# manual, and the example ledger stay out: none of them is ledger
# content.
#
# The product manifest is generated, not tracked: it lists exactly
# what self-update may replace, so the updater can three-way every
# product file against user edits. It is generated ledger-relative
# (--pylos pylos) so installed ledgers can hash-compare directly.
product_manifest="$(mktemp)"
pin_args=()
for p in "${pins[@]}"; do pin_args+=("--binary" "$p"); done
./pylos/bin/pylos manifest product --release-version "$tag" --pylos pylos "${pin_args[@]}" > "$product_manifest" \
	|| { echo "product manifest build failed; sweep before releasing" >&2; rm -f "$product_manifest"; exit 1; }
for pair in $targets; do rm -rf "dist/pylos-${pair%/*}-${pair#*/}"; done

stage="$(mktemp -d)"
# strip-components drops the pylos/ prefix: the tarball root is the
# ledger itself, so install.sh's mv stage DEST lands the ledger at the
# target directory.
git archive --format=tar HEAD pylos \
	| tar -x --strip-components=1 -C "$stage"
cp "$product_manifest" "$stage/manifests/product.json"
(cd "$stage" && zip -q -rX "$repo_root/dist/pylos-kb-$tag.zip" .)
rm -rf "$stage" "$product_manifest"

(cd dist && { sha256sum pylos-* 2>/dev/null || shasum -a 256 pylos-*; } > checksums.txt)

# One SSHSIG over checksums.txt authenticates the whole release: the
# installer already gates every asset on the sha256 list, so signing
# the list signs everything under it. Signing is mandatory: no key,
# no release. The key lives in the shared key folder; PYLOS_SIGNING_KEY
# overrides for a different key.
signing_key="${PYLOS_SIGNING_KEY:-$HOME/Dev/Sign-Keys-Certs/xyz-actitud/pylons-release}"
[ -f "$signing_key" ] || { echo "release signing key not found at $signing_key (override with PYLOS_SIGNING_KEY)" >&2; exit 1; }
ssh-keygen -Y sign -f "$signing_key" -n pylons-release dist/checksums.txt

# Installer smoke: the real install.sh against the real signed
# artifacts over file://, before anything ships.
if [ -n "$host" ]; then
	installer_smoke="$(mktemp -d)"
	dist_url="file://$PWD/dist"
	install_sh="$PWD/scripts/install.sh"
	# install.sh takes a plain folder name, so it runs from the smoke
	# directory and installs binroot/ in place.
	(cd "$installer_smoke" && mkdir -p binroot && PYLOS_BASE_URL="$dist_url" PYLOS_VERSION="$tag" bash "$install_sh" --bin-only binroot)
	got="$("$installer_smoke/binroot/bin/pylos" --version)"
	[ "$got" = "pylos $version" ] || { echo "installer smoke failed: '$got' (want pylos $version)" >&2; rm -rf "$installer_smoke"; exit 1; }
	rm -rf "$installer_smoke"
	echo "== installer smoke ok ($host)"
fi

# Draft first: a partial upload must never become the public latest.
if gh release view "$tag" >/dev/null 2>&1; then
	echo "release $tag exists; uploading assets"
	gh release upload "$tag" dist/pylos-* dist/checksums.txt dist/checksums.txt.sig --clobber
else
	gh release create "$tag" --draft --target "$head_sha" --title "$tag" --generate-notes
	gh release upload "$tag" dist/pylos-* dist/checksums.txt dist/checksums.txt.sig
	gh release edit "$tag" --draft=false
fi

echo "release $tag published"
