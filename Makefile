# MFR — build, test and check targets.
#
# The webkit2gtk-4.0 shim (Ubuntu 26.04+ ships only 4.1) has to be on
# PKG_CONFIG_PATH for anything that compiles the webview; exporting it
# here means plain `make` works without any environment setup.

GO    ?= go
GOARCH ?= $(shell $(GO) env GOARCH)

export PKG_CONFIG_PATH := $(CURDIR)/build/pkgconfig

.PHONY: all build build-linux build-macos build-windows run \
        test cover vet fmt js check clean

all: build

# Host OS -> build/<os>/mfr
build:
	$(GO) build -o build/$(shell $(GO) env GOOS)/mfr ./cmd/mfr

build-linux:
	GOOS=linux GOARCH=$(GOARCH) $(GO) build -o build/linux/mfr ./cmd/mfr

build-macos:
	GOOS=darwin GOARCH=$(GOARCH) $(GO) build -o build/darwin/mfr ./cmd/mfr

build-windows:
	GOOS=windows GOARCH=amd64 $(GO) build -o build/windows/mfr.exe ./cmd/mfr

run: build
	./build/$(shell $(GO) env GOOS)/mfr

test:
	$(GO) test ./...

# The coverage gate lives over ./internal/... (AGENTS.md excludes
# cmd/ and webview glue).
cover:
	$(GO) test ./internal/... -coverprofile=cover.out
	@$(GO) tool cover -func=cover.out | tail -1

vet:
	$(GO) vet ./...

# Fails, listing the files, when anything needs reformatting.
fmt:
	@out=$$(gofmt -l .); \
	if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

# Syntax check for the embedded UI (there is no JS build step).
js:
	node --check web/app.js
	node --check web/i18n.js

# Everything the pre-commit gate runs, in order.
check: fmt vet js test cover build

clean:
	rm -f cover.out build/*/mfr build/*/mfr.exe
