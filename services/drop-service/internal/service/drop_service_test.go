package service

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	repository "drop-platform/services/drop-service/internal/repository"
)

var (
	errMockNotSet   = errors.New("mock function is not set")
	errRepository   = errors.New("repository failure")
	errCache        = errors.New("cache failure")
	errPublisher    = errors.New("publisher failure")
	testPromoCodeRe = regexp.MustCompile(`^TEST-[A-Z0-9]{8}$`)
	testClaimedAt   = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	testDropCreated = time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
)

func timePtr(t time.Time) *time.Time {
	return &t
}

type mockDropRepository struct {
	CreateDropFn                 func(ctx context.Context, title, description, codePrefix string, totalCount int32, tags []string, startsAt, endsAt *time.Time) (*repository.Drop, error)
	ListDropsFn                  func(ctx context.Context, tag string) ([]repository.Drop, error)
	ClaimDropFn                  func(ctx context.Context, dropID, userID int64, fallbackPromoCode string) (*repository.Claim, error)
	GetUserClaimsFn              func(ctx context.Context, userID int64) ([]repository.Claim, error)
	GetDropByIDFn                func(ctx context.Context, dropID int64) (*repository.Drop, error)
	UploadCustomCodesFn          func(ctx context.Context, dropID int64, codes []string) (int32, error)
	GetTagAnalyticsFn            func(ctx context.Context) ([]repository.TagStat, error)
	GetUserStatsFn               func(ctx context.Context, userID int64) (*repository.UserStats, error)
	ReserveDropFn                func(ctx context.Context, dropID, userID int64, fallbackPromoCode string, ttl time.Duration) (*repository.Reservation, error)
	ConfirmClaimFn               func(ctx context.Context, dropID, userID int64) (*repository.Claim, error)
	ReleaseExpiredReservationsFn func(ctx context.Context) (int64, error)
}

func (m *mockDropRepository) CreateDrop(ctx context.Context, title, description, codePrefix string, totalCount int32, tags []string, startsAt, endsAt *time.Time) (*repository.Drop, error) {
	if m.CreateDropFn == nil {
		return nil, errMockNotSet
	}

	return m.CreateDropFn(ctx, title, description, codePrefix, totalCount, tags, startsAt, endsAt)
}

func (m *mockDropRepository) ListDrops(ctx context.Context, tag string) ([]repository.Drop, error) {
	if m.ListDropsFn == nil {
		return nil, errMockNotSet
	}

	return m.ListDropsFn(ctx, tag)
}

func (m *mockDropRepository) ClaimDrop(ctx context.Context, dropID, userID int64, fallbackPromoCode string) (*repository.Claim, error) {
	if m.ClaimDropFn == nil {
		return nil, errMockNotSet
	}

	return m.ClaimDropFn(ctx, dropID, userID, fallbackPromoCode)
}

func (m *mockDropRepository) GetUserClaims(ctx context.Context, userID int64) ([]repository.Claim, error) {
	if m.GetUserClaimsFn == nil {
		return nil, errMockNotSet
	}

	return m.GetUserClaimsFn(ctx, userID)
}

func (m *mockDropRepository) GetDropByID(ctx context.Context, dropID int64) (*repository.Drop, error) {
	if m.GetDropByIDFn == nil {
		return nil, errMockNotSet
	}

	return m.GetDropByIDFn(ctx, dropID)
}

func (m *mockDropRepository) UploadCustomCodes(ctx context.Context, dropID int64, codes []string) (int32, error) {
	if m.UploadCustomCodesFn == nil {
		return 0, errMockNotSet
	}

	return m.UploadCustomCodesFn(ctx, dropID, codes)
}

func (m *mockDropRepository) GetTagAnalytics(ctx context.Context) ([]repository.TagStat, error) {
	if m.GetTagAnalyticsFn == nil {
		return nil, errMockNotSet
	}

	return m.GetTagAnalyticsFn(ctx)
}

func (m *mockDropRepository) GetUserStats(ctx context.Context, userID int64) (*repository.UserStats, error) {
	if m.GetUserStatsFn == nil {
		return nil, errMockNotSet
	}

	return m.GetUserStatsFn(ctx, userID)
}

func (m *mockDropRepository) ReserveDrop(ctx context.Context, dropID, userID int64, fallbackPromoCode string, ttl time.Duration) (*repository.Reservation, error) {
	if m.ReserveDropFn == nil {
		return nil, errMockNotSet
	}

	return m.ReserveDropFn(ctx, dropID, userID, fallbackPromoCode, ttl)
}

func (m *mockDropRepository) ConfirmClaim(ctx context.Context, dropID, userID int64) (*repository.Claim, error) {
	if m.ConfirmClaimFn == nil {
		return nil, errMockNotSet
	}

	return m.ConfirmClaimFn(ctx, dropID, userID)
}

func (m *mockDropRepository) ReleaseExpiredReservations(ctx context.Context) (int64, error) {
	if m.ReleaseExpiredReservationsFn == nil {
		return 0, errMockNotSet
	}

	return m.ReleaseExpiredReservationsFn(ctx)
}

type mockDropCache struct {
	GetDropsFn        func(ctx context.Context, tag string) ([]repository.Drop, bool, error)
	SetDropsFn        func(ctx context.Context, tag string, drops []repository.Drop, ttl time.Duration) error
	InvalidateDropsFn func(ctx context.Context) error
}

func (m *mockDropCache) GetDrops(ctx context.Context, tag string) ([]repository.Drop, bool, error) {
	if m.GetDropsFn == nil {
		return nil, false, errMockNotSet
	}

	return m.GetDropsFn(ctx, tag)
}

func (m *mockDropCache) SetDrops(ctx context.Context, tag string, drops []repository.Drop, ttl time.Duration) error {
	if m.SetDropsFn == nil {
		return errMockNotSet
	}

	return m.SetDropsFn(ctx, tag, drops, ttl)
}

func (m *mockDropCache) InvalidateDrops(ctx context.Context) error {
	if m.InvalidateDropsFn == nil {
		return errMockNotSet
	}

	return m.InvalidateDropsFn(ctx)
}

type mockEventPublisher struct {
	PublishClaimedFn func(ctx context.Context, event ClaimEvent) error
}

func (m *mockEventPublisher) PublishClaimed(ctx context.Context, event ClaimEvent) error {
	if m.PublishClaimedFn == nil {
		return errMockNotSet
	}

	return m.PublishClaimedFn(ctx, event)
}

