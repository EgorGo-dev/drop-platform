package grpc

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "drop-platform/pkg/pb/drop"
	"drop-platform/services/drop-service/internal/repository"
	"drop-platform/services/drop-service/internal/service"
)

var errUnexpectedCall = errors.New("unexpected repository call")

type stubRepository struct {
	CreateDropFn                 func(ctx context.Context, title, description, codePrefix string, totalCount int32, tags []string, startsAt, endsAt *time.Time) (*repository.Drop, error)
	GetDropByIDFn                func(ctx context.Context, dropID int64) (*repository.Drop, error)
	ListDropsFn                  func(ctx context.Context, tag string) ([]repository.Drop, error)
	ClaimDropFn                  func(ctx context.Context, dropID, userID int64, fallbackPromoCode string) (*repository.Claim, error)
	GetUserClaimsFn              func(ctx context.Context, userID int64) ([]repository.Claim, error)
	UploadCustomCodesFn          func(ctx context.Context, dropID int64, codes []string) (int32, error)
	GetTagAnalyticsFn            func(ctx context.Context) ([]repository.TagStat, error)
	GetUserStatsFn               func(ctx context.Context, userID int64) (*repository.UserStats, error)
	ReserveDropFn                func(ctx context.Context, dropID, userID int64, fallbackPromoCode string, ttl time.Duration) (*repository.Reservation, error)
	ConfirmClaimFn               func(ctx context.Context, dropID, userID int64) (*repository.Claim, error)
	ReleaseExpiredReservationsFn func(ctx context.Context) (int64, error)
}

func (s *stubRepository) CreateDrop(ctx context.Context, title, description, codePrefix string, totalCount int32, tags []string, startsAt, endsAt *time.Time) (*repository.Drop, error) {
	if s.CreateDropFn == nil {
		return nil, errUnexpectedCall
	}

	return s.CreateDropFn(ctx, title, description, codePrefix, totalCount, tags, startsAt, endsAt)
}

func (s *stubRepository) GetDropByID(ctx context.Context, dropID int64) (*repository.Drop, error) {
	if s.GetDropByIDFn == nil {
		return nil, errUnexpectedCall
	}

	return s.GetDropByIDFn(ctx, dropID)
}

func (s *stubRepository) ListDrops(ctx context.Context, tag string) ([]repository.Drop, error) {
	if s.ListDropsFn == nil {
		return nil, errUnexpectedCall
	}

	return s.ListDropsFn(ctx, tag)
}

func (s *stubRepository) ClaimDrop(ctx context.Context, dropID, userID int64, fallbackPromoCode string) (*repository.Claim, error) {
	if s.ClaimDropFn == nil {
		return nil, errUnexpectedCall
	}

	return s.ClaimDropFn(ctx, dropID, userID, fallbackPromoCode)
}

func (s *stubRepository) GetUserClaims(ctx context.Context, userID int64) ([]repository.Claim, error) {
	if s.GetUserClaimsFn == nil {
		return nil, errUnexpectedCall
	}

	return s.GetUserClaimsFn(ctx, userID)
}

func (s *stubRepository) UploadCustomCodes(ctx context.Context, dropID int64, codes []string) (int32, error) {
	if s.UploadCustomCodesFn == nil {
		return 0, errUnexpectedCall
	}

	return s.UploadCustomCodesFn(ctx, dropID, codes)
}

func (s *stubRepository) GetTagAnalytics(ctx context.Context) ([]repository.TagStat, error) {
	if s.GetTagAnalyticsFn == nil {
		return nil, errUnexpectedCall
	}

	return s.GetTagAnalyticsFn(ctx)
}

func (s *stubRepository) GetUserStats(ctx context.Context, userID int64) (*repository.UserStats, error) {
	if s.GetUserStatsFn == nil {
		return nil, errUnexpectedCall
	}

	return s.GetUserStatsFn(ctx, userID)
}

func (s *stubRepository) ReserveDrop(ctx context.Context, dropID, userID int64, fallbackPromoCode string, ttl time.Duration) (*repository.Reservation, error) {
	if s.ReserveDropFn == nil {
		return nil, errUnexpectedCall
	}

	return s.ReserveDropFn(ctx, dropID, userID, fallbackPromoCode, ttl)
}

