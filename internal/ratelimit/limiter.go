package ratelimit

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

var ErrLimitExceeded = errors.New("rate limit exceeded")

type Limiter struct {
	client *redis.Client
	window time.Duration
}

func New(client *redis.Client) *Limiter {
	return &Limiter{client: client, window: time.Minute}
}

func (l *Limiter) Allow(ctx context.Context, userID int64, limit int) error {
	if limit <= 0 {
		limit = 60
	}
	key := "ratelimit:user:" + strconv.FormatInt(userID, 10) + ":" + strconv.FormatInt(time.Now().Unix()/int64(l.window.Seconds()), 10)
	count, err := l.client.Incr(ctx, key).Result()
	if err != nil {
		return err
	}
	if count == 1 {
		if err := l.client.Expire(ctx, key, l.window).Err(); err != nil {
			return err
		}
	}
	if count > int64(limit) {
		return ErrLimitExceeded
	}
	return nil
}
