package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/dop-engine/dop/internal/config"
	"github.com/dop-engine/dop/internal/engine"
	"github.com/dop-engine/dop/internal/store"
	"github.com/dop-engine/dop/internal/workspace"
	"github.com/dop-engine/dop/web"
)

// Options configures the dop HTTP server.
type Options struct {
	Host      string
	Port      int
	AuthToken string
	Logger    *slog.Logger
}

// Server serves the dop REST API, SSE streams, and embedded Web UI.
type Server struct {
	ws        *workspace.Workspace
	repo      *config.FileRepository
	store     *store.Store
	engine    *engine.Engine
	authToken string
	logger    *slog.Logger
	handler   http.Handler
}

// New creates a configured Server instance.
func New(ws *workspace.Workspace, repo *config.FileRepository, st *store.Store, eng *engine.Engine, opts Options) (*Server, error) {
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}

	s := &Server{
		ws:        ws,
		repo:      repo,
		store:     st,
		engine:    eng,
		authToken: strings.TrimSpace(opts.AuthToken),
		logger:    logger,
	}

	distFS, err := web.DistFS()
	if err != nil {
		return nil, fmt.Errorf("load embedded web assets: %w", err)
	}

	mux := http.NewServeMux()
	// Health & info
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/schema", s.handleSchema)

	// Commands
	mux.HandleFunc("GET /api/commands", s.handleListCommands)
	mux.HandleFunc("POST /api/commands", s.handleCreateCommand)
	mux.HandleFunc("PUT /api/commands/order", s.handleSaveCommandOrder)
	mux.HandleFunc("GET /api/commands/{id}", s.handleGetCommand)
	mux.HandleFunc("DELETE /api/commands/{id}", s.handleDeleteCommand)
	mux.HandleFunc("POST /api/commands/{id}/run", s.handleRunCommand)
	mux.HandleFunc("POST /api/commands/{id}/dry-run", s.handleDryRunCommand)

	// Runs & streaming
	mux.HandleFunc("GET /api/runs", s.handleListRuns)
	mux.HandleFunc("GET /api/runs/{id}", s.handleGetRun)
	mux.HandleFunc("POST /api/runs/{id}/cancel", s.handleCancelRun)
	mux.HandleFunc("GET /api/runs/{id}/stream", s.handleStreamRun)
	mux.HandleFunc("GET /api/events", s.handleStreamGlobalEvents)

	// Embedded Web UI SPA
	mux.Handle("/", spaHandler(distFS))

	s.handler = s.withMiddleware(mux)
	return s, nil
}

// Handler exposes the http.Handler (useful for httptest).
func (s *Server) Handler() http.Handler {
	return s.handler
}

// ListenAndServe starts the HTTP server on addr and shuts down gracefully when ctx is canceled.
func (s *Server) ListenAndServe(ctx context.Context, addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}

	srv := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return <-errCh
	}
}

func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Auth check for /api/* except /api/health when DOP_AUTH_TOKEN / --token is set.
		if s.authToken != "" && strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/health" {
			if !s.authorized(r) {
				writeError(w, http.StatusUnauthorized, "unauthorized: valid bearer token required")
				return
			}
		}

		// Local dev CORS headers for Vite dev server convenience.
		if origin := r.Header.Get("Origin"); origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

func (s *Server) authorized(r *http.Request) bool {
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		tok := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.authToken)) == 1 {
			return true
		}
	}
	if tok := strings.TrimSpace(r.URL.Query().Get("token")); tok != "" {
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.authToken)) == 1 {
			return true
		}
	}
	return false
}

func spaHandler(distFS fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(distFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "api endpoint not found")
			return
		}

		clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if clean == "" {
			clean = "index.html"
		}

		if f, err := distFS.Open(clean); err == nil {
			stat, statErr := f.Stat()
			_ = f.Close()
			if statErr == nil && !stat.IsDir() {
				fileServer.ServeHTTP(w, r)
				return
			}
		}

		// Fallback to index.html for SPA client-side routing.
		indexFile, err := distFS.Open("index.html")
		if err != nil {
			http.Error(w, "web ui not built", http.StatusNotFound)
			return
		}
		defer indexFile.Close()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.Copy(w, indexFile)
	})
}

func writeJSONResp(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSONResp(w, status, map[string]string{"error": msg})
}
