#!/bin/bash

# Скрипт запуска контроллера

export CONTROLLER_PORT=${CONTROLLER_PORT:-8080}
export PROXY_PORT=${PROXY_PORT:-8081}
export S3_ENDPOINT=${S3_ENDPOINT:-localhost:9000}
export S3_ACCESS_KEY=${S3_ACCESS_KEY:-minioadmin}
export S3_SECRET_KEY=${S3_SECRET_KEY:-minioadmin}
export S3_BUCKET=${S3_BUCKET:-configs}

echo "Запуск контроллера..."
echo "Порт контроллера: $CONTROLLER_PORT"
echo "Порт прокси: $PROXY_PORT"

./bin/controller

