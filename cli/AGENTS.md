# Pylos CLI Source (`cli/`)

Go module (`github.com/estebanforge/pylos/cli`) for the `pylos` command-line tool.

## Layout

- `cmd/pylos/`: CLI entry point, flag dispatch, and `review-brief` command.
- `internal/config/`: `pylos.yaml` loader, project registry, and per-project extension config.
- `internal/resolve/`: YAML frontmatter parser, `repo://`/`pylos://` URI parser, core contract resolvers, drop-in language/external extensions, and BM25 search index.
- `internal/rules/`: `PYLON*` rule catalog (`manifests/rules.json`), linter passes, collision `check`, `contract`, `staleness`, `review`, and package manifest builder.
- `internal/report/`: `human`, `json`, `sarif`, and `--stop-block` renderers.
- `internal/protocols/`: Protocol loader and `text/template` renderer (reads `../protocols/*.md`, falls back to `templates/*.md`).
- `docs/`: engine-facing reference pages (`machine-contract.md`, `vocabulary.md`, `extension-protocol.md`). Not shipped to ledgers; `pylon/pylos-docs/` carries the end-user equivalents.
- The ledger lives in `pylon/` and the built binary at `pylos/bin/pylos`; build with `go build -o ../pylos/bin/pylos ./cmd/pylos`.
- `templates/`: Compiled-in default `.md` protocol templates (`//go:embed *.md`).

## Build and Test

```bash
cd cli
go build -o ../pylos/bin/pylos ./cmd/pylos
go test ./...
```

The `cmd/pylos` tests exec the built binary at `pylos/bin/pylos`; `go test` never rebuilds it, so build before testing or a fresh clone fails those tests.

## Regression tests and quirk guards

- Name every FORCED-grade bug regression test after the rule it pins: `TestRegression_PYLON0xx_<slug>`, in the package that owns the defect, and open its body with a `// Quirk: quirks/<file>.md` comment pointing at the ledger quirk that records the trap.
- A quirk with `guard: test` must carry `verified_by: repo://<project>/<path>_test.go::<TestName>` against a registered project, so PYLON078 resolves the pointer and fails when the test is renamed or deleted. PYLON078 grants new quirks a 30-day grace; shipped quirks must resolve.

## Rules

- Run `go test ./...` before and after every change.
- After adding or editing rules in `internal/rules/catalog.go`, regenerate `pylon/manifests/rules.json` via `../pylos/bin/pylos manifest rules --pylos ../pylon`.
- Keep core contract resolution dependency-light; language-specific or external resolvers belong in `internal/resolve/extension.go` or external `pylos-ext-<name>` executables.
