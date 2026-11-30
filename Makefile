# Hop — installation depuis les sources.
#   make install    installe hop dans $(go env GOPATH)/bin (ou $GOBIN)
#   make build      compile ./hop dans le dossier du projet
#   make test       lance les tests
#   make uninstall  retire le binaire installé

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
BINDIR  := $(or $(shell go env GOBIN),$(shell go env GOPATH)/bin)

.PHONY: install build test uninstall

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/hop
	@echo "hop $(VERSION) installé dans $(BINDIR)"

build:
	go build -ldflags "$(LDFLAGS)" -o hop ./cmd/hop

test:
	go test ./...

uninstall:
	rm -f "$(BINDIR)/hop"
	@echo "hop retiré de $(BINDIR)"
