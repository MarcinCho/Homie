package httpapi

import (
	"net/http"
	"strings"
)

func (s *Server) handleGetCalendarToken(w http.ResponseWriter, r *http.Request) {
	active, err := s.deps.Calendar.TokenStatus(r.Context(), principalFrom(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"active": active})
}

func (s *Server) handleRotateCalendarToken(w http.ResponseWriter, r *http.Request) {
	raw, err := s.deps.Calendar.RotateToken(r.Context(), principalFrom(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"token":    raw,
		"feedPath": "/api/v1/calendar/" + raw + ".ics",
	})
}

func (s *Server) handleRevokeCalendarToken(w http.ResponseWriter, r *http.Request) {
	if err := s.deps.Calendar.RevokeToken(r.Context(), principalFrom(r)); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCalendarFeed(w http.ResponseWriter, r *http.Request) {
	raw := r.PathValue("token")
	token, ok := strings.CutSuffix(raw, ".ics")
	if !ok || token == "" {
		writeError(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	ics, err := s.deps.Calendar.FeedByToken(r.Context(), token)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(ics))
}
