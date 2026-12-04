GO ?= go
BINARY ?= gophp

.PHONY: build run test version clean

build:
	$(GO) build -o $(BINARY) ./cmd/gophp

run: build
	./$(BINARY) -S localhost:8080

test:
	$(GO) test ./...

version: build
	./$(BINARY) version

clean:
	$(RM) $(BINARY)
