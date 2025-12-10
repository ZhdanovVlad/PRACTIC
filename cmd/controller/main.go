package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"sync"
	"time"
)

// Controller - контроллер который управляет всем кластером
type Controller struct {
	Port            string                     // порт контроллера
	ProxyPort       string                     // порт прокси
	Agents          map[string]*AgentInfo      // список агентов
	Services        map[string]*ServiceReplica // список реплик сервисов
	DesiredReplicas int                        // сколько реплик хотим
	ConfigStorage   *S3ConfigStorage           // хранилище конфигураций (может быть nil)
	proxyCounter    int                        // счетчик для балансировки
	mu              sync.Mutex                 // мьютекс для защиты данных от одновременного доступа
}

// AgentInfo - информация об агенте
type AgentInfo struct {
	HostID   string    // ID хоста
	URL      string    // адрес агента
	LastSeen time.Time // когда последний раз видели
	Healthy  bool      // здоров ли
}

// ServiceReplica - информация о реплике сервиса
type ServiceReplica struct {
	ID        string    // ID реплики
	ServiceID string    // ID типа сервиса
	AgentHost string    // на каком агенте запущена
	AgentURL  string    // URL агента
	Host      string    // адрес хоста
	Port      string    // порт сервиса
	Status    string    // статус (running/unhealthy)
	StartTime time.Time // когда запустили
	LastCheck time.Time // когда последний раз проверяли
}

// ClusterStatus - статус всего кластера
type ClusterStatus struct {
	DesiredReplicas int             `json:"desired_replicas"` // сколько хотим
	ActualReplicas  int             `json:"actual_replicas"`  // сколько есть
	Replicas        []ReplicaStatus `json:"replicas"`         // список реплик
	Agents          []AgentStatus   `json:"agents"`           // список агентов
}

// ReplicaStatus - статус одной реплики
type ReplicaStatus struct {
	ID        string    `json:"id"`
	ServiceID string    `json:"service_id"`
	Host      string    `json:"host"`
	Port      string    `json:"port"`
	Status    string    `json:"status"`
	StartTime time.Time `json:"start_time"`
	Uptime    string    `json:"uptime"`
}

// AgentStatus - статус агента
type AgentStatus struct {
	HostID   string `json:"host_id"`
	URL      string `json:"url"`
	Healthy  bool   `json:"healthy"`
	LastSeen string `json:"last_seen"`
}

// ScaleRequest - запрос на изменение количества реплик
type ScaleRequest struct {
	Replicas int `json:"replicas"`
}

// AddAgentRequest - запрос на добавление агента
type AddAgentRequest struct {
	HostID string `json:"host_id"`
	URL    string `json:"url"`
}

