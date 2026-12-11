package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrOutOfStock     = errors.New("drop is out of stock")
	ErrAlreadyClaimed = errors.New("drop already claimed")
)

type Drop struct {
	ID             int64      `json:"id"`
	Title          string     `json:"title"`
	Description    string     `json:"description"`
	CodePrefix     string     `json:"code_prefix"`
	TotalCount     int32      `json:"total_count"`
	RemainingCount int32      `json:"remaining_count"`
	CreatedAt      time.Time  `json:"created_at"`
	Tags           []string   `json:"tags"`
	StartsAt       *time.Time `json:"starts_at"`
	EndsAt         *time.Time `json:"ends_at"`
}

type Claim struct {
	ID        int64     `json:"id"`
	DropID    int64     `json:"drop_id"`
	UserID    int64     `json:"user_id"`
	PromoCode string    `json:"promo_code"`
	ClaimedAt time.Time `json:"claimed_at"`
}

type Reservation struct {
	ID        int64     `json:"id"`
	DropID    int64     `json:"drop_id"`
	UserID    int64     `json:"user_id"`
	PromoCode string    `json:"promo_code"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type TagStat struct {
	Tag         string `json:"tag"`
	ClaimsCount int64  `json:"claims_count"`
	DropsCount  int64  `json:"drops_count"`
}

type UserStats struct {
	TotalClaims  int64     `json:"total_claims"`
	FavoriteTags []TagStat `json:"favorite_tags"`
}

type DropRepository struct {
	db *pgxpool.Pool
}

func NewDropRepository(db *pgxpool.Pool) *DropRepository {
	return &DropRepository{db: db}
}

func (r *DropRepository) CreateDrop(ctx context.Context, title, description, codePrefix string, totalCount int32, tags []string, startsAt, endsAt *time.Time) (*Drop, error) {
	if tags == nil {
		tags = []string{}
	}

	const query = `
		INSERT INTO drops (title, description, code_prefix, total_count, remaining_count, tags, starts_at, ends_at)
		VALUES ($1, $2, $3, $4, $4, $5, $6, $7)
		RETURNING id, title, COALESCE(description, ''), code_prefix, total_count, remaining_count, created_at, tags, starts_at, ends_at`

	var d Drop
	err := r.db.QueryRow(ctx, query, title, description, codePrefix, totalCount, tags, startsAt, endsAt).
		Scan(&d.ID, &d.Title, &d.Description, &d.CodePrefix, &d.TotalCount, &d.RemainingCount, &d.CreatedAt, &d.Tags, &d.StartsAt, &d.EndsAt)
	if err != nil {
		return nil, fmt.Errorf("create drop: %w", err)
	}

	return &d, nil
}

func (r *DropRepository) ListDrops(ctx context.Context, tag string) ([]Drop, error) {
	const baseQuery = `
		SELECT id, title, COALESCE(description, ''), code_prefix, total_count, remaining_count, created_at, tags, starts_at, ends_at
		FROM drops`

	query := baseQuery + `
		ORDER BY id DESC`
	var args []any
	if tag != "" {
		query = baseQuery + `
		WHERE $1 = ANY(tags)
		ORDER BY id DESC`
		args = append(args, tag)
	}

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list drops: %w", err)
	}
	defer rows.Close()

	drops := make([]Drop, 0)
	for rows.Next() {
		var d Drop
		if err := rows.Scan(&d.ID, &d.Title, &d.Description, &d.CodePrefix, &d.TotalCount, &d.RemainingCount, &d.CreatedAt, &d.Tags, &d.StartsAt, &d.EndsAt); err != nil {
			return nil, fmt.Errorf("scan drop: %w", err)
		}
		drops = append(drops, d)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate drops: %w", err)
	}

	return drops, nil
}

func (r *DropRepository) GetDropByID(ctx context.Context, dropID int64) (*Drop, error) {
	const query = `
		SELECT id, title, COALESCE(description, ''), code_prefix, total_count, remaining_count, created_at, tags, starts_at, ends_at
		FROM drops
		WHERE id = $1`

	var d Drop
	err := r.db.QueryRow(ctx, query, dropID).
		Scan(&d.ID, &d.Title, &d.Description, &d.CodePrefix, &d.TotalCount, &d.RemainingCount, &d.CreatedAt, &d.Tags, &d.StartsAt, &d.EndsAt)
	if err != nil {
		return nil, fmt.Errorf("get drop by id: %w", err)
	}

	return &d, nil
}

func (r *DropRepository) ClaimDrop(ctx context.Context, dropID, userID int64, fallbackPromoCode string) (*Claim, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	existing, err := claimByDropAndUser(ctx, tx, dropID, userID)
	switch {
	case err == nil:
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			return nil, fmt.Errorf("rollback transaction: %w", rbErr)
		}
		return existing, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, fmt.Errorf("select existing claim: %w", err)
	}

	promoCode, err := reserveCustomPromoCode(ctx, tx, dropID, fallbackPromoCode)
	if err != nil {
		return nil, err
	}

	const decrementQuery = `
		UPDATE drops
		SET remaining_count = remaining_count - 1
		WHERE id = $1 AND remaining_count > 0
		RETURNING id`

	var updatedID int64
	err = tx.QueryRow(ctx, decrementQuery, dropID).Scan(&updatedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOutOfStock
	}
	if err != nil {
		return nil, fmt.Errorf("decrement remaining count: %w", err)
	}

	const insertQuery = `
		INSERT INTO claims (drop_id, user_id, promo_code)
		VALUES ($1, $2, $3)
		RETURNING id, claimed_at`

	c := Claim{DropID: dropID, UserID: userID, PromoCode: promoCode}
	err = tx.QueryRow(ctx, insertQuery, c.DropID, c.UserID, c.PromoCode).Scan(&c.ID, &c.ClaimedAt)
	if err != nil {
		return nil, fmt.Errorf("insert claim: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit transaction: %w", err)
	}

	return &c, nil
}

func (r *DropRepository) ReserveDrop(ctx context.Context, dropID, userID int64, fallback string, ttl time.Duration) (*Reservation, error) {
	expiresAt := time.Now().UTC().Add(ttl)

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := claimByDropAndUser(ctx, tx, dropID, userID); err == nil {
		return nil, ErrAlreadyClaimed
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("select existing claim: %w", err)
	}

	reservation, err := activeReservation(ctx, tx, dropID, userID)
	switch {
	case err == nil:
		if err := tx.Commit(ctx); err != nil {
			return nil, fmt.Errorf("commit transaction: %w", err)
		}
		return reservation, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, fmt.Errorf("select active reservation: %w", err)
	}

	if err := releaseExpiredReservation(ctx, tx, dropID, userID); err != nil {
		return nil, err
	}

	const decrementQuery = `
		UPDATE drops
		SET remaining_count = remaining_count - 1
		WHERE id = $1 AND remaining_count > 0
		RETURNING id`

	var updatedID int64
	err = tx.QueryRow(ctx, decrementQuery, dropID).Scan(&updatedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrOutOfStock
	}
	if err != nil {
		return nil, fmt.Errorf("decrement remaining count: %w", err)
	}

	promoCode, err := reserveCustomPromoCode(ctx, tx, dropID, fallback)
	if err != nil {
		return nil, err
	}

	const insertQuery = `
		INSERT INTO reservations (drop_id, user_id, promo_code, expires_at)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at`

	res := Reservation{DropID: dropID, UserID: userID, PromoCode: promoCode, ExpiresAt: expiresAt}
	if err := tx.QueryRow(ctx, insertQuery, dropID, userID, promoCode, expiresAt).Scan(&res.ID, &res.CreatedAt); err != nil {
		return nil, fmt.Errorf("insert reservation: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit transaction: %w", err)
	}

	return &res, nil
}

func (r *DropRepository) ConfirmClaim(ctx context.Context, dropID, userID int64) (*Claim, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const selectQuery = `
		SELECT promo_code
		FROM reservations
		WHERE drop_id = $1 AND user_id = $2 AND expires_at > NOW()
		FOR UPDATE`

	var promoCode string
	if err := tx.QueryRow(ctx, selectQuery, dropID, userID).Scan(&promoCode); err != nil {
		return nil, err
	}

	const deleteQuery = `DELETE FROM reservations WHERE drop_id = $1 AND user_id = $2`
	if _, err := tx.Exec(ctx, deleteQuery, dropID, userID); err != nil {
		return nil, fmt.Errorf("delete reservation: %w", err)
	}

	const insertQuery = `
		INSERT INTO claims (drop_id, user_id, promo_code)
		VALUES ($1, $2, $3)
		RETURNING id, claimed_at`

	c := Claim{DropID: dropID, UserID: userID, PromoCode: promoCode}
	if err := tx.QueryRow(ctx, insertQuery, dropID, userID, promoCode).Scan(&c.ID, &c.ClaimedAt); err != nil {
		return nil, fmt.Errorf("insert claim: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit transaction: %w", err)
	}

	return &c, nil
}

func (r *DropRepository) ReleaseExpiredReservations(ctx context.Context) (int64, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const deleteQuery = `DELETE FROM reservations WHERE expires_at <= NOW() RETURNING drop_id, promo_code`

	rows, err := tx.Query(ctx, deleteQuery)
	if err != nil {
		return 0, fmt.Errorf("delete expired reservations: %w", err)
	}

	type released struct {
		dropID    int64
		promoCode string
	}

	releasedRows := make([]released, 0)
	for rows.Next() {
		var row released
		if err := rows.Scan(&row.dropID, &row.promoCode); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan expired reservation: %w", err)
		}
		releasedRows = append(releasedRows, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, fmt.Errorf("iterate expired reservations: %w", err)
	}
	rows.Close()

	for _, row := range releasedRows {
		if _, err := tx.Exec(ctx, `UPDATE drops SET remaining_count = remaining_count + 1 WHERE id = $1`, row.dropID); err != nil {
			return 0, fmt.Errorf("restore remaining count: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE custom_promo_codes SET is_used = FALSE WHERE code = $1`, row.promoCode); err != nil {
			return 0, fmt.Errorf("release custom promo code: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit transaction: %w", err)
	}

	return int64(len(releasedRows)), nil
}

