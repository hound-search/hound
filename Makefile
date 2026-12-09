CMDS := bin/houndd bin/hound

SRCS := $(shell find . -type f -name '*.go')
UI := $(shell find ui/assets -type f)

WEBPACK_ARGS := --mode production
ifdef DEBUG
	WEBPACK_ARGS := --mode development
endif

ALL: $(CMDS)

ui: ui/.build/.build

# Use a stamp to track when npm install completed.
node_modules/build:
	npm install
	date -u >> $@

bin/houndd: ui/.build/.build $(SRCS)
	go build -o $@ github.com/hound-search/hound/cmds/houndd

bin/hound: $(SRCS)
	go build -o $@ github.com/hound-search/hound/cmds/hound

# Updating existing assets may leave the output directory's mtime unchanged.
ui/.build/.build: node_modules/build $(UI)
	mkdir -p ui/.build/ui
	cp -r ui/assets/* ui/.build/ui
	npx webpack $(WEBPACK_ARGS)
	touch $@

dev: node_modules/build

test: ui/.build/.build
	go test github.com/hound-search/hound/...
	npm test

lint:
	export GO111MODULE=on
	go get github.com/golangci/golangci-lint/cmd/golangci-lint
	export GOPATH=/tmp/gopath
	export PATH=$GOPATH/bin:$PATH
	golangci-lint run ./...

clean:
	rm -rf bin .build ui/.build node_modules
