.PHONY: run stub build install uninstall test vet lint check
PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin

build:
	go build -o rimerelay ./cmd/rimerelay

run:
	go run ./cmd/rimerelay

stub:
	go run ./cmd/beeper-stub

install: build
	install -Dm755 rimerelay "$(BINDIR)/rimerelay"
	ln -sfn rimerelay "$(BINDIR)/rime"

uninstall:
	rm -f "$(BINDIR)/rimerelay" "$(BINDIR)/rime"

test:
	go test ./...

vet:
	go vet ./...

lint:
	golangci-lint run ./...

check: test vet lint
