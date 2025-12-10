CONTROLLER_URL=${CONTROLLER_URL:-http://localhost:8080}
PROXY_URL=${PROXY_URL:-http://localhost:8081}

echo "=== Тестирование кластера ==="
echo ""


echo "1. Проверка статуса кластера:"
curl -s $CONTROLLER_URL/status | jq .
echo ""

echo "2. Отправка тестового запроса через прокси:"
curl -X POST $PROXY_URL/ -H "Content-Type: application/json" -d '{"message": "Hello, Echo Server!"}' | jq .
echo ""


echo "3. Масштабирование до 3 реплик:"
curl -X POST $CONTROLLER_URL/scale -H "Content-Type: application/json" -d '{"replicas": 3}' | jq .
sleep 5
echo ""


echo "4. Статус после масштабирования:"
curl -s $CONTROLLER_URL/status | jq .
echo ""


echo "5. Масштабирование до 1 реплики:"
curl -X POST $CONTROLLER_URL/scale -H "Content-Type: application/json" -d '{"replicas": 1}' | jq .
sleep 5
echo ""


echo "6. Финальный статус:"
curl -s $CONTROLLER_URL/status | jq .

