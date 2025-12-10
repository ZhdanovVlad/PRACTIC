# Скрипт для принудительного запуска реплик

Write-Host "=== Принудительный запуск реплик ===" -ForegroundColor Cyan
Write-Host ""

# Проверяем статус
Write-Host "Текущий статус:" -ForegroundColor Yellow
try {
    $status = Invoke-RestMethod -Uri "http://localhost:8080/status"
    Write-Host "  Желаемое количество реплик: $($status.desired_replicas)" -ForegroundColor White
    Write-Host "  Фактическое количество: $($status.actual_replicas)" -ForegroundColor White
    Write-Host "  Агентов: $($status.agents.Count)" -ForegroundColor White
} catch {
    Write-Host "  Ошибка: Не удалось получить статус: $_" -ForegroundColor Red
    exit
}

Write-Host ""

# Если реплик нет, принудительно запускаем
if ($status.actual_replicas -eq 0 -and $status.desired_replicas -gt 0) {
    Write-Host "Реплики не запущены. Пытаюсь принудительно запустить..." -ForegroundColor Yellow
    Write-Host ""
    
    # Шаг 1: Проверяем что бинарники есть на каждом агенте
    Write-Host "Шаг 1: Проверка бинарников на агентах..." -ForegroundColor Cyan
    
    foreach ($agent in $status.agents) {
        Write-Host "  Проверяю агента $($agent.host_id)..." -ForegroundColor Gray
        
        try {
            # Пытаемся получить статус агента
            $agentStatus = Invoke-RestMethod -Uri "$($agent.url)/status"
            Write-Host "    OK: Агент отвечает" -ForegroundColor Green
            Write-Host "    Запущено сервисов на агенте: $($agentStatus.services.Count)" -ForegroundColor White
        } catch {
            Write-Host "    ОШИБКА: Агент не отвечает: $_" -ForegroundColor Red
        }
    }
    
    Write-Host ""
    
    # Шаг 2: Принудительно устанавливаем желаемое количество реплик
    Write-Host "Шаг 2: Принудительно устанавливаю желаемое количество реплик..." -ForegroundColor Cyan
    
    $scaleBody = @{
        replicas = $status.desired_replicas
    } | ConvertTo-Json
    
    try {
        $result = Invoke-RestMethod -Uri "http://localhost:8080/scale" -Method Post -ContentType "application/json" -Body $scaleBody
        Write-Host "  OK: Запрос на масштабирование отправлен" -ForegroundColor Green
    } catch {
        Write-Host "  ОШИБКА: $_" -ForegroundColor Red
    }
    
    Write-Host ""
    Write-Host "Ожидание 15 секунд для запуска реплик..." -ForegroundColor Yellow
    Start-Sleep -Seconds 15
    
    # Проверяем статус снова
    Write-Host ""
    Write-Host "Шаг 3: Проверка результата..." -ForegroundColor Cyan
    try {
        $newStatus = Invoke-RestMethod -Uri "http://localhost:8080/status"
        Write-Host "  Желаемое количество реплик: $($newStatus.desired_replicas)" -ForegroundColor White
        Write-Host "  Фактическое количество реплик: $($newStatus.actual_replicas)" -ForegroundColor $(if ($newStatus.actual_replicas -gt 0) { "Green" } else { "Red" })
        
        if ($newStatus.actual_replicas -gt 0) {
            Write-Host ""
            Write-Host "  OK: Реплики запущены!" -ForegroundColor Green
            Write-Host ""
            Write-Host "Запущенные реплики:" -ForegroundColor Yellow
            foreach ($replica in $newStatus.replicas) {
                $color = if ($replica.status -eq "running") { "Green" } else { "Red" }
                Write-Host "    - $($replica.id): $($replica.status) на $($replica.host):$($replica.port)" -ForegroundColor $color
            }
        } else {
            Write-Host ""
            Write-Host "  ОШИБКА: Реплики все еще не запущены!" -ForegroundColor Red
            Write-Host ""
            Write-Host "Возможные причины:" -ForegroundColor Yellow
            Write-Host "  1. Агент не может найти бинарник echo-service.exe" -ForegroundColor White
            Write-Host "  2. Проверьте логи контроллера - там должны быть ошибки" -ForegroundColor White
            Write-Host "  3. Проверьте логи агентов - там тоже могут быть ошибки" -ForegroundColor White
            Write-Host ""
            Write-Host "Что проверить:" -ForegroundColor Yellow
            Write-Host "  1. В окне агента должны быть сообщения о попытке запуска" -ForegroundColor White
            Write-Host "  2. Убедитесь что файл services\echo-service.exe существует" -ForegroundColor White
            Write-Host "  3. Проверьте что порты 9000+ не заняты" -ForegroundColor White
            Write-Host ""
            Write-Host "Попробуйте запустить диагностику:" -ForegroundColor Cyan
            Write-Host "  .\scripts\diagnose.ps1" -ForegroundColor Gray
        }
    } catch {
        Write-Host "  ОШИБКА проверки статуса: $_" -ForegroundColor Red
    }
} else {
    Write-Host "Реплики уже запущены или желаемое количество равно 0" -ForegroundColor Green
}

Write-Host ""
Write-Host "=== Конец ===" -ForegroundColor Cyan