func (r *DropRepository) GetUserClaims(ctx context.Context, userID int64) ([]Claim, error) {
	const query = `
		SELECT id, drop_id, user_id, promo_code, claimed_at
		FROM claims
		WHERE user_id = $1
		ORDER BY id DESC`

	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list user claims: %w", err)
	}
	defer rows.Close()

	claims := make([]Claim, 0)
	for rows.Next() {
		var c Claim
		if err := rows.Scan(&c.ID, &c.DropID, &c.UserID, &c.PromoCode, &c.ClaimedAt); err != nil {
			return nil, fmt.Errorf("scan claim: %w", err)
		}
		claims = append(claims, c)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate claims: %w", err)
	}

	return claims, nil
}

func (r *DropRepository) UploadCustomCodes(ctx context.Context, dropID int64, codes []string) (int32, error) {
	const existsQuery = `SELECT id FROM drops WHERE id = $1`

	var id int64
	if err := r.db.QueryRow(ctx, existsQuery, dropID).Scan(&id); err != nil {
		return 0, fmt.Errorf("check drop existence: %w", err)
	}

	const insertQuery = `
		INSERT INTO custom_promo_codes (drop_id, code)
		SELECT $1, unnest($2::text[])
		ON CONFLICT (code) DO NOTHING`

	tag, err := r.db.Exec(ctx, insertQuery, dropID, codes)
	if err != nil {
		return 0, fmt.Errorf("upload custom codes: %w", err)
	}

	return int32(tag.RowsAffected()), nil
}

