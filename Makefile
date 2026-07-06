.PHONY: help server bots client spectator test vet race build lint compose-up compose-down tidy

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

server: ## Run the authoritative game server
	go run ./server

bots: ## Run headless load bots (make bots ARGS="--players 500")
	go run ./bots $(ARGS)

client: ## Run the browser client dev server (Vite)
	cd client && npm install && npm run dev

spectator: ## Run the spectator odds panel dev server (Vite)
	cd spectator && npm install && npm run dev

test: ## Run Go tests
	go test ./...

race: ## Run Go tests with the race detector
	go test -race ./...

vet: ## Run go vet
	go vet ./...

wasm: ## Build the WebAssembly demo engine into web/public
	GOOS=js GOARCH=wasm go build -o web/public/arenacast.wasm ./cmd/arenacast-wasm
	cp "$$(go env GOROOT)/misc/wasm/wasm_exec.js" web/public/wasm_exec.js 2>/dev/null || \
		cp "$$(go env GOROOT)/lib/wasm/wasm_exec.js" web/public/wasm_exec.js

demo: wasm ## Build the WASM engine and run the GitHub Pages demo locally
	cd web && npm install && npm run dev

gif: ## Render a real match to docs/demo.gif from the actual engine
	go run ./cmd/arenacast-gif -out docs/demo.gif

build: ## Build all Go binaries and the web bundles
	go build ./...
	cd client && npm install && npm run build
	cd spectator && npm install && npm run build
	$(MAKE) wasm
	cd web && npm install && npm run build

tidy: ## Tidy go modules
	go mod tidy

compose-up: ## Start Redis + server via Docker Compose
	docker compose up -d --build

compose-down: ## Stop the Docker Compose stack
	docker compose down
