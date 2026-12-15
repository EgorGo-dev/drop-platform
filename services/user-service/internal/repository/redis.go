package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"

	"drop-platform/services/user-service/internal/service"
)

const (
	refreshPrefix   = "user:refresh:"
	blacklistPrefix = "user:blacklist:"
)

type Redis struct{ client *redis.Client }

func NewRedis(client *redis.Client) *Redis { return &Redis{client: client} }

func (r *Redis) SaveRefresh(ctx context.Context, token string, userID int64, ttl time.Duration) error {
	return r.client.Set(ctx, refreshKey(token), userID, ttl).Err()
}

func (r *Redis) TakeRefresh(ctx context.Context, token string) (int64, error) {
	id, err := r.client.GetDel(ctx, refreshKey(token)).Int64()
	if errors.Is(err, redis.Nil) {
		return 0, service.ErrInvalidToken
	}
	return id, err
}

func (r *Redis) Revoke(ctx context.Context, tokenID string, ttl time.Duration) error {
	return r.client.Set(ctx, blacklistPrefix+tokenID, 1, ttl).Err()
}

func (r *Redis) IsRevoked(ctx context.Context, tokenID string) (bool, error) {
	n, err := r.client.Exists(ctx, blacklistPrefix+tokenID).Result()
	return n > 0, err
}

func refreshKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return refreshPrefix + hex.EncodeToString(sum[:])
}
