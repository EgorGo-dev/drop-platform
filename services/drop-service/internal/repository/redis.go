package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	dropsCacheKeyPrefix = "drops:list:"
	dropsCacheAllTag    = "all"
	dropsCacheScanBatch = 100
)

type DropCache struct {
	client *redis.Client
}

func NewDropCache(client *redis.Client) *DropCache {
	return &DropCache{client: client}
}

func (c *DropCache) GetDrops(ctx context.Context, tag string) ([]Drop, bool, error) {
	raw, err := c.client.Get(ctx, dropsCacheKey(tag)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("get drops cache: %w", err)
	}

	var drops []Drop
	if err := json.Unmarshal(raw, &drops); err != nil {
		return nil, false, fmt.Errorf("unmarshal drops cache: %w", err)
	}

	return drops, true, nil
}

func (c *DropCache) SetDrops(ctx context.Context, tag string, drops []Drop, ttl time.Duration) error {
	raw, err := json.Marshal(drops)
	if err != nil {
		return fmt.Errorf("marshal drops cache: %w", err)
	}

	if err := c.client.Set(ctx, dropsCacheKey(tag), raw, ttl).Err(); err != nil {
		return fmt.Errorf("set drops cache: %w", err)
	}

	return nil
}

func (c *DropCache) InvalidateDrops(ctx context.Context) error {
	var cursor uint64
	for {
		keys, next, err := c.client.Scan(ctx, cursor, dropsCacheKeyPrefix+"*", dropsCacheScanBatch).Result()
		if err != nil {
			return fmt.Errorf("scan drops cache keys: %w", err)
		}

		if len(keys) > 0 {
			if err := c.client.Del(ctx, keys...).Err(); err != nil {
				return fmt.Errorf("invalidate drops cache: %w", err)
			}
		}

		cursor = next
		if cursor == 0 {
			return nil
		}
	}
}

func dropsCacheKey(tag string) string {
	if tag == "" {
		return dropsCacheKeyPrefix + dropsCacheAllTag
	}

	return dropsCacheKeyPrefix + tag
}
