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

type Agent struct {
	HostID     string
	Port       string
	Services   map[string]*ServiceInstance
	ServiceDir string
}

type ServiceInstance struct {
	ID        string
	Port      string
	Cmd       *exec.Cmd
	StartTime time.Time
	Config    ServiceConfig
}

type ServiceConfig struct {
	ServiceID string            `json:"service_id"`
	Port      string            `json:"port"`
	Command   string            `json:"command"`
	Args      []string          `json:"args"`
	Env       map[string]string `json:"env"`
}

type StartServiceRequest struct {
	Config ServiceConfig `json:"config"`
}

type StopServiceRequest struct {
	ServiceID string `json:"service_id"`
}

func main() {
	hostID := os.Getenv("HOST_ID")
	if hostID == "" {
		hostname, _ := os.Hostname()
		hostID = hostname
	}

	port := os.Getenv("AGENT_PORT")
	if port == "" {
		port = "9090"
	}

	serviceDir := os.Getenv("SERVICE_DIR")
	if serviceDir == "" {
		serviceDir = "./services"
	}

	os.MkdirAll(serviceDir, 0755)

	log.Printf("[Agent %s] Запускается на порту %s", hostID, port)
	log.Printf("[Agent %s] Директория сервисов: %s", hostID, serviceDir)

	agent := &Agent{
		HostID:     hostID,
		Port:       port,
		Services:   make(map[string]*ServiceInstance),
		ServiceDir: serviceDir,
	}

	http.HandleFunc("/start", agent.startServiceHandler)
	http.HandleFunc("/stop", agent.stopServiceHandler)
	http.HandleFunc("/status", agent.statusHandler)
	http.HandleFunc("/health", agent.healthHandler)

	addr := ":" + port
	log.Printf("[Agent %s] Сервер запущен на %s", hostID, addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

func (a *Agent) startServiceHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Только POST метод", http.StatusMethodNotAllowed)
		return
	}

	log.Printf("[Agent %s] Получен запрос на запуск сервиса", a.HostID)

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

	if _, exists := a.Services[serviceID]; exists {
		log.Printf("[Agent %s] Сервис %s уже запущен", a.HostID, serviceID)
		http.Error(w, fmt.Sprintf("Сервис %s уже запущен", serviceID), http.StatusConflict)
		return
	}

	instance, err := a.startService(req.Config)
	if err != nil {
		log.Printf("[Agent %s] Ошибка запуска сервиса %s: %v", a.HostID, serviceID, err)
		http.Error(w, fmt.Sprintf("Ошибка запуска: %v", err), http.StatusInternalServerError)
		return
	}

	a.Services[serviceID] = instance
	log.Printf("[Agent %s] Сервис %s запущен на порту %s", a.HostID, serviceID, instance.Port)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":     "started",
		"service_id": serviceID,
		"port":       instance.Port,
	})
}

func (a *Agent) stopServiceHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Только POST метод", http.StatusMethodNotAllowed)
		return
	}

	log.Printf("[Agent %s] Получен запрос на остановку сервиса", a.HostID)

	var req StopServiceRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		log.Printf("[Agent %s] Ошибка чтения запроса: %v", a.HostID, err)
		http.Error(w, fmt.Sprintf("Ошибка: %v", err), http.StatusBadRequest)
		return
	}

	instance, exists := a.Services[req.ServiceID]
	if !exists {
		log.Printf("[Agent %s] Сервис %s не найден", a.HostID, req.ServiceID)
		http.Error(w, fmt.Sprintf("Сервис %s не найден", req.ServiceID), http.StatusNotFound)
		return
	}

	err = a.stopService(instance)
	if err != nil {
		log.Printf("[Agent %s] Ошибка остановки сервиса %s: %v", a.HostID, req.ServiceID, err)
		http.Error(w, fmt.Sprintf("Ошибка остановки: %v", err), http.StatusInternalServerError)
		return
	}

	delete(a.Services, req.ServiceID)
	log.Printf("[Agent %s] Сервис %s остановлен", a.HostID, req.ServiceID)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":     "stopped",
		"service_id": req.ServiceID,
	})
}

