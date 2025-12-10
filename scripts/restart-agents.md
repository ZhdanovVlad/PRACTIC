# Как перезапустить агентов

## Способ 1: Через окна PowerShell (где запущены агенты)

1. Найдите окно PowerShell где запущен агент
2. Нажмите `Ctrl + C` чтобы остановить агента
3. Запустите снова теми же командами:

```powershell
$env:HOST_ID="host-1"
$env:AGENT_PORT="9090"
.\bin\agent.exe
```

## Способ 2: Если окно закрыто или нужно найти процесс

1. Найти процесс агента:
```powershell
Get-Process | Where-Object {$_.ProcessName -like "*agent*"}
```

2. Остановить процесс:
```powershell
# Остановить по имени
Stop-Process -Name "agent" -Force

# Или найти и остановить
Get-Process | Where-Object {$_.ProcessName -like "*agent*"} | Stop-Process -Force
```

3. Запустить снова в новом окне PowerShell

## Способ 3: Перезапуск через Task Manager

1. Откройте Task Manager (Ctrl + Shift + Esc)
2. Найдите процесс `agent.exe`
3. Завершите процесс
4. Запустите снова из PowerShell

