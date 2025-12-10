export SERVICE_ID=${SERVICE_ID:-echo-test}
export PORT=${PORT:-8080}

echo "Запуск эхо-сервиса..."
echo "Service ID: $SERVICE_ID"
echo "Порт: $PORT"

./bin/echo-service

