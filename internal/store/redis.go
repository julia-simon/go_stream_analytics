package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"simple-service/internal/models"
)

const latestKey = "metrics:latest"

type Redis struct {
	client *redis.Client
}

func NewRedis(addr, password string, db int) *Redis {
	return &Redis{
		client: redis.NewClient(&redis.Options{
			Addr:     addr,
			Password: password,
			DB:       db,
		}),
	}
}

func (r *Redis) Ping(ctx context.Context) error {
	return r.client.Ping(ctx).Err()
}

func (r *Redis) SaveLatest(ctx context.Context, m models.Metric, ttl time.Duration) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return r.client.Set(ctx, latestKey, b, ttl).Err()
}

func (r *Redis) GetLatest(ctx context.Context) (models.Metric, error) {
	b, err := r.client.Get(ctx, latestKey).Bytes()
	if err != nil {
		return models.Metric{}, err
	}
	var m models.Metric
	if err := json.Unmarshal(b, &m); err != nil {
		return models.Metric{}, err
	}
	return m, nil
}

func (r *Redis) Close() error {
	return r.client.Close()
}

func AddrFromEnv(host, port string) string {
	if host == "" {
		host = "localhost"
	}
	if port == "" {
		port = "6379"
	}
	return fmt.Sprintf("%s:%s", host, port)
}