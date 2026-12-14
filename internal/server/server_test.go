package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dop-engine/dop/internal/config"
	"github.com/dop-engine/dop/internal/engine"
	"github.com/dop-engine/dop/internal/model"
	"github.com/dop-engine/dop/internal/store"
	"github.com/dop-engine/dop/internal/workspace"
)

func setupTestServer(t *testing.T, authToken string) *Server {
	t.Helper()
	ws, err := workspace.Resolve(t.TempDir())
	if err != nil {
		t.Fatalf("resolve ws: %v", err)
	}
	if err := ws.Ensure(); err != nil {
		t.Fatalf("ensure ws: %v", err)
	}
	repo := config.NewFileRepository(ws.CommandsDir())
	st, err := store.Open(ws.DBPath())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	eng := engine.New(st, ws.Root)

	srv, err := New(ws, repo, st, eng, Options{AuthToken: authToken})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	return srv
}

func TestServerCommandLifecycleAndSSE(t *testing.T) {
	srv := setupTestServer(t, "")
	h := srv.Handler()

	// 1. Create command via POST /api/commands
	createBody := `{
		"id": "ping-test",
		"name": "Ping Test",
		"description": "Echoes a greeting with param.",
		"params": [{"name": "who", "type": "string", "default": "dop"}],
		"steps": [{"name": "Say hi", "run": "echo hi-{{ .Params.who }}"}]
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/commands", strings.NewReader(createBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Run command via POST /api/commands/ping-test/run
	runReq := httptest.NewRequest(http.MethodPost, "/api/commands/ping-test/run", strings.NewReader(`{"params":{"who":"alice"}}`))
	runReq.Header.Set("Content-Type", "application/json")
	runRec := httptest.NewRecorder()
	h.ServeHTTP(runRec, runReq)
	if runRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", runRec.Code, runRec.Body.String())
	}
	var started model.Run
	if err := json.NewDecoder(runRec.Body).Decode(&started); err != nil {
		t.Fatalf("decode run: %v", err)
	}

	// 3. Stream SSE until done
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	streamReq := httptest.NewRequest(http.MethodGet, "/api/runs/"+started.ID+"/stream", nil).WithContext(ctx)
	streamRec := httptest.NewRecorder()
	h.ServeHTTP(streamRec, streamReq)

	if ct := streamRec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("expected text/event-stream, got %q", ct)
	}
	sseText := streamRec.Body.String()
	if !strings.Contains(sseText, "hi-alice") || !strings.Contains(sseText, "event: done") {
		t.Fatalf("unexpected SSE output:\n%s", sseText)
	}
}

func TestServerAuthToken(t *testing.T) {
	srv := setupTestServer(t, "top-secret-token")
	h := srv.Handler()

	// Health stays accessible and advertises auth_required=true.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"auth_required":true`) {
		t.Fatalf("GET /api/health failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// Commands without token must be rejected.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/commands", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// Commands with valid Bearer token must succeed.
	req := httptest.NewRequest(http.MethodGet, "/api/commands", nil)
	req.Header.Set("Authorization", "Bearer top-secret-token")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid token, got %d", rec.Code)
	}
}
