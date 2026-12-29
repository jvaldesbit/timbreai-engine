.PHONY: check fmt vet test build

check: fmt vet test ## everything CI runs

fmt:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "run: gofmt -w ." && exit 1)

vet:
	go vet ./...

test:
	go test -race ./...

build:
	go build -o timbre ./cmd/timbre
