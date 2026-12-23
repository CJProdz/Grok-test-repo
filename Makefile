APP := discord-bot
DIST := dist

.PHONY: all test vet fmt build build-linux build-windows clean run

all: test build-linux build-windows

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal web

build:
	mkdir -p $(DIST)
	go build -trimpath -ldflags="-s -w" -o $(DIST)/$(APP) ./cmd/bot

build-linux:
	mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o $(DIST)/$(APP)-linux-amd64 ./cmd/bot

build-windows:
	mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o $(DIST)/$(APP).exe ./cmd/bot

clean:
	rm -rf $(DIST)

run:
	go run ./cmd/bot --no-browser
