# Скрипт для проверки статуса кластера на Windows

Write-Host "=== Проверка статуса кластера ===" -ForegroundColor Cyan
Write-Host ""

# Проверяем статус контроллера
Write-Host "Статус контроллера:" -ForegroundColor Yellow
try {
    $status = Invoke-RestMethod -Uri "http://localhost:8080/status"
    Write-Host "  Желаемое количество реплик: $($status.desired_replicas)" -ForegroundColor Green
    Write-Host "  Фактическое количество реплик: $($status.actual_replicas)" -ForegroundColor $(if ($status.actual_replicas -gt 0) { "Green" } else { "Red" })
    Write-Host "  Количество агентов: $($status.agents.Count)" -ForegroundColor $(if ($status.agents.Count -gt 0) { "Green" } else { "Red" })
    Write-Host ""
    
    if ($status.agents.Count -eq 0) {
        Write-Host "ВНИМАНИЕ: Агенты не зарегистрированы!" -ForegroundColor Red
        Write-Host "Сначала нужно зарегистрировать агентов:" -ForegroundColor Yellow
        Write-Host 'Invoke-RestMethod -Uri "http://localhost:8080/agent/add" -Method Post -ContentType "application/json" -Body ''{"host_id": "host-1", "url": "http://localhost:9090"}''' -ForegroundColor Gray
    }
    
    if ($status.actual_replicas -eq 0 -and $status.desired_replicas -gt 0) {
        Write-Host "ВНИМАНИЕ: Нет запущенных реплик!" -ForegroundColor Red
        Write-Host "Подождите несколько секунд или проверьте логи контроллера" -ForegroundColor Yellow
    }
    
    if ($status.replicas.Count -gt 0) {
        Write-Host "Запущенные реплики:" -ForegroundColor Yellow
        foreach ($replica in $status.replicas) {
            Write-Host "  - $($replica.id): $($replica.status) на $($replica.host):$($replica.port)" -ForegroundColor $(if ($replica.status -eq "running") { "Green" } else { "Red" })
        }
    }
    
    if ($status.agents.Count -gt 0) {
        Write-Host ""
        Write-Host "Зарегистрированные агенты:" -ForegroundColor Yellow
        foreach ($agent in $status.agents) {
            $healthColor = if ($agent.healthy) { "Green" } else { "Red" }
            Write-Host "  - $($agent.host_id): $($agent.url) (здоров: $($agent.healthy))" -ForegroundColor $healthColor
        }
    }
} catch {
    Write-Host "ОШИБКА: Контроллер не доступен на http://localhost:8080" -ForegroundColor Red
    Write-Host "Убедитесь что контроллер запущен!" -ForegroundColor Yellow
}

Write-Host ""
