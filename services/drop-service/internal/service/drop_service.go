package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"time"

	repository "drop-platform/services/drop-service/internal/repository"
)

const (
	promoCodeAlphabet     = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	promoCodeLength       = 8
	dropsCacheTTL         = 30 * time.Second
	defaultReservationTTL = 5 * time.Minute
)

var (
	ErrInvalidInput   = errors.New("invalid input")
	ErrDropNotStarted = errors.New("drop has not started yet")
	ErrDropExpired    = errors.New("drop has already expired")
	ErrAlreadyClaimed = repository.ErrAlreadyClaimed

	_ DropRepository = (*repository.DropRepository)(nil)
	_ DropCache      = (*repository.DropCache)(nil)
)

type DropRepository interface {
	CreateDrop(ctx context.Context, title, description, codePrefix string, totalCount int32, tags []string, startsAt, endsAt *time.Time) (*repository.Drop, error)
	GetDropByID(ctx context.Context, dropID int64) (*repository.Drop, error)
	ListDrops(ctx context.Context, tag string) ([]repository.Drop, error)
	ClaimDrop(ctx context.Context, dropID, userID int64, fallbackPromoCode string) (*repository.Claim, error)
	GetUserClaims(ctx context.Context, userID int64) ([]repository.Claim, error)
	UploadCustomCodes(ctx context.Context, dropID int64, codes []string) (int32, error)
	GetTagAnalytics(ctx context.Context) ([]repository.TagStat, error)
	GetUserStats(ctx context.Context, userID int64) (*repository.UserStats, error)
	ReserveDrop(ctx context.Context, dropID, userID int64, fallbackPromoCode string, ttl time.Duration) (*repository.Reservation, error)
	ConfirmClaim(ctx context.Context, dropID, userID int64) (*repository.Claim, error)
	ReleaseExpiredReservations(ctx context.Context) (int64, error)
}

type DropCache interface {
	GetDrops(ctx context.Context, tag string) ([]repository.Drop, bool, error)
	SetDrops(ctx context.Context, tag string, drops []repository.Drop, ttl time.Duration) error
	InvalidateDrops(ctx context.Context) error
}

type ClaimEvent struct {
	DropID    int64
	UserID    int64
	PromoCode string
	ClaimedAt time.Time
}

type EventPublisher interface {
	PublishClaimed(ctx context.Context, event ClaimEvent) error
}

type DropService struct {
	repo      DropRepository
	cache     DropCache
	publisher EventPublisher
}

func NewDropService(repo DropRepository, cache DropCache, publisher EventPublisher) *DropService {
	return &DropService{repo: repo, cache: cache, publisher: publisher}
}

func (s *DropService) CreateDrop(ctx context.Context, title, description, codePrefix string, totalCount int32, tags []string, startsAt, endsAt *time.Time) (*repository.Drop, error) {
	title = strings.TrimSpace(title)
	description = strings.TrimSpace(description)
	codePrefix = strings.TrimSpace(codePrefix)

	if title == "" || codePrefix == "" || totalCount <= 0 {
		return nil, ErrInvalidInput
	}
	if startsAt != nil && endsAt != nil && !endsAt.After(*startsAt) {
		return nil, ErrInvalidInput
	}

	drop, err := s.repo.CreateDrop(ctx, title, description, codePrefix, totalCount, normalizeTags(tags), startsAt, endsAt)
	if err != nil {
		return nil, fmt.Errorf("create drop: %w", err)
	}

	if err := s.cache.InvalidateDrops(ctx); err != nil {
		slog.Warn("failed to invalidate drops cache", "error", err)
	}

	return drop, nil
}

func (s *DropService) ListDrops(ctx context.Context, tag string) ([]repository.Drop, error) {
	tag = strings.ToLower(strings.TrimSpace(tag))

	drops, hit, err := s.cache.GetDrops(ctx, tag)
	if err != nil {
		slog.Warn("failed to get drops cache", "error", err)
	} else if hit {
		return drops, nil
	}

	drops, err = s.repo.ListDrops(ctx, tag)
	if err != nil {
		return nil, fmt.Errorf("list drops: %w", err)
	}

	if err := s.cache.SetDrops(ctx, tag, drops, dropsCacheTTL); err != nil {
		slog.Warn("failed to set drops cache", "error", err)
	}

	return drops, nil
}

func (s *DropService) ClaimDrop(ctx context.Context, dropID, userID int64) (*repository.Claim, error) {
	drop, err := s.repo.GetDropByID(ctx, dropID)
	if err != nil {
		return nil, fmt.Errorf("get drop %d: %w", dropID, err)
	}

	now := time.Now().UTC()
	if drop.StartsAt != nil && now.Before(*drop.StartsAt) {
		return nil, ErrDropNotStarted
	}
	if drop.EndsAt != nil && !now.Before(*drop.EndsAt) {
		return nil, ErrDropExpired
	}

	promoCode, err := generatePromoCode(drop.CodePrefix)
	if err != nil {
		return nil, err
	}

	claim, err := s.repo.ClaimDrop(ctx, dropID, userID, promoCode)
	if err != nil {
		return nil, fmt.Errorf("claim drop: %w", err)
	}

	if err := s.cache.InvalidateDrops(ctx); err != nil {
		slog.Warn("failed to invalidate drops cache", "error", err)
	}

	s.publishClaimed(ctx, claim)

	return claim, nil
}

