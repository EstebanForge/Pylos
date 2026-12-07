# Extension examples

Reference plugins for the `pylos-ext-<name>` protocol. Copy one into `extensions/` (or anywhere on `PATH`), make it executable, and enable its name in `manifests/pylos.yaml`.

- `pylos-ext-golang`, `pylos-ext-js`, `pylos-ext-php`, `pylos-ext-ruby`, `pylos-ext-rust` answer contract resolution for their language.
- `pylos-ext-parity` answers the parity `states` and `transitions` ops for a small canonical form; copy it and swap the parsers for your language.

The CLI ignores every directory starting with `_`, so nothing here is ever dispatched as a live extension. See the Pylos manual, `docs/EXTENSIONS.md` in the Pylos source repository, for the full protocol.
