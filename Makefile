VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

.PHONY: build install web generate check test release clean

build: web
	go build -trimpath -ldflags "$(LDFLAGS)" -o signoff$(shell go env GOEXE) .

install: build
	./signoff install

web:
	cd web && pnpm install --frozen-lockfile && pnpm build

# Writes the TypeScript types of internal/core. Run it after changing that package.
generate:
	go tool tygo generate

check:
	go vet ./...
	cd web && pnpm check

test:
	go test ./...
	cd web && pnpm test

# The menu bar icon of macOS needs cgo, so only a Mac builds macOS binaries with it.
release: $(PLATFORMS:%=release/%)

release/%: web
	GOOS=$(word 1,$(subst /, ,$*)) GOARCH=$(word 2,$(subst /, ,$*)) \
		CGO_ENABLED=$(if $(and $(findstring darwin,$*),$(filter Darwin,$(shell uname -s))),1,0) \
		go build -trimpath -ldflags "$(LDFLAGS)" \
		-o release/signoff-$(subst /,-,$*)$(if $(findstring windows,$*),.exe) .

clean:
	rm -rf release signoff signoff.exe
