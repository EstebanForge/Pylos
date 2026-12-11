default:
    @just --list

# Build the engine binary to pylos/bin/pylos
build:
    CGO_ENABLED=0 go build -C cli -trimpath -ldflags="-s -w" -o ../pylos/bin/pylos ./cmd/pylos

# Run all engine tests (builds the binary first: cmd tests exec it)
test: build
    cd cli && go test ./...

# Local CI gate: gofmt, vet, tests, own-ledger lint
ci: build
    test -z "$(gofmt -l cli)"
    cd cli && go vet ./... && go test -race ./...
    ./pylos/bin/pylos lint --pylos pylos

# Full release pipeline: gates, cross-build, sign, notarize, pack, publish
release *args:
    ./scripts/release.sh {{args}}
