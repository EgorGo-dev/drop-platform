package gateway

import (
	"context"
	droppb "drop-platform/pkg/pb/drop"
	"net/http"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	userpb "drop-platform/pkg/pb/user"
)

type authInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type createDropInput struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	CodePrefix  string   `json:"code_prefix"`
	TotalCount  int32    `json:"total_count"`
	Tags        []string `json:"tags"`
	StartsAt    string   `json:"starts_at"`
	EndsAt      string   `json:"ends_at"`
}

type reserveInput struct {
	TTLSeconds int32 `json:"ttl_seconds"`
}

type uploadCodesInput struct {
	Codes []string `json:"codes"`
}

type authView struct {
	UserID int64  `json:"user_id"`
	Token  string `json:"token"`
}

type dropView struct {
	ID             int64    `json:"id"`
	Title          string   `json:"title"`
	Description    string   `json:"description"`
	CodePrefix     string   `json:"code_prefix"`
	TotalCount     int32    `json:"total_count"`
	RemainingCount int32    `json:"remaining_count"`
	Tags           []string `json:"tags"`
	CreatedAt      string   `json:"created_at,omitempty"`
	StartsAt       *string  `json:"starts_at,omitempty"`
	EndsAt         *string  `json:"ends_at,omitempty"`
}

type claimView struct {
	ID        int64  `json:"claim_id"`
	DropID    int64  `json:"drop_id"`
	UserID    int64  `json:"user_id"`
	PromoCode string `json:"promo_code"`
	ClaimedAt string `json:"claimed_at,omitempty"`
}

type reserveView struct {
	DropID    int64  `json:"drop_id"`
	UserID    int64  `json:"user_id"`
	PromoCode string `json:"promo_code"`
	ExpiresAt string `json:"expires_at,omitempty"`
}

type tagStatView struct {
	Tag         string `json:"tag"`
	ClaimsCount int64  `json:"claims_count"`
	DropsCount  int64  `json:"drops_count"`
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var in authInput
	if !decodeJSON(w, r, &in) {
		return
	}
	var resp *userpb.RegisterResponse
	err := s.invoker.Do(r.Context(), "user.Register", func(ctx context.Context) error {
		var callErr error
		resp, callErr = s.users.Register(ctx, &userpb.RegisterRequest{
			Email:    in.Email,
			Password: in.Password,
		})
		return callErr
	})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, authView{UserID: resp.GetUserId(), Token: resp.GetToken()})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in authInput
	if !decodeJSON(w, r, &in) {
		return
	}
	var resp *userpb.LoginResponse
	err := s.invoker.Do(r.Context(), "user.Login", func(ctx context.Context) error {
		var callErr error
		resp, callErr = s.users.Login(ctx, &userpb.LoginRequest{
			Email:    in.Email,
			Password: in.Password,
		})
		return callErr
	})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, authView{UserID: resp.GetUserId(), Token: resp.GetToken()})
}

func (s *Server) handleListDrops(w http.ResponseWriter, r *http.Request) {
	tag := r.URL.Query().Get("tag")

	var resp *droppb.ListDropsResponse
	err := s.invoker.Do(r.Context(), "drop.ListDrops", func(ctx context.Context) error {
		var callErr error
		resp, callErr = s.drops.ListDrops(ctx, &droppb.ListDropsRequest{Tag: tag})
		return callErr
	})
	if err != nil {
		writeGRPCError(w, err)
		return
	}

	views := make([]dropView, 0, len(resp.GetDrops()))
	for _, d := range resp.GetDrops() {
		views = append(views, toDropView(d))
	}
	writeJSON(w, http.StatusOK, map[string]any{"drops": views})
}

