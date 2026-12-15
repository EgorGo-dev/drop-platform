package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"drop-platform/services/user-service/internal/service"
)

type Postgres struct{ pool *pgxpool.Pool }

func NewPostgres(pool *pgxpool.Pool) *Postgres { return &Postgres{pool: pool} }

func (p *Postgres) CreateUser(ctx context.Context, email, passwordHash string) (int64, error) {
	var id int64
	err := p.pool.QueryRow(ctx,
		`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id`, email, passwordHash).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return 0, service.ErrEmailTaken
	}
	return id, err
}

func (p *Postgres) GetByEmail(ctx context.Context, email string) (*service.User, error) {
	return p.getUser(ctx, `SELECT id, email, password_hash, role FROM users WHERE email = $1`, email)
}

func (p *Postgres) GetByID(ctx context.Context, id int64) (*service.User, error) {
	return p.getUser(ctx, `SELECT id, email, password_hash, role FROM users WHERE id = $1`, id)
}

func (p *Postgres) getUser(ctx context.Context, query string, arg any) (*service.User, error) {
	u := &service.User{}
	err := p.pool.QueryRow(ctx, query, arg).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, service.ErrNotFound
	}
	return u, err
}
