# Pylos CLI Source (`cli/`)

Go module (`github.com/estebanforge/pylos/cli`) for the `pylos` command-line tool.

## Layout

- `cmd/pylos/`: CLI entry point, flag dispatch, and `review-brief` command.
- `internal/config/`: `pylon.yaml` loader, project registry, and per-project extension config.
- `internal/resolve/`: YAML frontmatter parser, `repo://`/`pylon://` URI parser, core contract resolvers, drop-in language/external extensions, and BM25 search index.
- `internal/rules/`: `PYLON*` rule catalog (`manifests/rules.json`), linter passes, collision `check`, `contract`, `staleness`, `review`, and package manifest builder.
- `internal/report/`: `human`, `json`, `sarif`, and `--stop-block` renderers.
- `internal/protocols/`: Protocol loader and `text/template` renderer (reads `../protocols/*.md`, falls back to `templates/*.md`).
- `docs/`: engine-facing reference pages (`machine-contract.md`, `vocabulary.md`, `extension-protocol.md`). Not shipped to ledgers; `pylon/pylon-docs/` carries the end-user equivalents.
- The ledger lives in `pylon/` and the built binary at `pylon/bin/pylos`; build with `go build -o ../pylon/bin/pylos ./cmd/pylos`.
- `templates/`: Compiled-in default `.md` protocol templates (`//go:embed *.md`).

## Build and Test

```bash
cd cli
go build -o ../pylon/bin/pylos ./cmd/pylos
go test ./...
```

The `cmd/pylos` tests exec the built binary at `pylon/bin/pylos`; `go test` never rebuilds it, so build before testing or a fresh clone fails those tests.

## Rules

- Run `go test ./...` before and after every change.
- After adding or editing rules in `internal/rules/catalog.go`, regenerate `pylon/manifests/rules.json` via `../pylon/bin/pylos manifest rules --pylon ../pylon`.
- Keep core contract resolution dependency-light; language-specific or external resolvers belong in `internal/resolve/extension.go` or external `pylon-ext-<name>` executables.