func (s *Server) handleCreateDrop(w http.ResponseWriter, r *http.Request) {
	var in createDropInput
	if !decodeJSON(w, r, &in) {
		return
	}
	req := &droppb.CreateDropRequest{
		Title:       in.Title,
		Description: in.Description,
		CodePrefix:  in.CodePrefix,
		TotalCount:  in.TotalCount,
		Tags:        in.Tags,
	}
	if in.StartsAt != "" {
		t, err := time.Parse(time.RFC3339, in.StartsAt)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_argument", "starts_at должен быть в формате RFC3339")
			return
		}
		req.StartsAt = timestamppb.New(t)
	}
	if in.EndsAt != "" {
		t, err := time.Parse(time.RFC3339, in.EndsAt)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_argument", "ends_at должен быть в формате RFC3339")
			return
		}
		req.EndsAt = timestamppb.New(t)
	}

	var resp *droppb.Drop
	err := s.invoker.Do(r.Context(), "drop.CreateDrop", func(ctx context.Context) error {
		var callErr error
		resp, callErr = s.drops.CreateDrop(ctx, req)
		return callErr
	})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toDropView(resp))
}

// POST /api/v1/drops/{id}/claim — прямой клейм.
// ClaimDropResponse: promo_code + claimed_at.
func (s *Server) handleClaim(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "нет пользователя в контексте")
		return
	}
	dropID, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_argument", "id акции должен быть числом")
		return
	}

	var resp *droppb.ClaimDropResponse
	err = s.invoker.Do(r.Context(), "drop.ClaimDrop", func(ctx context.Context) error {
		var callErr error
		resp, callErr = s.drops.ClaimDrop(ctx, &droppb.ClaimDropRequest{
			DropId: dropID,
			UserId: userID,
		})
		return callErr
	})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, claimView{
		DropID:    dropID,
		UserID:    userID,
		PromoCode: resp.GetPromoCode(),
		ClaimedAt: formatTS(resp.GetClaimedAt()),
	})
}

// POST /api/v1/drops/{id}/reserve — забронировать промокод на TTL.
func (s *Server) handleReserve(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "нет пользователя в контексте")
		return
	}
	dropID, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_argument", "id акции должен быть числом")
		return
	}

	var in reserveInput
	if !decodeOptionalJSON(w, r, &in) {
		return
	}

	var resp *droppb.ReserveDropResponse
	err = s.invoker.Do(r.Context(), "drop.ReserveDrop", func(ctx context.Context) error {
		var callErr error
		resp, callErr = s.drops.ReserveDrop(ctx, &droppb.ReserveDropRequest{
			DropId:     dropID,
			UserId:     userID,
			TtlSeconds: in.TTLSeconds,
		})
		return callErr
	})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, reserveView{
		DropID:    dropID,
		UserID:    userID,
		PromoCode: resp.GetPromoCode(),
		ExpiresAt: formatTS(resp.GetExpiresAt()),
	})
}

// POST /api/v1/drops/{id}/confirm — подтвердить бронь.
func (s *Server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "нет пользователя в контексте")
		return
	}
	dropID, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_argument", "id акции должен быть числом")
		return
	}

	var resp *droppb.ConfirmClaimResponse
	err = s.invoker.Do(r.Context(), "drop.ConfirmClaim", func(ctx context.Context) error {
		var callErr error
		resp, callErr = s.drops.ConfirmClaim(ctx, &droppb.ConfirmClaimRequest{
			DropId: dropID,
			UserId: userID,
		})
		return callErr
	})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, claimView{
		DropID:    dropID,
		UserID:    userID,
		PromoCode: resp.GetPromoCode(),
		ClaimedAt: formatTS(resp.GetClaimedAt()),
	})
}

// POST /api/v1/drops/{id}/codes — загрузка кастомных кодов (админка).
func (s *Server) handleUploadCodes(w http.ResponseWriter, r *http.Request) {
	dropID, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_argument", "id акции должен быть числом")
		return
	}
	var in uploadCodesInput
	if !decodeJSON(w, r, &in) {
		return
	}

	var resp *droppb.UploadCustomCodesResponse
	err = s.invoker.Do(r.Context(), "drop.UploadCustomCodes", func(ctx context.Context) error {
		var callErr error
		resp, callErr = s.drops.UploadCustomCodes(ctx, &droppb.UploadCustomCodesRequest{
			DropId: dropID,
			Codes:  in.Codes,
		})
		return callErr
	})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"drop_id":     dropID,
		"added_count": resp.GetAddedCount(),
	})
}

