package streamlease

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

var ErrLeaseConflict = errors.New("stream lease already exists")

type Manager struct {
	client *redis.Client
	ttl    time.Duration
}

func New(client *redis.Client, ttl time.Duration) *Manager {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &Manager{client: client, ttl: ttl}
}

func (m *Manager) Acquire(ctx context.Context, requestID string) error {
	acquired, err := m.client.SetNX(ctx, "stream:lease:"+requestID, "held", m.ttl).Result()
	if err != nil {
		return err
	}
	if !acquired {
		return ErrLeaseConflict
	}
	return nil
}

func (m *Manager) Release(ctx context.Context, requestID string) error {
	_, err := m.client.Del(ctx, "stream:lease:"+requestID).Result()
	return err
}