func (a *Agent) statusHandler(w http.ResponseWriter, r *http.Request) {

	servicesList := make([]map[string]interface{}, 0)

	for id, instance := range a.Services {
		status := "running"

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

	response := map[string]interface{}{
		"host_id":  a.HostID,
		"services": servicesList,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (a *Agent) healthHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func (a *Agent) startService(config ServiceConfig) (*ServiceInstance, error) {
	log.Printf("[Agent %s] Запускаю сервис %s", a.HostID, config.ServiceID)

	cmdPath := config.Command
	if cmdPath == "" {

		isWindows := false
		if len(os.Args) > 0 {

			if filepath.Ext(os.Args[0]) == ".exe" || filepath.Ext(filepath.Base(os.Args[0])) == ".exe" {
				isWindows = true
			}
		}

		if os.Getenv("GOOS") == "windows" {
			isWindows = true
		}

		exeName := "echo-service"
		if isWindows {
			exeName = "echo-service.exe"
		}

		log.Printf("[Agent %s] Ищем бинарник %s (Windows: %v)", a.HostID, exeName, isWindows)

		cmdPath = filepath.Join(a.ServiceDir, exeName)
		if _, err := os.Stat(cmdPath); os.IsNotExist(err) {
			log.Printf("[Agent %s] Не найден %s, пробую без расширения", a.HostID, cmdPath)
			cmdPathWithoutExt := filepath.Join(a.ServiceDir, "echo-service")
			if _, err := os.Stat(cmdPathWithoutExt); err == nil {
				cmdPath = cmdPathWithoutExt
				log.Printf("[Agent %s] Найден без расширения: %s", a.HostID, cmdPath)
			} else {

				currentDirExe := exeName
				if _, err := os.Stat(currentDirExe); err == nil {
					cmdPath = currentDirExe
					log.Printf("[Agent %s] Найден в текущей директории: %s", a.HostID, cmdPath)
				} else {

					binPath := filepath.Join("bin", exeName)
					if _, err := os.Stat(binPath); err == nil {
						cmdPath = binPath
						log.Printf("[Agent %s] Найден в bin: %s", a.HostID, cmdPath)
					} else {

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

	cmd := exec.Command(cmdPath, config.Args...)

	env := os.Environ()
	for k, v := range config.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}

	env = append(env, fmt.Sprintf("SERVICE_ID=%s", config.ServiceID))
	if config.Port != "" {
		env = append(env, fmt.Sprintf("PORT=%s", config.Port))
	}
	cmd.Env = env

	logFile := filepath.Join(a.ServiceDir, fmt.Sprintf("%s.log", config.ServiceID))
	file, err := os.Create(logFile)
	if err != nil {
		return nil, fmt.Errorf("не могу создать лог файл: %v", err)
	}

	cmd.Stdout = file
	cmd.Stderr = file

	err = cmd.Start()
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("не могу запустить процесс: %v", err)
	}

	log.Printf("[Agent %s] Процесс запущен, PID: %d", a.HostID, cmd.Process.Pid)

	instance := &ServiceInstance{
		ID:        config.ServiceID,
		Port:      config.Port,
		Cmd:       cmd,
		StartTime: time.Now(),
		Config:    config,
	}

	go a.monitorService(instance, file)

	return instance, nil
}

func (a *Agent) stopService(instance *ServiceInstance) error {
	log.Printf("[Agent %s] Останавливаю сервис %s", a.HostID, instance.ID)

	if instance.Cmd.Process == nil {
		return fmt.Errorf("процесс не запущен")
	}

	err := instance.Cmd.Process.Kill()
	if err != nil {
		return fmt.Errorf("не могу остановить процесс: %v", err)
	}

	instance.Cmd.Wait()

	log.Printf("[Agent %s] Сервис %s остановлен", a.HostID, instance.ID)
	return nil
}

func (a *Agent) monitorService(instance *ServiceInstance, logFile *os.File) {
	instance.Cmd.Wait()
	logFile.Close()

	log.Printf("[Agent %s] Сервис %s завершился сам", a.HostID, instance.ID)

	if instance.Cmd.ProcessState != nil && instance.Cmd.ProcessState.Exited() {

		log.Printf("[Agent %s] Процесс сервиса %s завершился", a.HostID, instance.ID)
	}
}
