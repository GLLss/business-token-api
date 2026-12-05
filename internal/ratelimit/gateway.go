package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

type Scope struct {
	Type string
	ID   int64
}

func OrganizationScope(id int64) Scope { return Scope{Type: "org", ID: id} }
func UserScope(id int64) Scope         { return Scope{Type: "user", ID: id} }

func (s Scope) label() string {
	return s.Type + ":" + strconv.FormatInt(s.ID, 10)
}

type GatewayLimits struct {
	OwnerTPS, OwnerRPM, OwnerTPM, OwnerConcurrency int64
	SeatTPS, SeatTPM, SeatConcurrency              int64
	KeyRPM, KeyTPM, KeyConcurrency                 int64
}

type RedisGatewayLimiter struct{ client redis.UniversalClient }

func NewGatewayLimiter(client redis.UniversalClient) *RedisGatewayLimiter {
	return &RedisGatewayLimiter{client: client}
}

func (r *RedisGatewayLimiter) increment(ctx context.Context, key string, amount int64, ttl time.Duration) (int64, error) {
	count, err := r.client.IncrBy(ctx, key, amount).Result()
	if err != nil {
		return 0, err
	}
	if count == amount {
		_ = r.client.Expire(ctx, key, ttl).Err()
	}
	return count, nil
}

func (r *RedisGatewayLimiter) rollback(ctx context.Context, key string, amount int64) {
	if amount <= 0 {
		return
	}
	value, err := r.client.DecrBy(ctx, key, amount).Result()
	if err == nil && value <= 0 {
		_ = r.client.Del(ctx, key).Err()
	}
}

type trackedLimit struct {
	key     string
	amount  int64
	limit   int64
	message string
}

func (r *RedisGatewayLimiter) track(ctx context.Context, items []trackedLimit) error {
	for _, item := range items {
		count, err := r.increment(ctx, item.key, item.amount, 10*time.Minute)
		if err != nil {
			return err
		}
		if count > item.limit {
			for _, done := range items {
				if done.key == item.key {
					break
				}
				r.rollback(ctx, done.key, done.amount)
			}
			return errors.New(item.message)
		}
	}
	return nil
}

func (r *RedisGatewayLimiter) Allow(ctx context.Context, owner Scope, seatID *int64, apiKeyID, estimatedTokens int64, l GatewayLimits) error {
	now := time.Now()
	second := now.Unix()
	minute := second / 60
	org := owner.label()
	key := strconv.FormatInt(apiKeyID, 10)
	seat := "none"
	if seatID != nil {
		seat = strconv.FormatInt(*seatID, 10)
	}
	items := []trackedLimit{
		{fmt.Sprintf("rate:{owner:%s}:tps:%d", org, second), 1, l.OwnerTPS, "owner TPS limit exceeded"},
		{fmt.Sprintf("rate:{owner:%s}:rpm:%d", org, minute), 1, l.OwnerRPM, "owner RPM limit exceeded"},
		{fmt.Sprintf("rate:{owner:%s}:tpm:%d", org, minute), estimatedTokens, l.OwnerTPM, "owner TPM limit exceeded"},
		{fmt.Sprintf("concurrency:{owner:%s}:all", org), 1, l.OwnerConcurrency, "owner concurrency limit exceeded"},
	}
	if seatID != nil {
		items = append(items,
			trackedLimit{fmt.Sprintf("rate:{owner:%s}:seat:%s:tps:%d", org, seat, second), 1, l.SeatTPS, "seat TPS limit exceeded"},
			trackedLimit{fmt.Sprintf("rate:{owner:%s}:seat:%s:tpm:%d", org, seat, minute), estimatedTokens, l.SeatTPM, "seat TPM limit exceeded"},
			trackedLimit{fmt.Sprintf("concurrency:{owner:%s}:seat:%s", org, seat), 1, l.SeatConcurrency, "seat concurrency limit exceeded"},
		)
	}
	items = append(items,
		trackedLimit{fmt.Sprintf("rate:{owner:%s}:key:%s:rpm:%d", org, key, minute), 1, l.KeyRPM, "key RPM limit exceeded"},
		trackedLimit{fmt.Sprintf("rate:{owner:%s}:key:%s:tpm:%d", org, key, minute), estimatedTokens, l.KeyTPM, "key TPM limit exceeded"},
		trackedLimit{fmt.Sprintf("concurrency:{owner:%s}:key:%s", org, key), 1, l.KeyConcurrency, "key concurrency limit exceeded"},
	)
	return r.track(ctx, items)
}

func (r *RedisGatewayLimiter) AdjustTPM(ctx context.Context, owner Scope, seatID *int64, apiKeyID, estimated, actual int64) {
	delta := estimated - actual
	if delta == 0 {
		return
	}
	minute := time.Now().Unix() / 60
	org := owner.label()
	key := strconv.FormatInt(apiKeyID, 10)
	seat := "none"
	if seatID != nil {
		seat = strconv.FormatInt(*seatID, 10)
	}
	if delta > 0 {
		r.rollback(ctx, fmt.Sprintf("rate:{owner:%s}:tpm:%d", org, minute), delta)
		if seatID != nil {
			r.rollback(ctx, fmt.Sprintf("rate:{owner:%s}:seat:%s:tpm:%d", org, seat, minute), delta)
		}
		r.rollback(ctx, fmt.Sprintf("rate:{owner:%s}:key:%s:tpm:%d", org, key, minute), delta)
		return
	}
	increment := -delta
	_, _ = r.increment(ctx, fmt.Sprintf("rate:{owner:%s}:tpm:%d", org, minute), increment, time.Minute)
	if seatID != nil {
		_, _ = r.increment(ctx, fmt.Sprintf("rate:{owner:%s}:seat:%s:tpm:%d", org, seat, minute), increment, time.Minute)
	}
	_, _ = r.increment(ctx, fmt.Sprintf("rate:{owner:%s}:key:%s:tpm:%d", org, key, minute), increment, time.Minute)
}

func (r *RedisGatewayLimiter) ReleaseConcurrency(ctx context.Context, owner Scope, seatID *int64, apiKeyID int64) {
	org := owner.label()
	key := strconv.FormatInt(apiKeyID, 10)
	seat := "none"
	if seatID != nil {
		seat = strconv.FormatInt(*seatID, 10)
	}
	r.rollback(ctx, fmt.Sprintf("concurrency:{owner:%s}:all", org), 1)
	if seatID != nil {
		r.rollback(ctx, fmt.Sprintf("concurrency:{owner:%s}:seat:%s", org, seat), 1)
	}
	r.rollback(ctx, fmt.Sprintf("concurrency:{owner:%s}:key:%s", org, key), 1)
}