func (s *DropService) ReserveDrop(ctx context.Context, dropID, userID int64, ttlSeconds int32) (*repository.Reservation, error) {
	if dropID <= 0 || userID <= 0 {
		return nil, ErrInvalidInput
	}

	drop, err := s.repo.GetDropByID(ctx, dropID)
	if err != nil {
		return nil, fmt.Errorf("get drop %d: %w", dropID, err)
	}

	now := time.Now().UTC()
	if drop.StartsAt != nil && now.Before(*drop.StartsAt) {
		return nil, ErrDropNotStarted
	}
	if drop.EndsAt != nil && !now.Before(*drop.EndsAt) {
		return nil, ErrDropExpired
	}

	ttl := defaultReservationTTL
	if ttlSeconds > 0 {
		ttl = time.Duration(ttlSeconds) * time.Second
	}

	promoCode, err := generatePromoCode(drop.CodePrefix)
	if err != nil {
		return nil, err
	}

	reservation, err := s.repo.ReserveDrop(ctx, dropID, userID, promoCode, ttl)
	if err != nil {
		return nil, fmt.Errorf("reserve drop: %w", err)
	}

	if err := s.cache.InvalidateDrops(ctx); err != nil {
		slog.Warn("failed to invalidate drops cache", "error", err)
	}

	return reservation, nil
}

func (s *DropService) ConfirmClaim(ctx context.Context, dropID, userID int64) (*repository.Claim, error) {
	claim, err := s.repo.ConfirmClaim(ctx, dropID, userID)
	if err != nil {
		return nil, fmt.Errorf("confirm claim: %w", err)
	}

	s.publishClaimed(ctx, claim)

	return claim, nil
}

func (s *DropService) StartReservationCleaner(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			released, err := s.repo.ReleaseExpiredReservations(ctx)
			if err != nil {
				slog.Warn("failed to release expired reservations", "error", err)
				continue
			}
			if released == 0 {
				continue
			}
			if err := s.cache.InvalidateDrops(ctx); err != nil {
				slog.Warn("failed to invalidate drops cache", "error", err)
			}
		}
	}
}

func (s *DropService) publishClaimed(ctx context.Context, claim *repository.Claim) {
	if s.publisher == nil {
		return
	}

	event := ClaimEvent{
		DropID:    claim.DropID,
		UserID:    claim.UserID,
		PromoCode: claim.PromoCode,
		ClaimedAt: claim.ClaimedAt,
	}
	if err := s.publisher.PublishClaimed(ctx, event); err != nil {
		slog.Warn("failed to publish claim event", "drop_id", claim.DropID, "user_id", claim.UserID, "error", err)
	}
}

func (s *DropService) GetUserClaims(ctx context.Context, userID int64) ([]repository.Claim, error) {
	claims, err := s.repo.GetUserClaims(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user claims: %w", err)
	}

	return claims, nil
}

func (s *DropService) UploadCustomCodes(ctx context.Context, dropID int64, codes []string) (int32, error) {
	if dropID <= 0 {
		return 0, ErrInvalidInput
	}

	codes = normalizeCodes(codes)
	if len(codes) == 0 {
		return 0, ErrInvalidInput
	}

	added, err := s.repo.UploadCustomCodes(ctx, dropID, codes)
	if err != nil {
		return 0, fmt.Errorf("upload custom codes: %w", err)
	}

	return added, nil
}

func (s *DropService) GetTagAnalytics(ctx context.Context) ([]repository.TagStat, error) {
	stats, err := s.repo.GetTagAnalytics(ctx)
	if err != nil {
		return nil, fmt.Errorf("get tag analytics: %w", err)
	}

	return stats, nil
}

func (s *DropService) GetUserStats(ctx context.Context, userID int64) (*repository.UserStats, error) {
	if userID <= 0 {
		return nil, ErrInvalidInput
	}

	stats, err := s.repo.GetUserStats(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user stats: %w", err)
	}

	return stats, nil
}

func normalizeTags(tags []string) []string {
	normalized := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))

	for _, tag := range tags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}

		seen[tag] = struct{}{}
		normalized = append(normalized, tag)
	}

	return normalized
}

func normalizeCodes(codes []string) []string {
	normalized := make([]string, 0, len(codes))
	seen := make(map[string]struct{}, len(codes))

	for _, code := range codes {
		code = strings.ToUpper(strings.TrimSpace(code))
		if code == "" {
			continue
		}
		if _, ok := seen[code]; ok {
			continue
		}

		seen[code] = struct{}{}
		normalized = append(normalized, code)
	}

	return normalized
}

func generatePromoCode(prefix string) (string, error) {
	alphabetSize := big.NewInt(int64(len(promoCodeAlphabet)))

	code := make([]byte, promoCodeLength)
	for i := range code {
		n, err := rand.Int(rand.Reader, alphabetSize)
		if err != nil {
			return "", fmt.Errorf("generate promo code: %w", err)
		}
		code[i] = promoCodeAlphabet[n.Int64()]
	}

	return fmt.Sprintf("%s-%s", strings.ToUpper(strings.TrimSpace(prefix)), code), nil
}