// ServiceConfig - конфигурация сервиса
type ServiceConfig struct {
	ServiceID string            `json:"service_id"`
	Port      string            `json:"port"`
	Command   string            `json:"command"`
	Args      []string          `json:"args"`
	Env       map[string]string `json:"env"`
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
	// Получаем порты из переменных окружения
	port := os.Getenv("CONTROLLER_PORT")
	if port == "" {
		port = "8080"
	}

	proxyPort := os.Getenv("PROXY_PORT")
	if proxyPort == "" {
		proxyPort = "8081"
	}

	log.Println("Контроллер запускается...")
	log.Printf("Порт контроллера: %s", port)
	log.Printf("Порт прокси: %s", proxyPort)

	// Настраиваем S3 хранилище если нужно
	var configStorage *S3ConfigStorage
	s3Endpoint := os.Getenv("S3_ENDPOINT")
	s3AccessKey := os.Getenv("S3_ACCESS_KEY")
	s3SecretKey := os.Getenv("S3_SECRET_KEY")
	s3Bucket := os.Getenv("S3_BUCKET")

	if s3Endpoint != "" && s3AccessKey != "" && s3SecretKey != "" {
		var err error
		configStorage, err = NewS3ConfigStorage(s3Endpoint, s3AccessKey, s3SecretKey, s3Bucket)
		if err != nil {
			log.Printf("Предупреждение: не получилось подключиться к S3: %v", err)
			log.Println("Будем работать без S3")
		} else {
			log.Println("Подключено к S3 хранилищу")
		}
	}

	// Создаем контроллер
	controller := &Controller{
		Port:            port,
		ProxyPort:       proxyPort,
		Agents:          make(map[string]*AgentInfo),
		Services:        make(map[string]*ServiceReplica),
		DesiredReplicas: 2, // по умолчанию хотим 2 реплики
		ConfigStorage:   configStorage,
		proxyCounter:    0,
	}

	// Запускаем фоновые задачи
	go controller.monitorLoop() // проверяет состояние каждые 5 секунд
	go controller.scaleLoop()   // корректирует количество реплик каждые 10 секунд

	// Настраиваем HTTP сервер контроллера
	mux := http.NewServeMux()
	mux.HandleFunc("/status", controller.statusHandler)
	mux.HandleFunc("/scale", controller.scaleHandler)
	mux.HandleFunc("/agent/add", controller.addAgentHandler)
	mux.HandleFunc("/agent/remove", controller.removeAgentHandler)
	mux.HandleFunc("/health", controller.healthHandler)

	server := &http.Server{
		Addr:    ":" + port,
		Handler: mux,
	}

	// Настраиваем прокси сервер
	proxyMux := http.NewServeMux()
	proxyMux.HandleFunc("/", controller.proxyHandler)

	proxyServer := &http.Server{
		Addr:    ":" + proxyPort,
		Handler: proxyMux,
	}

	log.Printf("Контроллер запущен на порту %s", port)
	log.Printf("Прокси запущен на порту %s", proxyPort)

	// Запускаем прокси в отдельной горутине
	go func() {
		log.Fatal(proxyServer.ListenAndServe())
	}()

	// Запускаем основной сервер
	log.Fatal(server.ListenAndServe())
}

// statusHandler - показывает статус всего кластера
func (c *Controller) statusHandler(w http.ResponseWriter, r *http.Request) {
	log.Println("Запрос на получение статуса кластера")

	// Блокируем доступ чтобы никто не менял данные пока читаем
	c.mu.Lock()
	// Собираем информацию о репликах
	replicasList := make([]ReplicaStatus, 0)
	for _, replica := range c.Services {
		uptime := time.Since(replica.StartTime).String()
		replicasList = append(replicasList, ReplicaStatus{
			ID:        replica.ID,
			ServiceID: replica.ServiceID,
			Host:      replica.Host,
			Port:      replica.Port,
			Status:    replica.Status,
			StartTime: replica.StartTime,
			Uptime:    uptime,
		})
	}

	// Собираем информацию об агентах
	agentsList := make([]AgentStatus, 0)
	for _, agent := range c.Agents {
		agentsList = append(agentsList, AgentStatus{
			HostID:   agent.HostID,
			URL:      agent.URL,
			Healthy:  agent.Healthy,
			LastSeen: agent.LastSeen.Format(time.RFC3339),
		})
	}

	// Формируем ответ
	status := ClusterStatus{
		DesiredReplicas: c.DesiredReplicas,
		ActualReplicas:  len(c.Services),
		Replicas:        replicasList,
		Agents:          agentsList,
	}
	c.mu.Unlock() // разблокируем

	// Отправляем JSON
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}

// scaleHandler - меняет желаемое количество реплик
func (c *Controller) scaleHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Только POST метод", http.StatusMethodNotAllowed)
		return
	}

	log.Println("Запрос на изменение количества реплик")

	// Читаем запрос
	var req ScaleRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		log.Printf("Ошибка чтения запроса: %v", err)
		http.Error(w, fmt.Sprintf("Ошибка: %v", err), http.StatusBadRequest)
		return
	}

	if req.Replicas < 0 {
		http.Error(w, "Количество реплик не может быть отрицательным", http.StatusBadRequest)
		return
	}

	// Сохраняем новое желаемое количество
	c.mu.Lock()
	c.DesiredReplicas = req.Replicas
	c.mu.Unlock()
	log.Printf("Теперь хотим %d реплик", req.Replicas)

	// Отправляем ответ
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":           "scaling",
		"desired_replicas": req.Replicas,
	})
}

