package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Agent - агент который запускает и останавливает сервисы на хосте
type Agent struct {
	HostID     string                      // ID этого хоста
	Port       string                      // на каком порту слушаем
	Services   map[string]*ServiceInstance // список запущенных сервисов
	ServiceDir string                      // где храним бинарники сервисов
}

// ServiceInstance - информация об одном запущенном сервисе
type ServiceInstance struct {
	ID        string        // ID сервиса
	Port      string        // порт сервиса
	Cmd       *exec.Cmd     // процесс сервиса
	StartTime time.Time     // когда запустили
	Config    ServiceConfig // конфигурация
}

// ServiceConfig - конфигурация для запуска сервиса
type ServiceConfig struct {
	ServiceID string            `json:"service_id"` // ID сервиса
	Port      string            `json:"port"`       // порт
	Command   string            `json:"command"`    // команда запуска
	Args      []string          `json:"args"`       // аргументы
	Env       map[string]string `json:"env"`        // переменные окружения
}

// StartServiceRequest - запрос на запуск сервиса
type StartServiceRequest struct {
	Config ServiceConfig `json:"config"`
}

// StopServiceRequest - запрос на остановку сервиса
type StopServiceRequest struct {
	ServiceID string `json:"service_id"`
}

func main() {
	// Получаем ID хоста
	hostID := os.Getenv("HOST_ID")
	if hostID == "" {
		// Если не указан, берем имя компьютера
		hostname, _ := os.Hostname()
		hostID = hostname
	}

	// Получаем порт агента
	port := os.Getenv("AGENT_PORT")
	if port == "" {
		port = "9090"
	}

	// Где хранить сервисы
	serviceDir := os.Getenv("SERVICE_DIR")
	if serviceDir == "" {
		serviceDir = "./services"
	}

	// Создаем директорию если нет
	os.MkdirAll(serviceDir, 0755)

	log.Printf("[Agent %s] Запускается на порту %s", hostID, port)
	log.Printf("[Agent %s] Директория сервисов: %s", hostID, serviceDir)

	// Создаем агента
	agent := &Agent{
		HostID:     hostID,
		Port:       port,
		Services:   make(map[string]*ServiceInstance),
		ServiceDir: serviceDir,
	}

	// Настраиваем обработчики HTTP запросов
	http.HandleFunc("/start", agent.startServiceHandler)
	http.HandleFunc("/stop", agent.stopServiceHandler)
	http.HandleFunc("/status", agent.statusHandler)
	http.HandleFunc("/health", agent.healthHandler)

	// Запускаем HTTP сервер
	addr := ":" + port
	log.Printf("[Agent %s] Сервер запущен на %s", hostID, addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

// startServiceHandler - запускает новый сервис
func (a *Agent) startServiceHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Только POST метод", http.StatusMethodNotAllowed)
		return
	}

	log.Printf("[Agent %s] Получен запрос на запуск сервиса", a.HostID)

	// Читаем запрос
	var req StartServiceRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		log.Printf("[Agent %s] Ошибка чтения запроса: %v", a.HostID, err)
		http.Error(w, fmt.Sprintf("Ошибка: %v", err), http.StatusBadRequest)
		return
	}

	serviceID := req.Config.ServiceID
	if serviceID == "" {
		http.Error(w, "service_id обязателен", http.StatusBadRequest)
		return
	}

	// Проверяем не запущен ли уже
	if _, exists := a.Services[serviceID]; exists {
		log.Printf("[Agent %s] Сервис %s уже запущен", a.HostID, serviceID)
		http.Error(w, fmt.Sprintf("Сервис %s уже запущен", serviceID), http.StatusConflict)
		return
	}

	// Запускаем сервис
	instance, err := a.startService(req.Config)
	if err != nil {
		log.Printf("[Agent %s] Ошибка запуска сервиса %s: %v", a.HostID, serviceID, err)
		http.Error(w, fmt.Sprintf("Ошибка запуска: %v", err), http.StatusInternalServerError)
		return
	}

	// Сохраняем информацию о сервисе
	a.Services[serviceID] = instance
	log.Printf("[Agent %s] Сервис %s запущен на порту %s", a.HostID, serviceID, instance.Port)

	// Отправляем ответ
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":     "started",
		"service_id": serviceID,
		"port":       instance.Port,
	})
}

