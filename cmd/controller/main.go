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

type Controller struct {
	Port            string
	ProxyPort       string
	Agents          map[string]*AgentInfo
	Services        map[string]*ServiceReplica
	DesiredReplicas int
	ConfigStorage   *S3ConfigStorage
	proxyCounter    int
	mu              sync.Mutex
}

type AgentInfo struct {
	HostID   string
	URL      string
	LastSeen time.Time
	Healthy  bool
}

type ServiceReplica struct {
	ID        string
	ServiceID string
	AgentHost string
	AgentURL  string
	Host      string
	Port      string
	Status    string
	StartTime time.Time
	LastCheck time.Time
}

type ClusterStatus struct {
	DesiredReplicas int             `json:"desired_replicas"`
	ActualReplicas  int             `json:"actual_replicas"`
	Replicas        []ReplicaStatus `json:"replicas"`
	Agents          []AgentStatus   `json:"agents"`
}

type ReplicaStatus struct {
	ID        string    `json:"id"`
	ServiceID string    `json:"service_id"`
	Host      string    `json:"host"`
	Port      string    `json:"port"`
	Status    string    `json:"status"`
	StartTime time.Time `json:"start_time"`
	Uptime    string    `json:"uptime"`
}

type AgentStatus struct {
	HostID   string `json:"host_id"`
	URL      string `json:"url"`
	Healthy  bool   `json:"healthy"`
	LastSeen string `json:"last_seen"`
}

type ScaleRequest struct {
	Replicas int `json:"replicas"`
}

type AddAgentRequest struct {
	HostID string `json:"host_id"`
	URL    string `json:"url"`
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

	controller := &Controller{
		Port:            port,
		ProxyPort:       proxyPort,
		Agents:          make(map[string]*AgentInfo),
		Services:        make(map[string]*ServiceReplica),
		DesiredReplicas: 2,
		ConfigStorage:   configStorage,
		proxyCounter:    0,
	}

	go controller.monitorLoop()
	go controller.scaleLoop()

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

	proxyMux := http.NewServeMux()
	proxyMux.HandleFunc("/", controller.proxyHandler)

	proxyServer := &http.Server{
		Addr:    ":" + proxyPort,
		Handler: proxyMux,
	}

	log.Printf("Контроллер запущен на порту %s", port)
	log.Printf("Прокси запущен на порту %s", proxyPort)

	go func() {
		log.Fatal(proxyServer.ListenAndServe())
	}()

	log.Fatal(server.ListenAndServe())
}

func (c *Controller) statusHandler(w http.ResponseWriter, r *http.Request) {
	log.Println("Запрос на получение статуса кластера")

	c.mu.Lock()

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

	agentsList := make([]AgentStatus, 0)
	for _, agent := range c.Agents {
		agentsList = append(agentsList, AgentStatus{
			HostID:   agent.HostID,
			URL:      agent.URL,
			Healthy:  agent.Healthy,
			LastSeen: agent.LastSeen.Format(time.RFC3339),
		})
	}

	status := ClusterStatus{
		DesiredReplicas: c.DesiredReplicas,
		ActualReplicas:  len(c.Services),
		Replicas:        replicasList,
		Agents:          agentsList,
	}
	c.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}

func (c *Controller) scaleHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Только POST метод", http.StatusMethodNotAllowed)
		return
	}

	log.Println("Запрос на изменение количества реплик")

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

	c.mu.Lock()
	c.DesiredReplicas = req.Replicas
	c.mu.Unlock()
	log.Printf("Теперь хотим %d реплик", req.Replicas)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":           "scaling",
		"desired_replicas": req.Replicas,
	})
}

func (c *Controller) addAgentHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Только POST метод", http.StatusMethodNotAllowed)
		return
	}

	log.Println("Запрос на добавление агента")

	var req AddAgentRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		log.Printf("Ошибка чтения запроса: %v", err)
		http.Error(w, fmt.Sprintf("Ошибка: %v", err), http.StatusBadRequest)
		return
	}

	c.mu.Lock()
	c.Agents[req.HostID] = &AgentInfo{
		HostID:   req.HostID,
		URL:      req.URL,
		LastSeen: time.Now(),
		Healthy:  true,
	}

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

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "added",
		"host_id": req.HostID,
	})
}

func (c *Controller) removeAgentHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Только POST метод", http.StatusMethodNotAllowed)
		return
	}

	log.Println("Запрос на удаление агента")

	var req AddAgentRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		log.Printf("Ошибка чтения запроса: %v", err)
		http.Error(w, fmt.Sprintf("Ошибка: %v", err), http.StatusBadRequest)
		return
	}

	c.mu.Lock()
	delete(c.Agents, req.HostID)
	c.mu.Unlock()
	log.Printf("Удален агент %s", req.HostID)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "removed",
		"host_id": req.HostID,
	})
}

