.PHONY: check fmt vet test lint build

check: fmt vet test ## everything CI runs

fmt:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "run: gofmt -w ." && exit 1)

vet:
	go vet ./...

test:
	go test -race ./...

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run ./...

build:
	go build -o timbre ./cmd/timbre