// stopServiceHandler - останавливает сервис
func (a *Agent) stopServiceHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Только POST метод", http.StatusMethodNotAllowed)
		return
	}

	log.Printf("[Agent %s] Получен запрос на остановку сервиса", a.HostID)

	// Читаем запрос
	var req StopServiceRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		log.Printf("[Agent %s] Ошибка чтения запроса: %v", a.HostID, err)
		http.Error(w, fmt.Sprintf("Ошибка: %v", err), http.StatusBadRequest)
		return
	}

	// Находим сервис
	instance, exists := a.Services[req.ServiceID]
	if !exists {
		log.Printf("[Agent %s] Сервис %s не найден", a.HostID, req.ServiceID)
		http.Error(w, fmt.Sprintf("Сервис %s не найден", req.ServiceID), http.StatusNotFound)
		return
	}

	// Останавливаем
	err = a.stopService(instance)
	if err != nil {
		log.Printf("[Agent %s] Ошибка остановки сервиса %s: %v", a.HostID, req.ServiceID, err)
		http.Error(w, fmt.Sprintf("Ошибка остановки: %v", err), http.StatusInternalServerError)
		return
	}

	// Удаляем из списка
	delete(a.Services, req.ServiceID)
	log.Printf("[Agent %s] Сервис %s остановлен", a.HostID, req.ServiceID)

	// Отправляем ответ
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":     "stopped",
		"service_id": req.ServiceID,
	})
}

