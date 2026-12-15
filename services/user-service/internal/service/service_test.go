package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	userpb "drop-platform/pkg/pb/user"
)

type memStore struct {
	users map[string]*User
	next  int64
}

func (m *memStore) CreateUser(_ context.Context, email, hash string) (int64, error) {
	if _, ok := m.users[email]; ok {
		return 0, ErrEmailTaken
	}
	id := m.next
	m.next++
	m.users[email] = &User{ID: id, Email: email, PasswordHash: hash, Role: RoleUser}
	return id, nil
}

func (m *memStore) GetByEmail(_ context.Context, email string) (*User, error) {
	if u, ok := m.users[email]; ok {
		return u, nil
	}
	return nil, ErrNotFound
}

func (m *memStore) GetByID(_ context.Context, id int64) (*User, error) {
	for _, u := range m.users {
		if u.ID == id {
			return u, nil
		}
	}
	return nil, ErrNotFound
}

type memTokens struct {
	refresh map[string]int64
	revoked map[string]bool
	err     error
}

func (m *memTokens) SaveRefresh(_ context.Context, token string, id int64, _ time.Duration) error {
	m.refresh[token] = id
	return m.err
}

func (m *memTokens) TakeRefresh(_ context.Context, token string) (int64, error) {
	id, ok := m.refresh[token]
	if !ok {
		return 0, ErrInvalidToken
	}
	delete(m.refresh, token)
	return id, m.err
}

func (m *memTokens) Revoke(_ context.Context, id string, _ time.Duration) error {
	m.revoked[id] = true
	return m.err
}

func (m *memTokens) IsRevoked(_ context.Context, id string) (bool, error) {
	return m.revoked[id], m.err
}

func newSvc() (*Service, *memStore, *memTokens) {
	store := &memStore{users: map[string]*User{}, next: 1}
	tokens := &memTokens{refresh: map[string]int64{}, revoked: map[string]bool{}}
	s := New(store, tokens, "test-secret")
	s.bcryptCost = bcrypt.MinCost
	return s, store, tokens
}

func register(t *testing.T, s *Service, email string) (int64, Tokens) {
	t.Helper()
	id, tokens, err := s.Register(context.Background(), email, "secret123")
	if err != nil {
		t.Fatal(err)
	}
	return id, tokens
}

func TestLoginWithRole(t *testing.T) {
	s, store, _ := newSvc()
	ctx := context.Background()
	id, _ := register(t, s, " Admin@Example.com ")
	if store.users["admin@example.com"].PasswordHash == "secret123" {
		t.Fatal("password stored in plaintext")
	}
	store.users["admin@example.com"].Role = "admin"
	tokens, gotID, err := s.Login(ctx, "admin@example.com", "secret123")
	if err != nil || gotID != id || tokens.Refresh == "" {
		t.Fatalf("login: %v %v", err, gotID)
	}
	identity, err := s.ValidateToken(ctx, tokens.Access)
	if err != nil || identity.UserID != id || identity.Role != "admin" {
		t.Fatalf("validate: %v %+v", err, identity)
	}
}

func TestRegisterErrors(t *testing.T) {
	s, _, _ := newSvc()
	ctx := context.Background()
	for _, c := range []struct{ email, pass string }{{"bad", "secret123"}, {"a@b.co", "123"}} {
		if _, _, err := s.Register(ctx, c.email, c.pass); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%v: %v", c, err)
		}
	}
	register(t, s, "a@b.co")
	if _, _, err := s.Register(ctx, "a@b.co", "secret123"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("duplicate: %v", err)
	}
}

func TestLoginWrongPassword(t *testing.T) {
	s, _, _ := newSvc()
	ctx := context.Background()
	register(t, s, "a@b.co")
	for _, c := range []struct{ email, pass string }{{"a@b.co", "wrong"}, {"nobody@b.co", "secret123"}} {
		if _, _, err := s.Login(ctx, c.email, c.pass); !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("%v: %v", c, err)
		}
	}
}

func TestLogout(t *testing.T) {
	s, _, _ := newSvc()
	ctx := context.Background()
	_, tokens := register(t, s, "a@b.co")
	if err := s.Logout(ctx, tokens.Access, tokens.Refresh); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ValidateToken(ctx, tokens.Access); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("access after logout: %v", err)
	}
	if _, err := s.RefreshToken(ctx, tokens.Refresh); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("refresh after logout: %v", err)
	}
}

func TestLogoutForeignRefresh(t *testing.T) {
	s, _, _ := newSvc()
	_, first := register(t, s, "a@b.co")
	_, second := register(t, s, "c@d.co")
	if err := s.Logout(context.Background(), first.Access, second.Refresh); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("foreign refresh: %v", err)
	}
}

func TestRefresh(t *testing.T) {
	s, store, _ := newSvc()
	ctx := context.Background()
	_, tokens := register(t, s, "a@b.co")
	store.users["a@b.co"].Role = "admin"
	next, err := s.RefreshToken(ctx, tokens.Refresh)
	if err != nil || next.Refresh == tokens.Refresh {
		t.Fatalf("refresh: %v", err)
	}
	if identity, err := s.ValidateToken(ctx, next.Access); err != nil || identity.Role != "admin" {
		t.Fatalf("new role: %v %+v", err, identity)
	}
	if _, err := s.RefreshToken(ctx, tokens.Refresh); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("reuse: %v", err)
	}
}

func TestInvalidTokens(t *testing.T) {
	s, _, _ := newSvc()
	other := New(nil, nil, "other-secret")
	foreign, _ := other.issueAccess(42, RoleUser)
	claims := jwt.RegisteredClaims{ID: "x", Subject: "42", ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Hour))}
	expired, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(time.Hour))
	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	for name, token := range map[string]string{"foreign": foreign, "expired": expired, "none": none, "garbage": "abc"} {
		if _, err := s.ValidateToken(context.Background(), token); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestGRPC(t *testing.T) {
	s, _, tokens := newSvc()
	g := NewGRPCServer(s)
	ctx := context.Background()
	reg, err := g.Register(ctx, &userpb.RegisterRequest{Email: "a@b.co", Password: "secret123"})
	if err != nil {
		t.Fatal(err)
	}
	login, err := g.Login(ctx, &userpb.LoginRequest{Email: "a@b.co", Password: "secret123"})
	if err != nil {
		t.Fatal(err)
	}
	valid, err := g.ValidateToken(ctx, &userpb.ValidateTokenRequest{Token: login.Token})
	if err != nil || !valid.Valid || valid.Role != RoleUser {
		t.Fatalf("validate: %v %v", err, valid)
	}
	next, err := g.RefreshToken(ctx, &userpb.RefreshTokenRequest{RefreshToken: reg.RefreshToken})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Logout(ctx, &userpb.LogoutRequest{Token: next.Token, RefreshToken: next.RefreshToken}); err != nil {
		t.Fatal(err)
	}
	valid, err = g.ValidateToken(ctx, &userpb.ValidateTokenRequest{Token: next.Token})
	if err != nil || valid.Valid {
		t.Fatalf("after logout: %v %v", err, valid)
	}
	_, err = g.Login(ctx, &userpb.LoginRequest{Email: "a@b.co", Password: "wrong"})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("wrong password: %v", err)
	}
	tokens.err = errors.New("redis down")
	_, err = g.ValidateToken(ctx, &userpb.ValidateTokenRequest{Token: login.Token})
	if status.Code(err) != codes.Internal {
		t.Fatalf("redis down: %v", err)
	}
}
