package engine

import (
	"sync"

	"github.com/dop-engine/dop/internal/model"
)

// Hub broadcasts live RunEvents to subscribers (SSE streams, CLI listeners, etc.).
type Hub struct {
	mu      sync.RWMutex
	runSubs map[string]map[chan model.RunEvent]struct{}
	allSubs map[chan model.RunEvent]struct{}
}

func NewHub() *Hub {
	return &Hub{
		runSubs: make(map[string]map[chan model.RunEvent]struct{}),
		allSubs: make(map[chan model.RunEvent]struct{}),
	}
}

// SubscribeRun listens for live events belonging to a specific runID.
func (h *Hub) SubscribeRun(runID string) (<-chan model.RunEvent, func()) {
	ch := make(chan model.RunEvent, 128)
	h.mu.Lock()
	if h.runSubs[runID] == nil {
		h.runSubs[runID] = make(map[chan model.RunEvent]struct{})
	}
	h.runSubs[runID][ch] = struct{}{}
	h.mu.Unlock()

	unsub := func() {
		h.mu.Lock()
		if subs, ok := h.runSubs[runID]; ok {
			delete(subs, ch)
			if len(subs) == 0 {
				delete(h.runSubs, runID)
			}
		}
		h.mu.Unlock()
	}
	return ch, unsub
}

// SubscribeAll listens for run lifecycle events across all runs (useful for dashboard updates).
func (h *Hub) SubscribeAll() (<-chan model.RunEvent, func()) {
	ch := make(chan model.RunEvent, 64)
	h.mu.Lock()
	h.allSubs[ch] = struct{}{}
	h.mu.Unlock()

	unsub := func() {
		h.mu.Lock()
		delete(h.allSubs, ch)
		h.mu.Unlock()
	}
	return ch, unsub
}

// Publish broadcasts an event to run-specific subscribers (and lifecycle events to global subscribers).
func (h *Hub) Publish(runID string, ev model.RunEvent) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if subs, ok := h.runSubs[runID]; ok {
		for ch := range subs {
			select {
			case ch <- ev:
			default:
				// Drop if subscriber buffer is full so execution never blocks.
			}
		}
	}

	if ev.Type == "run_started" || ev.Type == "run_finished" {
		for ch := range h.allSubs {
			select {
			case ch <- ev:
			default:
			}
		}
	}
}