// addAgentHandler - добавляет нового агента
func (c *Controller) addAgentHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Только POST метод", http.StatusMethodNotAllowed)
		return
	}

	log.Println("Запрос на добавление агента")

	// Читаем запрос
	var req AddAgentRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		log.Printf("Ошибка чтения запроса: %v", err)
		http.Error(w, fmt.Sprintf("Ошибка: %v", err), http.StatusBadRequest)
		return
	}

	// Добавляем агента
	c.mu.Lock()
	c.Agents[req.HostID] = &AgentInfo{
		HostID:   req.HostID,
		URL:      req.URL,
		LastSeen: time.Now(),
		Healthy:  true,
	}

	// Если нужно больше реплик, запустим их через секунду
	desiredReplicas := c.DesiredReplicas
	actualReplicas := 0
	for _, replica := range c.Services {
		if replica.Status == "running" {
			actualReplicas++
		}
	}
	c.mu.Unlock()

	log.Printf("Добавлен агент %s по адресу %s", req.HostID, req.URL)

	if desiredReplicas > actualReplicas {
		log.Printf("Нужно больше реплик, запустим через секунду...")
		go func() {
			time.Sleep(1 * time.Second)
			c.adjustReplicas()
		}()
	}

	// Отправляем ответ
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "added",
		"host_id": req.HostID,
	})
}

// removeAgentHandler - удаляет агента
func (c *Controller) removeAgentHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Только POST метод", http.StatusMethodNotAllowed)
		return
	}

	log.Println("Запрос на удаление агента")

	// Читаем запрос
	var req AddAgentRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		log.Printf("Ошибка чтения запроса: %v", err)
		http.Error(w, fmt.Sprintf("Ошибка: %v", err), http.StatusBadRequest)
		return
	}

	// Удаляем агента
	c.mu.Lock()
	delete(c.Agents, req.HostID)
	c.mu.Unlock()
	log.Printf("Удален агент %s", req.HostID)

	// Отправляем ответ
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "removed",
		"host_id": req.HostID,
	})
}

// healthHandler - проверка что контроллер работает
func (c *Controller) healthHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

// proxyHandler - проксирует запросы к репликам (балансировка)
func (c *Controller) proxyHandler(w http.ResponseWriter, r *http.Request) {
	// Блокируем для чтения списка реплик
	c.mu.Lock()
	// Собираем список доступных реплик
	availableReplicas := make([]*ServiceReplica, 0)
	for _, replica := range c.Services {
		if replica.Status == "running" {
			availableReplicas = append(availableReplicas, replica)
		}
	}

	if len(availableReplicas) == 0 {
		c.mu.Unlock()
		log.Println("Нет доступных реплик для проксирования")
		http.Error(w, "Нет доступных реплик", http.StatusServiceUnavailable)
		return
	}

	// Простая round-robin балансировка - выбираем следующую реплику
	index := c.proxyCounter % len(availableReplicas)
	c.proxyCounter++
	selectedReplica := availableReplicas[index]
	c.mu.Unlock()

	log.Printf("Проксирую запрос к реплике %s на %s:%s", selectedReplica.ID, selectedReplica.Host, selectedReplica.Port)

	// Формируем URL целевого сервиса
	targetURL := fmt.Sprintf("http://%s:%s", selectedReplica.Host, selectedReplica.Port)
	target, err := url.Parse(targetURL)
	if err != nil {
		log.Printf("Ошибка парсинга URL: %v", err)
		http.Error(w, fmt.Sprintf("Ошибка: %v", err), http.StatusInternalServerError)
		return
	}

	// Проксируем запрос
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ServeHTTP(w, r)
}

// monitorLoop - проверяет состояние агентов и реплик
func (c *Controller) monitorLoop() {
	log.Println("Запущен цикл мониторинга")
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		c.checkAgents()
		c.checkServices()
	}
}

// checkAgents - проверяет все агенты
func (c *Controller) checkAgents() {
	c.mu.Lock()
	defer c.mu.Unlock()

	for hostID, agent := range c.Agents {
		// Пытаемся сделать запрос к агенту
		resp, err := http.Get(agent.URL + "/health")
		if err != nil {
			log.Printf("Агент %s недоступен: %v", hostID, err)
			agent.Healthy = false
			continue
		}

		if resp.StatusCode != http.StatusOK {
			log.Printf("Агент %s вернул код %d", hostID, resp.StatusCode)
			agent.Healthy = false
		} else {
			agent.Healthy = true
			agent.LastSeen = time.Now()
		}
		resp.Body.Close()
	}
}

