.PHONY: build test vet lint fmt check

build:
	go build -o pane .

test:
	go test -race -shuffle=on ./...

vet:
	go vet ./...

lint:
	golangci-lint run ./...

fmt:
	golangci-lint fmt ./...

check: vet lint test
