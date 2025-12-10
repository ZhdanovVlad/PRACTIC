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

// EchoService - это наш эхо-сервер
// Он просто возвращает обратно все что получил
type EchoService struct {
	ID        string    // уникальный номер сервиса
	Port      string    // на каком порту работает
	StartTime time.Time // когда запустился
}

func main() {
	// Получаем ID сервиса из переменной окружения
	serviceID := os.Getenv("SERVICE_ID")
	if serviceID == "" {
		// Если не указан, делаем свой из текущего времени
		serviceID = fmt.Sprintf("echo-%d", time.Now().Unix())
	}

	// Получаем порт из переменной окружения
	port := os.Getenv("PORT")
	if port == "" {
		// Если не указан, используем 8080
		port = "8080"
	}

	// Создаем наш сервис
	service := &EchoService{
		ID:        serviceID,
		Port:      port,
		StartTime: time.Now(),
	}

	log.Printf("[%s] Эхо-сервис запускается на порту %s", serviceID, port)

	// Настраиваем что делать при разных запросах
	http.HandleFunc("/", service.echoHandler)         // главная страница - эхо
	http.HandleFunc("/health", service.healthHandler) // проверка что жив
	http.HandleFunc("/status", service.statusHandler) // статус сервиса

	// Запускаем сервер
	addr := ":" + port
	log.Printf("[%s] Сервер запущен, слушаем %s", serviceID, addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

// echoHandler - обрабатывает обычные запросы и возвращает их обратно
func (s *EchoService) echoHandler(w http.ResponseWriter, r *http.Request) {
	log.Printf("[%s] Получен запрос: %s %s", s.ID, r.Method, r.URL.Path)

	// Читаем что пришло в запросе
	body, err := io.ReadAll(r.Body)
	if err != nil {
		log.Printf("[%s] Ошибка чтения запроса: %v", s.ID, err)
		http.Error(w, "Ошибка чтения тела запроса", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	// Делаем ответ - просто возвращаем то что получили
	response := map[string]interface{}{
		"echo":       string(body),                    // что пришло
		"service_id": s.ID,                            // наш ID
		"timestamp":  time.Now().Format(time.RFC3339), // когда получили
		"method":     r.Method,                        // метод запроса
		"path":       r.URL.Path,                      // путь
	}

	// Отправляем ответ в формате JSON
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// healthHandler - проверка что сервис работает
func (s *EchoService) healthHandler(w http.ResponseWriter, r *http.Request) {
	// Просто говорим что все ОК
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

// statusHandler - показывает статус сервиса
func (s *EchoService) statusHandler(w http.ResponseWriter, r *http.Request) {
	// Сколько времени работает
	uptime := time.Since(s.StartTime)

	// Формируем ответ
	status := map[string]interface{}{
		"id":         s.ID,
		"status":     "running",
		"uptime":     uptime.String(),
		"start_time": s.StartTime.Format(time.RFC3339),
	}

	// Отправляем JSON
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}
