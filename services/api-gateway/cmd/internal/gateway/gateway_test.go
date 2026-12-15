package gateway

import (
	"context"
	drop2 "drop-platform/pkg/pb/drop"
	"drop-platform/services/api-gateway/cmd/internal/auth"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/timestamppb"

	userpb "drop-platform/pkg/pb/user"
)

type fakeUserServer struct {
	userpb.UnimplementedUserServiceServer
	registerErr error
	loginErr    error
}

func (f *fakeUserServer) Register(_ context.Context, req *userpb.RegisterRequest) (*userpb.RegisterResponse, error) {
	if f.registerErr != nil {
		return nil, f.registerErr
	}
	return &userpb.RegisterResponse{UserId: 11, Token: "token-for-" + req.GetEmail()}, nil
}

func (f *fakeUserServer) Login(_ context.Context, _ *userpb.LoginRequest) (*userpb.LoginResponse, error) {
	if f.loginErr != nil {
		return nil, f.loginErr
	}
	return &userpb.LoginResponse{UserId: 11, Token: "login-token"}, nil
}

type fakeDropServer struct {
	drop2.UnimplementedDropServiceServer

	listErr    error
	listCalls  int32
	failNTimes int32
	lastMD     metadata.MD
}

func (f *fakeDropServer) ListDrops(ctx context.Context, req *drop2.ListDropsRequest) (*drop2.ListDropsResponse, error) {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		f.lastMD = md
	}
	atomic.AddInt32(&f.listCalls, 1)
	if f.failNTimes > 0 && atomic.AddInt32(&f.failNTimes, -1) >= 0 {
		return nil, status.Error(codes.Unavailable, "ещё не проснулся")
	}
	if f.listErr != nil {
		return nil, f.listErr
	}
	return &drop2.ListDropsResponse{Drops: []*drop2.Drop{{
		Id:             1,
		Title:          "Акция " + req.GetTag(),
		CodePrefix:     "SALE",
		TotalCount:     10,
		RemainingCount: 7,
		Tags:           []string{"sale"},
		CreatedAt:      timestamppb.New(time.Unix(1_700_000_000, 0)),
		StartsAt:       timestamppb.New(time.Unix(1_700_000_000, 0)),
	}}}, nil
}

func (f *fakeDropServer) CreateDrop(context.Context, *drop2.CreateDropRequest) (*drop2.Drop, error) {
	return &drop2.Drop{Id: 2, Title: "Новая", TotalCount: 5, RemainingCount: 5}, nil
}

func (f *fakeDropServer) ClaimDrop(_ context.Context, req *drop2.ClaimDropRequest) (*drop2.ClaimDropResponse, error) {
	if req.GetUserId() != 7 {
		return nil, status.Error(codes.InvalidArgument, "чужой пользователь")
	}
	return &drop2.ClaimDropResponse{
		PromoCode: "SALE-CODE1",
		ClaimedAt: timestamppb.New(time.Unix(1_700_000_000, 0)),
	}, nil
}

func (f *fakeDropServer) ConfirmClaim(_ context.Context, req *drop2.ConfirmClaimRequest) (*drop2.ConfirmClaimResponse, error) {
	if req.GetDropId() != 1 || req.GetUserId() != 7 {
		return nil, status.Error(codes.InvalidArgument, "нет такой брони")
	}
	return &drop2.ConfirmClaimResponse{
		PromoCode: "SALE-CODE1",
		ClaimedAt: timestamppb.New(time.Unix(1_700_000_000, 0)),
	}, nil
}

func (f *fakeDropServer) GetUserClaims(context.Context, *drop2.GetUserClaimsRequest) (*drop2.GetUserClaimsResponse, error) {
	return &drop2.GetUserClaimsResponse{Claims: []*drop2.UserClaim{{
		Id: 42, DropId: 1, UserId: 7, PromoCode: "SALE-CODE1",
		ClaimedAt: timestamppb.New(time.Unix(1_700_000_000, 0)),
	}}}, nil
}