func (s *Server) handleMyClaims(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "нет пользователя в контексте")
		return
	}

	var resp *droppb.GetUserClaimsResponse
	err := s.invoker.Do(r.Context(), "drop.GetUserClaims", func(ctx context.Context) error {
		var callErr error
		resp, callErr = s.drops.GetUserClaims(ctx, &droppb.GetUserClaimsRequest{UserId: userID})
		return callErr
	})
	if err != nil {
		writeGRPCError(w, err)
		return
	}

	views := make([]claimView, 0, len(resp.GetClaims()))
	for _, c := range resp.GetClaims() {
		views = append(views, claimView{
			ID:        c.GetId(),
			DropID:    c.GetDropId(),
			UserID:    c.GetUserId(),
			PromoCode: c.GetPromoCode(),
			ClaimedAt: formatTS(c.GetClaimedAt()),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"claims": views})
}

func (s *Server) handleMyStats(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "нет пользователя в контексте")
		return
	}

	var resp *droppb.GetUserStatsResponse
	err := s.invoker.Do(r.Context(), "drop.GetUserStats", func(ctx context.Context) error {
		var callErr error
		resp, callErr = s.drops.GetUserStats(ctx, &droppb.GetUserStatsRequest{UserId: userID})
		return callErr
	})
	if err != nil {
		writeGRPCError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"total_claims":  resp.GetTotalClaims(),
		"favorite_tags": toTagStatViews(resp.GetFavoriteTags()),
	})
}

func (s *Server) handleTagAnalytics(w http.ResponseWriter, r *http.Request) {
	var resp *droppb.GetTagAnalyticsResponse
	err := s.invoker.Do(r.Context(), "drop.GetTagAnalytics", func(ctx context.Context) error {
		var callErr error
		resp, callErr = s.drops.GetTagAnalytics(ctx, &droppb.GetTagAnalyticsRequest{})
		return callErr
	})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stats": toTagStatViews(resp.GetStats())})
}

func toDropView(d *droppb.Drop) dropView {
	tags := d.GetTags()
	if tags == nil {
		tags = []string{}
	}
	return dropView{
		ID:             d.GetId(),
		Title:          d.GetTitle(),
		Description:    d.GetDescription(),
		CodePrefix:     d.GetCodePrefix(),
		TotalCount:     d.GetTotalCount(),
		RemainingCount: d.GetRemainingCount(),
		Tags:           tags,
		CreatedAt:      formatTS(d.GetCreatedAt()),
		StartsAt:       formatTSPtr(d.GetStartsAt()),
		EndsAt:         formatTSPtr(d.GetEndsAt()),
	}
}

func toTagStatViews(stats []*droppb.TagStat) []tagStatView {
	out := make([]tagStatView, 0, len(stats))
	for _, s := range stats {
		out = append(out, tagStatView{
			Tag:         s.GetTag(),
			ClaimsCount: s.GetClaimsCount(),
			DropsCount:  s.GetDropsCount(),
		})
	}
	return out
}

func formatTS(ts *timestamppb.Timestamp) string {
	if ts == nil {
		return ""
	}
	return ts.AsTime().UTC().Format(time.RFC3339)
}

func formatTSPtr(ts *timestamppb.Timestamp) *string {
	if ts == nil {
		return nil
	}
	v := formatTS(ts)
	return &v
}

func pathID(r *http.Request, name string) (int64, error) {
	return strconv.ParseInt(strings.TrimSpace(r.PathValue(name)), 10, 64)
}

// decodeOptionalJSON — как decodeJSON, но пустое тело не является ошибкой.
func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.ContentLength == 0 {
		return true
	}
	return decodeJSON(w, r, v)
}
