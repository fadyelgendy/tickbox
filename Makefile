BINARY := tickbox

.PHONY: build test lint run clean release-snapshot

build:
	go build -trimpath -ldflags "-s -w" -o $(BINARY) ./cmd/tickbox

test:
	go test -race ./...

lint:
	go vet ./...
	golangci-lint run

run: build
	./$(BINARY)

release-snapshot:
	goreleaser release --snapshot --clean

clean:
	$(RM) $(BINARY)
	dist/
