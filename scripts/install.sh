#!/usr/bin/env bash
# One-time Pylos installer: places a working pylos in ./pylos (or
# the directory you name), with the pylos binary and its own git
# repository.
#
#   curl -fsSL https://raw.githubusercontent.com/EstebanForge/Pylos/main/scripts/install.sh | bash
#   curl -fsSL ... | bash -s -- my-kb                  # custom directory
#   curl -fsSL ... | bash -s -- --agents               # also add pointer to parent AGENTS.md/CLAUDE.md/GEMINI.md
#   curl -fsSL ... | PYLOS_VERSION=0.2.0 bash        # pinned version
#   PYLOS_BASE_URL=https://mirror.example/dl         # asset mirror (optional)
#   PYLOS_BASE_URL=file:///path/to/assets            # offline bundle (air-gapped install)
#   curl -fsSL ... | bash -s -- --bin-only .          # binary only, into an existing directory
#
# Run from a file (bash install.sh) the installer asks for the ledger
# folder name, default pylos. A piped install takes the default or
# the positional argument without a prompt. A fresh install creates
# the ledger with its own remote-less git repository; an install over
# an existing pylos updates it in place and never touches user files.
#
# --bin-only places bin/pylos (with its license files) into an
# existing directory and nothing else: no scaffolding, no git, no
# hooks. For ledgers that predate Pylos.
#
# Requires bash, curl or wget, a sha256 tool, and ssh-keygen (the
# SSHSIG verify needs OpenSSH 8.2+). The installer never
# touches anything outside the target directory.
main() {
	set -euo pipefail

	REPO="EstebanForge/Pylos"
	VERSION="${PYLOS_VERSION:-latest}"
	BIN_ONLY=0
	ADD_AGENTS=0
	DEST_ARG=""
	# The release signing public key; principal pylons-release. The
	# private key stays off-repo. Rotation re-signs checksums.txt of
	# every live release (docs/INSTALL.md).
	RELEASE_PUB="pylons-release ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIIFs2hnbQwCY456oNIYhT2fA0M0aPlTdKBi6rzOQ1Kj0"
	while [ "$#" -gt 0 ]; do
		case "$1" in
			--bin-only) BIN_ONLY=1 ;;
			--agents) ADD_AGENTS=1 ;;
			--)
				shift
				if [ "$#" -gt 0 ] && [ -z "$DEST_ARG" ]; then
					DEST_ARG="$1"
				fi
				break
				;;
			-*)
				printf 'pylos-install: unknown flag: %s\n' "$1" >&2
				exit 2
				;;
			*)
				if [ -z "$DEST_ARG" ]; then
					DEST_ARG="$1"
				else
					printf 'pylos-install: unexpected argument: %s\n' "$1" >&2
					exit 2
				fi
				;;
		esac
		shift
	done
	if [ -z "$DEST_ARG" ] && [ "$BIN_ONLY" != 1 ] && [ -t 0 ]; then
		# Ask for the ledger folder name. A piped install (curl | bash)
		# has the script on stdin, so -t 0 is false there and the
		# default applies without a prompt.
		printf 'pylos-install: ledger folder name [pylos]: '
		IFS= read -r answer || answer=""
		DEST="${answer:-pylos}"
	else
		DEST="${DEST_ARG:-pylos}"
	fi
	if [ "$BIN_ONLY" != 1 ] && [ "$ADD_AGENTS" != 1 ] && [ -t 0 ] && ! { [ -d "$DEST" ] && [ -f "$DEST/manifests/pylos.yaml" ]; }; then
		printf 'pylos-install: add Pylos pointer to parent AGENTS.md (or existing CLAUDE.md/GEMINI.md)? [y/N]: '
		IFS= read -r agents_answer || agents_answer=""
		case "$agents_answer" in
			[yY]|[yY][eE][sS]) ADD_AGENTS=1 ;;
		esac
	fi
	log() { printf 'pylos-install: %s\n' "$*"; }
	die() { printf 'pylos-install: %s\n' "$*" >&2; exit 1; }

	while [ "$DEST" != "/" ] && [ "${DEST%/}" != "$DEST" ]; do
		DEST="${DEST%/}"
	done
	DEST="${DEST#./}"
	[ -n "$DEST" ] || DEST="."
	case "$DEST" in
		""|*'>'*|/) die "invalid target directory '$DEST'" ;;
	esac
	printf -v q '%q' "$DEST"
	printf -v q2 '%q' "$DEST"

	# --- tools, up front ------------------------------------------------
	command -v curl >/dev/null 2>&1 || command -v wget >/dev/null 2>&1 ||
		die "need curl or wget to download"
	command -v unzip >/dev/null 2>&1 || die "need unzip to extract release archives"
	command -v sha256sum >/dev/null 2>&1 || command -v shasum >/dev/null 2>&1 ||
		command -v openssl >/dev/null 2>&1 || die "need sha256sum, shasum, or openssl"
	command -v ssh-keygen >/dev/null 2>&1 ||
		die "need ssh-keygen (OpenSSH 8.2+) to verify the release signature"

	fetch() { # fetch <url> <outfile>
		case "$1" in
			file://*)
				# A local mirror (file://) serves air-gapped installs
				# and offline bundles; no network transport runs.
				cp "${1#file://}" "$2"
				;;
			*)
				if command -v curl >/dev/null 2>&1; then
					curl -fsSL --proto '=https' --tlsv1.2 "$1" -o "$2"
				else
					wget -qO "$2" --secure-protocol=TLSv1_2 "$1"
				fi
				;;
		esac
	}
	sum() { # sum <file> -> sha256 hex
		if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1
		elif command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | cut -d' ' -f1
		else openssl dgst -sha256 -r "$1" | cut -d' ' -f1
		fi
	}

	# --- platform -------------------------------------------------------
	case "$(uname -s)" in
		Linux) os=linux ;;
		Darwin) os=darwin ;;
		*) die "unsupported OS '$(uname -s)'; download a tarball manually from https://github.com/$REPO/releases" ;;
	esac
	case "$(uname -m)" in
		x86_64|amd64) arch=amd64 ;;
		arm64|aarch64) arch=arm64 ;;
		*) die "unsupported architecture '$(uname -m)'; download a tarball manually from https://github.com/$REPO/releases" ;;
	esac

	# --- resolve version ------------------------------------------------
	case "$VERSION" in
		latest)
			case "${PYLOS_BASE_URL:-}" in
				file://*) die "PYLOS_BASE_URL=file:// needs an explicit PYLOS_VERSION" ;;
			esac
			latest_url="https://github.com/$REPO/releases/latest"
			if command -v curl >/dev/null 2>&1; then
				# Ask for the redirect itself; do not follow it.
				loc="$(curl -fsS --proto '=https' -o /dev/null -w '%{redirect_url}' "$latest_url" || true)"
			else
				loc="$(wget -S --spider --max-redirect=0 "$latest_url" 2>&1 |
					tr -d '\r' | sed -n 's/^ *[Ll]ocation: *//p' | head -n1 || true)"
			fi
			case "$loc" in */releases/tag/*) VERSION="${loc##*/}" ;; *) die "could not resolve the latest release; pin one, e.g. curl ... | PYLOS_VERSION=0.2.0 bash" ;; esac
			;;
	esac
	# Semantic form only; VERSION lands in download URLs, so constrain
	# it. Bare semver everywhere: the tag, the URLs, the asset names.
	[[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$ ]] ||
		die "invalid version '$VERSION'"
	base="${PYLOS_BASE_URL:-https://github.com/$REPO/releases/download}"
	case "$base" in
		file://*) ;; # a bundle already contains the version directory
		*) base="$base/$VERSION" ;;
	esac

	if [ "$BIN_ONLY" != 1 ] && [ -d "$DEST" ] && [ -f "$DEST/manifests/pylos.yaml" ] && [ -x "$DEST/bin/pylos" ] && [ -f "$DEST/manifests/product.json" ]; then
		installed_ver="$("$DEST/bin/pylos" --version 2>/dev/null || true)"
		if [ "$installed_ver" = "pylos $VERSION" ]; then
			log "pylos at $DEST is already at $VERSION"
			if [ "$ADD_AGENTS" = 1 ]; then
				(cd "$DEST" && ./bin/pylos install --agents --pylos .) || log "agents pointer not added; run: cd $q && ./bin/pylos install --agents --pylos ."
			fi
			log "done"
			return 0
		fi
	fi

	# --- download + verify, before touching the target ------------------
	bin_asset="pylos-$VERSION-$os-$arch.zip"
	kb_asset="pylos-kb-$VERSION.zip"
	work="$(mktemp -d)"
	trap 'rm -rf "$work"' EXIT

	log "downloading $VERSION for $os/$arch"
	fetch "$base/$bin_asset" "$work/$bin_asset"
	fetch "$base/checksums.txt" "$work/checksums.txt"
	fetch "$base/checksums.txt.sig" "$work/checksums.txt.sig"
	if [ "$BIN_ONLY" != 1 ]; then
		fetch "$base/$kb_asset" "$work/$kb_asset"
	fi

	# The signature comes first: the sha256 list is only as
	# trustworthy as its signature, and an unsigned release is a
	# failed install.
	printf '%s\n' "$RELEASE_PUB" > "$work/allowed_signers"
	if ! ssh-keygen -Y verify -f "$work/allowed_signers" -I pylons-release \
		-n pylons-release -s "$work/checksums.txt.sig" \
		< "$work/checksums.txt" >/dev/null 2>&1; then
		die "release signature verification failed for checksums.txt; refusing to install"
	fi
	log "release signature verified"

	for f in "$bin_asset" $([ "$BIN_ONLY" != 1 ] && printf '%s' "$kb_asset"); do
		want="$(awk -v f="$f" '{ sub(/.*\//, "", $2); if ($2 == f) print $1 }' "$work/checksums.txt")"
		got="$(sum "$work/$f")"
		[ -n "$want" ] || die "no checksum found for $f"
		[ "$want" = "$got" ] || die "checksum mismatch for $f (want $want, got $got)"
	done
	log "checksums verified"

	if [ "$BIN_ONLY" = 1 ]; then
		# Binary-only mode: an existing ledger gets the engine and its
		# license files under bin/ and nothing else.
		[ -d "$DEST" ] || die "--bin-only needs an existing directory; $DEST does not exist"
		# The archive carries a bin/ prefix plus root-level LICENSE
		# and NOTICE. Extract whole, then lay out: engine + license
		# files flat under the target's bin/.
		mkdir -p "$DEST/bin" "$work/extract"
		unzip -q "$work/$bin_asset" -d "$work/extract"
		mv "$work/extract/bin/"* "$DEST/bin/"
		for f in LICENSE NOTICE; do
			[ -f "$work/extract/$f" ] && cp "$work/extract/$f" "$DEST/bin/$f"
			done
		chmod +x "$DEST/bin/pylos"
		printf -v q '%q' "$DEST"
		log "binary installed at $DEST/bin/pylos"
		log "next steps:"
		log "  1. write manifests/pylos.yaml in $q (see the README)"
		log "  2. $DEST/bin/pylos install --pylos $DEST"
		log "  3. consider adding bin/ to .gitignore"
		log "done"
		return 0
	fi

	mkdir -p "$work/stage"
	# KB payload first, then the platform zip over it: both zips carry
	# bin/pylos and bin/THIRD_PARTY_NOTICES, and the platform zip's
	# binary is the one that matches the host, so it must win. Plain
	# unzip prompts on overlap and dies headless.
	unzip -q "$work/$kb_asset" -d "$work/stage"
	unzip -qo "$work/$bin_asset" -d "$work/stage"
	chmod +x "$work/stage/bin/pylos"

	# --- target: fresh install or in-place update -----------------------
	if [ -d "$DEST" ] && [ -f "$DEST/manifests/pylos.yaml" ]; then
		# An installed pylos: hand the staged release to the NEW binary.
		# self-update never touches user files; it three-ways every
		# product file, backs up what it replaces under _pylos-backup,
		# and leaves your edits as .pylos-new copies for review. The
		# one carve-out: AGENTS.md files are product domain, so a guide
		# you edited is replaced anyway (backup keeps your version);
		# pylos lint flags such edits and points at AGENTS.custom.md.
		log "existing pylos at $DEST; updating in place"
		update_exit=0
		"$work/stage/bin/pylos" self-update --from "$work/stage" --pylos "$DEST" || update_exit=$?
		case "$update_exit" in
			0)
				log "update applied; run: cd $q2 && ./bin/pylos lint"
				log "remove _pylos-backup/ once clean, then review with: cd $q2 && git status"
				;;
			4)
				# Drift is the three-way mechanism working: your edits
				# were kept and the new copies sit beside them. AGENTS.md
				# guides never drift: their old copies are in _pylos-backup.
				log "update applied with kept edits; review the .pylos-new copies, merge or remove each, then run: cd $q2 && ./bin/pylos lint"
				log "edited AGENTS.md files were overwritten; your versions are under _pylos-backup/ and the edits belong in AGENTS.custom.md"
				log "if advisory counts shifted, run ./bin/pylos review ratchet --update; remove _pylos-backup/ once clean"
				;;
			*)
				die "self-update failed; inspect $DEST for .pylos-new copies, resolve each one, then run ./bin/pylos lint"
				;;
		esac
		if [ "$ADD_AGENTS" = 1 ]; then
			(cd "$DEST" && ./bin/pylos install --agents --pylos .) || log "agents pointer not added; run: cd $q && ./bin/pylos install --agents --pylos ."
		fi
		log "done"
		return 0
	fi
	[ "$DEST" = "." ] && die "fresh install needs a folder name, not '.'"
	mkdir -p "$(dirname "$DEST")"
	# An existing repository inside the target is never touched: a
	# folder holding a repo but no pylos.yaml is someone's work, not
	# a fresh install.
	[ -e "$DEST/.git" ] && die "$DEST already holds a git repository and does not look like a pylos (no manifests/pylos.yaml); refusing to touch it"
	[ -e "$DEST" ] && die "$DEST already exists and does not look like a pylos (no manifests/pylos.yaml); remove it or pass another directory"
	# Rename the whole stage dir: no pre-created target to conflict with,
	# and a failure above this line leaves nothing on disk.
	mv "$work/stage" "$DEST"

	# --- git + gates ----------------------------------------------------
	# The ledger tracks its own work: a fresh, remote-less repository
	# inside the ledger folder, never a remote and never a reuse of an
	# existing repo.
	if command -v git >/dev/null 2>&1; then
		if (cd "$DEST" && git init -q -b main 2>/dev/null || { git init -q && git symbolic-ref HEAD refs/heads/main; }); then
			log "initialized a fresh git repository in $DEST (no remote)"
			install_flags=(--pylos .)
			if [ "$ADD_AGENTS" = 1 ]; then
				install_flags+=(--agents)
			fi
			if (cd "$DEST" && ./bin/pylos install "${install_flags[@]}"); then
				log "gate hooks wired"
			else
				log "hooks not wired; run: cd $q && ./bin/pylos install ${install_flags[*]}"
			fi
			# Scaffolders commit: an untracked skeleton tracks nothing.
			if commit_err="$(cd "$DEST" && git add -A && git commit -qm "chore: scaffold pylos" 2>&1)"; then
				log "initial commit created"
			else
				log "initial commit failed: $commit_err"
				log "if git identity is missing: cd $q && git config user.name <name> && git config user.email <email> && git add -A && git commit -m 'chore: scaffold pylos'"
			fi
		else
			log "git init failed; run it later: cd $q && git init && ./bin/pylos install --pylos ."
		fi
	else
		log "git not found; run: cd $q && git init && ./bin/pylos install --pylos ."
	fi

	log "installed $VERSION in $DEST/"
	log "next steps:"
	log "  1. cd $q and register your code repositories in manifests/pylos.yaml"
	log "  2. ./bin/pylos --help"
	if [ "$ADD_AGENTS" != 1 ]; then
		log "  3. (optional) cd $q && ./bin/pylos install --agents  # add Pylos pointer to parent AGENTS.md/CLAUDE.md/GEMINI.md"
	fi
}
# Sourced callers (tests, mirrors) may pre-define the fetch surface;
# a direct run keeps the https-only transport.
if [ -z "${PYLOS_SOURCED:-}" ]; then
	main "$@"
fi
