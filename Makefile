.DEFAULT_GOAL := check

BIN := omnifocus-mcp
MISE := $(shell command -v mise >/dev/null 2>&1 && printf 'mise exec -- ')
GO := $(MISE)go
GOFMT := $(MISE)gofmt
GREMLINS := $(MISE)gremlins
TSC := $(MISE)tsc
PKG ?= .
DIFF ?=
TIMEOUT_COEF ?= 30

.PHONY: check lint lintfix ready build release-build live mutate docs

check:
	$(GO) test ./...

lint:
	@files=$$($(GOFMT) -l .); \
	if [ -n "$$files" ]; then printf '%s\n' "$$files"; exit 1; fi
	$(GO) vet ./...
	$(GO) vet -tags live ./...
	$(TSC) --noEmit -p types/tsconfig.json

# Regenerates docs/tools.json and docs/tools.md from the Go types. `check`
# (go test) fails while either is stale.
docs:
	$(GO) test ./internal/server -run TestToolsListGolden -update

lintfix:
	$(GOFMT) -w .

ready: lint check build

build:
	$(GO) build -o $(BIN) .

# Universal (arm64 + amd64) darwin tarball and SHA256SUMS in dist/. The
# release workflow calls this; VERSION defaults to the nearest tag.
VERSION ?= $(shell git describe --tags --always --dirty)
DIST := dist
release-build:
	@printf %s "$(VERSION)" | grep -Eq '^[0-9A-Za-z.-]+$$' || { echo "bad VERSION: $(VERSION)" >&2; exit 1; }
	$(GO) mod verify
	rm -rf $(DIST) && mkdir -p $(DIST)/stage
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 $(GO) build -trimpath -buildvcs=true -ldflags "-s -w -X main.version=$(VERSION)" -o $(DIST)/$(BIN)-arm64 .
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 $(GO) build -trimpath -buildvcs=true -ldflags "-s -w -X main.version=$(VERSION)" -o $(DIST)/$(BIN)-amd64 .
	lipo -create -output $(DIST)/stage/$(BIN) $(DIST)/$(BIN)-arm64 $(DIST)/$(BIN)-amd64
	cp LICENSE README.md $(DIST)/stage/
	tar -C $(DIST)/stage -czf $(DIST)/$(BIN)_$(VERSION)_darwin_universal.tar.gz $(BIN) LICENSE README.md
	cd $(DIST) && shasum -a 256 $(BIN)_$(VERSION)_darwin_universal.tar.gz > SHA256SUMS

# Opt-in: runs against the real OmniFocus (needs it running and Automation
# permission). Reads your database and creates, edits and deletes its own
# objects in an "MCP Sandbox" project, "MCP Sandbox Folder" and "mcp-test-*" tags.
live:
	$(GO) test -tags live -count=1 -v ./internal/omni/...

# Opt-in mutation testing (unit tests only, no live tag). PKG narrows the path
# (default: the module root, so repo-relative DIFF paths match);
# DIFF=<ref> mutates only code changed since that ref.
mutate:
	$(GREMLINS) unleash $(if $(DIFF),--diff $(DIFF)) --timeout-coefficient $(TIMEOUT_COEF) $(PKG)