func (s *stubRepository) ConfirmClaim(ctx context.Context, dropID, userID int64) (*repository.Claim, error) {
	if s.ConfirmClaimFn == nil {
		return nil, errUnexpectedCall
	}

	return s.ConfirmClaimFn(ctx, dropID, userID)
}

func (s *stubRepository) ReleaseExpiredReservations(ctx context.Context) (int64, error) {
	if s.ReleaseExpiredReservationsFn == nil {
		return 0, errUnexpectedCall
	}

	return s.ReleaseExpiredReservationsFn(ctx)
}

type stubCache struct{}

func (stubCache) GetDrops(context.Context, string) ([]repository.Drop, bool, error) {
	return nil, false, nil
}

func (stubCache) SetDrops(context.Context, string, []repository.Drop, time.Duration) error {
	return nil
}

func (stubCache) InvalidateDrops(context.Context) error {
	return nil
}

func newTestServer(repo *stubRepository) *DropGRPCServer {
	return NewDropGRPCServer(service.NewDropService(repo, stubCache{}, nil))
}

func TestReserveDrop(t *testing.T) {
	expiresAt := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)

	t.Run("success", func(t *testing.T) {
		var gotTTL time.Duration

		repo := &stubRepository{
			GetDropByIDFn: func(_ context.Context, dropID int64) (*repository.Drop, error) {
				if dropID != 5 {
					t.Errorf("GetDropByID dropID = %d, want 5", dropID)
				}

				return &repository.Drop{ID: 5, CodePrefix: "TEST", RemainingCount: 1}, nil
			},
			ReserveDropFn: func(_ context.Context, dropID, userID int64, fallbackPromoCode string, ttl time.Duration) (*repository.Reservation, error) {
				gotTTL = ttl

				return &repository.Reservation{
					ID:        1,
					DropID:    dropID,
					UserID:    userID,
					PromoCode: "CUSTOM01",
					ExpiresAt: expiresAt,
				}, nil
			},
		}

		resp, err := newTestServer(repo).ReserveDrop(context.Background(), &pb.ReserveDropRequest{
			DropId:     5,
			UserId:     42,
			TtlSeconds: 90,
		})
		if err != nil {
			t.Fatalf("ReserveDrop() error = %v, want nil", err)
		}
		if resp.GetPromoCode() != "CUSTOM01" {
			t.Errorf("ReserveDrop() promo code = %q, want %q", resp.GetPromoCode(), "CUSTOM01")
		}
		if !resp.GetExpiresAt().AsTime().Equal(expiresAt) {
			t.Errorf("ReserveDrop() expires at = %v, want %v", resp.GetExpiresAt().AsTime(), expiresAt)
		}
		if gotTTL != 90*time.Second {
			t.Errorf("ReserveDrop() ttl = %v, want %v", gotTTL, 90*time.Second)
		}
	})

	t.Run("errors are mapped", func(t *testing.T) {
		tests := []struct {
			name    string
			dropID  int64
			userID  int64
			repo    *stubRepository
			wantErr codes.Code
		}{
			{
				name:    "invalid input",
				dropID:  0,
				userID:  42,
				repo:    &stubRepository{},
				wantErr: codes.InvalidArgument,
			},
			{
				name:   "drop not found",
				dropID: 404,
				userID: 42,
				repo: &stubRepository{
					GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
						return nil, pgx.ErrNoRows
					},
				},
				wantErr: codes.NotFound,
			},
			{
				name:   "drop not started",
				dropID: 5,
				userID: 42,
				repo: &stubRepository{
					GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
						startsAt := time.Now().Add(time.Hour)

						return &repository.Drop{ID: 5, CodePrefix: "TEST", StartsAt: &startsAt}, nil
					},
				},
				wantErr: codes.FailedPrecondition,
			},
			{
				name:   "already claimed",
				dropID: 5,
				userID: 42,
				repo: &stubRepository{
					GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
						return &repository.Drop{ID: 5, CodePrefix: "TEST"}, nil
					},
					ReserveDropFn: func(context.Context, int64, int64, string, time.Duration) (*repository.Reservation, error) {
						return nil, repository.ErrAlreadyClaimed
					},
				},
				wantErr: codes.AlreadyExists,
			},
			{
				name:   "out of stock",
				dropID: 5,
				userID: 42,
				repo: &stubRepository{
					GetDropByIDFn: func(context.Context, int64) (*repository.Drop, error) {
						return &repository.Drop{ID: 5, CodePrefix: "TEST", RemainingCount: 0}, nil
					},
					ReserveDropFn: func(context.Context, int64, int64, string, time.Duration) (*repository.Reservation, error) {
						return nil, repository.ErrOutOfStock
					},
				},
				wantErr: codes.ResourceExhausted,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				resp, err := newTestServer(tt.repo).ReserveDrop(context.Background(), &pb.ReserveDropRequest{
					DropId:     tt.dropID,
					UserId:     tt.userID,
					TtlSeconds: 60,
				})
				if resp != nil {
					t.Errorf("ReserveDrop() = %+v, want nil", resp)
				}
				assertStatusCode(t, err, tt.wantErr)
			})
		}
	})
}

