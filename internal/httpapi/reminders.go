package httpapi

import (
	"net/http"

	"mealplan/internal/reminders"
)

type reminderSettingsJSON struct {
	Enabled        bool   `json:"enabled"`
	Hour           int    `json:"hour"`
	VAPIDPublicKey string `json:"vapidPublicKey"`
	PushActive     bool   `json:"pushActive"`
}

func toReminderSettingsJSON(v reminders.SettingsView) reminderSettingsJSON {
	return reminderSettingsJSON{
		Enabled:        v.Enabled,
		Hour:           v.Hour,
		VAPIDPublicKey: v.VAPIDPublicKey,
		PushActive:     v.PushActive,
	}
}

func (s *Server) handleGetReminders(w http.ResponseWriter, r *http.Request) {
	v, err := s.deps.Reminders.GetSettings(r.Context(), principalFrom(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toReminderSettingsJSON(v))
}

func (s *Server) handlePutReminders(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool `json:"enabled"`
		Hour    int  `json:"hour"`
	}
	if !decode(w, r, &in) {
		return
	}
	v, err := s.deps.Reminders.SaveSettings(r.Context(), principalFrom(r), in.Enabled, in.Hour)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toReminderSettingsJSON(v))
}

func (s *Server) handleSubscribePush(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.deps.Reminders.Subscribe(r.Context(), principalFrom(r), in.Endpoint, in.Keys.P256dh, in.Keys.Auth); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUnsubscribePush(w http.ResponseWriter, r *http.Request) {
	endpoint := r.URL.Query().Get("endpoint")
	if err := s.deps.Reminders.Unsubscribe(r.Context(), principalFrom(r), endpoint); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
