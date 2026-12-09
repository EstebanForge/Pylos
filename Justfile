default:
    @just --list

# Build the engine binary to pylos/bin/pylos
build:
    go build -C cli -o ../pylos/bin/pylos ./cmd/pylos

# Run all engine tests (builds the binary first: cmd tests exec it)
test:
    go build -C cli -o ../pylos/bin/pylos ./cmd/pylos
    cd cli && go test ./...

# Local CI gate: gofmt, vet, tests, own-ledger lint
ci:
    test -z "$(gofmt -l cli)"
    go build -C cli -o ../pylos/bin/pylos ./cmd/pylos
    cd cli && go vet ./... && go test ./...
    ./pylos/bin/pylos lint --pylos pylos

# Full release pipeline: gates, cross-build, sign, notarize, pack, publish
release *args:
    ./scripts/release.sh {{args}}