func TestConfirmClaim(t *testing.T) {
	claimedAt := time.Date(2026, 4, 5, 6, 7, 8, 0, time.UTC)

	t.Run("success", func(t *testing.T) {
		repo := &stubRepository{
			ConfirmClaimFn: func(_ context.Context, dropID, userID int64) (*repository.Claim, error) {
				return &repository.Claim{
					ID:        1,
					DropID:    dropID,
					UserID:    userID,
					PromoCode: "CUSTOM01",
					ClaimedAt: claimedAt,
				}, nil
			},
		}

		resp, err := newTestServer(repo).ConfirmClaim(context.Background(), &pb.ConfirmClaimRequest{
			DropId: 5,
			UserId: 42,
		})
		if err != nil {
			t.Fatalf("ConfirmClaim() error = %v, want nil", err)
		}
		if resp.GetPromoCode() != "CUSTOM01" {
			t.Errorf("ConfirmClaim() promo code = %q, want %q", resp.GetPromoCode(), "CUSTOM01")
		}
		if !resp.GetClaimedAt().AsTime().Equal(claimedAt) {
			t.Errorf("ConfirmClaim() claimed at = %v, want %v", resp.GetClaimedAt().AsTime(), claimedAt)
		}
	})

	t.Run("reservation not found", func(t *testing.T) {
		repo := &stubRepository{
			ConfirmClaimFn: func(context.Context, int64, int64) (*repository.Claim, error) {
				return nil, pgx.ErrNoRows
			},
		}

		resp, err := newTestServer(repo).ConfirmClaim(context.Background(), &pb.ConfirmClaimRequest{
			DropId: 5,
			UserId: 42,
		})
		if resp != nil {
			t.Errorf("ConfirmClaim() = %+v, want nil", resp)
		}
		assertStatusCode(t, err, codes.NotFound)
	})
}

func TestMapError(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		wantErr codes.Code
	}{
		{name: "invalid input", err: service.ErrInvalidInput, wantErr: codes.InvalidArgument},
		{name: "already claimed", err: service.ErrAlreadyClaimed, wantErr: codes.AlreadyExists},
		{name: "already claimed wrapped", err: fmt.Errorf("reserve drop: %w", repository.ErrAlreadyClaimed), wantErr: codes.AlreadyExists},
		{name: "not found", err: pgx.ErrNoRows, wantErr: codes.NotFound},
		{name: "out of stock", err: repository.ErrOutOfStock, wantErr: codes.ResourceExhausted},
		{name: "drop not started", err: service.ErrDropNotStarted, wantErr: codes.FailedPrecondition},
		{name: "drop expired", err: service.ErrDropExpired, wantErr: codes.FailedPrecondition},
		{name: "unknown", err: errors.New("boom"), wantErr: codes.Internal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertStatusCode(t, mapError(tt.err), tt.wantErr)
		})
	}
}

func assertStatusCode(t *testing.T, err error, want codes.Code) {
	t.Helper()

	if err == nil {
		t.Fatalf("error = nil, want status code %v", want)
	}
	if got := status.Code(err); got != want {
		t.Fatalf("status code = %v, want %v (error: %v)", got, want, err)
	}
}
