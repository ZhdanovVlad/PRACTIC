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

type S3ConfigStorage struct {
	client *minio.Client
	bucket string
}

func NewS3ConfigStorage(endpoint, accessKey, secretKey, bucket string) (*S3ConfigStorage, error) {
	log.Printf("Подключаюсь к S3: %s", endpoint)

	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: false,
	})
	if err != nil {
		return nil, fmt.Errorf("не могу создать S3 клиент: %v", err)
	}

	ctx := context.Background()

	exists, err := client.BucketExists(ctx, bucket)
	if err != nil {
		return nil, fmt.Errorf("не могу проверить bucket: %v", err)
	}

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

func (s *S3ConfigStorage) GetConfig(key string) (ServiceConfig, error) {
	log.Printf("Загружаю конфигурацию %s из S3", key)

	ctx := context.Background()

	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return ServiceConfig{}, fmt.Errorf("не могу получить объект: %v", err)
	}
	defer obj.Close()

	var config ServiceConfig
	err = json.NewDecoder(obj).Decode(&config)
	if err != nil {
		return ServiceConfig{}, fmt.Errorf("не могу прочитать JSON: %v", err)
	}

	log.Printf("Конфигурация %s загружена успешно", key)
	return config, nil
}

func (s *S3ConfigStorage) PutConfig(key string, config ServiceConfig) error {
	log.Printf("Сохраняю конфигурацию %s в S3", key)

	ctx := context.Background()

	data, err := json.Marshal(config)
	if err != nil {
		return fmt.Errorf("не могу преобразовать в JSON: %v", err)
	}

	_, err = s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{
		ContentType: "application/json",
	})
	if err != nil {
		return fmt.Errorf("не могу сохранить в S3: %v", err)
	}

	log.Printf("Конфигурация %s сохранена успешно", key)
	return nil
}
