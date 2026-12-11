---
title: "Installing into an Existing Project"
type: reference
status: active
created: 2026-12-08
updated: 2026-12-08
owners: [Pylos]
sources: []
description: "Where a ledger can live: the supported layouts for adopting Pylos in an existing workspace, monorepo, or single repository."
tags: [install, adoption, reference]
---

# Installing into an existing project

You do not install Pylos into your code. You place one ledger directory somewhere on disk, and the ledger points at your code through `manifests/pylos.yaml`. The engine binary lives inside the ledger (`bin/pylos`), so the ledger is self-contained: copy it, move it, or keep several on one machine. Nothing outside the ledger directory is written, except the hooks you ask for in step "Wire the code repositories".

The only real decision is where the ledger lives. This document shows the supported layouts, with a directory tree for each. Pick the one that matches your situation; the commands after install are the same in every layout.

## Choose the layout

| Your situation | Layout |
| --- | --- |
| Several repositories and packages, one shared map | [Hub beside the code](#1-hub-beside-the-code) |
| One repository or a monorepo; docs should version with the code | [Inside the repository](#2-inside-the-repository) |
| The map is a team artifact, cloned like any repository | [Standalone ledger repository](#3-standalone-ledger-repository) |
| A docs directory predates Pylos and must keep its content | [Bin-only adoption](#4-bin-only-adoption-of-an-existing-directory) |

Every layout uses the same installer. A fresh install needs a target directory that does not exist yet; the installer creates it, downloads and verifies the release, unpacks the skeleton, and runs `git init` inside it. A directory that already exists is either a Pylos to update in place or a foreign directory the installer refuses to touch.

## 1. Hub beside the code

One ledger sits in a workspace folder, next to the checkouts it tracks. This is the layout the installer assumes, and the one to choose when your code is several repositories: services, apps, libraries, or vendor packages. One map covers all of them.

```text
~/dev/workspace/
├── pylos/                      # the ledger: its own git repository, no remote
│   ├── bin/pylos               # the engine, self-contained
│   ├── manifests/pylos.yaml    # projects: billing-api, web, vault
│   ├── packages/               # one manifest per tracked repository
│   ├── decisions/
│   └── ...
├── billing-api/                # repository 1
├── web/                        # repository 2
└── vault/                      # repository 3
```

Install and register:

```bash
cd ~/dev/workspace
curl -fsSL https://raw.githubusercontent.com/EstebanForge/Pylos/main/scripts/install.sh | bash
```

Then edit `pylos/manifests/pylos.yaml`. Each key under `projects:` is an alias; each alias points at one checkout, relative to the ledger root:

```yaml
version: 1
projects:
  billing-api:
    path: ../billing-api
    ref: main
    extensions: [go]
  web:
    path: ../web
    extensions: [typescript]
  vault:
    path: ../vault
    tier: core
```

Links in ledger documents now name code as `repo://billing-api/cmd/server/main.go`. The engine reads the checkout through the alias, so the ledger never stores machine-specific absolute paths.

## 2. Inside the repository

The ledger lives inside the repository it tracks, at the repository root. Choose this for a monorepo, or for a single repository whose documentation should sit with the code. One project alias names the whole repository; its path is `..`, the ledger's parent.

```text
acme-platform/                   # the repository (git root)
├── services/api/
├── services/worker/
├── web/dashboard/
├── packages/shared-ui/
└── pylos/                       # the ledger
    ├── bin/pylos
    ├── manifests/pylos.yaml     # projects: platform -> ..
    └── ...
```

```yaml
version: 1
extensions: [go, typescript]
projects:
  platform:
    path: ..
    ref: main
```

Install from the repository root:

```bash
cd acme-platform
curl -fsSL https://raw.githubusercontent.com/EstebanForge/Pylos/main/scripts/install.sh | bash -s -- pylos
```

The installer gives the ledger its own git repository inside `pylos/`, so the ledger's history stays separate from the repository's history. Git treats `pylos/` as an embedded repository; commit it as a submodule if the ledger must travel with clones. Two layouts cover the common cases:

| Variant | How | What you gain, what you lose |
| --- | --- | --- |
| Ledger with its own repository (installer default) | Run the installer as above | Ledger hooks gate ledger commits; ledger history is separate; `pylos sync` works. The ledger does not travel with plain clones; use a submodule or share it as layout 3. |
| Ledger files tracked by the repository itself | Unpack the release tarballs into `pylos/` by hand (see the manual install in `docs/INSTALL.md`); do not run `git init` inside `pylos/`; commit `pylos/` in the repository. Or run the installer, then remove the fresh `pylos/.git` (it holds only the scaffold commit) and commit `pylos/`. | Documentation versions with the code, one history, no submodule. The ledger hook gates cannot wire here (`pylos install` reports that the ledger is not a repository root); gate the repository instead with `install --project platform`, and run `pylos lint` in CI as the ledger-side backstop. `pylos sync` has nothing to fetch. |

In both variants, wire the repository's commit gate the same way:

```bash
cd acme-platform/pylos
./bin/pylos install --project platform
```

This writes a shim under `.pylos-githooks/` at the repository root, points the repository's local `core.hooksPath` there, and records the ledger location in the repository's local `pylos.root` git config. From then on, every commit in the repository passes its staged paths through the ledger's checks.

## 3. Standalone ledger repository

The ledger is a repository of its own, with a remote, cloned by every teammate beside their checkouts. Choose this when the map is a team artifact: the architecture record outlives any one checkout, reviews land as commits, and CI checks out the ledger beside the code. The Pylos source repository itself is this layout.

```text
~/dev/workspace/
├── acme-pylos/                 # cloned from git@example.com:acme/acme-pylos.git
│   ├── bin/pylos
│   ├── manifests/pylos.yaml
│   └── ...
├── acme-platform/              # cloned from the code remote
└── billing-api/                # cloned from the code remote
```

The clone carries the full skeleton; add the binary with `--bin-only`, or run the installer against the cloned directory to refresh it in place:

```bash
git clone git@example.com:acme/acme-pylos.git && cd acme-pylos
curl -fsSL https://raw.githubusercontent.com/EstebanForge/Pylos/main/scripts/install.sh | bash -s -- --bin-only .
```

Each teammate edits the `projects:` paths in their clone, because the layout is per-clone state, not team state. Keep those paths relative and the map survives any checkout location. Push the ledger to its remote; `pylos sync` fetches and fast-forwards it like any repository. CI checks out the ledger beside the code and runs `pylos lint` and `pylos check`; the boundary and the workflow live in `ci-server-boundary.md`.

## 4. Bin-only adoption of an existing directory

An established documentation directory can adopt the engine without losing its content: `--bin-only` places `bin/pylos` and its license files into the existing directory and touches nothing else. No scaffolding, no git, no hooks. Configuration then absorbs your frontmatter conventions, your URI schemes, and your accepted debt, one knob at a time. The full procedure is `adopting.md`.

```bash
cd ~/dev/legacy-docs
curl -fsSL https://raw.githubusercontent.com/EstebanForge/Pylos/main/scripts/install.sh | bash -s -- --bin-only .
```

## What a fresh install creates and refuses

A fresh install into a new directory creates:

- `bin/pylos`, the engine binary, plus its license files.
- The full skeleton: `manifests/pylos.yaml`, every zone folder, `templates/`, `protocols/`, `pylos-docs/`.
- A fresh git repository with no remote, and an initial scaffold commit.
- The gate hooks in `.githooks/`, wired through `core.hooksPath`.

The installer refuses to:

- overwrite a directory that exists and holds no `manifests/pylos.yaml`;
- touch a directory that holds a git repository but no `manifests/pylos.yaml`;
- run a fresh install into `.`;
- install a release whose signature or checksums fail verification.

A directory that already holds a Pylos updates in place instead: the new binary runs `self-update`, your edits come back as `.pylos-new` copies for review, and user files are never touched. `AGENTS.md` files are product domain: updates overwrite them, and `AGENTS.custom.md` is where your edits live — shipped empty beside every guide, created for new zones, never rewritten by an update. The procedure is `docs/UPDATING.md`.

Installer variants:

```bash
curl -fsSL https://raw.githubusercontent.com/EstebanForge/Pylos/main/scripts/install.sh | bash -s -- my-ledger   # custom directory name
curl -fsSL https://raw.githubusercontent.com/EstebanForge/Pylos/main/scripts/install.sh | bash -s -- --agents    # also add a pointer to the parent AGENTS.md
curl -fsSL https://raw.githubusercontent.com/EstebanForge/Pylos/main/scripts/install.sh | PYLOS_VERSION=1.2.5 bash   # pinned version
curl -fsSL https://raw.githubusercontent.com/EstebanForge/Pylos/main/scripts/install.sh | PYLOS_BASE_URL=file:///path/to/assets PYLOS_VERSION=1.2.5 bash   # offline bundle
```

The installer needs `bash`, `curl` or `wget`, a sha256 tool, and `ssh-keygen` 8.2 or newer. A container without `bash` takes the manual install: unpack the release tarballs into one directory, run `git init`, then `./bin/pylos install --pylos .`.

## After install, in any layout

1. Register your repositories under `projects:` in `manifests/pylos.yaml`. The full schema is `pylos-yaml.md`.
2. Regenerate the manifests: `./bin/pylos manifest rules`, `./bin/pylos manifest packages`, `./bin/pylos manifest vocabulary`.
3. Wire each repository: `./bin/pylos install --project <alias>`. The installer refuses a checkout that is not a repository root, and refuses to replace another tool's `core.hooksPath` unless you pass `--force`.
4. Verify: `./bin/pylos doctor`, `./bin/pylos brief`, `./bin/pylos lint`. All exit 0 on a fresh skeleton.
5. Walk the embedded setup guide for the rest: `./bin/pylos skill first-time-setup`.

Updating later uses the same installer against the existing ledger directory, or `./bin/pylos self-update`; see `docs/UPDATING.md`.
