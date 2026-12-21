.PHONY: build run test bench vet fmt clean

build:
	go build -o cellar .

run:
	go run .

test:
	go test ./...

bench:
	go test ./internal/render/ ./internal/game/ -bench=. -benchmem -run=^$$

vet:
	go vet ./...

fmt:
	gofmt -l -w .

clean:
	rm -f cellar