func TestCreateDrop(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		startsAt := time.Now().Add(-time.Hour).UTC()
		endsAt := time.Now().Add(time.Hour).UTC()

		created := &repository.Drop{
			ID:             7,
			Title:          "test drop",
			Description:    "test description",
			CodePrefix:     "TEST",
			TotalCount:     5,
			RemainingCount: 5,
			CreatedAt:      testDropCreated,
			Tags:           []string{"go", "backend"},
			StartsAt:       &startsAt,
			EndsAt:         &endsAt,
		}

		var (
			repoCalls       int
			invalidateCalls int
			gotTitle        string
			gotDescription  string
			gotCodePrefix   string
			gotTotalCount   int32
			gotTags         []string
			gotStartsAt     *time.Time
			gotEndsAt       *time.Time
		)

		repo := &mockDropRepository{
			CreateDropFn: func(_ context.Context, title, description, codePrefix string, totalCount int32, tags []string, startsAt, endsAt *time.Time) (*repository.Drop, error) {
				repoCalls++
				gotTitle = title
				gotDescription = description
				gotCodePrefix = codePrefix
				gotTotalCount = totalCount
				gotTags = tags
				gotStartsAt = startsAt
				gotEndsAt = endsAt

				return created, nil
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(_ context.Context) error {
				invalidateCalls++

				return nil
			},
		}

		svc := NewDropService(repo, cache, nil)

		got, err := svc.CreateDrop(
			context.Background(),
			"  test drop  ",
			"\ttest description\n",
			" TEST ",
			5,
			[]string{" Go ", "go", "", "  ", "Backend"},
			&startsAt,
			&endsAt,
		)
		if err != nil {
			t.Fatalf("CreateDrop() error = %v, want nil", err)
		}
		if got != created {
			t.Fatalf("CreateDrop() = %+v, want %+v", got, created)
		}
		if repoCalls != 1 {
			t.Errorf("repo.CreateDrop calls = %d, want 1", repoCalls)
		}
		if gotTitle != "test drop" {
			t.Errorf("repo.CreateDrop title = %q, want %q", gotTitle, "test drop")
		}
		if gotDescription != "test description" {
			t.Errorf("repo.CreateDrop description = %q, want %q", gotDescription, "test description")
		}
		if gotCodePrefix != "TEST" {
			t.Errorf("repo.CreateDrop codePrefix = %q, want %q", gotCodePrefix, "TEST")
		}
		if gotTotalCount != 5 {
			t.Errorf("repo.CreateDrop totalCount = %d, want 5", gotTotalCount)
		}
		if want := []string{"go", "backend"}; !reflect.DeepEqual(gotTags, want) {
			t.Errorf("repo.CreateDrop tags = %v, want %v", gotTags, want)
		}
		if gotStartsAt == nil || !gotStartsAt.Equal(startsAt) {
			t.Errorf("repo.CreateDrop startsAt = %v, want %v", gotStartsAt, startsAt)
		}
		if gotEndsAt == nil || !gotEndsAt.Equal(endsAt) {
			t.Errorf("repo.CreateDrop endsAt = %v, want %v", gotEndsAt, endsAt)
		}
		if invalidateCalls != 1 {
			t.Errorf("cache.InvalidateDrops calls = %d, want 1", invalidateCalls)
		}
	})

	t.Run("nil tags become empty slice", func(t *testing.T) {
		var gotTags []string

		repo := &mockDropRepository{
			CreateDropFn: func(_ context.Context, _, _, _ string, _ int32, tags []string, _, _ *time.Time) (*repository.Drop, error) {
				gotTags = tags

				return &repository.Drop{ID: 1}, nil
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(context.Context) error {
				return nil
			},
		}

		svc := NewDropService(repo, cache, nil)

		if _, err := svc.CreateDrop(context.Background(), "title", "", "TEST", 1, nil, nil, nil); err != nil {
			t.Fatalf("CreateDrop() error = %v, want nil", err)
		}
		if gotTags == nil {
			t.Fatalf("repo.CreateDrop tags = nil, want empty slice")
		}
		if len(gotTags) != 0 {
			t.Errorf("repo.CreateDrop tags = %v, want empty slice", gotTags)
		}
	})

	t.Run("cache invalidation error does not fail creation", func(t *testing.T) {
		created := &repository.Drop{ID: 1, Title: "test drop", CodePrefix: "TEST", TotalCount: 1, RemainingCount: 1}

		repo := &mockDropRepository{
			CreateDropFn: func(_ context.Context, _, _, _ string, _ int32, _ []string, _, _ *time.Time) (*repository.Drop, error) {
				return created, nil
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(context.Context) error {
				return errCache
			},
		}

		svc := NewDropService(repo, cache, nil)

		got, err := svc.CreateDrop(context.Background(), "test drop", "", "TEST", 1, nil, nil, nil)
		if err != nil {
			t.Fatalf("CreateDrop() error = %v, want nil", err)
		}
		if got != created {
			t.Errorf("CreateDrop() = %+v, want %+v", got, created)
		}
	})

	t.Run("repository error is wrapped", func(t *testing.T) {
		invalidateCalls := 0

		repo := &mockDropRepository{
			CreateDropFn: func(_ context.Context, _, _, _ string, _ int32, _ []string, _, _ *time.Time) (*repository.Drop, error) {
				return nil, errRepository
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(context.Context) error {
				invalidateCalls++

				return nil
			},
		}

		svc := NewDropService(repo, cache, nil)

		got, err := svc.CreateDrop(context.Background(), "test drop", "", "TEST", 1, nil, nil, nil)
		if !errors.Is(err, errRepository) {
			t.Fatalf("CreateDrop() error = %v, want wrapping %v", err, errRepository)
		}
		if got != nil {
			t.Errorf("CreateDrop() = %+v, want nil", got)
		}
		if invalidateCalls != 0 {
			t.Errorf("cache.InvalidateDrops calls = %d, want 0", invalidateCalls)
		}
	})

	t.Run("validation errors", func(t *testing.T) {
		now := time.Now().UTC()
		startsAt := now.Add(time.Hour)
		endsAt := now

		tests := []struct {
			name        string
			title       string
			description string
			codePrefix  string
			totalCount  int32
			startsAt    *time.Time
			endsAt      *time.Time
		}{
			{name: "empty title", title: "   ", description: "desc", codePrefix: "TEST", totalCount: 1},
			{name: "empty code prefix", title: "title", description: "desc", codePrefix: "\t\n ", totalCount: 1},
			{name: "zero total count", title: "title", description: "desc", codePrefix: "TEST", totalCount: 0},
			{name: "negative total count", title: "title", description: "desc", codePrefix: "TEST", totalCount: -5},
			{name: "ends at before starts at", title: "title", description: "desc", codePrefix: "TEST", totalCount: 1, startsAt: &startsAt, endsAt: &endsAt},
			{name: "ends at equal to starts at", title: "title", description: "desc", codePrefix: "TEST", totalCount: 1, startsAt: &startsAt, endsAt: &startsAt},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				repoCalls := 0

				repo := &mockDropRepository{
					CreateDropFn: func(_ context.Context, _, _, _ string, _ int32, _ []string, _, _ *time.Time) (*repository.Drop, error) {
						repoCalls++

						return nil, nil
					},
				}
				cache := &mockDropCache{
					InvalidateDropsFn: func(context.Context) error {
						t.Errorf("cache.InvalidateDrops called on invalid input")

						return nil
					},
				}

				svc := NewDropService(repo, cache, nil)

				got, err := svc.CreateDrop(context.Background(), tt.title, tt.description, tt.codePrefix, tt.totalCount, nil, tt.startsAt, tt.endsAt)
				if !errors.Is(err, ErrInvalidInput) {
					t.Fatalf("CreateDrop() error = %v, want %v", err, ErrInvalidInput)
				}
				if got != nil {
					t.Errorf("CreateDrop() = %+v, want nil", got)
				}
				if repoCalls != 0 {
					t.Errorf("repo.CreateDrop calls = %d, want 0", repoCalls)
				}
			})
		}
	})
}