func (f *fakeDropServer) GetUserStats(context.Context, *drop2.GetUserStatsRequest) (*drop2.GetUserStatsResponse, error) {
	return &drop2.GetUserStatsResponse{
		TotalClaims:  3,
		FavoriteTags: []*drop2.TagStat{{Tag: "sale", ClaimsCount: 3, DropsCount: 2}},
	}, nil
}

func (f *fakeDropServer) GetTagAnalytics(context.Context, *drop2.GetTagAnalyticsRequest) (*drop2.GetTagAnalyticsResponse, error) {
	return &drop2.GetTagAnalyticsResponse{Stats: []*drop2.TagStat{{Tag: "sale", ClaimsCount: 5, DropsCount: 1}}}, nil
}

func newTestGateway(t *testing.T, users *fakeUserServer, drops *fakeDropServer, opts Options) (*Server, *auth.TokenManager) {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	grpcServer := grpc.NewServer()
	userpb.RegisterUserServiceServer(grpcServer, users)
	drop2.RegisterDropServiceServer(grpcServer, drops)
	go func() {
		_ = grpcServer.Serve(lis)
	}()
	t.Cleanup(grpcServer.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	tokens := auth.NewTokenManager("test-secret-key-123456", time.Hour)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(opts, userpb.NewUserServiceClient(conn), drop2.NewDropServiceClient(conn), tokens, log)
	return server, tokens
}

func defaultOptions() Options {
	return Options{
		RequestTimeout:  time.Second,
		RetryAttempts:   1,
		RetryBaseDelay:  time.Millisecond,
		RetryMaxDelay:   time.Millisecond,
		CircuitFailures: 100,
		CircuitCooldown: time.Second,
		AdminToken:      "admin",
		AppName:         "api-gateway",
		AppVersion:      "test",
	}
}

func doRequest(t *testing.T, handler http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("тело не JSON: %q (%v)", rec.Body.String(), err)
	}
	return out
}

func TestHealth(t *testing.T) {
	srv, _ := newTestGateway(t, &fakeUserServer{}, &fakeDropServer{}, defaultOptions())
	rec := doRequest(t, srv.Handler(), http.MethodGet, "/healthz", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d", rec.Code)
	}
}

