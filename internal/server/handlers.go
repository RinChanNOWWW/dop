package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"time"

	"github.com/dop-engine/dop/internal/config"
	"github.com/dop-engine/dop/internal/engine"
	"github.com/dop-engine/dop/internal/model"
	"github.com/dop-engine/dop/internal/store"
	"github.com/dop-engine/dop/internal/version"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSONResp(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"version":       version.Version,
		"commit":        version.Commit,
		"workspace":     s.ws.Root,
		"pid":           os.Getpid(),
		"auth_required": s.authToken != "",
		"active_runs":   s.engine.ActiveRunIDs(),
	})
}

func (s *Server) handleSchema(w http.ResponseWriter, r *http.Request) {
	writeJSONResp(w, http.StatusOK, model.CommandJSONSchema())
}

func (s *Server) handleListCommands(w http.ResponseWriter, r *http.Request) {
	commands, err := s.repo.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	latest, err := s.store.LatestRunsByCommand(r.Context())
	if err != nil {
		s.logger.Warn("failed to load latest runs", "err", err)
		latest = map[string]*model.Run{}
	}

	orders, err := s.store.GetCommandOrders(r.Context())
	if err != nil {
		s.logger.Warn("failed to load command orders", "err", err)
		orders = map[string]int{}
	}

	if len(orders) > 0 {
		sort.SliceStable(commands, func(i, j int) bool {
			pi, oki := orders[commands[i].ID]
			pj, okj := orders[commands[j].ID]
			if oki && okj {
				return pi < pj
			}
			if oki != okj {
				return oki
			}
			return false
		})
	}

	summaries := make([]model.CommandSummary, 0, len(commands))
	for _, cmd := range commands {
		summaries = append(summaries, model.CommandSummary{
			Command: *cmd,
			LastRun: latest[cmd.ID],
		})
	}

	writeJSONResp(w, http.StatusOK, map[string]any{
		"commands":  summaries,
		"workspace": s.ws.Root,
	})
}

