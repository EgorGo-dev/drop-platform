package service

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	userpb "drop-platform/pkg/pb/user"
)

type GRPCServer struct {
	userpb.UnimplementedUserServiceServer
	svc *Service
}

func NewGRPCServer(svc *Service) *GRPCServer { return &GRPCServer{svc: svc} }

func (g *GRPCServer) Register(ctx context.Context, r *userpb.RegisterRequest) (*userpb.RegisterResponse, error) {
	id, tokens, err := g.svc.Register(ctx, r.GetEmail(), r.GetPassword())
	if err != nil {
		return nil, toStatus(err)
	}
	return &userpb.RegisterResponse{UserId: id, Token: tokens.Access, RefreshToken: tokens.Refresh}, nil
}

func (g *GRPCServer) Login(ctx context.Context, r *userpb.LoginRequest) (*userpb.LoginResponse, error) {
	tokens, id, err := g.svc.Login(ctx, r.GetEmail(), r.GetPassword())
	if err != nil {
		return nil, toStatus(err)
	}
	return &userpb.LoginResponse{Token: tokens.Access, UserId: id, RefreshToken: tokens.Refresh}, nil
}

func (g *GRPCServer) ValidateToken(ctx context.Context, r *userpb.ValidateTokenRequest) (*userpb.ValidateTokenResponse, error) {
	identity, err := g.svc.ValidateToken(ctx, r.GetToken())
	if errors.Is(err, ErrInvalidToken) {
		return &userpb.ValidateTokenResponse{Valid: false}, nil
	}
	if err != nil {
		return nil, toStatus(err)
	}
	return &userpb.ValidateTokenResponse{Valid: true, UserId: identity.UserID, Role: identity.Role}, nil
}

func (g *GRPCServer) RefreshToken(ctx context.Context, r *userpb.RefreshTokenRequest) (*userpb.RefreshTokenResponse, error) {
	tokens, err := g.svc.RefreshToken(ctx, r.GetRefreshToken())
	if err != nil {
		return nil, toStatus(err)
	}
	return &userpb.RefreshTokenResponse{Token: tokens.Access, RefreshToken: tokens.Refresh}, nil
}

func (g *GRPCServer) Logout(ctx context.Context, r *userpb.LogoutRequest) (*userpb.LogoutResponse, error) {
	if err := g.svc.Logout(ctx, r.GetToken(), r.GetRefreshToken()); err != nil {
		return nil, toStatus(err)
	}
	return &userpb.LogoutResponse{}, nil
}

func toStatus(err error) error {
	switch {
	case errors.Is(err, ErrInvalidInput):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, ErrEmailTaken):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, ErrInvalidCredentials), errors.Is(err, ErrInvalidToken):
		return status.Error(codes.Unauthenticated, err.Error())
	default:
		return status.Error(codes.Internal, "internal error")
	}
}