// checkServices - проверяет все реплики сервисов
func (c *Controller) checkServices() {
	c.mu.Lock()
	defer c.mu.Unlock()

	for id, replica := range c.Services {
		// Проверяем что агент здоров
		agent, exists := c.Agents[replica.AgentHost]
		if !exists || !agent.Healthy {
			log.Printf("Реплика %s на нездоровом агенте", id)
			replica.Status = "unhealthy"
			continue
		}

		// Проверяем сам сервис
		serviceURL := fmt.Sprintf("http://%s:%s/health", replica.Host, replica.Port)
		resp, err := http.Get(serviceURL)
		if err != nil {
			log.Printf("Реплика %s недоступна: %v", id, err)
			replica.Status = "unhealthy"
		} else {
			if resp.StatusCode == http.StatusOK {
				replica.Status = "running"
				replica.LastCheck = time.Now()
			} else {
				replica.Status = "unhealthy"
			}
		}
		if resp != nil {
			resp.Body.Close()
		}
	}
}

// scaleLoop - корректирует количество реплик
func (c *Controller) scaleLoop() {
	log.Println("Запущен цикл масштабирования")
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		c.adjustReplicas()
	}
}

// adjustReplicas - подстраивает количество реплик под желаемое
func (c *Controller) adjustReplicas() {
	c.mu.Lock()
	// Считаем сколько работающих реплик есть
	actualReplicas := 0
	for _, replica := range c.Services {
		if replica.Status == "running" {
			actualReplicas++
		}
	}

	// Вычисляем разницу
	desiredReplicas := c.DesiredReplicas
	diff := desiredReplicas - actualReplicas
	c.mu.Unlock()

	log.Printf("Хотим %d реплик, есть %d работающих, разница: %d", desiredReplicas, actualReplicas, diff)

	if diff > 0 {
		// Нужно добавить реплики
		log.Printf("Нужно добавить %d реплик", diff)
		c.scaleUp(diff)
	} else if diff < 0 {
		// Нужно удалить реплики
		log.Printf("Нужно удалить %d реплик", -diff)
		c.scaleDown(-diff)
	} else {
		log.Printf("Количество реплик соответствует желаемому")
	}

	// Перезапускаем неработоспособные реплики
	c.restartUnhealthyReplicas()
}

// scaleUp - добавляет реплики
func (c *Controller) scaleUp(count int) {
	// Блокируем для чтения списка агентов
	c.mu.Lock()
	// Собираем список здоровых агентов
	healthyAgents := make([]*AgentInfo, 0)
	for _, agent := range c.Agents {
		if agent.Healthy {
			healthyAgents = append(healthyAgents, agent)
		}
	}
	c.mu.Unlock()

	if len(healthyAgents) == 0 {
		log.Println("Нет здоровых агентов для запуска реплик")
		return
	}

	log.Printf("Запускаю %d реплик на %d агентах", count, len(healthyAgents))

	// Распределяем реплики между агентами (round-robin)
	for i := 0; i < count; i++ {
		agent := healthyAgents[i%len(healthyAgents)]
		c.startReplicaOnAgent(agent)
	}
}

// scaleDown - удаляет реплики
func (c *Controller) scaleDown(count int) {
	c.mu.Lock()
	// Собираем список работающих реплик для остановки
	replicasToStop := make([]*ServiceReplica, 0)
	idsToStop := make([]string, 0)
	for id, replica := range c.Services {
		if len(replicasToStop) >= count {
			break
		}
		if replica.Status == "running" {
			replicasToStop = append(replicasToStop, replica)
			idsToStop = append(idsToStop, id)
		}
	}
	c.mu.Unlock()

	// Останавливаем реплики
	for i, id := range idsToStop {
		log.Printf("Останавливаю реплику %s", id)
		c.stopReplica(id, replicasToStop[i])
	}
}