func TestListDrops(t *testing.T) {
	cachedDrops := []repository.Drop{
		{ID: 2, Title: "second", CodePrefix: "SE", TotalCount: 2, RemainingCount: 1, CreatedAt: testDropCreated, Tags: []string{"go"}},
		{ID: 1, Title: "first", CodePrefix: "FI", TotalCount: 1, RemainingCount: 1, CreatedAt: testDropCreated, Tags: []string{"go"}},
	}

	t.Run("cache hit", func(t *testing.T) {
		var (
			repoCalls int
			cacheTag  string
		)

		repo := &mockDropRepository{
			ListDropsFn: func(context.Context, string) ([]repository.Drop, error) {
				repoCalls++

				return nil, errRepository
			},
		}
		cache := &mockDropCache{
			GetDropsFn: func(_ context.Context, tag string) ([]repository.Drop, bool, error) {
				cacheTag = tag

				return cachedDrops, true, nil
			},
		}

		svc := NewDropService(repo, cache, nil)

		got, err := svc.ListDrops(context.Background(), "  Go ")
		if err != nil {
			t.Fatalf("ListDrops() error = %v, want nil", err)
		}
		if !reflect.DeepEqual(got, cachedDrops) {
			t.Errorf("ListDrops() = %+v, want %+v", got, cachedDrops)
		}
		if repoCalls != 0 {
			t.Errorf("repo.ListDrops calls = %d, want 0", repoCalls)
		}
		if cacheTag != "go" {
			t.Errorf("cache.GetDrops tag = %q, want %q", cacheTag, "go")
		}
	})

	t.Run("cache miss with tag filter", func(t *testing.T) {
		repoDrops := []repository.Drop{
			{ID: 3, Title: "third", CodePrefix: "TH", TotalCount: 3, RemainingCount: 3, CreatedAt: testDropCreated, Tags: []string{"backend"}},
		}

		var (
			repoCalls int
			repoTag   string
			setCalls  int
			setTag    string
			gotTTL    time.Duration
			gotDrops  []repository.Drop
		)

		repo := &mockDropRepository{
			ListDropsFn: func(_ context.Context, tag string) ([]repository.Drop, error) {
				repoCalls++
				repoTag = tag

				return repoDrops, nil
			},
		}
		cache := &mockDropCache{
			GetDropsFn: func(context.Context, string) ([]repository.Drop, bool, error) {
				return nil, false, nil
			},
			SetDropsFn: func(_ context.Context, tag string, drops []repository.Drop, ttl time.Duration) error {
				setCalls++
				setTag = tag
				gotDrops = drops
				gotTTL = ttl

				return nil
			},
		}

		svc := NewDropService(repo, cache, nil)

		got, err := svc.ListDrops(context.Background(), " Backend ")
		if err != nil {
			t.Fatalf("ListDrops() error = %v, want nil", err)
		}
		if !reflect.DeepEqual(got, repoDrops) {
			t.Errorf("ListDrops() = %+v, want %+v", got, repoDrops)
		}
		if repoCalls != 1 {
			t.Errorf("repo.ListDrops calls = %d, want 1", repoCalls)
		}
		if repoTag != "backend" {
			t.Errorf("repo.ListDrops tag = %q, want %q", repoTag, "backend")
		}
		if setCalls != 1 {
			t.Errorf("cache.SetDrops calls = %d, want 1", setCalls)
		}
		if setTag != "backend" {
			t.Errorf("cache.SetDrops tag = %q, want %q", setTag, "backend")
		}
		if !reflect.DeepEqual(gotDrops, repoDrops) {
			t.Errorf("cache.SetDrops drops = %+v, want %+v", gotDrops, repoDrops)
		}
		if gotTTL != dropsCacheTTL {
			t.Errorf("cache.SetDrops ttl = %v, want %v", gotTTL, dropsCacheTTL)
		}
	})

	t.Run("cache miss without tag", func(t *testing.T) {
		var gotTag string

		repo := &mockDropRepository{
			ListDropsFn: func(_ context.Context, tag string) ([]repository.Drop, error) {
				gotTag = tag

				return []repository.Drop{}, nil
			},
		}
		cache := &mockDropCache{
			GetDropsFn: func(context.Context, string) ([]repository.Drop, bool, error) {
				return nil, false, nil
			},
			SetDropsFn: func(context.Context, string, []repository.Drop, time.Duration) error {
				return nil
			},
		}

		svc := NewDropService(repo, cache, nil)

		if _, err := svc.ListDrops(context.Background(), "   "); err != nil {
			t.Fatalf("ListDrops() error = %v, want nil", err)
		}
		if gotTag != "" {
			t.Errorf("repo.ListDrops tag = %q, want empty", gotTag)
		}
	})

	t.Run("cache error falls back to repository", func(t *testing.T) {
		repoDrops := []repository.Drop{{ID: 4, Title: "fourth", CodePrefix: "FO", TotalCount: 4, RemainingCount: 4}}

		repoCalls := 0
		setCalls := 0

		repo := &mockDropRepository{
			ListDropsFn: func(context.Context, string) ([]repository.Drop, error) {
				repoCalls++

				return repoDrops, nil
			},
		}
		cache := &mockDropCache{
			GetDropsFn: func(context.Context, string) ([]repository.Drop, bool, error) {
				return nil, false, errCache
			},
			SetDropsFn: func(context.Context, string, []repository.Drop, time.Duration) error {
				setCalls++

				return errCache
			},
		}

		svc := NewDropService(repo, cache, nil)

		got, err := svc.ListDrops(context.Background(), "")
		if err != nil {
			t.Fatalf("ListDrops() error = %v, want nil", err)
		}
		if !reflect.DeepEqual(got, repoDrops) {
			t.Errorf("ListDrops() = %+v, want %+v", got, repoDrops)
		}
		if repoCalls != 1 {
			t.Errorf("repo.ListDrops calls = %d, want 1", repoCalls)
		}
		if setCalls != 1 {
			t.Errorf("cache.SetDrops calls = %d, want 1", setCalls)
		}
	})

	t.Run("repository error is wrapped", func(t *testing.T) {
		repo := &mockDropRepository{
			ListDropsFn: func(context.Context, string) ([]repository.Drop, error) {
				return nil, errRepository
			},
		}
		cache := &mockDropCache{
			GetDropsFn: func(context.Context, string) ([]repository.Drop, bool, error) {
				return nil, false, nil
			},
			SetDropsFn: func(context.Context, string, []repository.Drop, time.Duration) error {
				t.Errorf("cache.SetDrops called on repository error")

				return nil
			},
		}

		svc := NewDropService(repo, cache, nil)

		got, err := svc.ListDrops(context.Background(), "go")
		if !errors.Is(err, errRepository) {
			t.Fatalf("ListDrops() error = %v, want wrapping %v", err, errRepository)
		}
		if got != nil {
			t.Errorf("ListDrops() = %+v, want nil", got)
		}
	})
}