func (s *Server) handleSaveCommandOrder(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	var payload struct {
		IDs []string `json:"ids"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload: expected {\"ids\": [...]}")
		return
	}
	if err := s.store.SaveCommandOrders(r.Context(), payload.IDs); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSONResp(w, http.StatusOK, map[string]any{
		"status": "saved",
		"count":  len(payload.IDs),
	})
}

func (s *Server) handleGetCommand(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cmd, err := s.repo.Get(id)
	if err != nil {
		if errors.Is(err, config.ErrCommandNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSONResp(w, http.StatusOK, cmd)
}

func (s *Server) handleCreateCommand(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}

	cmd, err := config.ParseCommandJSON(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	overwrite := r.URL.Query().Get("overwrite") == "true"
	savedPath, err := s.repo.Save(cmd, overwrite)
	if err != nil {
		if errors.Is(err, config.ErrCommandAlreadyExists) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSONResp(w, http.StatusCreated, map[string]any{
		"path":    savedPath,
		"command": cmd,
	})
}

func (s *Server) handleDeleteCommand(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.repo.Delete(id); err != nil {
		if errors.Is(err, config.ErrCommandNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSONResp(w, http.StatusOK, map[string]string{"status": "deleted", "id": id})
}

type runRequestBody struct {
	Params map[string]any `json:"params"`
}

func decodeRunRequest(r *http.Request) (map[string]any, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return map[string]any{}, nil
	}
	var req runRequestBody
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		return nil, fmt.Errorf("invalid JSON request body: %w", err)
	}
	if req.Params == nil {
		return map[string]any{}, nil
	}
	return req.Params, nil
}

func (s *Server) handleRunCommand(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cmd, err := s.repo.Get(id)
	if err != nil {
		if errors.Is(err, config.ErrCommandNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	params, err := decodeRunRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	run, err := s.engine.StartAsync(cmd, params, model.TriggerWeb)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSONResp(w, http.StatusAccepted, run)
}

func (s *Server) handleDryRunCommand(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cmd, err := s.repo.Get(id)
	if err != nil {
		if errors.Is(err, config.ErrCommandNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	params, err := decodeRunRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	res, err := s.engine.DryRun(cmd, params)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSONResp(w, http.StatusOK, res)
}

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))

	runs, err := s.store.ListRuns(r.Context(), store.ListRunsFilter{
		CommandID: q.Get("command_id"),
		Status:    model.RunStatus(q.Get("status")),
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if runs == nil {
		runs = []*model.Run{}
	}
	writeJSONResp(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	run, err := s.store.GetRun(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrRunNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	logs, err := s.store.GetLogs(r.Context(), id, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if logs == nil {
		logs = []model.LogEntry{}
	}

	writeJSONResp(w, http.StatusOK, map[string]any{
		"run":    run,
		"logs":   logs,
		"active": s.engine.IsActive(id),
	})
}

func (s *Server) handleCancelRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.engine.CancelRun(id); err != nil {
		if errors.Is(err, engine.ErrRunNotActive) {
			writeError(w, http.StatusConflict, "run is not currently active in this server")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSONResp(w, http.StatusOK, map[string]string{"status": "canceling", "id": id})
}

func (s *Server) handleStreamRun(w http.ResponseWriter, r *http.Request) {
	runID := r.PathValue("id")

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	// Subscribe BEFORE loading snapshot so no live events are missed in between.
	ch, unsub := s.engine.Hub().SubscribeRun(runID)
	defer unsub()

	run, err := s.store.GetRun(r.Context(), runID)
	if err != nil {
		if errors.Is(err, store.ErrRunNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	logs, err := s.store.GetLogs(r.Context(), runID, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if logs == nil {
		logs = []model.LogEntry{}
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	var lastLogID int64
	if len(logs) > 0 {
		lastLogID = logs[len(logs)-1].ID
	}

	writeSSE(w, "snapshot", map[string]any{
		"run":    run,
		"logs":   logs,
		"active": s.engine.IsActive(runID),
	})
	flusher.Flush()

	if run.Status.IsTerminal() {
		writeSSE(w, "done", map[string]any{"status": run.Status})
		flusher.Flush()
		return
	}

	pingTicker := time.NewTicker(15 * time.Second)
	defer pingTicker.Stop()

	// Fallback DB poll supports streaming runs triggered externally via CLI.
	pollTicker := time.NewTicker(600 * time.Millisecond)
	defer pollTicker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return

		case ev := <-ch:
			if ev.Type == "log" && ev.Log != nil {
				if ev.Log.ID > 0 && ev.Log.ID <= lastLogID {
					continue
				}
				if ev.Log.ID > lastLogID {
					lastLogID = ev.Log.ID
				}
			}
			writeSSE(w, ev.Type, ev)
			flusher.Flush()
			if ev.Type == "run_finished" {
				writeSSE(w, "done", map[string]any{"status": ev.Run.Status})
				flusher.Flush()
				return
			}

		case <-pollTicker.C:
			if s.engine.IsActive(runID) {
				continue
			}
			latestLogs, err := s.store.GetLogs(r.Context(), runID, lastLogID)
			if err == nil {
				for i := range latestLogs {
					entry := latestLogs[i]
					lastLogID = entry.ID
					writeSSE(w, "log", model.RunEvent{Type: "log", Log: &entry})
				}
			}
			updatedRun, err := s.store.GetRun(r.Context(), runID)
			if err == nil {
				writeSSE(w, "snapshot", map[string]any{
					"run":    updatedRun,
					"logs":   []model.LogEntry{},
					"active": false,
				})
				flusher.Flush()
				if updatedRun.Status.IsTerminal() {
					writeSSE(w, "done", map[string]any{"status": updatedRun.Status})
					flusher.Flush()
					return
				}
			}

		case <-pingTicker.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) handleStreamGlobalEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	ch, unsub := s.engine.Hub().SubscribeAll()
	defer unsub()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	writeSSE(w, "connected", map[string]any{"active_runs": s.engine.ActiveRunIDs()})
	flusher.Flush()

	pingTicker := time.NewTicker(20 * time.Second)
	defer pingTicker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			writeSSE(w, ev.Type, ev)
			flusher.Flush()
		case <-pingTicker.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func writeSSE(w io.Writer, event string, data any) {
	payload, err := json.Marshal(data)
	if err != nil {
		return
	}
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload)
}
