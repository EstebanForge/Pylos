# What Pylos is

Pylos is a plain-text ledger and map of a platform, and an enforcer of the rules the team lays down, checked against the code. Three jobs in one artifact:

- **The ledger.** Decisions, quirks, plans, and conventions live as Markdown files with structured frontmatter, versioned in git beside the code they describe. What was decided, what nearly broke, what is provisional.
- **The map.** Package docs record what each project does, what depends on what, and which interfaces are safe to build on, with typed contracts (`kind` + `id`) the engine resolves against real code.
- **The enforcer.** The `pylos` binary re-checks the claims on every commit. A symbol, route, or machine transition the map declares must exist in code, or the gate fails. The map cannot quietly rot into fiction.

The engine is deterministic: zero model calls, closed vocabularies, stable rule IDs (`PYLON0xx`), and two grades only. `FORCED` stops work; `ADVISORY` informs. That contract is the product's spine; see `SPINE.md`.

## Pylos the product

The installable copy of Pylos, what users will see and use, lives at: `pylos/`

## Pylos CLI

- Go module `github.com/estebanforge/pylos/cli` (Go 1.27+, single dep `gopkg.in/yaml.v3`). No cobra: hand-rolled dispatch in `cli/cmd/pylos/main.go`.
- Source guide with per-package layout: `cli/AGENTS.md` (read before editing the engine). Agent loop for ledger work: `protocols/agent.md`.
- Build: `cd cli && go build -o ../pylos/bin/pylos ./cmd/pylos` (no `go.mod` at repo root — never `go build` from the root).
- Test all: build first (`cd cli && go build -o ../pylos/bin/pylos ./cmd/pylos`), then `cd cli && go test ./...`; the `cmd/pylos` tests exec the built binary and a fresh clone fails without it. Single: `cd cli && go test ./internal/resolve -run Name`. Vet: `cd cli && go vet ./...`.
- Format: `gofmt -l cli` (release gate; run `gofmt -w` on touched files).
- Exit codes: `0` clean/advisory, `1` FORCED finding, `2` usage/setup error, `3` no ledger root, `4` update applied with drift (self-update).
- Lint the product's own ledger: `./pylos/bin/pylos lint --pylos pylos`; gates: `pylos gate pre-commit|pre-push`; refresh accepted debt with `pylos lint --update-baseline --pylos pylos`.

## Product project structure

- `cli/` — the engine (this is the product code): `cmd/pylos/` entry + dispatch; `internal/config/` pylos.yaml loader; `internal/resolve/` frontmatter, URI + contract resolvers, BM25 search, language/external extensions; `internal/rules/` PYLON catalog, lint passes, check/contract/staleness/review, package-manifest builder; `internal/report/` human/json/sarif renderers; `internal/install/` gate hooks + installer; `internal/protocols/` protocol loader/renderer; `internal/sync/` retrieval/refresh; `internal/version/` pins `Version` (the release tag must match it).
- `cli/docs/` — engine-facing reference (machine contract, vocabulary, extension protocol). Not shipped; end-user equivalents live in `pylos/pylos-docs/`.
- `pylos/` — the installable ledger payload: zones (`packages/ decisions/ quirks/ conventions/ plans/ tickets/ investigations/ proposals/ domain/ references/ runbooks/ prompts/ skills/ templates/ protocols/ extensions/`) plus `manifests/` and `pylos-docs/`. Releases archive this folder verbatim.
- `pylos/manifests/` — `rules.json`, `packages.json`, `parity.json`, `ratchet.json`, `vocabulary.json`, `extensions.json`, `pylos.yaml` (+ `.example.*` twins). Generated files: never hand-edit.
- `docs/` — source-repo manual: `USAGE.md` (canonical command dictionary, single source), `FEATURES.md`, `INSTALL.md`, `CHANGELOG.md`, `ROADMAP.md`, `SPINE.md`, `EXTENSIONS.md`, `INDEX.md`.
- `scripts/` — `install.sh` (bootstrap a ledger; `--bin-only .` drops the binary into an existing dir), `release.sh` (the CI: gates, cross-build, sign, notarize, pack, checksum, publish), `sign-release.sh` + `notarize-release.sh` (the Developer ID signing and notary steps release.sh calls).
- `dist/` — release artifacts. `examples/ledger/` — sample ledger. No CI workflows; a thin Justfile wraps the gates (`build`, `test`, `ci`, `release`), and `scripts/release.sh` stays the single release path.

## Working on Pylos the product

- Determinism is the spine: no model calls, no network in the engine, closed vocabularies, stable `PYLON0xx` IDs. A change that breaks reproducibility is a design defect, not a trade-off.
- Test-first: `go test ./...` before and after every engine change. Bugs reproduce fail-first; new rules ship with tests.
- After editing rules in `internal/rules/catalog.go`, regenerate: `../pylos/bin/pylos manifest rules --pylos ../pylos`. Same for `manifest packages` after package-doc edits. Verify regeneration is byte-stable (it must be).
- Shipped work: add a `docs/CHANGELOG.md` entry in the same change; delete the item from `docs/ROADMAP.md` when it ships (never mark in place). `USAGE.md` is the command dictionary — a new or changed command updates it, and `FEATURES.md` points there, never duplicates it.
- Ledger docs are dogfooded: they pass this repo's own lint. Write ASD-STE100 (short sentences), keep frontmatter typed per `manifests/vocabulary.json`, underscore-prefixed dirs are never linted/indexed.
- Keep `internal/resolve/` dependency-light; language-specific resolvers go in `resolve/extension.go`, external ones as `pylos-ext-<name>` executables (protocol: `cli/docs/extension-protocol.md`).
- Release: `just release [tag]` (wraps `scripts/release.sh [tag]`) — bare semver, tag must equal `cli/internal/version`'s `Version`; requires a pushed, clean tree; gates gofmt + vet + tests + own-ledger lint + AppleDouble sweep; Developer ID signs the darwin binaries and notarizes the universal zip (shared key folder `~/Dev/Sign-Keys-Certs/xyz-actitud/`, identifier `xyz.actitud.pylos`); the release SSHSIG signs `checksums.txt` with `pylons-release` from the same shared key folder (override the key with `PYLOS_SIGNING_KEY`; the principal stays `pylons-release` to match `RELEASE_PUB` in `scripts/install.sh`); cross-builds linux/darwin (amd64+arm64) + windows as zip assets, packs the `pylos/` skeleton, smokes the install, then creates the draft release and publishes it. `scripts/install.sh` is the distribution channel (curl-piped, needs unzip): each install places a self-contained `pylos` inside its ledger, and several ledgers per machine are the designed model — no package-manager formula.
- Verify wire-level, not unit-only: gates green means `gate pre-commit` + `gate pre-push` exit 0 on the product ledger, not just package tests.

## Commits

Conventional Commits, imperative, no trailing period: `fix:`, `feat:`, `docs:`, `chore(release): X.Y.Z`. Short WHY-first body. No AI attribution or sign-offs.
