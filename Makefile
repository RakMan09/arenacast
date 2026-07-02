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

build: ## Build all Go binaries and the web bundles
	go build ./...
	cd client && npm install && npm run build
	cd spectator && npm install && npm run build

tidy: ## Tidy go modules
	go mod tidy

compose-up: ## Start Redis + server via Docker Compose
	docker compose up -d --build

compose-down: ## Stop the Docker Compose stack
	docker compose down
