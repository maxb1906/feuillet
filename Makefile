# Feuillet — boîte à outils PDF et bureautique hors ligne (produit autonome).
# Go pur, CGO_ENABLED=0, compilation croisée vers Windows amd64 et arm64.
# Garantie centrale : aucun paquet réseau dans l'arbre de dépendances (make zeronet).

GO       ?= go
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//' || echo dev)
COMMIT   ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE     ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
PKG_BI   := github.com/maxb1906/socle/v2/buildinfo
LDFLAGS  := -s -w -buildid= -X $(PKG_BI).Version=$(VERSION) -X $(PKG_BI).Commit=$(COMMIT) -X $(PKG_BI).Date=$(DATE) -H windowsgui
WINTAGS  := desktop,production
ARCHS    := amd64 arm64
DIST     := dist
GOLANGCI ?= $(shell command -v golangci-lint 2>/dev/null || echo $(HOME)/go/bin/golangci-lint)
export CGO_ENABLED := 0

.PHONY: all fmt-check vet test lint zeronet licenses winres windows release clean ci

all: fmt-check vet test lint zeronet licenses windows

fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "Fichiers non formatés :"; echo "$$out"; exit 1; fi

vet:
	$(GO) vet ./...
	GOOS=windows $(GO) vet -tags $(WINTAGS) ./...

test:
	$(GO) test ./...

lint:
	$(GOLANGCI) run ./...
	GOOS=windows $(GOLANGCI) run --build-tags $(WINTAGS) ./...

## zeronet : aucun paquet réseau (net, net/*, x/net, TLS, X.509, wails) — Windows et Linux, amd64 et arm64
zeronet:
	$(GO) run ./tools/zeronet

licenses:
	$(GO) run ./tools/licensecheck

winres:
	$(GO) run ./tools/winres -version $(VERSION)

## windows : dist/windows-<arch>/feuillet.exe
windows: winres
	@set -e; for arch in $(ARCHS); do \
	  mkdir -p $(DIST)/windows-$$arch; \
	  echo "→ feuillet.exe ($$arch)"; \
	  GOOS=windows GOARCH=$$arch $(GO) build -trimpath -buildvcs=false -tags $(WINTAGS) -ldflags "$(LDFLAGS)" \
	    -o $(DIST)/windows-$$arch/feuillet.exe ./cmd/feuillet; \
	done
	$(GO) run ./tools/pecheck $(DIST)/windows-*/feuillet.exe

release: clean fmt-check vet test zeronet licenses windows
	@set -e; cd $(DIST); for arch in $(ARCHS); do \
	  cp ../LICENSE windows-$$arch/LICENSE.txt; cp ../README.md ../THIRD_PARTY_LICENSES.md windows-$$arch/; done; \
	  find . -type f | grep -v SHA256SUMS | LC_ALL=C sort | xargs sha256sum > SHA256SUMS
	$(GO) run ./tools/pack -dist $(DIST) -version $(VERSION)
	@cat $(DIST)/SHA256SUMS

ci: fmt-check vet test lint zeronet licenses windows

clean:
	rm -rf $(DIST)
