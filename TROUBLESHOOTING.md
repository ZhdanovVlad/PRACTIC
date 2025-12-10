# Решение проблем

## Ошибка: "Нет доступных реплик"

Эта ошибка означает, что прокси работает, но не может найти запущенные реплики.

### Шаг 1: Проверьте статус кластера

```powershell
Invoke-RestMethod -Uri "http://localhost:8080/status" | ConvertTo-Json
```

Или используйте скрипт:

```powershell
.\scripts\check-status.ps1
```

### Шаг 2: Проверьте что агенты зарегистрированы

В статусе должно быть `"agents": [...]` с хотя бы одним агентом.

Если агентов нет, зарегистрируйте их:

```powershell
# Убедитесь что агенты запущены в других окнах PowerShell!

# Регистрация агента 1
Invoke-RestMethod -Uri "http://localhost:8080/agent/add" -Method Post -ContentType "application/json" -Body '{"host_id": "host-1", "url": "http://localhost:9090"}'

# Регистрация агента 2
Invoke-RestMethod -Uri "http://localhost:8080/agent/add" -Method Post -ContentType "application/json" -Body '{"host_id": "host-2", "url": "http://localhost:9091"}'
```

### Шаг 3: Подождите запуска реплик

После регистрации агентов контроллер автоматически запустит реплики, но это занимает 10-15 секунд.

Подождите и проверьте статус снова:

```powershell
Start-Sleep -Seconds 10
Invoke-RestMethod -Uri "http://localhost:8080/status" | ConvertTo-Json
```

Должно появиться `"actual_replicas": 2` (или больше).

### Шаг 4: Проверьте что бинарник скопирован

Убедитесь что на каждом агенте в папке `services\` есть файл `echo-service.exe`:

```powershell
# На агенте проверьте:
Test-Path .\services\echo-service.exe
```

Если файла нет, скопируйте его:

```powershell
Copy-Item .\bin\echo-service.exe .\services\
```

### Шаг 5: Проверьте логи

Посмотрите в окно контроллера - там должны быть сообщения о запуске реплик.

В окне агента тоже должны быть сообщения о запуске сервисов.

### Быстрое решение

Используйте автоматический скрипт настройки:

```powershell
.\scripts\setup-cluster.ps1
```

Он автоматически:
1. Проверит контроллер
2. Зарегистрирует агентов
3. Подождет запуска реплик
4. Покажет статус

## Другие проблемы

### Контроллер не запускается - порт занят

Измените порт:

```powershell
$env:CONTROLLER_PORT="8082"
$env:PROXY_PORT="8083"
.\bin\controller.exe
```

### Агент не отвечает

1. Проверьте что агент запущен
2. Проверьте что порт правильный (9090 или 9091)
3. Проверьте доступность: `Invoke-RestMethod -Uri "http://localhost:9090/health"`

### Реплики не запускаются

1. Убедитесь что бинарник `echo-service.exe` в папке `services\`
2. Проверьте логи контроллера - там должны быть сообщения об ошибках
3. Проверьте логи агента
4. Убедитесь что порты сервисов не заняты (9000+)

