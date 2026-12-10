SRCS := $(shell find . -type f -name '*.go')
UI := $(shell find internal/ui/assets -type f)

GOLANGCI_LINT_VERSION := v2.15.0

WEBPACK_ARGS := --mode production
ifdef DEBUG
	WEBPACK_ARGS := --mode development
endif

ASSETS := internal/ui/dist_v1/.build \
		  internal/ui/dist_v2/index.html

ALL: bin/hound bin/houndd

.PHONY: all ui dev test lint clean

ui: $(ASSETS)

# Use a stamp to track when npm install completed.
node_modules/build:
	npm install
	date -u >> $@

bin/houndd: Makefile $(SRCS) $(ASSETS)
	go build -o $@ ./cmd/houndd

bin/hound: Makefile $(SRCS)
	go build -o $@ ./cmd/hound

internal/ui/dist_v1/.build: node_modules/build $(UI) webpack.config.js
	mkdir -p internal/ui/dist_v1
	cp -r internal/ui/assets/* internal/ui/dist_v1
	npx webpack $(WEBPACK_ARGS)
	touch $@

internal/ui/dist_v2/index.html: ui/node_modules/.build $(shell find ui -path ui/node_modules -prune -o -type f -print)
	cd ui && npm run build

ui/node_modules/.build: ui/package.json ui/package-lock.json
	cd ui && npm install
	touch $@

dev: node_modules/build

test: internal/ui/dist_v1/.build
	go test -race ./...
	npm test

lint: bin/golangci-lint internal/ui/dist_v1/.build ui/node_modules/.build
	bin/golangci-lint run ./...
	cd ui && npm run lint

bin/golangci-lint: Makefile
	GOBIN="$(CURDIR)/bin" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

clean:
	rm -rf bin internal/ui/dist_v1 internal/ui/dist_v2

nuke: clean
	rm -rf node_modules ui/node_modules
