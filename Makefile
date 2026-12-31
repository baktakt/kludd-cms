BINARY := bin/kludd
VERSION ?= 0.1.0
LDFLAGS := -s -w -X main.Version=$(VERSION)

.PHONY: all build test vet fmt smoke clean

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

clean:
	rm -rf bin data
