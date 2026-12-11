.PHONY: up down build logs test test-race loadtest proto clean

# Запуск всей инфраструктуры и сервисов в Docker
up:
	docker compose up -d --build

# Остановка контейнеров
down:
	docker compose down

# Просмотр логов всех сервисов
logs:
	docker compose logs -f

# Запуск юнит-тестов
test:
	go test -v ./services/...

# Запуск тестов с детектором гонок данных (Race Detector)
test-race:
	go test -race -v ./services/...

# Запуск нагрузочного теста
loadtest:
	go run ./loadtest -url http://localhost:8080 -users 200 -codes 100

# Генерация Go-кода из .proto контрактов
proto:
	protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative proto/*.proto

# Очистка временных файлов и томов Docker
clean:
	docker compose down -v