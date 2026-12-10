CMDS := bin/houndd bin/hound

SRCS := $(shell find . -type f -name '*.go')
UI := $(shell find internal/ui/assets -type f)

WEBPACK_ARGS := --mode production
ifdef DEBUG
	WEBPACK_ARGS := --mode development
endif

ALL: $(CMDS)

ui: internal/ui/dist_v1/.build

# Use a stamp to track when npm install completed.
node_modules/build:
	npm install
	date -u >> $@

bin/houndd: Makefile internal/ui/dist_v1/.build $(SRCS)
	go build -o $@ ./cmd/houndd

bin/hound: Makefile $(SRCS)
	go build -o $@ ./cmd/hound

# Updating existing assets may leave the output directory's mtime unchanged.
internal/ui/dist_v1/.build: node_modules/build $(UI) webpack.config.js
	mkdir -p internal/ui/dist_v1
	cp -r internal/ui/assets/* internal/ui/dist_v1
	npx webpack $(WEBPACK_ARGS)
	touch $@

dev: node_modules/build

test: internal/ui/dist_v1/.build
	go test github.com/hound-search/hound/...
	npm test

lint:
	export GO111MODULE=on
	go get github.com/golangci/golangci-lint/cmd/golangci-lint
	export GOPATH=/tmp/gopath
	export PATH=$GOPATH/bin:$PATH
	golangci-lint run ./...

clean:
	rm -rf bin .build internal/ui/dist_v1 node_modules
