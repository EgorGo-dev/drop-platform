.PHONY: generate build test cover vet fmt lint up down logs loadtest clean

# Генерация Go-кода из proto. Требует buf, protoc-gen-go, protoc-gen-go-grpc.
generate:
	PATH="$$(go env GOPATH)/bin:$$PATH" BUF_CACHE_DIR="$${TMPDIR:-/tmp}/buf-cache" buf generate

build:
	go build ./...

test:
	go test ./...

cover:
	go test -covermode=atomic -coverprofile=coverage.out ./internal/... ./loadtest/...
	go tool cover -func=coverage.out | tail -1
	go tool cover -html=coverage.out -o coverage.html

vet:
	go vet ./...

fmt:
	gofmt -w ./cmd ./internal ./loadtest ./pkg

lint: vet
	@unformatted=$$(gofmt -l ./cmd ./internal ./loadtest ./pkg); \
	if [ -n "$$unformatted" ]; then echo "Не отформатировано:"; echo "$$unformatted"; exit 1; fi

up:
	docker compose up -d --build

down:
	docker compose down

logs:
	docker compose logs -f --tail=100

loadtest:
	go run ./loadtest -url http://localhost:8080 -admin-token dev-admin-token -users 200 -codes 100

clean:
	rm -f coverage.out coverage.html