func TestClaimDrop(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		startsAt := time.Now().Add(-time.Hour).UTC()
		endsAt := time.Now().Add(time.Hour).UTC()
		claim := &repository.Claim{ID: 11, DropID: 5, UserID: 42, PromoCode: "TEST-ABCD1234", ClaimedAt: testClaimedAt}

		var (
			getDropCalls    int
			claimCalls      int
			invalidateCalls int
			gotPromoCode    string
			gotDropID       int64
			gotUserID       int64
		)

		repo := &mockDropRepository{
			GetDropByIDFn: func(_ context.Context, dropID int64) (*repository.Drop, error) {
				getDropCalls++
				if dropID != 5 {
					t.Errorf("repo.GetDropByID dropID = %d, want 5", dropID)
				}

				return &repository.Drop{
					ID:             5,
					CodePrefix:     "TEST",
					TotalCount:     1,
					RemainingCount: 1,
					StartsAt:       &startsAt,
					EndsAt:         &endsAt,
				}, nil
			},
			ClaimDropFn: func(_ context.Context, dropID, userID int64, fallbackPromoCode string) (*repository.Claim, error) {
				claimCalls++
				gotDropID = dropID
				gotUserID = userID
				gotPromoCode = fallbackPromoCode

				return claim, nil
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(context.Context) error {
				invalidateCalls++

				return nil
			},
		}

		svc := NewDropService(repo, cache, nil)

		got, err := svc.ClaimDrop(context.Background(), 5, 42)
		if err != nil {
			t.Fatalf("ClaimDrop() error = %v, want nil", err)
		}
		if got != claim {
			t.Fatalf("ClaimDrop() = %+v, want %+v", got, claim)
		}
		if getDropCalls != 1 {
			t.Errorf("repo.GetDropByID calls = %d, want 1", getDropCalls)
		}
		if claimCalls != 1 {
			t.Errorf("repo.ClaimDrop calls = %d, want 1", claimCalls)
		}
		if !testPromoCodeRe.MatchString(gotPromoCode) {
			t.Errorf("generated promo code = %q, want match %q", gotPromoCode, testPromoCodeRe.String())
		}
		if gotDropID != 5 {
			t.Errorf("repo.ClaimDrop dropID = %d, want 5", gotDropID)
		}
		if gotUserID != 42 {
			t.Errorf("repo.ClaimDrop userID = %d, want 42", gotUserID)
		}
		if invalidateCalls != 1 {
			t.Errorf("cache.InvalidateDrops calls = %d, want 1", invalidateCalls)
		}
	})

	t.Run("publishes claim event", func(t *testing.T) {
		claim := &repository.Claim{ID: 13, DropID: 5, UserID: 42, PromoCode: "TEST-PUBL1234", ClaimedAt: testClaimedAt}

		var gotEvent ClaimEvent
		publishCalls := 0

		repo := &mockDropRepository{
			GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
				return &repository.Drop{ID: 5, CodePrefix: "TEST"}, nil
			},
			ClaimDropFn: func(context.Context, int64, int64, string) (*repository.Claim, error) {
				return claim, nil
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(context.Context) error {
				return nil
			},
		}
		publisher := &mockEventPublisher{
			PublishClaimedFn: func(_ context.Context, event ClaimEvent) error {
				publishCalls++
				gotEvent = event

				return nil
			},
		}

		svc := NewDropService(repo, cache, publisher)

		if _, err := svc.ClaimDrop(context.Background(), 5, 42); err != nil {
			t.Fatalf("ClaimDrop() error = %v, want nil", err)
		}
		if publishCalls != 1 {
			t.Fatalf("publisher.PublishClaimed calls = %d, want 1", publishCalls)
		}
		want := ClaimEvent{DropID: 5, UserID: 42, PromoCode: "TEST-PUBL1234", ClaimedAt: testClaimedAt}
		if gotEvent != want {
			t.Errorf("publisher.PublishClaimed event = %+v, want %+v", gotEvent, want)
		}
	})

	t.Run("publisher error does not fail claim", func(t *testing.T) {
		claim := &repository.Claim{ID: 14, DropID: 5, UserID: 42, PromoCode: "TEST-ERRP1234", ClaimedAt: testClaimedAt}

		repo := &mockDropRepository{
			GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
				return &repository.Drop{ID: 5, CodePrefix: "TEST"}, nil
			},
			ClaimDropFn: func(context.Context, int64, int64, string) (*repository.Claim, error) {
				return claim, nil
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(context.Context) error {
				return nil
			},
		}
		publisher := &mockEventPublisher{
			PublishClaimedFn: func(context.Context, ClaimEvent) error {
				return errPublisher
			},
		}

		svc := NewDropService(repo, cache, publisher)

		got, err := svc.ClaimDrop(context.Background(), 5, 42)
		if err != nil {
			t.Fatalf("ClaimDrop() error = %v, want nil", err)
		}
		if got != claim {
			t.Errorf("ClaimDrop() = %+v, want %+v", got, claim)
		}
	})

	t.Run("cache invalidation error does not fail claim", func(t *testing.T) {
		claim := &repository.Claim{ID: 12, DropID: 5, UserID: 42, PromoCode: "TEST-ZZZZ9999", ClaimedAt: testClaimedAt}

		repo := &mockDropRepository{
			GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
				return &repository.Drop{ID: 5, CodePrefix: "TEST"}, nil
			},
			ClaimDropFn: func(context.Context, int64, int64, string) (*repository.Claim, error) {
				return claim, nil
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(context.Context) error {
				return errCache
			},
		}

		svc := NewDropService(repo, cache, nil)

		got, err := svc.ClaimDrop(context.Background(), 5, 42)
		if err != nil {
			t.Fatalf("ClaimDrop() error = %v, want nil", err)
		}
		if got != claim {
			t.Errorf("ClaimDrop() = %+v, want %+v", got, claim)
		}
	})

	t.Run("drop not found", func(t *testing.T) {
		claimCalls := 0
		invalidateCalls := 0

		repo := &mockDropRepository{
			GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
				return nil, pgx.ErrNoRows
			},
			ClaimDropFn: func(context.Context, int64, int64, string) (*repository.Claim, error) {
				claimCalls++

				return nil, nil
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(context.Context) error {
				invalidateCalls++

				return nil
			},
		}

		svc := NewDropService(repo, cache, nil)

		got, err := svc.ClaimDrop(context.Background(), 404, 42)
		if !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("ClaimDrop() error = %v, want %v", err, pgx.ErrNoRows)
		}
		if got != nil {
			t.Errorf("ClaimDrop() = %+v, want nil", got)
		}
		if claimCalls != 0 {
			t.Errorf("repo.ClaimDrop calls = %d, want 0", claimCalls)
		}
		if invalidateCalls != 0 {
			t.Errorf("cache.InvalidateDrops calls = %d, want 0", invalidateCalls)
		}
	})

	t.Run("out of stock", func(t *testing.T) {
		invalidateCalls := 0

		repo := &mockDropRepository{
			GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
				return &repository.Drop{ID: 5, CodePrefix: "TEST", TotalCount: 1, RemainingCount: 0}, nil
			},
			ClaimDropFn: func(context.Context, int64, int64, string) (*repository.Claim, error) {
				return nil, repository.ErrOutOfStock
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(context.Context) error {
				invalidateCalls++

				return nil
			},
		}

		svc := NewDropService(repo, cache, nil)

		got, err := svc.ClaimDrop(context.Background(), 5, 42)
		if !errors.Is(err, repository.ErrOutOfStock) {
			t.Fatalf("ClaimDrop() error = %v, want %v", err, repository.ErrOutOfStock)
		}
		if got != nil {
			t.Errorf("ClaimDrop() = %+v, want nil", got)
		}
		if invalidateCalls != 0 {
			t.Errorf("cache.InvalidateDrops calls = %d, want 0", invalidateCalls)
		}
	})

	t.Run("schedule window blocks claim", func(t *testing.T) {
		tests := []struct {
			name     string
			startsAt *time.Time
			endsAt   *time.Time
			wantErr  error
		}{
			{name: "not started yet", startsAt: timePtr(time.Now().Add(time.Hour)), wantErr: ErrDropNotStarted},
			{name: "already expired", endsAt: timePtr(time.Now().Add(-time.Hour)), wantErr: ErrDropExpired},
			{
				name:     "past window",
				startsAt: timePtr(time.Now().Add(-2 * time.Hour)),
				endsAt:   timePtr(time.Now().Add(-time.Hour)),
				wantErr:  ErrDropExpired,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				claimCalls := 0
				invalidateCalls := 0

				repo := &mockDropRepository{
					GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
						return &repository.Drop{
							ID:             5,
							CodePrefix:     "TEST",
							TotalCount:     1,
							RemainingCount: 1,
							StartsAt:       tt.startsAt,
							EndsAt:         tt.endsAt,
						}, nil
					},
					ClaimDropFn: func(context.Context, int64, int64, string) (*repository.Claim, error) {
						claimCalls++

						return nil, nil
					},
				}
				cache := &mockDropCache{
					InvalidateDropsFn: func(context.Context) error {
						invalidateCalls++

						return nil
					},
				}

				svc := NewDropService(repo, cache, nil)

				got, err := svc.ClaimDrop(context.Background(), 5, 42)
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("ClaimDrop() error = %v, want %v", err, tt.wantErr)
				}
				if got != nil {
					t.Errorf("ClaimDrop() = %+v, want nil", got)
				}
				if claimCalls != 0 {
					t.Errorf("repo.ClaimDrop calls = %d, want 0", claimCalls)
				}
				if invalidateCalls != 0 {
					t.Errorf("cache.InvalidateDrops calls = %d, want 0", invalidateCalls)
				}
			})
		}
	})
}

