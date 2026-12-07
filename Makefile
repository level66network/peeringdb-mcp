.PHONY: build test lint vuln notices

build:
	go build -o peeringdb-mcp .

test:
	go test -race -cover ./...

lint:
	test -z "$$(gofmt -l *.go internal)"
	go vet ./...
	scripts/notices.sh | diff THIRD_PARTY_NOTICES -

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...

notices:
	scripts/notices.sh > THIRD_PARTY_NOTICES
