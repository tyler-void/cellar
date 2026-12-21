.PHONY: build run test bench vet fmt clean web play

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

# The browser build (spec 003 FR-15): the same program for GOOS=js, Go's
# wasm_exec.js, and cellar's page (web/). Nothing in web/dist is committed.
WEB := web/dist
web:
	rm -rf $(WEB) && mkdir -p $(WEB)
	GOOS=js GOARCH=wasm go build -trimpath -ldflags='-s -w' -o $(WEB)/cellar.wasm .
	cp "$$(go env GOROOT)/lib/wasm/wasm_exec.js" $(WEB)/
	cp web/index.html web/cellar.js web/cellar.css $(WEB)/
	go run ./scripts/poster -o $(WEB)/poster.png
	if [ -f media-src/cellar.mp4 ]; then cp media-src/cellar.mp4 $(WEB)/; fi

# Build the browser version and serve it on http://localhost:8080/.
play: web
	@echo "cellar in the browser: http://localhost:8080/  (Ctrl+C stops the server)"
	python3 -m http.server --directory $(WEB) --bind 127.0.0.1 8080