func TestGetUserClaims(t *testing.T) {
	want := []repository.Claim{
		{ID: 3, DropID: 5, UserID: 42, PromoCode: "TEST-AAAABBBB", ClaimedAt: testClaimedAt},
		{ID: 1, DropID: 2, UserID: 42, PromoCode: "TEST-CCCCDDDD", ClaimedAt: testClaimedAt},
	}

	t.Run("success", func(t *testing.T) {
		var gotUserID int64

		repo := &mockDropRepository{
			GetUserClaimsFn: func(_ context.Context, userID int64) ([]repository.Claim, error) {
				gotUserID = userID

				return want, nil
			},
		}

		svc := NewDropService(repo, &mockDropCache{}, nil)

		got, err := svc.GetUserClaims(context.Background(), 42)
		if err != nil {
			t.Fatalf("GetUserClaims() error = %v, want nil", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("GetUserClaims() = %+v, want %+v", got, want)
		}
		if gotUserID != 42 {
			t.Errorf("repo.GetUserClaims userID = %d, want 42", gotUserID)
		}
	})

	t.Run("repository error is wrapped", func(t *testing.T) {
		repo := &mockDropRepository{
			GetUserClaimsFn: func(context.Context, int64) ([]repository.Claim, error) {
				return nil, errRepository
			},
		}

		svc := NewDropService(repo, &mockDropCache{}, nil)

		got, err := svc.GetUserClaims(context.Background(), 42)
		if !errors.Is(err, errRepository) {
			t.Fatalf("GetUserClaims() error = %v, want wrapping %v", err, errRepository)
		}
		if got != nil {
			t.Errorf("GetUserClaims() = %+v, want nil", got)
		}
	})
}

func TestUploadCustomCodes(t *testing.T) {
	t.Run("success with normalization", func(t *testing.T) {
		var (
			repoCalls int
			gotDropID int64
			gotCodes  []string
		)

		repo := &mockDropRepository{
			UploadCustomCodesFn: func(_ context.Context, dropID int64, codes []string) (int32, error) {
				repoCalls++
				gotDropID = dropID
				gotCodes = codes

				return int32(len(codes)), nil
			},
		}

		svc := NewDropService(repo, &mockDropCache{}, nil)

		added, err := svc.UploadCustomCodes(context.Background(), 5, []string{" abc ", "ABC", "", "  ", "X1"})
		if err != nil {
			t.Fatalf("UploadCustomCodes() error = %v, want nil", err)
		}
		if want := []string{"ABC", "X1"}; !reflect.DeepEqual(gotCodes, want) {
			t.Errorf("repo.UploadCustomCodes codes = %v, want %v", gotCodes, want)
		}
		if added != 2 {
			t.Errorf("UploadCustomCodes() = %d, want 2", added)
		}
		if repoCalls != 1 {
			t.Errorf("repo.UploadCustomCodes calls = %d, want 1", repoCalls)
		}
		if gotDropID != 5 {
			t.Errorf("repo.UploadCustomCodes dropID = %d, want 5", gotDropID)
		}
	})

	t.Run("invalid input", func(t *testing.T) {
		tests := []struct {
			name   string
			dropID int64
			codes  []string
		}{
			{name: "zero drop id", dropID: 0, codes: []string{"ABC"}},
			{name: "negative drop id", dropID: -1, codes: []string{"ABC"}},
			{name: "empty codes", dropID: 5, codes: nil},
			{name: "blank codes only", dropID: 5, codes: []string{"", "   "}},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				repoCalls := 0

				repo := &mockDropRepository{
					UploadCustomCodesFn: func(context.Context, int64, []string) (int32, error) {
						repoCalls++

						return 0, nil
					},
				}

				svc := NewDropService(repo, &mockDropCache{}, nil)

				got, err := svc.UploadCustomCodes(context.Background(), tt.dropID, tt.codes)
				if !errors.Is(err, ErrInvalidInput) {
					t.Fatalf("UploadCustomCodes() error = %v, want %v", err, ErrInvalidInput)
				}
				if got != 0 {
					t.Errorf("UploadCustomCodes() = %d, want 0", got)
				}
				if repoCalls != 0 {
					t.Errorf("repo.UploadCustomCodes calls = %d, want 0", repoCalls)
				}
			})
		}
	})

	t.Run("repository error is wrapped", func(t *testing.T) {
		repo := &mockDropRepository{
			UploadCustomCodesFn: func(context.Context, int64, []string) (int32, error) {
				return 0, errRepository
			},
		}

		svc := NewDropService(repo, &mockDropCache{}, nil)

		got, err := svc.UploadCustomCodes(context.Background(), 5, []string{"ABC"})
		if !errors.Is(err, errRepository) {
			t.Fatalf("UploadCustomCodes() error = %v, want wrapping %v", err, errRepository)
		}
		if got != 0 {
			t.Errorf("UploadCustomCodes() = %d, want 0", got)
		}
	})
}

