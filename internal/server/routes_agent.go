package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/renewa/renewa/internal/agent"
	"github.com/renewa/renewa/internal/model"
)

func (a *App) registerAgentRoutes(authed chi.Router) {
	// AI Agent, Copilot SSE, Watchdog & Human-in-the-loop Inbox
	authed.Get("/agent/config", func(w http.ResponseWriter, r *http.Request) {
		cfgDTO, err := a.Agent.GetAiConfig(r.Context(), currentUser(r).ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"config": cfgDTO})
	})

	authed.Put("/agent/config", func(w http.ResponseWriter, r *http.Request) {
		var in agent.UpsertAiConfigInput
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		cfgDTO, err := a.Agent.UpsertAiConfig(r.Context(), currentUser(r).ID, in)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"config": cfgDTO})
	})

	authed.Post("/agent/config/test", func(w http.ResponseWriter, r *http.Request) {
		res, err := a.Agent.TestAiConfig(r.Context(), currentUser(r).ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	authed.Post("/agent/ingest", func(w http.ResponseWriter, r *http.Request) {
		var in agent.IngestInput
		if err := decodeJSONLimit(r, &in, 25*1024*1024); err != nil {
			writeError(w, err)
			return
		}
		props, err := a.Agent.IngestMultimodal(r.Context(), currentUser(r).ID, in)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"proposals": props})
	})

	authed.Post("/agent/chat", func(w http.ResponseWriter, r *http.Request) {
		var in agent.ChatInput
		if err := decodeJSONLimit(r, &in, 25*1024*1024); err != nil {
			writeError(w, err)
			return
		}
		if !in.Stream {
			res, err := a.Agent.Chat(r.Context(), currentUser(r).ID, in, nil)
			if err != nil {
				writeError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, res)
			return
		}

		flusher, canFlush := w.(http.Flusher)
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)

		var writeMu sync.Mutex
		sendSSE := func(event string, payload any) {
			writeMu.Lock()
			defer writeMu.Unlock()
			b, _ := json.Marshal(payload)
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, string(b))
			if canFlush {
				flusher.Flush()
			}
		}

		res, err := a.Agent.Chat(r.Context(), currentUser(r).ID, in, &agent.ChatStreamCallbacks{
			OnDelta: func(chunk string) {
				sendSSE("delta", map[string]any{"type": "delta", "delta": chunk})
			},
			OnCard: func(card agent.ChatCard) {
				sendSSE("card", map[string]any{"type": "card", "card": card})
			},
			OnProposal: func(proposal model.AgentProposal) {
				sendSSE("proposal", map[string]any{"type": "proposal", "proposal": proposal})
			},
		})
		if err != nil {
			sendSSE("error", map[string]any{"type": "error", "message": err.Error()})
			return
		}
		sendSSE("done", map[string]any{"type": "done", "reply": res.Reply})
	})

	authed.Post("/agent/watchdog/run", func(w http.ResponseWriter, r *http.Request) {
		res, err := a.Agent.RunWatchdog(r.Context(), currentUser(r).ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	authed.Get("/inbox/proposals", func(w http.ResponseWriter, r *http.Request) {
		status := r.URL.Query().Get("status")
		items, pendingCnt, err := a.Agent.ListProposals(r.Context(), currentUser(r).ID, status)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items":        items,
			"pendingCount": pendingCnt,
		})
	})

	authed.Post("/inbox/proposals/{id}/approve", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			OverridePayload json.RawMessage `json:"overridePayload"`
			EditedPayload   json.RawMessage `json:"editedPayload"`
		}
		if r.ContentLength > 0 {
			_ = decodeJSON(r, &body)
		}
		override := body.OverridePayload
		if len(override) == 0 {
			override = body.EditedPayload
		}
		prop, applied, err := a.Agent.ApproveProposal(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), override)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"proposal":      prop,
			"appliedResult": applied,
		})
	})

	authed.Post("/inbox/proposals/{id}/reject", func(w http.ResponseWriter, r *http.Request) {
		prop, err := a.Agent.RejectProposal(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"proposal": prop})
	})
}
