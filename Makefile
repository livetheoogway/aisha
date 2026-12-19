BIN := bin/aisha

.PHONY: build install test lint fmt clean snapshot

build:
	go build -o $(BIN) ./cmd/aisha

install:
	go install ./cmd/aisha

test:
	go test ./...

lint:
	go vet ./...
	@test -z "$$(gofmt -l .)" || (gofmt -l .; exit 1)

fmt:
	gofmt -w .

clean:
	rm -rf bin dist

snapshot:
	goreleaser release --snapshot --clean
