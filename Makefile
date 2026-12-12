GOLANGCI_LINT_VERSION := v2.15.0

BE_PROTOS := \
	hound.pb.go \
	houndconnect/hound.connect.go

SRCS := $(filter-out $(BE_PROTOS),$(patsubst ./%,%,$(shell find . -type f -name '*.go'))) $(BE_PROTOS)
UI := $(shell find internal/ui/assets -type f)

WEBPACK_ARGS := --mode production
ifdef DEBUG
	WEBPACK_ARGS := --mode development
endif

ASSETS := internal/ui/dist_v1/.build \
		  internal/ui/dist_v2/index.html

ALL: bin/hound bin/houndd

.PHONY: all ui proto check-ui dev test lint clean

ui: $(ASSETS)

proto: $(BE_PROTOS)

check-ui:
	./misc/check-ui-assets.sh

# A multi-target pattern rule tells Make that one invocation writes both files.
%.pb.go houndconnect/%.connect.go: %.proto buf.yaml buf.gen.yaml go.mod go.sum
	go tool buf generate --path $<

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

test: $(BE_PROTOS) $(ASSETS)
	go test -race ./...
	npm test

lint: $(BE_PROTOS) bin/golangci-lint $(ASSETS)
	bin/golangci-lint run ./...
	cd ui && npm run lint

bin/golangci-lint: Makefile
	GOBIN="$(CURDIR)/bin" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

clean:
	rm -rf bin internal/ui/dist_v1 internal/ui/dist_v2
	rm -f $(BE_PROTOS)

nuke: clean
	rm -rf node_modules ui/node_modules
