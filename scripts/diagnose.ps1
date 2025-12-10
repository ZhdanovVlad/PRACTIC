# Диагностический скрипт для проверки проблем с запуском реплик

Write-Host "=== Диагностика кластера ===" -ForegroundColor Cyan
Write-Host ""

# 1. Проверяем статус контроллера
Write-Host "1. Проверка статуса контроллера..." -ForegroundColor Yellow
try {
    $status = Invoke-RestMethod -Uri "http://localhost:8080/status"
    Write-Host "  ✓ Контроллер доступен" -ForegroundColor Green
    Write-Host "  Желаемое реплик: $($status.desired_replicas)" -ForegroundColor White
    Write-Host "  Фактических реплик: $($status.actual_replicas)" -ForegroundColor $(if ($status.actual_replicas -gt 0) { "Green" } else { "Red" })
    Write-Host "  Агентов: $($status.agents.Count)" -ForegroundColor White
} catch {
    Write-Host "  ✗ Контроллер недоступен: $_" -ForegroundColor Red
    exit
}

Write-Host ""

# 2. Проверяем агентов
Write-Host "2. Проверка агентов..." -ForegroundColor Yellow
foreach ($agent in $status.agents) {
    Write-Host "  Агент $($agent.host_id):" -ForegroundColor Cyan
    Write-Host "    URL: $($agent.url)" -ForegroundColor Gray
    Write-Host "    Здоров: $($agent.healthy)" -ForegroundColor $(if ($agent.healthy) { "Green" } else { "Red" })
    
    # Проверяем статус агента
    try {
        $agentStatus = Invoke-RestMethod -Uri "$($agent.url)/status"
        Write-Host "    Запущено сервисов на агенте: $($agentStatus.services.Count)" -ForegroundColor White
        if ($agentStatus.services.Count -gt 0) {
            foreach ($svc in $agentStatus.services) {
                Write-Host "      - $($svc.id): $($svc.status) (порт $($svc.port))" -ForegroundColor $(if ($svc.status -eq "running") { "Green" } else { "Red" })
            }
        }
    } catch {
        Write-Host "    ✗ Не удалось получить статус агента: $_" -ForegroundColor Red
    }
}

Write-Host ""

# 3. Проверяем наличие бинарников
Write-Host "3. Проверка бинарников..." -ForegroundColor Yellow

$binPath = "bin\echo-service.exe"
$servicePath = "services\echo-service.exe"

if (Test-Path $binPath) {
    Write-Host "  ✓ Бинарник найден: $binPath" -ForegroundColor Green
} else {
    Write-Host "  ✗ Бинарник не найден: $binPath" -ForegroundColor Red
    Write-Host "    Нужно собрать: go build -o bin\echo-service.exe .\cmd\echo-service" -ForegroundColor Yellow
}

if (Test-Path $servicePath) {
    Write-Host "  ✓ Бинарник скопирован: $servicePath" -ForegroundColor Green
} else {
    Write-Host "  ✗ Бинарник НЕ скопирован в services: $servicePath" -ForegroundColor Red
    Write-Host "    Скопируйте: Copy-Item bin\echo-service.exe services\" -ForegroundColor Yellow
    if (Test-Path $binPath) {
        Write-Host "    Копирую сейчас..." -ForegroundColor Gray
        New-Item -ItemType Directory -Force -Path "services" | Out-Null
        Copy-Item $binPath $servicePath -ErrorAction SilentlyContinue
        if (Test-Path $servicePath) {
            Write-Host "    ✓ Скопировано!" -ForegroundColor Green
        }
    }
}

Write-Host ""

# 4. Пытаемся принудительно запустить реплики
if ($status.actual_replicas -eq 0 -and $status.desired_replicas -gt 0) {
    Write-Host "4. Попытка принудительного запуска реплик..." -ForegroundColor Yellow
    
    # Проверяем что желаемое количество установлено
    Write-Host "  Устанавливаю желаемое количество реплик: $($status.desired_replicas)" -ForegroundColor Gray
    try {
        $scaleBody = @{
            replicas = $status.desired_replicas
        } | ConvertTo-Json
        
        Invoke-RestMethod -Uri "http://localhost:8080/scale" -Method Post -ContentType "application/json" -Body $scaleBody | Out-Null
        Write-Host "  ✓ Запрос на масштабирование отправлен" -ForegroundColor Green
        Write-Host "  Ожидание 10 секунд..." -ForegroundColor Gray
        Start-Sleep -Seconds 10
        
        # Проверяем снова
        $newStatus = Invoke-RestMethod -Uri "http://localhost:8080/status"
        Write-Host "  Новое количество реплик: $($newStatus.actual_replicas)" -ForegroundColor $(if ($newStatus.actual_replicas -gt 0) { "Green" } else { "Red" })
        
        if ($newStatus.actual_replicas -eq 0) {
            Write-Host ""
            Write-Host "  ⚠ Реплики все еще не запущены. Возможные причины:" -ForegroundColor Yellow
            Write-Host "    1. Агент не может найти бинарник echo-service.exe" -ForegroundColor White
            Write-Host "    2. Проверьте логи агента в окне где он запущен" -ForegroundColor White
            Write-Host "    3. Убедитесь что пересобрали агента после изменений" -ForegroundColor White
            Write-Host "    4. Проверьте что файл services\echo-service.exe существует" -ForegroundColor White
        }
    } catch {
        Write-Host "  ✗ Ошибка: $_" -ForegroundColor Red
    }
}

Write-Host ""
Write-Host "=== Конец диагностики ===" -ForegroundColor Cyan
Write-Host ""
Write-Host "Следующие шаги:" -ForegroundColor Yellow
Write-Host "1. Убедитесь что бинарник скопирован в services\" -ForegroundColor White
Write-Host "2. Перезапустите агента если вы его пересобрали" -ForegroundColor White
Write-Host "3. Проверьте логи агента на наличие ошибок" -ForegroundColor White
Write-Host "4. Подождите еще 10-15 секунд и проверьте статус снова" -ForegroundColor White

