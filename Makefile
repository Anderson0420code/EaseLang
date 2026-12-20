.PHONY: build test clean

build:
	mkdir -p bin
	go build -o bin/E.run ./cmd/E.run

test:
	go test ./...

clean:
	rm -rf bin
