package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"
)

type EchoService struct {
	ID        string
	Port      string
	StartTime time.Time
}

func main() {

	serviceID := os.Getenv("SERVICE_ID")
	if serviceID == "" {
		serviceID = fmt.Sprintf("echo-%d", time.Now().Unix())
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	service := &EchoService{
		ID:        serviceID,
		Port:      port,
		StartTime: time.Now(),
	}

	log.Printf("[%s] Эхо-сервис запускается на порту %s", serviceID, port)

	http.HandleFunc("/", service.echoHandler)
	http.HandleFunc("/health", service.healthHandler)
	http.HandleFunc("/status", service.statusHandler)

	addr := ":" + port
	log.Printf("[%s] Сервер запущен, слушаем %s", serviceID, addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

func (s *EchoService) echoHandler(w http.ResponseWriter, r *http.Request) {
	log.Printf("[%s] Получен запрос: %s %s", s.ID, r.Method, r.URL.Path)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		log.Printf("[%s] Ошибка чтения запроса: %v", s.ID, err)
		http.Error(w, "Ошибка чтения тела запроса", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	response := map[string]interface{}{
		"echo":       string(body),
		"service_id": s.ID,
		"timestamp":  time.Now().Format(time.RFC3339),
		"method":     r.Method,
		"path":       r.URL.Path,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (s *EchoService) healthHandler(w http.ResponseWriter, r *http.Request) {

	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func (s *EchoService) statusHandler(w http.ResponseWriter, r *http.Request) {

	uptime := time.Since(s.StartTime)

	status := map[string]interface{}{
		"id":         s.ID,
		"status":     "running",
		"uptime":     uptime.String(),
		"start_time": s.StartTime.Format(time.RFC3339),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}
