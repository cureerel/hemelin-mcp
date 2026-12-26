BINARY := hemelin-mcp
CMD := ./cmd/hemelin-mcp
DIST := dist

.PHONY: all build build-all run-stdio run-http test clean

all: build

build:
	go build -ldflags="-s -w" -o $(BINARY) $(CMD)

build-all:
	mkdir -p $(DIST)
	GOOS=darwin  GOARCH=amd64 go build -ldflags="-s -w" -o $(DIST)/$(BINARY)-darwin-amd64 $(CMD)
	GOOS=darwin  GOARCH=arm64 go build -ldflags="-s -w" -o $(DIST)/$(BINARY)-darwin-arm64 $(CMD)
	GOOS=linux   GOARCH=amd64 go build -ldflags="-s -w" -o $(DIST)/$(BINARY)-linux-amd64 $(CMD)
	GOOS=linux   GOARCH=arm64 go build -ldflags="-s -w" -o $(DIST)/$(BINARY)-linux-arm64 $(CMD)
	GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o $(DIST)/$(BINARY)-windows-amd64.exe $(CMD)
	cd $(DIST) && shasum -a 256 $(BINARY)-* > checksums.txt

run-stdio: build
	MCP_TRANSPORT=stdio ./$(BINARY)

run-http: build
	MCP_TRANSPORT=http ./$(BINARY)

test:
	go test ./...
	printf '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}\n{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}\n' | go run $(CMD)

clean:
	rm -rf $(BINARY) $(DIST)
