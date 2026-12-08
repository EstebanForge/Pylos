---
title: "Installing and Setting Up Pylos"
type: meta
status: active
created: 2026-11-19
updated: 2026-12-08
---

# Installing and Setting Up Pylos

Pylos has two parts: the pylos itself (a directory of Markdown, `manifests/pylos.yaml`, and gate hooks) and the `pylos` Go CLI binary.

## 1. Prerequisites

- One of: the one-line installer (needs `curl` or `wget`, plus `git`), Go 1.27+ to build `pylos` from `cli/`, or a release tarball from the [GitHub releases](https://github.com/EstebanForge/Pylos/releases).
- Git (optional, used for `--changed` staged-file checks and `@branch` validation).

## 2. Install the `pylos` CLI and a Pylon

The installer places a ready-to-use pylos in `./pylos`: the `pylos` binary in `bin/`, the skeleton, a fresh git repository, and wired gate hooks. On interactive fresh installs it also asks whether to add a Pylos context pointer to the parent directory's `AGENTS.md` (or existing `CLAUDE.md` / `GEMINI.md`).

Where the ledger lives is a layout decision, not a default: beside several repositories, inside a monorepo, or as a standalone shared repository. The layouts, with a directory tree each, are in [installing.md](../pylos/pylos-docs/installing.md); this section shows the commands.

```bash
curl -fsSL https://raw.githubusercontent.com/EstebanForge/Pylos/main/scripts/install.sh | bash
```

Variants:

```bash
curl -fsSL https://raw.githubusercontent.com/EstebanForge/Pylos/main/scripts/install.sh | bash -s -- my-kb          # custom directory
curl -fsSL https://raw.githubusercontent.com/EstebanForge/Pylos/main/scripts/install.sh | bash -s -- --agents       # add parent agent pointer non-interactively
curl -fsSL https://raw.githubusercontent.com/EstebanForge/Pylos/main/scripts/install.sh | PYLOS_VERSION=0.2.0 bash  # pinned version
curl -fsSL https://raw.githubusercontent.com/EstebanForge/Pylos/main/scripts/install.sh | bash -s -- --bin-only .    # binary only, into an existing directory
```

The installer needs `bash`, `curl` or `wget`, a sha256 tool, and `ssh-keygen` (the SSHSIG verify needs OpenSSH 8.2+). Minimal containers without `bash` cannot run it; download the release tarballs manually there.

Released binaries are cross-built per platform (linux and macOS in amd64 and arm64; Windows amd64 only) with symbols and DWARF tables stripped (`-ldflags "-s -w"`, `CGO_ENABLED=0`, `-trimpath`). Every release carries `checksums.txt` and an SSH signature over it (`checksums.txt.sig`). The installer verifies the signature first, then each artifact's hash, before unpacking. An unsigned or tampered release refuses to install. Releases published before signing carry no signature; install those by hand if you need them.

To verify a release by hand, copy the `RELEASE_PUB` line out of `scripts/install.sh` into an `allowed_signers` file, then run:

```bash
ssh-keygen -Y verify -f allowed_signers -I pylons-release -n pylons-release -s checksums.txt.sig < checksums.txt
```

Rotating the signing key: generate a new ed25519 key (comment `pylons-release`), replace the `RELEASE_PUB` constant in `scripts/install.sh`, re-sign `checksums.txt` for every release that still needs installs, and upload the new `.sig` files.

To install manually instead, download `pylos-X.Y.Z-<os>-<arch>.tar.gz` and `pylos-kb-X.Y.Z.tar.gz` from a release, unpack both into one directory, run `git init`, then `./bin/pylos install --pylos .`.

## 3. Build the `pylos` CLI from Source

Build the binary into `pylos/bin/pylos` or install it onto your `PATH`:

```bash
cd cli
go test ./...
go build -o ../pylos/bin/pylos ./cmd/pylos
```

To install globally on your `PATH`:

```bash
cd cli
go install ./cmd/pylos
```

## 4. Initialize a Pylos Workspace

If starting a fresh pylos, run:

```bash
pylos init /path/to/my-ledger
```

If cloning this repository directly, `manifests/pylos.yaml`, `templates/`, `manifests/vocabulary.json`, and `protocols/` are already in place. Section 2's installer produces the same shape without the clone.

## 5. Register Tracked Projects in `manifests/pylos.yaml`

Add each project or repository you want Pylos to track in `manifests/pylos.yaml`:

```yaml
version: 1
extensions:
  - go
projects:
  core-api:
    path: ../core-api
    ref: main
    tier: core
    extensions: [typescript]
```

- `path`: Local path to the project checkout (relative to the Pylos root or absolute).
- `ref`: Default base branch for the project (defaults to `main`).
- `extensions`: Language or custom extensions enabled globally or per project.

## 6. Wire Pre-Commit and CI Gates

The repo ships gate hooks in `.githooks/`. Enable them once per clone:

```bash
./bin/pylos install
```

The command is idempotent: it writes only missing hook scripts and reports what it kept. `pylos init` wires the same hooks automatically when it runs inside a git repository.

The shipped hooks are thin shims: all gate logic lives in the compiled engine, so the shim files rarely change and `self-update` never needs to touch them. When `bin/pylos` is absent the shim falls back to whatever `pylos` is on your `PATH`, and that fallback has no version check: a stale PATH copy can run old gate logic, so keep `bin/pylos` present in the ledger you gate.

If another tool owns your hooks, `pylos install` refuses instead of silently leaving you ungated. Two ways out:

1. Chain the engine from your own hook template. Add one line to it: `bin/pylos gate pre-commit || exit 1` (and `bin/pylos gate pre-push || exit 1` for push). The engine entry is stable across releases.
2. Take over with `pylos install --force`. Your previous hook files are kept beside the new ones as `.bak` copies.

In either case, add `pylos lint` and `pylos review gate-surface` to CI as the backstop.

`pre-commit` regenerates the manifests and auto-stages drift, lints changed docs, and reviews staged proposals and quirks. `pre-push` blocks on stale manifests, full-corpus lint findings, and quirk source validation.

In CI, run full corpus validation with:

```bash
./bin/pylos lint --format sarif
```

To bring an existing pylos to a new release later, see [UPDATING.md](UPDATING.md).