func (c *Controller) healthHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func (c *Controller) proxyHandler(w http.ResponseWriter, r *http.Request) {

	c.mu.Lock()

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

	index := c.proxyCounter % len(availableReplicas)
	c.proxyCounter++
	selectedReplica := availableReplicas[index]
	c.mu.Unlock()

	log.Printf("Проксирую запрос к реплике %s на %s:%s", selectedReplica.ID, selectedReplica.Host, selectedReplica.Port)

	targetURL := fmt.Sprintf("http://%s:%s", selectedReplica.Host, selectedReplica.Port)
	target, err := url.Parse(targetURL)
	if err != nil {
		log.Printf("Ошибка парсинга URL: %v", err)
		http.Error(w, fmt.Sprintf("Ошибка: %v", err), http.StatusInternalServerError)
		return
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ServeHTTP(w, r)
}

func (c *Controller) monitorLoop() {
	log.Println("Запущен цикл мониторинга")
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		c.checkAgents()
		c.checkServices()
	}
}

func (c *Controller) checkAgents() {
	c.mu.Lock()
	defer c.mu.Unlock()

	for hostID, agent := range c.Agents {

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

func (c *Controller) checkServices() {
	c.mu.Lock()
	defer c.mu.Unlock()

	for id, replica := range c.Services {

		agent, exists := c.Agents[replica.AgentHost]
		if !exists || !agent.Healthy {
			log.Printf("Реплика %s на нездоровом агенте", id)
			replica.Status = "unhealthy"
			continue
		}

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

func (c *Controller) scaleLoop() {
	log.Println("Запущен цикл масштабирования")
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		c.adjustReplicas()
	}
}

func (c *Controller) adjustReplicas() {
	c.mu.Lock()

	actualReplicas := 0
	for _, replica := range c.Services {
		if replica.Status == "running" {
			actualReplicas++
		}
	}

	desiredReplicas := c.DesiredReplicas
	diff := desiredReplicas - actualReplicas
	c.mu.Unlock()

	log.Printf("Хотим %d реплик, есть %d работающих, разница: %d", desiredReplicas, actualReplicas, diff)

	if diff > 0 {

		log.Printf("Нужно добавить %d реплик", diff)
		c.scaleUp(diff)
	} else if diff < 0 {

		log.Printf("Нужно удалить %d реплик", -diff)
		c.scaleDown(-diff)
	} else {
		log.Printf("Количество реплик соответствует желаемому")
	}

	c.restartUnhealthyReplicas()
}

func (c *Controller) scaleUp(count int) {

	c.mu.Lock()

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

	for i := 0; i < count; i++ {
		agent := healthyAgents[i%len(healthyAgents)]
		c.startReplicaOnAgent(agent)
	}
}

func (c *Controller) scaleDown(count int) {
	c.mu.Lock()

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

	for i, id := range idsToStop {
		log.Printf("Останавливаю реплику %s", id)
		c.stopReplica(id, replicasToStop[i])
	}
}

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
	for i, id := range unhealthyIDs {
		log.Printf("Перезапускаю неработоспособную реплику %s", id)
		c.stopReplica(id, unhealthyReplicas[i])

		c.mu.Lock()
		delete(c.Services, id)
		c.mu.Unlock()
	}
}

func (c *Controller) startReplicaOnAgent(agent *AgentInfo) {

	replicaID := fmt.Sprintf("echo-%d", time.Now().UnixNano())

	port := fmt.Sprintf("%d", 9000+len(c.Services))

	log.Printf("Запускаю реплику %s на агенте %s на порту %s", replicaID, agent.HostID, port)

	config := ServiceConfig{
		ServiceID: replicaID,
		Port:      port,
		Command:   "",
		Args:      []string{},
		Env:       make(map[string]string),
	}

	if c.ConfigStorage != nil {
		s3Config, err := c.ConfigStorage.GetConfig("echo-service.json")
		if err == nil {

			config = s3Config
			config.ServiceID = replicaID
			config.Port = port
			log.Printf("Использую конфигурацию из S3")
		} else {
			log.Printf("Не удалось загрузить конфигурацию из S3: %v", err)
		}
	}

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

	agentURL, err := url.Parse(agent.URL)
	if err != nil {
		log.Printf("Ошибка парсинга URL агента: %v", err)
		return
	}
	host := agentURL.Hostname()
	if host == "" {
		host = "localhost"
	}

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

func (c *Controller) stopReplica(id string, replica *ServiceReplica) {

	agent, exists := c.Agents[replica.AgentHost]
	if !exists {
		log.Printf("Агент %s не найден для реплики %s", replica.AgentHost, id)
		delete(c.Services, id)
		return
	}

	reqBody, _ := json.Marshal(StopServiceRequest{ServiceID: id})
	resp, err := http.Post(agent.URL+"/stop", "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		log.Printf("Ошибка остановки реплики %s: %v", id, err)
	} else {
		resp.Body.Close()
	}

	c.mu.Lock()
	delete(c.Services, id)
	c.mu.Unlock()
	log.Printf("Реплика %s остановлена", id)
}
