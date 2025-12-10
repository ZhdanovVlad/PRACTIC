# Инструкции для Windows

## Быстрый старт на Windows

### 1. Установка Go

Если Go не установлен, скачайте с https://golang.org/dl/

### 2. Сборка проекта

Откройте PowerShell или Command Prompt в директории проекта:

```powershell
go mod download
go mod tidy
go build -o bin\echo-service.exe .\cmd\echo-service
go build -o bin\agent.exe .\cmd\agent
go build -o bin\controller.exe .\cmd\controller
```

Или используйте Make (если установлен):
```powershell
make build
```

### 3. Запуск компонентов

Откройте 3 окна PowerShell:

**Окно 1 - Контроллер:**
```powershell
$env:CONTROLLER_PORT="8080"
$env:PROXY_PORT="8081"
.\bin\controller.exe
```

**Окно 2 - Агент 1:**
```powershell
$env:HOST_ID="host-1"
$env:AGENT_PORT="9090"

# ВАЖНО: Создаем папку и копируем бинарник
New-Item -ItemType Directory -Force -Path .\services | Out-Null
Copy-Item .\bin\echo-service.exe .\services\ -ErrorAction SilentlyContinue

# Проверяем что файл скопирован
if (Test-Path .\services\echo-service.exe) {
    Write-Host "Бинарник готов, запускаю агента..." -ForegroundColor Green
} else {
    Write-Host "ОШИБКА: Бинарник не найден! Скопируйте вручную:" -ForegroundColor Red
    Write-Host "Copy-Item .\bin\echo-service.exe .\services\" -ForegroundColor Yellow
}

.\bin\agent.exe
```

**Окно 3 - Агент 2:**
```powershell
$env:HOST_ID="host-2"
$env:AGENT_PORT="9091"

# ВАЖНО: Создаем папку и копируем бинарник
New-Item -ItemType Directory -Force -Path .\services | Out-Null
Copy-Item .\bin\echo-service.exe .\services\ -ErrorAction SilentlyContinue

# Проверяем что файл скопирован
if (Test-Path .\services\echo-service.exe) {
    Write-Host "Бинарник готов, запускаю агента..." -ForegroundColor Green
} else {
    Write-Host "ОШИБКА: Бинарник не найден! Скопируйте вручную:" -ForegroundColor Red
    Write-Host "Copy-Item .\bin\echo-service.exe .\services\" -ForegroundColor Yellow
}

.\bin\agent.exe
```

### 4. Регистрация агентов

**Вариант 1: Использовать автоматический скрипт (рекомендуется)**

В новом окне PowerShell запустите:

```powershell
.\scripts\setup-cluster.ps1
```

**Вариант 2: Вручную**

В новом окне PowerShell:

```powershell
# Агент 1
Invoke-RestMethod -Uri "http://localhost:8080/agent/add" -Method Post -ContentType "application/json" -Body '{"host_id": "host-1", "url": "http://localhost:9090"}'

# Агент 2
Invoke-RestMethod -Uri "http://localhost:8080/agent/add" -Method Post -ContentType "application/json" -Body '{"host_id": "host-2", "url": "http://localhost:9091"}'

# Подождите 5-10 секунд для запуска реплик
Start-Sleep -Seconds 10
```

### 5. Проверка статуса

**Быстрая проверка (с цветным выводом):**

```powershell
.\scripts\check-status.ps1
```

**Или вручную:**

```powershell
Invoke-RestMethod -Uri "http://localhost:8080/status" | ConvertTo-Json
```

**Если видите ошибку "Нет доступных реплик":**
- Убедитесь что агенты зарегистрированы (см. шаг 4)
- Подождите 10-15 секунд после регистрации агентов - реплики запускаются автоматически
- Проверьте что на агентах скопирован бинарник `echo-service.exe` в папку `services\`

### 6. Тестирование эхо-сервера

```powershell
Invoke-RestMethod -Uri "http://localhost:8081/" -Method Post -ContentType "application/json" -Body '{"message": "Hello, Echo Server!"}' | ConvertTo-Json
```

### 7. Масштабирование

```powershell
# Увеличить до 5 реплик
Invoke-RestMethod -Uri "http://localhost:8080/scale" -Method Post -ContentType "application/json" -Body '{"replicas": 5}'

# Проверить статус
Start-Sleep -Seconds 5
Invoke-RestMethod -Uri "http://localhost:8080/status" | ConvertTo-Json
```

## Альтернатива с curl (если установлен)

Если у вас установлен curl (входит в Windows 10 версии 1803 и выше):

```cmd
curl -X POST http://localhost:8080/agent/add -H "Content-Type: application/json" -d "{\"host_id\": \"host-1\", \"url\": \"http://localhost:9090\"}"

curl http://localhost:8080/status

curl -X POST http://localhost:8081/ -H "Content-Type: application/json" -d "{\"message\": \"Hello!\"}"
```

## Перезапуск компонентов

### Как перезапустить агента

**Способ 1 (простой):**
1. В окне PowerShell где запущен агент нажмите `Ctrl + C`
2. Запустите снова теми же командами:
```powershell
$env:HOST_ID="host-1"
$env:AGENT_PORT="9090"
.\bin\agent.exe
```

**Способ 2 (если окно закрыто):**
```powershell
# Найти и остановить процесс агента
Get-Process | Where-Object {$_.ProcessName -like "*agent*"} | Stop-Process -Force

# Затем запустить снова в новом окне
```

### Как перезапустить контроллер

1. В окне PowerShell где запущен контроллер нажмите `Ctrl + C`
2. Запустите снова:
```powershell
$env:CONTROLLER_PORT="8080"
$env:PROXY_PORT="8081"
.\bin\controller.exe
```

## Проблемы и решения

### Порт уже занят

Измените порт через переменные окружения:
```powershell
$env:CONTROLLER_PORT="8082"
$env:AGENT_PORT="9092"
```

### Файл заблокирован антивирусом

Добавьте исключение для директории проекта в настройках антивируса.

### Проблемы с правами доступа

Запустите PowerShell от имени администратора.

### Агент не запускается после изменений в коде

1. Пересоберите агента:
```powershell
go build -o bin\agent.exe .\cmd\agent
```

2. Перезапустите агента (см. раздел "Перезапуск компонентов")
3. Убедитесь что бинарник скопирован:
```powershell
Copy-Item .\bin\echo-service.exe .\services\ -Force
```