func (r *DropRepository) GetTagAnalytics(ctx context.Context) ([]TagStat, error) {
	const query = `
		SELECT tag, COUNT(DISTINCT d.id) AS drops_count, COUNT(c.id) AS claims_count
		FROM drops d
		CROSS JOIN LATERAL unnest(d.tags) AS tag
		LEFT JOIN claims c ON c.drop_id = d.id
		GROUP BY tag
		ORDER BY claims_count DESC, tag ASC`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("tag analytics: %w", err)
	}
	defer rows.Close()

	stats := make([]TagStat, 0)
	for rows.Next() {
		var s TagStat
		if err := rows.Scan(&s.Tag, &s.DropsCount, &s.ClaimsCount); err != nil {
			return nil, fmt.Errorf("scan tag stat: %w", err)
		}
		stats = append(stats, s)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tag stats: %w", err)
	}

	return stats, nil
}

func (r *DropRepository) GetUserStats(ctx context.Context, userID int64) (*UserStats, error) {
	const totalQuery = `SELECT COUNT(*) FROM claims WHERE user_id = $1`

	var total int64
	if err := r.db.QueryRow(ctx, totalQuery, userID).Scan(&total); err != nil {
		return nil, fmt.Errorf("count user claims: %w", err)
	}

	const favoritesQuery = `
		SELECT tag, COUNT(c.id) AS claims_count, COUNT(DISTINCT d.id) AS drops_count
		FROM claims c
		JOIN drops d ON c.drop_id = d.id
		CROSS JOIN LATERAL unnest(d.tags) AS tag
		WHERE c.user_id = $1
		GROUP BY tag
		ORDER BY claims_count DESC, tag ASC
		LIMIT 5`

	rows, err := r.db.Query(ctx, favoritesQuery, userID)
	if err != nil {
		return nil, fmt.Errorf("user favorite tags: %w", err)
	}
	defer rows.Close()

	favorites := make([]TagStat, 0)
	for rows.Next() {
		var s TagStat
		if err := rows.Scan(&s.Tag, &s.ClaimsCount, &s.DropsCount); err != nil {
			return nil, fmt.Errorf("scan favorite tag: %w", err)
		}
		favorites = append(favorites, s)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate favorite tags: %w", err)
	}

	return &UserStats{TotalClaims: total, FavoriteTags: favorites}, nil
}

