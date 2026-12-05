package quota

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const reserveScript = `
local required = tonumber(ARGV[1])
local total_required = 0
for i,key in ipairs(KEYS) do
  local remaining = tonumber(redis.call('HGET',key,'remaining') or '0')
  local frozen = tonumber(redis.call('HGET',key,'frozen') or '0')
  if remaining < frozen or remaining-frozen < 0 then return -i end
  total_required = total_required + remaining-frozen
end
if total_required < required then return 0 end
local left = required
for i,key in ipairs(KEYS) do
  if left > 0 then
    local available = tonumber(redis.call('HGET',key,'remaining') or '0') - tonumber(redis.call('HGET',key,'frozen') or '0')
    local take = math.min(available,left)
    redis.call('HINCRBY',key,'frozen',take)
    left = left-take
  end
end
return 1
`

const releaseScript = `
for i,amount in ipairs(ARGV) do
  local key=KEYS[i]
  redis.call('HINCRBY',key,'frozen',-tonumber(amount))
end
return 1
`

const commitScript = `
for i=1,#KEYS do
  local actual=tonumber(ARGV[i*2-1])
  local estimated=tonumber(ARGV[i*2])
  local remaining=tonumber(redis.call('HGET',KEYS[i],'remaining') or '0')
  local frozen=tonumber(redis.call('HGET',KEYS[i],'frozen') or '0')
  if actual<0 or estimated<0 or actual>estimated or remaining<actual or frozen<estimated then return -i end
end
for i=1,#KEYS do
  local actual=tonumber(ARGV[i*2-1])
  local estimated=tonumber(ARGV[i*2])
  if actual>0 then redis.call('HINCRBY',KEYS[i],'remaining',-actual) end
  if estimated>0 then redis.call('HINCRBY',KEYS[i],'frozen',-estimated) end
end
return 1
`

type RedisLedger struct {
	client redis.UniversalClient
	ttl    time.Duration
}

func NewRedisLedger(client redis.UniversalClient, ttl time.Duration) *RedisLedger {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &RedisLedger{client: client, ttl: ttl}
}

func AccountKey(ownerType string, ownerID, accountID int64) string {
	return fmt.Sprintf("credit:{%s:%d}:account:%d", ownerType, ownerID, accountID)
}

func keysFor(reservation Reservation) []string {
	keys := make([]string, 0, len(reservation.Allocations))
	for _, allocation := range reservation.Allocations {
		keys = append(keys, AccountKey(allocation.OwnerType, allocation.OwnerID, allocation.AccountID))
	}
	return keys
}

func (r *RedisLedger) Freeze(ctx context.Context, reservation *Reservation) error {
	keys := keysFor(*reservation)
	args := []any{reservation.EstimatedMicroCredits}
	_, err := r.client.Eval(ctx, reserveScript, keys, args...).Result()
	if err != nil {
		return err
	}
	reservation.ExpiresAt = time.Now().Add(r.ttl)
	return nil
}

func (r *RedisLedger) Release(ctx context.Context, reservation Reservation) error {
	args := make([]any, 0, len(reservation.Allocations))
	for _, allocation := range reservation.Allocations {
		args = append(args, allocation.EstimatedMicroCredits)
	}
	_, err := r.client.Eval(ctx, releaseScript, keysFor(reservation), args...).Result()
	return err
}

func (r *RedisLedger) Commit(ctx context.Context, reservation Reservation) error {
	args := make([]any, 0, len(reservation.Allocations)*2)
	for _, allocation := range reservation.Allocations {
		args = append(args, allocation.ActualMicroCredits, allocation.EstimatedMicroCredits)
	}
	result, err := r.client.Eval(ctx, commitScript, keysFor(reservation), args...).Int()
	if err != nil {
		return err
	}
	if result != 1 {
		return fmt.Errorf("quota commit failed at account index %d", result)
	}
	return nil
}
