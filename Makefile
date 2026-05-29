.PHONY: build run build-release clean vet test fmt lint

BINARY := limictl
CMD := ./cmd/limictl
CONFIG := configs/config.yaml

LDFLAGS := -ldflags '-s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildTime=$(BUILDTIME)'

build:
	go build -o $(BINARY) $(CMD)

build-release:
	go build $(LDFLAGS) -o $(BINARY) $(CMD)

run:
	go run $(CMD) -c $(CONFIG)

vet:
	go vet ./...

fmt:
	gofmt -w .

lint: fmt vet

test:
	go test ./...

test-race:
	go test -race ./...

clean:
	rm -f $(BINARY)
	rm -rf logs/ workspaces/ *.db