func TestGetTagAnalytics(t *testing.T) {
	want := []repository.TagStat{
		{Tag: "go", ClaimsCount: 10, DropsCount: 3},
		{Tag: "backend", ClaimsCount: 4, DropsCount: 2},
	}

	t.Run("success", func(t *testing.T) {
		calls := 0

		repo := &mockDropRepository{
			GetTagAnalyticsFn: func(context.Context) ([]repository.TagStat, error) {
				calls++

				return want, nil
			},
		}

		svc := NewDropService(repo, &mockDropCache{}, nil)

		got, err := svc.GetTagAnalytics(context.Background())
		if err != nil {
			t.Fatalf("GetTagAnalytics() error = %v, want nil", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("GetTagAnalytics() = %+v, want %+v", got, want)
		}
		if calls != 1 {
			t.Errorf("repo.GetTagAnalytics calls = %d, want 1", calls)
		}
	})

	t.Run("repository error is wrapped", func(t *testing.T) {
		repo := &mockDropRepository{
			GetTagAnalyticsFn: func(context.Context) ([]repository.TagStat, error) {
				return nil, errRepository
			},
		}

		svc := NewDropService(repo, &mockDropCache{}, nil)

		got, err := svc.GetTagAnalytics(context.Background())
		if !errors.Is(err, errRepository) {
			t.Fatalf("GetTagAnalytics() error = %v, want wrapping %v", err, errRepository)
		}
		if got != nil {
			t.Errorf("GetTagAnalytics() = %+v, want nil", got)
		}
	})
}

func TestGetUserStats(t *testing.T) {
	want := &repository.UserStats{
		TotalClaims: 12,
		FavoriteTags: []repository.TagStat{
			{Tag: "go", ClaimsCount: 7, DropsCount: 2},
			{Tag: "backend", ClaimsCount: 5, DropsCount: 1},
		},
	}

	t.Run("success", func(t *testing.T) {
		var gotUserID int64

		repo := &mockDropRepository{
			GetUserStatsFn: func(_ context.Context, userID int64) (*repository.UserStats, error) {
				gotUserID = userID

				return want, nil
			},
		}

		svc := NewDropService(repo, &mockDropCache{}, nil)

		got, err := svc.GetUserStats(context.Background(), 42)
		if err != nil {
			t.Fatalf("GetUserStats() error = %v, want nil", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("GetUserStats() = %+v, want %+v", got, want)
		}
		if gotUserID != 42 {
			t.Errorf("repo.GetUserStats userID = %d, want 42", gotUserID)
		}
	})

	t.Run("invalid user id", func(t *testing.T) {
		repoCalls := 0

		repo := &mockDropRepository{
			GetUserStatsFn: func(context.Context, int64) (*repository.UserStats, error) {
				repoCalls++

				return nil, nil
			},
		}

		svc := NewDropService(repo, &mockDropCache{}, nil)

		for _, userID := range []int64{0, -7} {
			got, err := svc.GetUserStats(context.Background(), userID)
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("GetUserStats(%d) error = %v, want %v", userID, err, ErrInvalidInput)
			}
			if got != nil {
				t.Errorf("GetUserStats(%d) = %+v, want nil", userID, got)
			}
		}
		if repoCalls != 0 {
			t.Errorf("repo.GetUserStats calls = %d, want 0", repoCalls)
		}
	})

	t.Run("repository error is wrapped", func(t *testing.T) {
		repo := &mockDropRepository{
			GetUserStatsFn: func(context.Context, int64) (*repository.UserStats, error) {
				return nil, errRepository
			},
		}

		svc := NewDropService(repo, &mockDropCache{}, nil)

		got, err := svc.GetUserStats(context.Background(), 42)
		if !errors.Is(err, errRepository) {
			t.Fatalf("GetUserStats() error = %v, want wrapping %v", err, errRepository)
		}
		if got != nil {
			t.Errorf("GetUserStats() = %+v, want nil", got)
		}
	})
}

func TestReserveDrop(t *testing.T) {
	t.Run("success with default ttl", func(t *testing.T) {
		reservation := &repository.Reservation{
			ID:        21,
			DropID:    5,
			UserID:    42,
			PromoCode: "CUSTOM01",
			ExpiresAt: testClaimedAt,
			CreatedAt: testDropCreated,
		}

		var (
			gotDropID       int64
			gotUserID       int64
			gotFallback     string
			gotTTL          time.Duration
			invalidateCalls int
		)

		repo := &mockDropRepository{
			GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
				return &repository.Drop{ID: 5, CodePrefix: "TEST"}, nil
			},
			ReserveDropFn: func(_ context.Context, dropID, userID int64, fallbackPromoCode string, ttl time.Duration) (*repository.Reservation, error) {
				gotDropID = dropID
				gotUserID = userID
				gotFallback = fallbackPromoCode
				gotTTL = ttl

				return reservation, nil
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(context.Context) error {
				invalidateCalls++

				return nil
			},
		}

		svc := NewDropService(repo, cache, nil)

		got, err := svc.ReserveDrop(context.Background(), 5, 42, 0)
		if err != nil {
			t.Fatalf("ReserveDrop() error = %v, want nil", err)
		}
		if got != reservation {
			t.Fatalf("ReserveDrop() = %+v, want %+v", got, reservation)
		}
		if gotDropID != 5 {
			t.Errorf("repo.ReserveDrop dropID = %d, want 5", gotDropID)
		}
		if gotUserID != 42 {
			t.Errorf("repo.ReserveDrop userID = %d, want 42", gotUserID)
		}
		if !testPromoCodeRe.MatchString(gotFallback) {
			t.Errorf("fallback promo code = %q, want match %q", gotFallback, testPromoCodeRe.String())
		}
		if gotTTL != defaultReservationTTL {
			t.Errorf("repo.ReserveDrop ttl = %v, want %v", gotTTL, defaultReservationTTL)
		}
		if invalidateCalls != 1 {
			t.Errorf("cache.InvalidateDrops calls = %d, want 1", invalidateCalls)
		}
	})

	t.Run("custom ttl", func(t *testing.T) {
		var gotTTL time.Duration

		repo := &mockDropRepository{
			GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
				return &repository.Drop{ID: 5, CodePrefix: "TEST"}, nil
			},
			ReserveDropFn: func(_ context.Context, _, _ int64, _ string, ttl time.Duration) (*repository.Reservation, error) {
				gotTTL = ttl

				return &repository.Reservation{ID: 21, DropID: 5, UserID: 42}, nil
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(context.Context) error {
				return nil
			},
		}

		svc := NewDropService(repo, cache, nil)

		if _, err := svc.ReserveDrop(context.Background(), 5, 42, 30); err != nil {
			t.Fatalf("ReserveDrop() error = %v, want nil", err)
		}
		if gotTTL != 30*time.Second {
			t.Errorf("repo.ReserveDrop ttl = %v, want %v", gotTTL, 30*time.Second)
		}
	})

	t.Run("invalid input", func(t *testing.T) {
		tests := []struct {
			name   string
			dropID int64
			userID int64
		}{
			{name: "zero drop id", dropID: 0, userID: 42},
			{name: "negative drop id", dropID: -1, userID: 42},
			{name: "zero user id", dropID: 5, userID: 0},
			{name: "negative user id", dropID: 5, userID: -42},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				repoCalls := 0

				repo := &mockDropRepository{
					GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
						repoCalls++

						return nil, nil
					},
					ReserveDropFn: func(context.Context, int64, int64, string, time.Duration) (*repository.Reservation, error) {
						repoCalls++

						return nil, nil
					},
				}

				svc := NewDropService(repo, &mockDropCache{}, nil)

				got, err := svc.ReserveDrop(context.Background(), tt.dropID, tt.userID, 60)
				if !errors.Is(err, ErrInvalidInput) {
					t.Fatalf("ReserveDrop() error = %v, want %v", err, ErrInvalidInput)
				}
				if got != nil {
					t.Errorf("ReserveDrop() = %+v, want nil", got)
				}
				if repoCalls != 0 {
					t.Errorf("repository calls = %d, want 0", repoCalls)
				}
			})
		}
	})

	t.Run("schedule window blocks reservation", func(t *testing.T) {
		tests := []struct {
			name     string
			startsAt *time.Time
			endsAt   *time.Time
			wantErr  error
		}{
			{name: "not started yet", startsAt: timePtr(time.Now().Add(time.Hour)), wantErr: ErrDropNotStarted},
			{name: "already expired", endsAt: timePtr(time.Now().Add(-time.Hour)), wantErr: ErrDropExpired},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				repoCalls := 0

				repo := &mockDropRepository{
					GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
						return &repository.Drop{ID: 5, CodePrefix: "TEST", StartsAt: tt.startsAt, EndsAt: tt.endsAt}, nil
					},
					ReserveDropFn: func(context.Context, int64, int64, string, time.Duration) (*repository.Reservation, error) {
						repoCalls++

						return nil, nil
					},
				}

				svc := NewDropService(repo, &mockDropCache{}, nil)

				got, err := svc.ReserveDrop(context.Background(), 5, 42, 60)
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("ReserveDrop() error = %v, want %v", err, tt.wantErr)
				}
				if got != nil {
					t.Errorf("ReserveDrop() = %+v, want nil", got)
				}
				if repoCalls != 0 {
					t.Errorf("repo.ReserveDrop calls = %d, want 0", repoCalls)
				}
			})
		}
	})

	t.Run("already claimed", func(t *testing.T) {
		repo := &mockDropRepository{
			GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
				return &repository.Drop{ID: 5, CodePrefix: "TEST"}, nil
			},
			ReserveDropFn: func(context.Context, int64, int64, string, time.Duration) (*repository.Reservation, error) {
				return nil, repository.ErrAlreadyClaimed
			},
		}

		svc := NewDropService(repo, &mockDropCache{}, nil)

		got, err := svc.ReserveDrop(context.Background(), 5, 42, 60)
		if !errors.Is(err, ErrAlreadyClaimed) {
			t.Fatalf("ReserveDrop() error = %v, want %v", err, ErrAlreadyClaimed)
		}
		if got != nil {
			t.Errorf("ReserveDrop() = %+v, want nil", got)
		}
	})

	t.Run("out of stock", func(t *testing.T) {
		repo := &mockDropRepository{
			GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
				return &repository.Drop{ID: 5, CodePrefix: "TEST", RemainingCount: 0}, nil
			},
			ReserveDropFn: func(context.Context, int64, int64, string, time.Duration) (*repository.Reservation, error) {
				return nil, repository.ErrOutOfStock
			},
		}

		svc := NewDropService(repo, &mockDropCache{}, nil)

		got, err := svc.ReserveDrop(context.Background(), 5, 42, 60)
		if !errors.Is(err, repository.ErrOutOfStock) {
			t.Fatalf("ReserveDrop() error = %v, want %v", err, repository.ErrOutOfStock)
		}
		if got != nil {
			t.Errorf("ReserveDrop() = %+v, want nil", got)
		}
	})

	t.Run("drop not found", func(t *testing.T) {
		repo := &mockDropRepository{
			GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
				return nil, pgx.ErrNoRows
			},
		}

		svc := NewDropService(repo, &mockDropCache{}, nil)

		if _, err := svc.ReserveDrop(context.Background(), 404, 42, 60); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("ReserveDrop() error = %v, want %v", err, pgx.ErrNoRows)
		}
	})

	t.Run("cache invalidation error does not fail reservation", func(t *testing.T) {
		reservation := &repository.Reservation{ID: 21, DropID: 5, UserID: 42, PromoCode: "CUSTOM01"}

		repo := &mockDropRepository{
			GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
				return &repository.Drop{ID: 5, CodePrefix: "TEST"}, nil
			},
			ReserveDropFn: func(context.Context, int64, int64, string, time.Duration) (*repository.Reservation, error) {
				return reservation, nil
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(context.Context) error {
				return errCache
			},
		}

		svc := NewDropService(repo, cache, nil)

		got, err := svc.ReserveDrop(context.Background(), 5, 42, 60)
		if err != nil {
			t.Fatalf("ReserveDrop() error = %v, want nil", err)
		}
		if got != reservation {
			t.Errorf("ReserveDrop() = %+v, want %+v", got, reservation)
		}
	})
}

