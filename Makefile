BINARY := bin/kludd
VERSION ?= 0.1.0
LDFLAGS := -s -w -X main.Version=$(VERSION)

.PHONY: all build test vet fmt smoke client client-test clean

all: test build

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/kludd
	@echo "binary size:"
	@ls -lh $(BINARY)
	@wc -c $(BINARY)

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w $$(find . -name '*.go')

smoke: build
	./scripts/smoke.sh

client:
	cd clients/js && npm install && npm run build

client-test:
	cd clients/js && npm install && npm test

clean:
	rm -rf bin data clients/js/dist