func TestRegister(t *testing.T) {
	srv, _ := newTestGateway(t, &fakeUserServer{}, &fakeDropServer{}, defaultOptions())
	rec := doRequest(t, srv.Handler(), http.MethodPost, "/api/v1/auth/register",
		`{"email":"a@b.ru","password":"password123"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d body=%s", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	if body["user_id"].(float64) != 11 || body["token"] != "token-for-a@b.ru" {
		t.Fatalf("body = %v", body)
	}
}

func TestRegisterBadJSON(t *testing.T) {
	srv, _ := newTestGateway(t, &fakeUserServer{}, &fakeDropServer{}, defaultOptions())
	for _, body := range []string{"", "{", `{"email":"a@b.ru","password":1}`, `{"email":"a@b.ru","password":"x","extra":1}`} {
		rec := doRequest(t, srv.Handler(), http.MethodPost, "/api/v1/auth/register", body, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body=%q code = %d", body, rec.Code)
		}
	}
}

func TestLoginErrorMapping(t *testing.T) {
	users := &fakeUserServer{loginErr: status.Error(codes.Unauthenticated, "неверный пароль")}
	srv, _ := newTestGateway(t, users, &fakeDropServer{}, defaultOptions())
	rec := doRequest(t, srv.Handler(), http.MethodPost, "/api/v1/auth/login",
		`{"email":"a@b.ru","password":"bad"}`, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("code = %d", rec.Code)
	}
}

func TestListDrops(t *testing.T) {
	drops := &fakeDropServer{}
	srv, _ := newTestGateway(t, &fakeUserServer{}, drops, defaultOptions())
	rec := doRequest(t, srv.Handler(), http.MethodGet, "/api/v1/drops?tag=sale&include_scheduled=true", "",
		map[string]string{"X-O3-Trace-Id": "trace-123"})
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d body=%s", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	list := body["drops"].([]any)
	if len(list) != 1 {
		t.Fatalf("drops = %v", body)
	}
	first := list[0].(map[string]any)
	if first["title"] != "Акция sale" {
		t.Fatalf("drop = %v", first)
	}
	if first["created_at"] == "" || first["starts_at"] == nil {
		t.Fatalf("время не сериализовано: %v", first)
	}

	// x-o3-* заголовок должен доехать до gRPC.
	if got := drops.lastMD.Get("x-o3-trace-id"); len(got) != 1 || got[0] != "trace-123" {
		t.Fatalf("metadata = %v", drops.lastMD)
	}
	if got := drops.lastMD.Get("x-o3-app-name"); len(got) != 1 || got[0] != "api-gateway" {
		t.Fatalf("metadata app name = %v", drops.lastMD)
	}
}

func TestListDropsRateLimited(t *testing.T) {
	drops := &fakeDropServer{listErr: status.Error(codes.ResourceExhausted, "нет кодов")}
	srv, _ := newTestGateway(t, &fakeUserServer{}, drops, defaultOptions())
	rec := doRequest(t, srv.Handler(), http.MethodGet, "/api/v1/drops", "", nil)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("code = %d", rec.Code)
	}
	if decodeBody(t, rec)["code"] != "rate_limited" {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestListDropsUnavailable(t *testing.T) {
	drops := &fakeDropServer{listErr: status.Error(codes.Unavailable, "down")}
	srv, _ := newTestGateway(t, &fakeUserServer{}, drops, defaultOptions())
	rec := doRequest(t, srv.Handler(), http.MethodGet, "/api/v1/drops", "", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("code = %d", rec.Code)
	}
	if decodeBody(t, rec)["code"] != "service_unavailable" {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestRetryThenSuccess(t *testing.T) {
	drops := &fakeDropServer{failNTimes: 2}
	opts := defaultOptions()
	opts.RetryAttempts = 3
	srv, _ := newTestGateway(t, &fakeUserServer{}, drops, opts)
	rec := doRequest(t, srv.Handler(), http.MethodGet, "/api/v1/drops", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d body=%s", rec.Code, rec.Body.String())
	}
	if calls := atomic.LoadInt32(&drops.listCalls); calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
}

func TestCircuitBreakerOpens(t *testing.T) {
	drops := &fakeDropServer{listErr: status.Error(codes.Unavailable, "down")}
	opts := defaultOptions()
	opts.CircuitFailures = 1
	opts.CircuitCooldown = time.Minute
	srv, _ := newTestGateway(t, &fakeUserServer{}, drops, opts)

	first := doRequest(t, srv.Handler(), http.MethodGet, "/api/v1/drops", "", nil)
	if first.Code != http.StatusInternalServerError {
		t.Fatalf("first code = %d", first.Code)
	}
	second := doRequest(t, srv.Handler(), http.MethodGet, "/api/v1/drops", "", nil)
	if second.Code != http.StatusInternalServerError {
		t.Fatalf("second code = %d", second.Code)
	}
	if calls := atomic.LoadInt32(&drops.listCalls); calls != 1 {
		t.Fatalf("breaker не сработал: calls = %d, want 1", calls)
	}
}

func TestCreateDropRequiresAdmin(t *testing.T) {
	srv, _ := newTestGateway(t, &fakeUserServer{}, &fakeDropServer{}, defaultOptions())
	rec := doRequest(t, srv.Handler(), http.MethodPost, "/api/v1/drops",
		`{"title":"T","code_prefix":"X","total_count":1}`, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("code = %d", rec.Code)
	}

	rec = doRequest(t, srv.Handler(), http.MethodPost, "/api/v1/drops",
		`{"title":"T","code_prefix":"X","total_count":1}`, map[string]string{"X-Admin-Token": "admin"})
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestCreateDropBadTime(t *testing.T) {
	srv, _ := newTestGateway(t, &fakeUserServer{}, &fakeDropServer{}, defaultOptions())
	headers := map[string]string{"X-Admin-Token": "admin"}
	rec := doRequest(t, srv.Handler(), http.MethodPost, "/api/v1/drops",
		`{"title":"T","code_prefix":"X","total_count":1,"starts_at":"завтра"}`, headers)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("starts_at: code = %d", rec.Code)
	}
	rec = doRequest(t, srv.Handler(), http.MethodPost, "/api/v1/drops",
		`{"title":"T","code_prefix":"X","total_count":1,"ends_at":"завтра"}`, headers)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ends_at: code = %d", rec.Code)
	}
}

func TestClaimAuth(t *testing.T) {
	srv, tokens := newTestGateway(t, &fakeUserServer{}, &fakeDropServer{}, defaultOptions())
	handler := srv.Handler()

	rec := doRequest(t, handler, http.MethodPost, "/api/v1/drops/1/claim", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("без токена: code = %d", rec.Code)
	}
	rec = doRequest(t, handler, http.MethodPost, "/api/v1/drops/1/claim", "",
		map[string]string{"Authorization": "Bearer garbage"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("плохой токен: code = %d", rec.Code)
	}

	token, _ := tokens.Issue(7)
	rec = doRequest(t, handler, http.MethodPost, "/api/v1/drops/abc/claim", "",
		map[string]string{"Authorization": "Bearer " + token})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("плохой id: code = %d", rec.Code)
	}

	rec = doRequest(t, handler, http.MethodPost, "/api/v1/drops/1/claim", "",
		map[string]string{"Authorization": "Bearer " + token})
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d body=%s", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	if body["promo_code"] != "SALE-CODE1" || body["user_id"].(float64) != 7 {
		t.Fatalf("body = %v", body)
	}
}

func TestConfirmAndMyData(t *testing.T) {
	srv, tokens := newTestGateway(t, &fakeUserServer{}, &fakeDropServer{}, defaultOptions())
	token, _ := tokens.Issue(7)
	headers := map[string]string{"Authorization": "Bearer " + token}
	handler := srv.Handler()

	rec := doRequest(t, handler, http.MethodPost, "/api/v1/drops/1/confirm", "", headers)
	if rec.Code != http.StatusOK || decodeBody(t, rec)["promo_code"] != "SALE-CODE1" {
		t.Fatalf("confirm: code = %d body=%s", rec.Code, rec.Body.String())
	}

	rec = doRequest(t, handler, http.MethodPost, "/api/v1/drops/abc/confirm", "", headers)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("плохой id: code = %d", rec.Code)
	}

	rec = doRequest(t, handler, http.MethodGet, "/api/v1/me/claims", "", headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("claims: code = %d", rec.Code)
	}
	claims := decodeBody(t, rec)["claims"].([]any)
	if len(claims) != 1 || claims[0].(map[string]any)["promo_code"] != "SALE-CODE1" {
		t.Fatalf("claims = %v", claims)
	}

	rec = doRequest(t, handler, http.MethodGet, "/api/v1/me/stats", "", headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("stats: code = %d", rec.Code)
	}
	if decodeBody(t, rec)["total_claims"].(float64) != 3 {
		t.Fatalf("body = %s", rec.Body.String())
	}

	rec = doRequest(t, handler, http.MethodGet, "/api/v1/analytics/tags", "", headers)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("analytics без админа: code = %d", rec.Code)
	}
	rec = doRequest(t, handler, http.MethodGet, "/api/v1/analytics/tags", "",
		map[string]string{"X-Admin-Token": "admin"})
	if rec.Code != http.StatusOK {
		t.Fatalf("analytics: code = %d", rec.Code)
	}
	stats := decodeBody(t, rec)["stats"].([]any)
	if len(stats) != 1 || stats[0].(map[string]any)["tag"] != "sale" {
		t.Fatalf("stats = %v", stats)
	}
}

func TestRequestID(t *testing.T) {
	srv, _ := newTestGateway(t, &fakeUserServer{}, &fakeDropServer{}, defaultOptions())
	rec := doRequest(t, srv.Handler(), http.MethodGet, "/healthz", "",
		map[string]string{"X-Request-Id": "my-id"})
	if rec.Header().Get("X-Request-Id") != "my-id" {
		t.Fatalf("request id = %q", rec.Header().Get("X-Request-Id"))
	}

	rec = doRequest(t, srv.Handler(), http.MethodGet, "/healthz", "", nil)
	if len(rec.Header().Get("X-Request-Id")) != 16 {
		t.Fatalf("сгенерированный request id = %q", rec.Header().Get("X-Request-Id"))
	}
}
