---
title: "Updating Pylos"
type: meta
status: active
created: 2026-11-27
updated: 2026-12-05
---

# Updating Pylos

How to bring an existing pylos to a new release: the `pylos` binary, the product files beside it, or both. First install lives in [INSTALL.md](INSTALL.md); command flags live in the dictionary in [USAGE.md](USAGE.md). A release never touches your zones (`packages/`, `plans/`, `quirks/`, and the rest). It updates the engine and the product layer only.

## 1. Check what you run

`pylos --version` prints the engine version. The last applied release is recorded in `manifests/product.json` under `version`; that file exists after the first update or a fresh install.

## 2. Pick an update path

| Goal | Command | Touches |
|---|---|---|
| Everything, simplest | Re-run the piped installer against the ledger directory | Binary and product files |
| Everything, manual | Download a release, then `pylos self-update --from <dir>` | Binary and product files |
| Binary only | `install.sh --bin-only <ledger-dir>` | `bin/` only |

## 3. The piped installer (recommended)

Run the same command as the first install, with the ledger directory as the target:

```bash
curl -fsSL https://raw.githubusercontent.com/EstebanForge/Pylos/main/scripts/install.sh | bash -s -- path/to/ledger
```

The installer sees `manifests/pylos.yaml` in the target, downloads the latest release, verifies the release signature and `checksums.txt`, and hands the staged release to the new binary. The binary runs `self-update` under the hood; section 5 says what that does. Pin a version, or read from a local bundle:

```bash
curl -fsSL ... | PYLOS_VERSION=0.10.4 bash -s -- path/to/ledger
curl -fsSL ... | PYLOS_BASE_URL=file:///mnt/offline PYLOS_VERSION=0.10.4 bash -s -- path/to/ledger
```

If the run ends with `update applied with kept edits`, some files carried your edits. Review them (section 6), then run the same command again; the rerun ends clean.

## 4. Manual self-update

Download `pylos-<tag>-<os>-<arch>.tar.gz` and `pylos-kb-<tag>.tar.gz` from the releases page. Verify the signature on `checksums.txt` first (the one-time `allowed_signers` setup is in `docs/INSTALL.md`), then verify both archives against it, then stage and update:

```bash
ssh-keygen -Y verify -f allowed_signers -I pylons-release -n pylons-release -s checksums.txt.sig < checksums.txt
mkdir stage
tar -xzf pylons-0.10.4-linux-amd64.tar.gz -C stage
tar -xzf pylons-kb-0.10.4.tar.gz -C stage        # the release manifest lands here
./stage/bin/pylos self-update --from stage --pylos path/to/ledger --dry-run   # preview
./stage/bin/pylos self-update --from stage --pylos path/to/ledger
```

Both archives go into one stage: the platform tarball brings `bin/`, the kb tarball brings the product files and `manifests/product.json`. `--from` is required; `self-update` refuses to run without a staged release directory. The staged files are checked against the release manifest before anything is written. Use `--force` only when you want the shipped copies to win over local edits (the backups of section 5 keep your versions).

## 5. What the update does to your files

The engine reads `manifests/product.json`: one hash per product file as the last applied release shipped it. Then, per staged file:

| State of the file on disk | Result |
|---|---|
| Unmodified since the last release (hash matches the record) | Replaced with the new shipped copy |
| Agents guide (`AGENTS.md` at the root, in a shipped zone, or under `bin/` or `extensions/`) with any local edit | Always replaced with the new shipped copy; your edit is backed up first and PYLON086 points you at `AGENTS.custom.md` |
| Edited by you, unchanged upstream | Kept as you wrote it |
| Edited by you, changed upstream | Your edit stays; the new copy lands beside it as `<name>.pylos-new` |
| Missing on disk | Installed fresh |

Every replaced file is backed up under `_pylos-backup/<old-version>/` before it is overwritten. Same-version re-releases get `<old-version>-2`, `<old-version>-3`, and so on. The `pylos` binary swaps last. A `--dry-run` prints the plan and writes nothing.

`AGENTS.custom.md` files sit beside every guide and work the other way: the update creates one when it is missing (a new zone ships, an init-seeded ledger gains its first companion) and never reads, rewrites, drifts, or backs up an existing one. Whatever you wrote there stays exactly as you wrote it.

One lag to know: the binary that classifies the update is the one you run. A binary older than 1.5.0 predates the always-replace rule for guides, so a manual `old-binary self-update --from` drift-keeps an edited guide on the first hop and replaces it on the second. `scripts/install.sh` hands the staged release to the staged binary, which replaces immediately.

