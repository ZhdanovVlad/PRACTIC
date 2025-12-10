.PHONY: build clean run-controller run-agent run-echo test

# Сборка всех компонентов
build:
	@echo "Сборка всех компонентов..."
	@go build -o bin/echo-service ./cmd/echo-service
	@go build -o bin/agent ./cmd/agent
	@go build -o bin/controller ./cmd/controller
	@echo "Сборка завершена"

# Очистка
clean:
	@echo "Очистка..."
	@rm -rf bin/
	@rm -rf services/
	@echo "Очистка завершена"

# Запуск контроллера
run-controller:
	@go run ./cmd/controller

# Запуск агента
run-agent:
	@go run ./cmd/agent

# Запуск эхо-сервиса
run-echo:
	@go run ./cmd/echo-service

# Тестирование
test:
	@go test ./...

# Установка зависимостей
deps:
	@go mod download
	@go mod tidy

