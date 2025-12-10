export HOST_ID=${HOST_ID:-$(hostname)}
export AGENT_PORT=${AGENT_PORT:-9090}
export SERVICE_DIR=${SERVICE_DIR:-./services}

echo "Запуск агента..."
echo "Host ID: $HOST_ID"
echo "Порт агента: $AGENT_PORT"
echo "Директория сервисов: $SERVICE_DIR"


mkdir -p $SERVICE_DIR
cp bin/echo-service $SERVICE_DIR/ 2>/dev/null || true

./bin/agent

