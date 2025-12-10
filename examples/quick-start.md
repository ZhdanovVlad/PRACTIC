# Быстрый старт

## Локальное тестирование на одной машине

### Шаг 1: Сборка проекта

```bash
make build
```

### Шаг 2: Запуск компонентов

Откройте 3 терминала:

**Терминал 1 - Контроллер:**
```bash
export CONTROLLER_PORT=8080
export PROXY_PORT=8081
./bin/controller
```

**Терминал 2 - Агент 1:**
```bash
export HOST_ID=host-1
export AGENT_PORT=9090
mkdir -p ./services
cp bin/echo-service ./services/
./bin/agent
```

**Терминал 3 - Агент 2:**
```bash
export HOST_ID=host-2
export AGENT_PORT=9091
mkdir -p ./services
cp bin/echo-service ./services/
./bin/agent
```

### Шаг 3: Регистрация агентов

```bash
curl -X POST http://localhost:8080/agent/add \
  -H "Content-Type: application/json" \
  -d '{"host_id": "host-1", "url": "http://localhost:9090"}'

curl -X POST http://localhost:8080/agent/add \
  -H "Content-Type: application/json" \
  -d '{"host_id": "host-2", "url": "http://localhost:9091"}'
```

### Шаг 4: Проверка статуса

```bash
curl http://localhost:8080/status | jq .
```

### Шаг 5: Тестирование эхо-сервера

```bash
curl -X POST http://localhost:8081/ \
  -H "Content-Type: application/json" \
  -d '{"message": "Hello, Echo Server!"}'
```

### Шаг 6: Масштабирование

```bash
# Увеличить до 5 реплик
curl -X POST http://localhost:8080/scale \
  -H "Content-Type: application/json" \
  -d '{"replicas": 5}'

# Подождать несколько секунд и проверить статус
sleep 5
curl http://localhost:8080/status | jq .
```

## Развертывание на разных хостах

### Хост 1: Контроллер

```bash
# Сборка
make build

# Запуск
export CONTROLLER_PORT=8080
export PROXY_PORT=8081
./bin/controller
```

### Хост 2, 3, ...: Агенты

```bash
# Копируем бинарники на хост
scp bin/agent user@host:/path/to/app/
scp bin/echo-service user@host:/path/to/app/

# На хосте
export HOST_ID=host-2
export AGENT_PORT=9090
mkdir -p ./services
cp echo-service ./services/
./agent
```

### Регистрация агентов

С хоста контроллера или любой машины с доступом к контроллеру:

```bash
curl -X POST http://<CONTROLLER_IP>:8080/agent/add \
  -H "Content-Type: application/json" \
  -d '{"host_id": "host-2", "url": "http://<AGENT_IP>:9090"}'
```

## Тестирование сценариев

### Сценарий 1: Штатный запуск

После регистрации агентов контроллер автоматически запустит начальное количество реплик (по умолчанию 2).

### Сценарий 2: Увеличение реплик

```bash
curl -X POST http://localhost:8080/scale -d '{"replicas": 5}'
```

### Сценарий 3: Уменьшение реплик

```bash
curl -X POST http://localhost:8080/scale -d '{"replicas": 1}'
```

### Сценарий 4: Остановка реплики

Остановите процесс echo-service на одном из агентов. Контроллер обнаружит это и автоматически запустит новую реплику.

### Сценарий 5: Добавление нового хоста

1. Запустите агент на новом хосте
2. Зарегистрируйте его:
```bash
curl -X POST http://localhost:8080/agent/add \
  -H "Content-Type: application/json" \
  -d '{"host_id": "host-3", "url": "http://<NEW_HOST>:9090"}'
```
3. Увеличьте количество реплик - они будут распределены между всеми хостами

