package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrEmailTaken         = errors.New("email already registered")
	ErrNotFound           = errors.New("user not found")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidInput       = errors.New("invalid email or password format")
	ErrInvalidToken       = errors.New("invalid token")
)

const RoleUser = "user"

const (
	minPasswordLen = 6
	maxPasswordLen = 72
)

type User struct {
	ID           int64
	Email        string
	PasswordHash string
	Role         string
}

type Store interface {
	CreateUser(ctx context.Context, email, passwordHash string) (int64, error)
	GetByEmail(ctx context.Context, email string) (*User, error)
	GetByID(ctx context.Context, id int64) (*User, error)
}

type TokenStore interface {
	SaveRefresh(ctx context.Context, token string, userID int64, ttl time.Duration) error
	TakeRefresh(ctx context.Context, token string) (int64, error)
	Revoke(ctx context.Context, tokenID string, ttl time.Duration) error
	IsRevoked(ctx context.Context, tokenID string) (bool, error)
}

type Tokens struct {
	Access  string
	Refresh string
}

type Claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

type Identity struct {
	UserID int64
	Role   string
}

type Service struct {
	store      Store
	tokens     TokenStore
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	bcryptCost int
}

func New(store Store, tokens TokenStore, jwtSecret string) *Service {
	return &Service{
		store:      store,
		tokens:     tokens,
		secret:     []byte(jwtSecret),
		accessTTL:  15 * time.Minute,
		refreshTTL: 7 * 24 * time.Hour,
		bcryptCost: bcrypt.DefaultCost,
	}
}

func (s *Service) Register(ctx context.Context, email, password string) (int64, Tokens, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if _, err := mail.ParseAddress(email); err != nil || len(password) < minPasswordLen || len(password) > maxPasswordLen {
		return 0, Tokens{}, ErrInvalidInput
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.bcryptCost)
	if err != nil {
		return 0, Tokens{}, fmt.Errorf("hash password: %w", err)
	}
	id, err := s.store.CreateUser(ctx, email, string(hash))
	if err != nil {
		return 0, Tokens{}, err
	}
	tokens, err := s.issueTokens(ctx, id, RoleUser)
	return id, tokens, err
}

func (s *Service) Login(ctx context.Context, email, password string) (Tokens, int64, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	u, err := s.store.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Tokens{}, 0, ErrInvalidCredentials
		}
		return Tokens{}, 0, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return Tokens{}, 0, ErrInvalidCredentials
	}
	tokens, err := s.issueTokens(ctx, u.ID, u.Role)
	return tokens, u.ID, err
}

func (s *Service) ValidateToken(ctx context.Context, token string) (Identity, error) {
	claims, id, err := s.parse(token)
	if err != nil {
		return Identity{}, err
	}
	revoked, err := s.tokens.IsRevoked(ctx, claims.ID)
	if err != nil {
		return Identity{}, fmt.Errorf("check blacklist: %w", err)
	}
	if revoked {
		return Identity{}, ErrInvalidToken
	}
	return Identity{UserID: id, Role: claims.Role}, nil
}

func (s *Service) RefreshToken(ctx context.Context, refresh string) (Tokens, error) {
	if refresh == "" {
		return Tokens{}, ErrInvalidToken
	}
	userID, err := s.tokens.TakeRefresh(ctx, refresh)
	if err != nil {
		return Tokens{}, err
	}
	u, err := s.store.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Tokens{}, ErrInvalidToken
		}
		return Tokens{}, err
	}
	return s.issueTokens(ctx, u.ID, u.Role)
}

func (s *Service) Logout(ctx context.Context, access, refresh string) error {
	claims, id, err := s.parse(access)
	if err != nil {
		return err
	}
	if ttl := time.Until(claims.ExpiresAt.Time); ttl > 0 {
		if err := s.tokens.Revoke(ctx, claims.ID, ttl); err != nil {
			return fmt.Errorf("revoke token: %w", err)
		}
	}
	if refresh == "" {
		return nil
	}
	owner, err := s.tokens.TakeRefresh(ctx, refresh)
	if errors.Is(err, ErrInvalidToken) {
		return nil
	}
	if err != nil {
		return err
	}
	if owner != id {
		return ErrInvalidToken
	}
	return nil
}

func (s *Service) parse(token string) (*Claims, int64, error) {
	claims := &Claims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil || !parsed.Valid || claims.ID == "" {
		return nil, 0, ErrInvalidToken
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil {
		return nil, 0, ErrInvalidToken
	}
	return claims, id, nil
}

func (s *Service) issueTokens(ctx context.Context, userID int64, role string) (Tokens, error) {
	access, err := s.issueAccess(userID, role)
	if err != nil {
		return Tokens{}, err
	}
	refresh, err := randomHex(32)
	if err != nil {
		return Tokens{}, err
	}
	if err := s.tokens.SaveRefresh(ctx, refresh, userID, s.refreshTTL); err != nil {
		return Tokens{}, fmt.Errorf("save refresh token: %w", err)
	}
	return Tokens{Access: access, Refresh: refresh}, nil
}

func (s *Service) issueAccess(userID int64, role string) (string, error) {
	jti, err := randomHex(16)
	if err != nil {
		return "", err
	}
	now := time.Now()
	claims := Claims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        jti,
			Subject:   strconv.FormatInt(userID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.accessTTL)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random: %w", err)
	}
	return hex.EncodeToString(b), nil
}
