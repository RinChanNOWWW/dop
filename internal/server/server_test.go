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

func TestServerCommandOrderPersistence(t *testing.T) {
	srv := setupTestServer(t, "")
	h := srv.Handler()

	for _, id := range []string{"alpha", "beta", "gamma"} {
		body := `{"id":"` + id + `","name":"Cmd ` + id + `","description":"desc","steps":[{"run":"echo ok"}]}`
		req := httptest.NewRequest(http.MethodPost, "/api/commands", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s: status=%d", id, rec.Code)
		}
	}

	// Save custom order: gamma, alpha, beta
	orderReq := httptest.NewRequest(http.MethodPut, "/api/commands/order", strings.NewReader(`{"ids":["gamma","alpha","beta"]}`))
	orderReq.Header.Set("Content-Type", "application/json")
	orderRec := httptest.NewRecorder()
	h.ServeHTTP(orderRec, orderReq)
	if orderRec.Code != http.StatusOK {
		t.Fatalf("PUT /api/commands/order failed: status=%d body=%s", orderRec.Code, orderRec.Body.String())
	}

	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/api/commands", nil))
	if listRec.Code != http.StatusOK {
		t.Fatalf("GET /api/commands failed: status=%d", listRec.Code)
	}

	var resp struct {
		Commands []model.CommandSummary `json:"commands"`
	}
	if err := json.NewDecoder(listRec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(resp.Commands) != 3 {
		t.Fatalf("expected 3 commands, got %d", len(resp.Commands))
	}
	got := []string{resp.Commands[0].ID, resp.Commands[1].ID, resp.Commands[2].ID}
	want := []string{"gamma", "alpha", "beta"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected order %v, got %v", want, got)
		}
	}
}
