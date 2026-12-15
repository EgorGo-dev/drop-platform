package gateway

import (
	droppb "drop-platform/pkg/pb/drop"
	"drop-platform/services/api-gateway/cmd/internal/auth"
	"log/slog"
	"net/http"

	userpb "drop-platform/pkg/pb/user"
)

type Server struct {
	opts    Options
	users   userpb.UserServiceClient
	drops   droppb.DropServiceClient
	tokens  *auth.TokenManager
	invoker *Invoker
	log     *slog.Logger
	mux     *http.ServeMux
}

func NewServer(
	opts Options,
	users userpb.UserServiceClient,
	drops droppb.DropServiceClient,
	tokens *auth.TokenManager,
	log *slog.Logger,
) *Server {
	if opts.MaxBodyBytes <= 0 {
		opts.MaxBodyBytes = 1 << 20 // 1 MiB
	}
	s := &Server{
		opts:    opts,
		users:   users,
		drops:   drops,
		tokens:  tokens,
		invoker: NewInvoker(opts),
		log:     log,
		mux:     http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /ready", s.handleHealth)

	s.mux.HandleFunc("POST /api/v1/auth/register", s.handleRegister)
	s.mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)

	s.mux.HandleFunc("GET /api/v1/drops", s.handleListDrops)
	s.mux.HandleFunc("POST /api/v1/drops", s.requireAdmin(s.handleCreateDrop))
	s.mux.HandleFunc("POST /api/v1/drops/{id}/claim", s.requireAuth(s.handleClaim))
	s.mux.HandleFunc("POST /api/v1/drops/{id}/confirm", s.requireAuth(s.handleConfirm))

	s.mux.HandleFunc("GET /api/v1/me/claims", s.requireAuth(s.handleMyClaims))
	s.mux.HandleFunc("GET /api/v1/me/stats", s.requireAuth(s.handleMyStats))

	s.mux.HandleFunc("GET /api/v1/analytics/tags", s.requireAdmin(s.handleTagAnalytics))

	s.mux.HandleFunc("POST /api/v1/drops/{id}/reserve", s.requireAuth(s.handleReserve))
	s.mux.HandleFunc("POST /api/v1/drops/{id}/codes", s.requireAdmin(s.handleUploadCodes))
}

func (s *Server) Handler() http.Handler {
	var h http.Handler = s.mux
	h = headersMiddleware(h)
	h = loggingMiddleware(s.log)(h)
	h = requestIDMiddleware(h)
	h = limitBody(s.opts.MaxBodyBytes)(h)
	h = recoverMiddleware(s.log)(h)
	return h
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func limitBody(max int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, max)
			next.ServeHTTP(w, r)
		})
	}
}
