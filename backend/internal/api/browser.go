package api

import (
	"errors"
	"net/http"

	"github.com/ayyshim/teef/backend/internal/scheduler"
)

// Managed browser endpoints (see scheduler/browser.go). Sessions run on the pod's device;
// the hub relays control and input to it.

func (s *Server) handleListBrowserSessions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"sessions": s.scheduler.BrowserSessions(r.PathValue("id"))})
}

func (s *Server) handleBrowserControl(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, err := s.scheduler.BrowserControl(r.Context(), r.PathValue("id"), r.PathValue("podId"), action)
		if err != nil {
			writeBrowserError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sess)
	}
}

func (s *Server) handleBrowserInput(w http.ResponseWriter, r *http.Request) {
	var in scheduler.WebBrowserInput
	if err := decodeJSON(r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid input event"})
		return
	}
	if err := s.scheduler.BrowserInput(r.PathValue("id"), r.PathValue("podId"), in); err != nil {
		writeBrowserError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeBrowserError(w http.ResponseWriter, err error) {
	status := http.StatusConflict
	switch {
	case errors.Is(err, scheduler.ErrBrowserNotFound):
		status = http.StatusNotFound
	case errors.Is(err, scheduler.ErrBrowserOffline):
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, map[string]any{"error": err.Error()})
}