// restartUnhealthyReplicas - перезапускает неработоспособные реплики
func (c *Controller) restartUnhealthyReplicas() {
	c.mu.Lock()
	unhealthyReplicas := make([]*ServiceReplica, 0)
	unhealthyIDs := make([]string, 0)
	for id, replica := range c.Services {
		if replica.Status == "unhealthy" {
			unhealthyReplicas = append(unhealthyReplicas, replica)
			unhealthyIDs = append(unhealthyIDs, id)
		}
	}
	c.mu.Unlock()

	// Останавливаем и удаляем неработоспособные реплики
	for i, id := range unhealthyIDs {
		log.Printf("Перезапускаю неработоспособную реплику %s", id)
		c.stopReplica(id, unhealthyReplicas[i])
		// Удаляем из списка, новая запустится автоматически в следующем цикле
		c.mu.Lock()
		delete(c.Services, id)
		c.mu.Unlock()
	}
}

// startReplicaOnAgent - запускает реплику на агенте
func (c *Controller) startReplicaOnAgent(agent *AgentInfo) {
	// Генерируем уникальный ID для реплики
	replicaID := fmt.Sprintf("echo-%d", time.Now().UnixNano())
	// Выбираем порт
	port := fmt.Sprintf("%d", 9000+len(c.Services))

	log.Printf("Запускаю реплику %s на агенте %s на порту %s", replicaID, agent.HostID, port)

	// Оставляем Command пустым - агент сам найдет бинарник в правильном месте
	// Это лучше чем указывать только имя файла, потому что агент ищет в нескольких местах
	config := ServiceConfig{
		ServiceID: replicaID,
		Port:      port,
		Command:   "", // Пустое - агент сам определит путь к бинарнику
		Args:      []string{},
		Env:       make(map[string]string),
	}

	// Пытаемся загрузить конфигурацию из S3
	if c.ConfigStorage != nil {
		s3Config, err := c.ConfigStorage.GetConfig("echo-service.json")
		if err == nil {
			// Используем конфигурацию из S3, но подставляем свой ID и порт
			config = s3Config
			config.ServiceID = replicaID
			config.Port = port
			log.Printf("Использую конфигурацию из S3")
		} else {
			log.Printf("Не удалось загрузить конфигурацию из S3: %v", err)
		}
	}

	// Формируем запрос к агенту
	reqBody, _ := json.Marshal(StartServiceRequest{Config: config})
	resp, err := http.Post(agent.URL+"/start", "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		log.Printf("Ошибка запуска реплики на агенте %s: %v", agent.HostID, err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		log.Printf("Агент вернул ошибку: %s", string(body))
		return
	}

	// Извлекаем адрес хоста из URL агента
	agentURL, err := url.Parse(agent.URL)
	if err != nil {
		log.Printf("Ошибка парсинга URL агента: %v", err)
		return
	}
	host := agentURL.Hostname()
	if host == "" {
		host = "localhost"
	}

	// Сохраняем информацию о реплике
	replica := &ServiceReplica{
		ID:        replicaID,
		ServiceID: "echo-service",
		AgentHost: agent.HostID,
		AgentURL:  agent.URL,
		Host:      host,
		Port:      port,
		Status:    "running",
		StartTime: time.Now(),
		LastCheck: time.Now(),
	}

	c.mu.Lock()
	c.Services[replicaID] = replica
	c.mu.Unlock()
	log.Printf("Реплика %s успешно запущена на агенте %s", replicaID, agent.HostID)
}

// stopReplica - останавливает реплику
func (c *Controller) stopReplica(id string, replica *ServiceReplica) {
	// Находим агента
	agent, exists := c.Agents[replica.AgentHost]
	if !exists {
		log.Printf("Агент %s не найден для реплики %s", replica.AgentHost, id)
		delete(c.Services, id)
		return
	}

	// Отправляем запрос агенту на остановку
	reqBody, _ := json.Marshal(StopServiceRequest{ServiceID: id})
	resp, err := http.Post(agent.URL+"/stop", "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		log.Printf("Ошибка остановки реплики %s: %v", id, err)
	} else {
		resp.Body.Close()
	}

	// Удаляем из списка
	c.mu.Lock()
	delete(c.Services, id)
	c.mu.Unlock()
	log.Printf("Реплика %s остановлена", id)
}
