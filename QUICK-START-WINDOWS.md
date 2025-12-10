# Полная пошаговая инструкция запуска проекта на Windows

## Шаг 1: Подготовка

### 1.1. Убедитесь что Go установлен

Откройте PowerShell и проверьте:

```powershell
go version
```

Если Go не установлен, скачайте с https://golang.org/dl/

### 1.2. Перейдите в директорию проекта

```powershell
cd C:\Users\влад\Desktop\practic-room
```

## Шаг 2: Установка зависимостей

```powershell
go mod download
go mod tidy
```

## Шаг 3: Сборка проекта

Соберите все три компонента:

```powershell
# Эхо-сервис
go build -o bin\echo-service.exe .\cmd\echo-service

# Агент
go build -o bin\agent.exe .\cmd\agent

# Контроллер
go build -o bin\controller.exe .\cmd\controller
```

Проверьте что файлы созданы:

```powershell
dir bin\
```

Должны быть три файла: `echo-service.exe`, `agent.exe`, `controller.exe`

## Шаг 4: Запуск компонентов

**ВАЖНО: Все команды нужно выполнять из директории проекта!**

Вам нужно открыть **4 окна PowerShell**:

### Окно 1: Контроллер

```powershell
# СНАЧАЛА перейдите в директорию проекта!
cd C:\Users\влад\Desktop\practic-room

# Проверьте что вы в правильной директории
pwd
# Должно показать: C:\Users\влад\Desktop\practic-room

# Устанавливаем порты
$env:CONTROLLER_PORT="8080"
$env:PROXY_PORT="8081"

# Запускаем контроллер
.\bin\controller.exe
```

Вы должны увидеть сообщения:
```
Контроллер запускается...
Порт контроллера: 8080
Порт прокси: 8081
Контроллер запущен на порту 8080
Прокси запущен на порту 8081
```

**Оставьте это окно открытым!**

### Окно 2: Агент 1

```powershell
# СНАЧАЛА перейдите в директорию проекта!
cd C:\Users\влад\Desktop\practic-room

# Проверьте что вы в правильной директории
pwd
# Должно показать: C:\Users\влад\Desktop\practic-room

# Устанавливаем переменные окружения
$env:HOST_ID="host-1"
$env:AGENT_PORT="9090"

# Создаем папку для сервисов
New-Item -ItemType Directory -Force -Path .\services | Out-Null

# Копируем бинарник эхо-сервиса (ВАЖНО!)
Copy-Item .\bin\echo-service.exe .\services\ -ErrorAction SilentlyContinue

# Проверяем что файл скопирован
if (Test-Path .\services\echo-service.exe) {
    Write-Host "✓ Бинарник готов" -ForegroundColor Green
} else {
    Write-Host "✗ ОШИБКА: Бинарник не найден!" -ForegroundColor Red
    exit
}

# Запускаем агента
.\bin\agent.exe
```

Вы должны увидеть:
```
[Agent host-1] Запускается на порту 9090
[Agent host-1] Директория сервисов: ./services
[Agent host-1] Сервер запущен на :9090
```

**Оставьте это окно открытым!**

### Окно 3: Агент 2

```powershell
# Переходим в директорию проекта
cd C:\Users\влад\Desktop\practic-room

# Устанавливаем переменные окружения
$env:HOST_ID="host-2"
$env:AGENT_PORT="9091"

# Создаем папку для сервисов
New-Item -ItemType Directory -Force -Path .\services | Out-Null

# Копируем бинарник эхо-сервиса (ВАЖНО!)
Copy-Item .\bin\echo-service.exe .\services\ -ErrorAction SilentlyContinue

# Проверяем что файл скопирован
if (Test-Path .\services\echo-service.exe) {
    Write-Host "✓ Бинарник готов" -ForegroundColor Green
} else {
    Write-Host "✗ ОШИБКА: Бинарник не найден!" -ForegroundColor Red
    exit
}

# Запускаем агента
.\bin\agent.exe
```

Вы должны увидеть:
```
[Agent host-2] Запускается на порту 9091
[Agent host-2] Директория сервисов: ./services
[Agent host-2] Сервер запущен на :9091
```

**Оставьте это окно открытым!**

### Окно 4: Команды управления

Это окно используем для управления кластером.

## Шаг 5: Регистрация агентов

В **Окне 4** выполните:

```powershell
# Регистрируем агент 1
$body1 = @{
    host_id = "host-1"
    url     = "http://localhost:9090"
} | ConvertTo-Json

Invoke-RestMethod -Uri "http://localhost:8080/agent/add" -Method Post -ContentType "application/json" -Body $body1

# Регистрируем агент 2
$body2 = @{
    host_id = "host-2"
    url     = "http://localhost:9091"
} | ConvertTo-Json

Invoke-RestMethod -Uri "http://localhost:8080/agent/add" -Method Post -ContentType "application/json" -Body $body2
```