## 6. Review drift, then converge

Exit code `4` means the update applied and some files carried your edits. That is the mechanism working, not a failure:

1. Open each `<name>.pylos-new` copy and compare with its neighbor.
2. Merge what you want, or delete the copy.
3. Run the same update command again. The release is now recorded, so your edited files count as current, and the run exits `0`.

Exit `1` is a real failure. The ledger is intact and the message names the problem.

## 7. Ledgers from before product manifests

A ledger without `manifests/product.json` has no release record to compare against. The first update therefore reports every product file as drifted. That is the expected first-pass shape. Either resolve each `.pylos-new` copy by hand, or run once with `--force` to accept the shipped state, then re-run clean. The run records `manifests/product.json`; every later update three-ways normally. On that first pass the backups land under `_pylos-backup/unknown/`, because there is no old version to name.

## 8. Binary-only updates

When only the engine changed, skip the file merge:

```bash
curl -fsSL ... | bash -s -- --bin-only path/to/ledger
```

`--bin-only` needs an existing directory. It strips the tarball's `bin/` into the ledger's `bin/` and stops; it never scaffolds, initializes git, or touches hooks. Gate hooks are thin shims that call `bin/pylos`, so a binary swap is enough.

## 9. Migrating decision archives

Releases after 1.0.2 drop the decisions archive flow. The `decisions/` status vocabulary is `proposed` and `accepted` only, and a superseding decision deletes its predecessor in the same change that adds it.

If your ledger has a `decisions/archive/` folder, delete the files in it; git keeps the history. Decisions still carrying `status: superseded` or `status: deprecated` fail lint until they are gone.

## 10. Migrating from Pylons 1.0.x to Pylos 1.1.0

Pylos 1.1.0 renames the product, repository (`EstebanForge/Pylos`), Go module (`github.com/estebanforge/pylos/cli`), and binary (`pylos`). The ledger unit stays `pylon` (`PYLON0xx` rule IDs are unchanged), while ledger identifiers singularize: `--pylon`, `manifests/pylon.yaml`, `pylon.root`, `pylon-docs/`, and `PYLOS_*` environment variables.

To upgrade an existing 1.0.x ledger in place:

1. Rename `manifests/pylons.yaml` to `manifests/pylon.yaml` (and `manifests/pylons.example.yaml` to `manifests/pylon.example.yaml`, if present).
2. Run the piped installer against the ledger directory (or `install.sh --bin-only <ledger>`), then run `./bin/pylos install --force` to refresh `.githooks/` for `bin/pylos`.
3. For any mapped code repository, re-run `./bin/pylos install --project <alias> --force` from the ledger so `.pylon-githooks/` and `git config pylon.root` replace the old `pylons.root` pointer.
4. Remove the old `bin/pylon` binary once `bin/pylos --version` succeeds.

## 11. Migrating the ledger unit to pylos naming

The pylos/ rename moves every ledger-unit identifier from `pylon` to `pylos`: the `--pylos` flag, `manifests/pylos.yaml`, the `pylos.root` git-config pointer, `pylos-docs/`, `_pylos/` receipts, `.pylos-review-brief.md`, `pylos-ext-*` extensions, the `pylos://` scheme, and `PYLOS_*` environment variables. `PYLON0xx` rule IDs, `PYLON-CHECK-*` gate IDs, and the `Pylon-Gate` trailer are unchanged: each rule is a single PYLON.

To upgrade an existing 1.2.x ledger in place:

1. Rename `manifests/pylon.yaml` to `manifests/pylos.yaml` (and `manifests/pylon.example.yaml` to `manifests/pylos.example.yaml`, if present).
2. Run the piped installer against the ledger directory, then run `./bin/pylos install --force` to refresh `.githooks/` for the new `PYLOS_HOOKS_OPTIONAL` opt-out.
3. For any mapped code repository, re-run `./bin/pylos install --project <alias> --force` from the ledger so `.pylos-githooks/` and `git config pylos.root` replace the old `.pylon-githooks` wiring.
4. Rename the `pylon-docs/` folder to `pylos-docs/` if your ledger carries it, and replace `pylon://` references with `pylos://` across your documents.
5. `pylos lint` and `pylos doctor` verify the result; `git config --local --unset pylon.root` removes the stale pointer if install did not.