func reserveCustomPromoCode(ctx context.Context, tx pgx.Tx, dropID int64, fallbackPromoCode string) (string, error) {
	const query = `
		SELECT id, code
		FROM custom_promo_codes
		WHERE drop_id = $1 AND is_used = FALSE
		ORDER BY id
		LIMIT 1
		FOR UPDATE SKIP LOCKED`

	var (
		codeID int64
		code   string
	)
	err := tx.QueryRow(ctx, query, dropID).Scan(&codeID, &code)
	if errors.Is(err, pgx.ErrNoRows) {
		return fallbackPromoCode, nil
	}
	if err != nil {
		return "", fmt.Errorf("select custom promo code: %w", err)
	}

	const updateQuery = `UPDATE custom_promo_codes SET is_used = TRUE WHERE id = $1`
	if _, err := tx.Exec(ctx, updateQuery, codeID); err != nil {
		return "", fmt.Errorf("mark custom promo code as used: %w", err)
	}

	return code, nil
}

func claimByDropAndUser(ctx context.Context, tx pgx.Tx, dropID, userID int64) (*Claim, error) {
	const query = `
		SELECT id, drop_id, user_id, promo_code, claimed_at
		FROM claims
		WHERE drop_id = $1 AND user_id = $2`

	var c Claim
	err := tx.QueryRow(ctx, query, dropID, userID).
		Scan(&c.ID, &c.DropID, &c.UserID, &c.PromoCode, &c.ClaimedAt)
	if err != nil {
		return nil, err
	}

	return &c, nil
}

func activeReservation(ctx context.Context, tx pgx.Tx, dropID, userID int64) (*Reservation, error) {
	const query = `
		SELECT id, drop_id, user_id, promo_code, expires_at, created_at
		FROM reservations
		WHERE drop_id = $1 AND user_id = $2 AND expires_at > NOW()
		FOR UPDATE`

	var res Reservation
	err := tx.QueryRow(ctx, query, dropID, userID).
		Scan(&res.ID, &res.DropID, &res.UserID, &res.PromoCode, &res.ExpiresAt, &res.CreatedAt)
	if err != nil {
		return nil, err
	}

	return &res, nil
}

func releaseExpiredReservation(ctx context.Context, tx pgx.Tx, dropID, userID int64) error {
	const query = `DELETE FROM reservations WHERE drop_id = $1 AND user_id = $2 RETURNING promo_code`

	var promoCode string
	err := tx.QueryRow(ctx, query, dropID, userID).Scan(&promoCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("delete expired reservation: %w", err)
	}

	if _, err := tx.Exec(ctx, `UPDATE drops SET remaining_count = remaining_count + 1 WHERE id = $1`, dropID); err != nil {
		return fmt.Errorf("restore remaining count: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE custom_promo_codes SET is_used = FALSE WHERE code = $1`, promoCode); err != nil {
		return fmt.Errorf("release custom promo code: %w", err)
	}

	return nil
}
