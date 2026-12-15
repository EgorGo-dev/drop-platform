package grpc

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "drop-platform/pkg/pb/drop"
	"drop-platform/services/drop-service/internal/repository"
	"drop-platform/services/drop-service/internal/service"
)

var _ pb.DropServiceServer = (*DropGRPCServer)(nil)

type DropGRPCServer struct {
	pb.UnimplementedDropServiceServer
	svc *service.DropService
}

func NewDropGRPCServer(svc *service.DropService) *DropGRPCServer {
	return &DropGRPCServer{svc: svc}
}

func (s *DropGRPCServer) CreateDrop(ctx context.Context, req *pb.CreateDropRequest) (*pb.Drop, error) {
	drop, err := s.svc.CreateDrop(ctx, req.GetTitle(), req.GetDescription(), req.GetCodePrefix(), req.GetTotalCount(), req.GetTags(), toTime(req.GetStartsAt()), toTime(req.GetEndsAt()))
	if err != nil {
		return nil, mapError(err)
	}

	return toPBDrop(drop), nil
}

func (s *DropGRPCServer) ListDrops(ctx context.Context, req *pb.ListDropsRequest) (*pb.ListDropsResponse, error) {
	drops, err := s.svc.ListDrops(ctx, req.GetTag())
	if err != nil {
		return nil, mapError(err)
	}

	resp := &pb.ListDropsResponse{Drops: make([]*pb.Drop, 0, len(drops))}
	for i := range drops {
		resp.Drops = append(resp.Drops, toPBDrop(&drops[i]))
	}

	return resp, nil
}

func (s *DropGRPCServer) ClaimDrop(ctx context.Context, req *pb.ClaimDropRequest) (*pb.ClaimDropResponse, error) {
	claim, err := s.svc.ClaimDrop(ctx, req.GetDropId(), req.GetUserId())
	if err != nil {
		return nil, mapError(err)
	}

	return &pb.ClaimDropResponse{
		PromoCode: claim.PromoCode,
		ClaimedAt: timestamppb.New(claim.ClaimedAt),
	}, nil
}

func (s *DropGRPCServer) ReserveDrop(ctx context.Context, req *pb.ReserveDropRequest) (*pb.ReserveDropResponse, error) {
	reservation, err := s.svc.ReserveDrop(ctx, req.GetDropId(), req.GetUserId(), req.GetTtlSeconds())
	if err != nil {
		return nil, mapError(err)
	}

	return &pb.ReserveDropResponse{
		PromoCode: reservation.PromoCode,
		ExpiresAt: timestamppb.New(reservation.ExpiresAt),
	}, nil
}

func (s *DropGRPCServer) ConfirmClaim(ctx context.Context, req *pb.ConfirmClaimRequest) (*pb.ConfirmClaimResponse, error) {
	claim, err := s.svc.ConfirmClaim(ctx, req.GetDropId(), req.GetUserId())
	if err != nil {
		return nil, mapError(err)
	}

	return &pb.ConfirmClaimResponse{
		PromoCode: claim.PromoCode,
		ClaimedAt: timestamppb.New(claim.ClaimedAt),
	}, nil
}

func (s *DropGRPCServer) GetUserClaims(ctx context.Context, req *pb.GetUserClaimsRequest) (*pb.GetUserClaimsResponse, error) {
	claims, err := s.svc.GetUserClaims(ctx, req.GetUserId())
	if err != nil {
		return nil, mapError(err)
	}

	resp := &pb.GetUserClaimsResponse{Claims: make([]*pb.UserClaim, 0, len(claims))}
	for i := range claims {
		resp.Claims = append(resp.Claims, toPBUserClaim(&claims[i]))
	}

	return resp, nil
}

func (s *DropGRPCServer) UploadCustomCodes(ctx context.Context, req *pb.UploadCustomCodesRequest) (*pb.UploadCustomCodesResponse, error) {
	added, err := s.svc.UploadCustomCodes(ctx, req.GetDropId(), req.GetCodes())
	if err != nil {
		return nil, mapError(err)
	}

	return &pb.UploadCustomCodesResponse{AddedCount: added}, nil
}

func (s *DropGRPCServer) GetTagAnalytics(ctx context.Context, _ *pb.GetTagAnalyticsRequest) (*pb.GetTagAnalyticsResponse, error) {
	stats, err := s.svc.GetTagAnalytics(ctx)
	if err != nil {
		return nil, mapError(err)
	}

	return &pb.GetTagAnalyticsResponse{Stats: toPBTagStats(stats)}, nil
}

func (s *DropGRPCServer) GetUserStats(ctx context.Context, req *pb.GetUserStatsRequest) (*pb.GetUserStatsResponse, error) {
	stats, err := s.svc.GetUserStats(ctx, req.GetUserId())
	if err != nil {
		return nil, mapError(err)
	}

	return &pb.GetUserStatsResponse{
		TotalClaims:  stats.TotalClaims,
		FavoriteTags: toPBTagStats(stats.FavoriteTags),
	}, nil
}

func toPBDrop(d *repository.Drop) *pb.Drop {
	return &pb.Drop{
		Id:             d.ID,
		Title:          d.Title,
		Description:    d.Description,
		CodePrefix:     d.CodePrefix,
		TotalCount:     d.TotalCount,
		RemainingCount: d.RemainingCount,
		CreatedAt:      timestamppb.New(d.CreatedAt),
		Tags:           d.Tags,
		StartsAt:       toTimestamp(d.StartsAt),
		EndsAt:         toTimestamp(d.EndsAt),
	}
}

func toTime(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}

	t := ts.AsTime().UTC()

	return &t
}

func toTimestamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}

	return timestamppb.New(*t)
}

func toPBTagStats(stats []repository.TagStat) []*pb.TagStat {
	pbStats := make([]*pb.TagStat, 0, len(stats))
	for _, stat := range stats {
		pbStats = append(pbStats, &pb.TagStat{
			Tag:         stat.Tag,
			ClaimsCount: stat.ClaimsCount,
			DropsCount:  stat.DropsCount,
		})
	}

	return pbStats
}

func toPBUserClaim(c *repository.Claim) *pb.UserClaim {
	return &pb.UserClaim{
		Id:        c.ID,
		DropId:    c.DropID,
		UserId:    c.UserID,
		PromoCode: c.PromoCode,
		ClaimedAt: timestamppb.New(c.ClaimedAt),
	}
}

func mapError(err error) error {
	switch {
	case errors.Is(err, service.ErrInvalidInput):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, repository.ErrAlreadyClaimed):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, pgx.ErrNoRows):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, repository.ErrOutOfStock):
		return status.Error(codes.ResourceExhausted, err.Error())
	case errors.Is(err, service.ErrDropNotStarted), errors.Is(err, service.ErrDropExpired):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}