func TestConfirmClaim(t *testing.T) {
	t.Run("success publishes claim event", func(t *testing.T) {
		claim := &repository.Claim{ID: 31, DropID: 5, UserID: 42, PromoCode: "CUSTOM01", ClaimedAt: testClaimedAt}

		var (
			confirmCalls int
			gotEvent     ClaimEvent
			publishCalls int
		)

		repo := &mockDropRepository{
			ConfirmClaimFn: func(_ context.Context, dropID, userID int64) (*repository.Claim, error) {
				confirmCalls++
				if dropID != 5 || userID != 42 {
					t.Errorf("repo.ConfirmClaim(dropID=%d, userID=%d), want (5, 42)", dropID, userID)
				}

				return claim, nil
			},
		}
		publisher := &mockEventPublisher{
			PublishClaimedFn: func(_ context.Context, event ClaimEvent) error {
				publishCalls++
				gotEvent = event

				return nil
			},
		}

		svc := NewDropService(repo, &mockDropCache{}, publisher)

		got, err := svc.ConfirmClaim(context.Background(), 5, 42)
		if err != nil {
			t.Fatalf("ConfirmClaim() error = %v, want nil", err)
		}
		if got != claim {
			t.Fatalf("ConfirmClaim() = %+v, want %+v", got, claim)
		}
		if confirmCalls != 1 {
			t.Errorf("repo.ConfirmClaim calls = %d, want 1", confirmCalls)
		}
		if publishCalls != 1 {
			t.Fatalf("publisher.PublishClaimed calls = %d, want 1", publishCalls)
		}
		want := ClaimEvent{DropID: 5, UserID: 42, PromoCode: "CUSTOM01", ClaimedAt: testClaimedAt}
		if gotEvent != want {
			t.Errorf("publisher.PublishClaimed event = %+v, want %+v", gotEvent, want)
		}
	})

	t.Run("reservation not found", func(t *testing.T) {
		publishCalls := 0

		repo := &mockDropRepository{
			ConfirmClaimFn: func(context.Context, int64, int64) (*repository.Claim, error) {
				return nil, pgx.ErrNoRows
			},
		}
		publisher := &mockEventPublisher{
			PublishClaimedFn: func(context.Context, ClaimEvent) error {
				publishCalls++

				return nil
			},
		}

		svc := NewDropService(repo, &mockDropCache{}, publisher)

		got, err := svc.ConfirmClaim(context.Background(), 5, 42)
		if !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("ConfirmClaim() error = %v, want %v", err, pgx.ErrNoRows)
		}
		if got != nil {
			t.Errorf("ConfirmClaim() = %+v, want nil", got)
		}
		if publishCalls != 0 {
			t.Errorf("publisher.PublishClaimed calls = %d, want 0", publishCalls)
		}
	})

	t.Run("publisher error does not fail confirmation", func(t *testing.T) {
		claim := &repository.Claim{ID: 32, DropID: 5, UserID: 42, PromoCode: "CUSTOM02", ClaimedAt: testClaimedAt}

		repo := &mockDropRepository{
			ConfirmClaimFn: func(context.Context, int64, int64) (*repository.Claim, error) {
				return claim, nil
			},
		}
		publisher := &mockEventPublisher{
			PublishClaimedFn: func(context.Context, ClaimEvent) error {
				return errPublisher
			},
		}

		svc := NewDropService(repo, &mockDropCache{}, publisher)

		got, err := svc.ConfirmClaim(context.Background(), 5, 42)
		if err != nil {
			t.Fatalf("ConfirmClaim() error = %v, want nil", err)
		}
		if got != claim {
			t.Errorf("ConfirmClaim() = %+v, want %+v", got, claim)
		}
	})
}

