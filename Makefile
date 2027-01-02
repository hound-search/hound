BE_PROTOS := \
	hound.pb.go \
	houndconnect/hound.connect.go

FE_PROTOS := \
	ui/src/gen/hound_pb.ts

SRCS := $(filter-out $(BE_PROTOS),$(patsubst ./%,%,$(shell find . -type f -name '*.go'))) $(BE_PROTOS)
UI := $(shell find internal/ui/src internal/ui/static -type f)

WEBPACK_ARGS := --mode production
ifdef DEBUG
	WEBPACK_ARGS := --mode development
endif

ASSETS := internal/ui/dist_v1/.build \
		  internal/ui/dist_v2/index.html

ALL: bin/hound bin/houndd

.PHONY: all ui proto dev test lint fmt fmt-go clean validate always-build

ui: $(ASSETS)

proto: $(BE_PROTOS) $(FE_PROTOS)

# A multi-target pattern rule tells Make that one invocation writes both files.
%.pb.go houndconnect/%.connect.go: %.proto buf.yaml buf.gen.yaml go.mod go.sum
	go tool buf generate --path $<
	touch $*.pb.go houndconnect/$*.connect.go

$(FE_PROTOS): hound.proto buf.yaml ui/buf.gen.yaml go.mod go.sum ui/node_modules/.build
	cd ui && npm run generate
	touch $@

# Use a stamp to track when npm install completed.
node_modules/build: package.json package-lock.json
	npm install
	date -u >> $@

bin/houndd: always-build Makefile $(SRCS) $(ASSETS)
	go build -o $@ ./cmd/houndd

bin/hound: always-build Makefile $(SRCS)
	go build -o $@ ./cmd/hound

internal/ui/dist_v1/.build: node_modules/build $(UI) webpack.config.js
	npx webpack $(WEBPACK_ARGS)
	touch $@

internal/ui/dist_v2/index.html: ui/node_modules/.build $(FE_PROTOS) $(shell find ui -path ui/node_modules -prune -o -type f -print)
	cd ui && npm run build

ui/node_modules/.build: ui/package.json ui/package-lock.json
	cd ui && npm install
	touch $@

dev: node_modules/build

test: $(BE_PROTOS) $(ASSETS)
	go test -race ./...
	node --test .agents/skills/make-release/scripts/test-preflight.mjs
	npm test
	cd ui && npm test

lint: $(BE_PROTOS) $(ASSETS)
	go tool golangci-lint run ./cmd/... ./internal/...
	cd ui && npm run lint

fmt: fmt-go node_modules/build
	./node_modules/.bin/prettier --write \
		'ui/**/*.{js,jsx,ts,tsx,css,scss,html,json}' \
		'internal/ui/src/**/*.{js,jsx}' \
		'internal/ui/static/**/*.css' \
		'.agents/skills/make-release/scripts/*.mjs'

fmt-go:
	module=$$(go list -m) && \
	find cmd internal \( -name .git -o -name node_modules -o -name vendor \) -prune -o \
		-type f -name '*.go' \
		-exec go tool goimports -local "$$module/" -w {} +

validate: test lint

clean:
	rm -rf bin internal/ui/dist_v1 internal/ui/dist_v2
	rm -f $(BE_PROTOS) $(FE_PROTOS)

nuke: clean
	rm -rf node_modules ui/node_modules