// statusHandler - показывает статус агента и всех сервисов
func (a *Agent) statusHandler(w http.ResponseWriter, r *http.Request) {
	// Собираем информацию о всех сервисах
	servicesList := make([]map[string]interface{}, 0)

	for id, instance := range a.Services {
		status := "running"
		// Проверяем не завершился ли процесс
		if instance.Cmd.ProcessState != nil && instance.Cmd.ProcessState.Exited() {
			status = "stopped"
		}

		uptime := time.Since(instance.StartTime).String()

		servicesList = append(servicesList, map[string]interface{}{
			"id":         id,
			"status":     status,
			"port":       instance.Port,
			"start_time": instance.StartTime.Format(time.RFC3339),
			"uptime":     uptime,
		})
	}

	// Формируем ответ
	response := map[string]interface{}{
		"host_id":  a.HostID,
		"services": servicesList,
	}

	// Отправляем JSON
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// healthHandler - проверка что агент работает
func (a *Agent) healthHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

// startService - запускает процесс сервиса
func (a *Agent) startService(config ServiceConfig) (*ServiceInstance, error) {
	log.Printf("[Agent %s] Запускаю сервис %s", a.HostID, config.ServiceID)

	// Определяем путь к бинарнику
	cmdPath := config.Command
	if cmdPath == "" {
		// Проверяем на какой ОС мы работаем
		// Если файл агента имеет расширение .exe, значит мы на Windows
		isWindows := false
		if len(os.Args) > 0 {
			// Проверяем расширение текущего исполняемого файла
			if filepath.Ext(os.Args[0]) == ".exe" || filepath.Ext(filepath.Base(os.Args[0])) == ".exe" {
				isWindows = true
			}
		}
		// Также проверяем переменную окружения
		if os.Getenv("GOOS") == "windows" {
			isWindows = true
		}

		// Определяем имя файла с правильным расширением
		exeName := "echo-service"
		if isWindows {
			exeName = "echo-service.exe"
		}

		log.Printf("[Agent %s] Ищем бинарник %s (Windows: %v)", a.HostID, exeName, isWindows)

		// Сначала ищем в директории сервисов
		cmdPath = filepath.Join(a.ServiceDir, exeName)
		if _, err := os.Stat(cmdPath); os.IsNotExist(err) {
			log.Printf("[Agent %s] Не найден %s, пробую без расширения", a.HostID, cmdPath)
			// Пробуем без расширения (на случай Linux)
			cmdPathWithoutExt := filepath.Join(a.ServiceDir, "echo-service")
			if _, err := os.Stat(cmdPathWithoutExt); err == nil {
				cmdPath = cmdPathWithoutExt
				log.Printf("[Agent %s] Найден без расширения: %s", a.HostID, cmdPath)
			} else {
				// Пробуем в текущей директории
				currentDirExe := exeName
				if _, err := os.Stat(currentDirExe); err == nil {
					cmdPath = currentDirExe
					log.Printf("[Agent %s] Найден в текущей директории: %s", a.HostID, cmdPath)
				} else {
					// Последняя попытка - в bin директории
					binPath := filepath.Join("bin", exeName)
					if _, err := os.Stat(binPath); err == nil {
						cmdPath = binPath
						log.Printf("[Agent %s] Найден в bin: %s", a.HostID, cmdPath)
					} else {
						// Не нашли, возвращаем ошибку с подсказкой
						return nil, fmt.Errorf("бинарник не найден! Искал: %s, %s, %s, %s. Убедитесь что скопировали echo-service.exe в папку %s",
							filepath.Join(a.ServiceDir, exeName),
							cmdPathWithoutExt,
							currentDirExe,
							binPath,
							a.ServiceDir)
					}
				}
			}
		} else {
			log.Printf("[Agent %s] Найден бинарник: %s", a.HostID, cmdPath)
		}
	}

	log.Printf("[Agent %s] Использую команду: %s", a.HostID, cmdPath)

	// Создаем команду
	cmd := exec.Command(cmdPath, config.Args...)

	// Настраиваем переменные окружения
	env := os.Environ() // берем текущие переменные окружения
	for k, v := range config.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}
	// Обязательно ставим SERVICE_ID и PORT
	env = append(env, fmt.Sprintf("SERVICE_ID=%s", config.ServiceID))
	if config.Port != "" {
		env = append(env, fmt.Sprintf("PORT=%s", config.Port))
	}
	cmd.Env = env

	// Создаем файл для логов
	logFile := filepath.Join(a.ServiceDir, fmt.Sprintf("%s.log", config.ServiceID))
	file, err := os.Create(logFile)
	if err != nil {
		return nil, fmt.Errorf("не могу создать лог файл: %v", err)
	}

	// Перенаправляем вывод в лог файл
	cmd.Stdout = file
	cmd.Stderr = file

	// Запускаем процесс в фоне
	err = cmd.Start()
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("не могу запустить процесс: %v", err)
	}

	log.Printf("[Agent %s] Процесс запущен, PID: %d", a.HostID, cmd.Process.Pid)

	// Создаем запись о сервисе
	instance := &ServiceInstance{
		ID:        config.ServiceID,
		Port:      config.Port,
		Cmd:       cmd,
		StartTime: time.Now(),
		Config:    config,
	}

	// Следим за процессом в фоне
	go a.monitorService(instance, file)

	return instance, nil
}

// stopService - останавливает процесс сервиса
func (a *Agent) stopService(instance *ServiceInstance) error {
	log.Printf("[Agent %s] Останавливаю сервис %s", a.HostID, instance.ID)

	if instance.Cmd.Process == nil {
		return fmt.Errorf("процесс не запущен")
	}

	// Убиваем процесс
	err := instance.Cmd.Process.Kill()
	if err != nil {
		return fmt.Errorf("не могу остановить процесс: %v", err)
	}

	// Ждем пока завершится
	instance.Cmd.Wait()

	log.Printf("[Agent %s] Сервис %s остановлен", a.HostID, instance.ID)
	return nil
}

// monitorService - следит за процессом сервиса
func (a *Agent) monitorService(instance *ServiceInstance, logFile *os.File) {
	// Ждем пока процесс завершится
	instance.Cmd.Wait()
	logFile.Close()

	log.Printf("[Agent %s] Сервис %s завершился сам", a.HostID, instance.ID)

	// Удаляем из списка если процесс завершился
	if instance.Cmd.ProcessState != nil && instance.Cmd.ProcessState.Exited() {
		// Просто логируем, удаление сделает контроллер при проверке статуса
		log.Printf("[Agent %s] Процесс сервиса %s завершился", a.HostID, instance.ID)
	}
}