func TestStartReservationCleaner(t *testing.T) {
	t.Run("releases expired reservations and invalidates cache", func(t *testing.T) {
		var releaseCalls, invalidateCalls atomic.Int64

		repo := &mockDropRepository{
			ReleaseExpiredReservationsFn: func(context.Context) (int64, error) {
				releaseCalls.Add(1)

				return 2, nil
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(context.Context) error {
				invalidateCalls.Add(1)

				return nil
			},
		}

		svc := NewDropService(repo, cache, nil)
		cancel, done := startReservationCleaner(svc, 2*time.Millisecond)

		waitFor(t, 2*time.Second, func() bool { return invalidateCalls.Load() > 0 })

		cancel()
		<-done

		if releaseCalls.Load() == 0 {
			t.Errorf("repo.ReleaseExpiredReservations calls = 0, want > 0")
		}
	})

	t.Run("does not invalidate cache when nothing was released", func(t *testing.T) {
		var releaseCalls, invalidateCalls atomic.Int64

		repo := &mockDropRepository{
			ReleaseExpiredReservationsFn: func(context.Context) (int64, error) {
				releaseCalls.Add(1)

				return 0, nil
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(context.Context) error {
				invalidateCalls.Add(1)

				return nil
			},
		}

		svc := NewDropService(repo, cache, nil)
		cancel, done := startReservationCleaner(svc, 2*time.Millisecond)

		waitFor(t, 2*time.Second, func() bool { return releaseCalls.Load() > 1 })

		cancel()
		<-done

		if invalidateCalls.Load() != 0 {
			t.Errorf("cache.InvalidateDrops calls = %d, want 0", invalidateCalls.Load())
		}
	})

	t.Run("keeps running after repository error", func(t *testing.T) {
		var releaseCalls, invalidateCalls atomic.Int64

		repo := &mockDropRepository{
			ReleaseExpiredReservationsFn: func(context.Context) (int64, error) {
				releaseCalls.Add(1)

				return 0, errRepository
			},
		}
		cache := &mockDropCache{
			InvalidateDropsFn: func(context.Context) error {
				invalidateCalls.Add(1)

				return nil
			},
		}

		svc := NewDropService(repo, cache, nil)
		cancel, done := startReservationCleaner(svc, 2*time.Millisecond)

		waitFor(t, 2*time.Second, func() bool { return releaseCalls.Load() > 1 })

		cancel()
		<-done

		if invalidateCalls.Load() != 0 {
			t.Errorf("cache.InvalidateDrops calls = %d, want 0", invalidateCalls.Load())
		}
	})
}

func startReservationCleaner(svc *DropService, interval time.Duration) (context.CancelFunc, <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)
		svc.StartReservationCleaner(ctx, interval)
	}()

	return cancel, done
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}

	t.Fatal("condition was not met before timeout")
}

func TestGeneratePromoCode(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		want   *regexp.Regexp
	}{
		{name: "plain prefix", prefix: "TEST", want: testPromoCodeRe},
		{name: "lowercase and spaces", prefix: "  test  ", want: testPromoCodeRe},
		{name: "empty prefix", prefix: "", want: regexp.MustCompile(`^-[A-Z0-9]{8}$`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := generatePromoCode(tt.prefix)
			if err != nil {
				t.Fatalf("generatePromoCode() error = %v, want nil", err)
			}
			if !tt.want.MatchString(got) {
				t.Errorf("generatePromoCode(%q) = %q, want match %q", tt.prefix, got, tt.want.String())
			}
		})
	}
}
