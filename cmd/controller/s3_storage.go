package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// S3ConfigStorage - хранилище конфигураций в S3
type S3ConfigStorage struct {
	client *minio.Client // клиент S3
	bucket string        // имя bucket
}

// NewS3ConfigStorage - создает новое хранилище
func NewS3ConfigStorage(endpoint, accessKey, secretKey, bucket string) (*S3ConfigStorage, error) {
	log.Printf("Подключаюсь к S3: %s", endpoint)

	// Создаем клиент S3
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: false, // false = HTTP, true = HTTPS
	})
	if err != nil {
		return nil, fmt.Errorf("не могу создать S3 клиент: %v", err)
	}

	ctx := context.Background()

	// Проверяем существует ли bucket
	exists, err := client.BucketExists(ctx, bucket)
	if err != nil {
		return nil, fmt.Errorf("не могу проверить bucket: %v", err)
	}

	// Если bucket нет, создаем его
	if !exists {
		log.Printf("Bucket %s не существует, создаю...", bucket)
		err = client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{})
		if err != nil {
			return nil, fmt.Errorf("не могу создать bucket: %v", err)
		}
		log.Printf("Bucket %s создан", bucket)
	}

	log.Printf("Подключено к S3 хранилищу, bucket: %s", bucket)

	storage := &S3ConfigStorage{
		client: client,
		bucket: bucket,
	}

	return storage, nil
}

// GetConfig - получает конфигурацию из S3
func (s *S3ConfigStorage) GetConfig(key string) (ServiceConfig, error) {
	log.Printf("Загружаю конфигурацию %s из S3", key)

	ctx := context.Background()

	// Получаем объект из S3
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return ServiceConfig{}, fmt.Errorf("не могу получить объект: %v", err)
	}
	defer obj.Close()

	// Читаем JSON
	var config ServiceConfig
	err = json.NewDecoder(obj).Decode(&config)
	if err != nil {
		return ServiceConfig{}, fmt.Errorf("не могу прочитать JSON: %v", err)
	}

	log.Printf("Конфигурация %s загружена успешно", key)
	return config, nil
}

// PutConfig - сохраняет конфигурацию в S3
func (s *S3ConfigStorage) PutConfig(key string, config ServiceConfig) error {
	log.Printf("Сохраняю конфигурацию %s в S3", key)

	ctx := context.Background()

	// Преобразуем конфигурацию в JSON
	data, err := json.Marshal(config)
	if err != nil {
		return fmt.Errorf("не могу преобразовать в JSON: %v", err)
	}

	// Сохраняем в S3
	_, err = s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{
		ContentType: "application/json",
	})
	if err != nil {
		return fmt.Errorf("не могу сохранить в S3: %v", err)
	}

	log.Printf("Конфигурация %s сохранена успешно", key)
	return nil
}