Должны увидеть ответы:
```json
status  host_id
-----   -------
added   host-1
added   host-2
```

## Шаг 6: Проверка статуса

Подождите **15-20 секунд** (контроллер автоматически запустит реплики), затем:

```powershell
# Проверяем статус кластера
Invoke-RestMethod -Uri "http://localhost:8080/status" | ConvertTo-Json
```

Должны увидеть:
- `desired_replicas: 2` (желаемое количество)
- `actual_replicas: 2` (фактическое количество)
- Список реплик со статусом `running`

Или используйте диагностический скрипт:

```powershell
.\scripts\check-status.ps1
```

### Если реплики не запускаются (actual_replicas = 0):

1. **Проверьте логи контроллера** - в окне контроллера должны быть сообщения об ошибках
2. **Проверьте логи агентов** - в окнах агентов тоже должны быть сообщения
3. **Убедитесь что бинарники скопированы** - проверьте на каждом агенте:
   ```powershell
   Test-Path .\services\echo-service.exe
   ```
4. **Принудительно запустите реплики:**
   ```powershell
   .\scripts\force-start-replicas.ps1
   ```
5. **Или запустите полную диагностику:**
   ```powershell
   .\scripts\diagnose.ps1
   ```

## Шаг 7: Тестирование эхо-сервера

Теперь можно отправлять запросы через прокси:

```powershell
$body = @{
    message = "Hello, Echo Server!"
} | ConvertTo-Json

Invoke-RestMethod -Uri "http://localhost:8081/" -Method Post -ContentType "application/json" -Body $body | ConvertTo-Json
```

Должны получить ответ с вашим сообщением и информацией о сервисе.

## Шаг 8: Масштабирование (опционально)

Попробуйте увеличить количество реплик:

```powershell
$scaleBody = @{
    replicas = 5
} | ConvertTo-Json

Invoke-RestMethod -Uri "http://localhost:8080/scale" -Method Post -ContentType "application/json" -Body $scaleBody

# Подождите 10 секунд
Start-Sleep -Seconds 10

# Проверьте статус
Invoke-RestMethod -Uri "http://localhost:8080/status" | ConvertTo-Json
```

Должно появиться 5 реплик.

## Решение проблем

### Проблема: "Нет доступных реплик"

1. Проверьте что агенты зарегистрированы (шаг 5)
2. Подождите 15-20 секунд после регистрации
3. Проверьте что бинарники скопированы: `Test-Path .\services\echo-service.exe`
4. Запустите диагностику: `.\scripts\diagnose.ps1`

### Проблема: Агент не запускается

1. Проверьте что порт свободен (9090, 9091)
2. Если занят, измените: `$env:AGENT_PORT="9092"`
3. Пересоберите: `go build -o bin\agent.exe .\cmd\agent`

### Проблема: Контроллер не запускается

1. Проверьте что порты свободны (8080, 8081)
2. Если заняты, измените:
   ```powershell
   $env:CONTROLLER_PORT="8082"
   $env:PROXY_PORT="8083"
   ```

### Проблема: Реплики не запускаются

1. Убедитесь что бинарник скопирован: `Copy-Item .\bin\echo-service.exe .\services\`
2. Проверьте логи агента в его окне - там должны быть сообщения об ошибках
3. Пересоберите агента после изменений кода

## Остановка всех компонентов

Для остановки нажмите `Ctrl + C` в каждом окне где запущены компоненты.

Или остановите все процессы:

```powershell
Get-Process | Where-Object {$_.ProcessName -like "*agent*" -or $_.ProcessName -like "*controller*" -or $_.ProcessName -like "*echo-service*"} | Stop-Process -Force
```

## Полезные команды

### Проверка статуса (красиво)

```powershell
.\scripts\check-status.ps1
```

### Диагностика проблем

```powershell
.\scripts\diagnose.ps1
```

### Автоматическая настройка

```powershell
.\scripts\setup-cluster.ps1
```

## Что должно работать:

✅ Контроллер слушает на порту 8080  
✅ Прокси слушает на порту 8081  
✅ Два агента запущены на портах 9090 и 9091  
✅ Агенты зарегистрированы в контроллере  
✅ Запущено 2 реплики эхо-сервиса (по умолчанию)  
✅ Запросы через прокси работают  
✅ Масштабирование работает  
✅ Автоматическое восстановление работает  

## Дополнительная информация

- Основная документация: `README.md`
- Решение проблем: `TROUBLESHOOTING.md`
- Примеры использования: `examples/quick-start.md`

