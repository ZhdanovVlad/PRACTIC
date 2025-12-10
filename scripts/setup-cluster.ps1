# Скрипт для настройки кластера на Windows
# Запускайте этот скрипт после того как запустили контроллер и агентов

Write-Host "=== Настройка кластера ===" -ForegroundColor Cyan
Write-Host ""

# Шаг 1: Проверяем что контроллер работает
Write-Host "Шаг 1: Проверка контроллера..." -ForegroundColor Yellow
try {
    $health = Invoke-RestMethod -Uri "http://localhost:8080/health" -TimeoutSec 2
    Write-Host "✓ Контроллер работает" -ForegroundColor Green
} catch {
    Write-Host "✗ Контроллер не доступен! Убедитесь что он запущен на порту 8080" -ForegroundColor Red
    exit
}

Write-Host ""

# Шаг 2: Регистрируем агенты
Write-Host "Шаг 2: Регистрация агентов..." -ForegroundColor Yellow

# Агент 1
Write-Host "Регистрирую агент host-1 на порту 9090..." -ForegroundColor Gray
try {
    $body1 = @{
        host_id = "host-1"
        url     = "http://localhost:9090"
    } | ConvertTo-Json
    
    $result1 = Invoke-RestMethod -Uri "http://localhost:8080/agent/add" -Method Post -ContentType "application/json" -Body $body1
    Write-Host "✓ Агент host-1 зарегистрирован" -ForegroundColor Green
} catch {
    Write-Host "✗ Ошибка регистрации агента host-1. Убедитесь что агент запущен на порту 9090" -ForegroundColor Red
    Write-Host "  Ошибка: $_" -ForegroundColor Gray
}

# Агент 2
Write-Host "Регистрирую агент host-2 на порту 9091..." -ForegroundColor Gray
try {
    $body2 = @{
        host_id = "host-2"
        url     = "http://localhost:9091"
    } | ConvertTo-Json
    
    $result2 = Invoke-RestMethod -Uri "http://localhost:8080/agent/add" -Method Post -ContentType "application/json" -Body $body2
    Write-Host "✓ Агент host-2 зарегистрирован" -ForegroundColor Green
} catch {
    Write-Host "✗ Ошибка регистрации агента host-2. Убедитесь что агент запущен на порту 9091" -ForegroundColor Red
    Write-Host "  Ошибка: $_" -ForegroundColor Gray
}

Write-Host ""

# Шаг 3: Ждем немного и проверяем статус
Write-Host "Шаг 3: Ожидание запуска реплик (5 секунд)..." -ForegroundColor Yellow
Start-Sleep -Seconds 5

Write-Host ""
Write-Host "Шаг 4: Проверка статуса кластера..." -ForegroundColor Yellow
try {
    $status = Invoke-RestMethod -Uri "http://localhost:8080/status"
    
    Write-Host ""
    Write-Host "Статус кластера:" -ForegroundColor Cyan
    Write-Host "  Желаемое количество реплик: $($status.desired_replicas)" -ForegroundColor White
    Write-Host "  Фактическое количество реплик: $($status.actual_replicas)" -ForegroundColor $(if ($status.actual_replicas -gt 0) { "Green" } else { "Yellow" })
    Write-Host "  Зарегистрировано агентов: $($status.agents.Count)" -ForegroundColor White
    
    if ($status.actual_replicas -gt 0) {
        Write-Host ""
        Write-Host "✓ Кластер настроен и работает!" -ForegroundColor Green
        Write-Host ""
        Write-Host "Теперь можно тестировать эхо-сервер:" -ForegroundColor Cyan
        Write-Host 'Invoke-RestMethod -Uri "http://localhost:8081/" -Method Post -ContentType "application/json" -Body ''{"message": "Hello!"}''' -ForegroundColor Gray
    } else {
        Write-Host ""
        Write-Host "⚠ Реплики еще не запущены. Подождите еще 5-10 секунд и проверьте снова:" -ForegroundColor Yellow
        Write-Host 'Invoke-RestMethod -Uri "http://localhost:8080/status" | ConvertTo-Json' -ForegroundColor Gray
    }
} catch {
    Write-Host "✗ Ошибка получения статуса: $_" -ForegroundColor Red
}

Write-Host ""

