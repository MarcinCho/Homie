package httpapi_test

import (
	"net/url"
	"testing"
)

type reminderSettingsResp struct {
	Enabled        bool   `json:"enabled"`
	Hour           int    `json:"hour"`
	VAPIDPublicKey string `json:"vapidPublicKey"`
	PushActive     bool   `json:"pushActive"`
}

func TestRemindersContractAndUserIsolation(t *testing.T) {
	e := newEnv(t)
	admin := e.client(t)
	setup(t, admin)
	member, _ := inviteMember(t, e, admin, "ola")

	// 1. Default GET before anything is configured: enabled=false, hour=8, vapidPublicKey="", pushActive=false.
	rec := admin.do("GET", "/api/v1/me/reminders", nil)
	if rec.Code != 200 {
		t.Fatalf("GET reminders: %d %s", rec.Code, rec.Body)
	}
	var got reminderSettingsResp
	decode(t, rec, &got)
	if got.Enabled || got.Hour != 8 || got.VAPIDPublicKey != "" || got.PushActive {
		t.Fatalf("unexpected initial reminders: %+v", got)
	}

	// 2. PUT enables reminders and initializes VAPID public key lazily.
	rec = admin.do("PUT", "/api/v1/me/reminders", map[string]any{"enabled": true, "hour": 9})
	if rec.Code != 200 {
		t.Fatalf("PUT reminders: %d %s", rec.Code, rec.Body)
	}
	decode(t, rec, &got)
	if !got.Enabled || got.Hour != 9 || got.VAPIDPublicKey == "" || got.PushActive {
		t.Fatalf("unexpected after PUT: %+v", got)
	}
	vapidKey := got.VAPIDPublicKey

	// 3. Member in the same household has independent settings (enabled=false, hour=8, pushActive=false),
	//    while sharing the server's VAPID public key.
	rec = member.do("GET", "/api/v1/me/reminders", nil)
	if rec.Code != 200 {
		t.Fatalf("member GET reminders: %d %s", rec.Code, rec.Body)
	}
	var memberGot reminderSettingsResp
	decode(t, rec, &memberGot)
	if memberGot.Enabled || memberGot.Hour != 8 || memberGot.VAPIDPublicKey != vapidKey || memberGot.PushActive {
		t.Fatalf("unexpected member reminders: %+v", memberGot)
	}

	// 4. POST push-subscription registers subscription for admin; member still has pushActive=false.
	endpoint := "https://push.example/sub-admin-1"
	rec = admin.do("POST", "/api/v1/me/push-subscription", map[string]any{
		"endpoint": endpoint,
		"keys": map[string]string{
			"p256dh": "BOr7vJ8Z0w3Z0w3Z0w3Z0w3Z0w3Z0w3Z0w3Z0w3Z0w3Z0w3Z0w3Z0w3Z0w3Z0w3Z0w3Z0w3Z0w3Z0w3Z0w3Z0w0",
			"auth":   "dGVzdGF1dGhrZXkxMjM0NTY",
		},
	})
	if rec.Code != 204 {
		t.Fatalf("POST push-subscription: %d %s", rec.Code, rec.Body)
	}

	rec = admin.do("GET", "/api/v1/me/reminders", nil)
	decode(t, rec, &got)
	if !got.PushActive {
		t.Fatalf("expected pushActive=true for admin")
	}

	rec = member.do("GET", "/api/v1/me/reminders", nil)
	decode(t, rec, &memberGot)
	if memberGot.PushActive {
		t.Fatalf("member must not see admin's push subscription")
	}

	// 5. Member cannot delete admin's subscription.
	rec = member.do("DELETE", "/api/v1/me/push-subscription?endpoint="+url.QueryEscape(endpoint), nil)
	if rec.Code != 204 {
		t.Fatalf("member DELETE: %d %s", rec.Code, rec.Body)
	}
	rec = admin.do("GET", "/api/v1/me/reminders", nil)
	decode(t, rec, &got)
	if !got.PushActive {
		t.Fatalf("member DELETE must not remove admin's subscription")
	}

	// 6. Admin deletes own subscription; second DELETE is idempotent 204.
	rec = admin.do("DELETE", "/api/v1/me/push-subscription?endpoint="+url.QueryEscape(endpoint), nil)
	if rec.Code != 204 {
		t.Fatalf("admin DELETE: %d %s", rec.Code, rec.Body)
	}
	rec = admin.do("GET", "/api/v1/me/reminders", nil)
	decode(t, rec, &got)
	if got.PushActive {
		t.Fatalf("expected pushActive=false after DELETE")
	}
	rec = admin.do("DELETE", "/api/v1/me/push-subscription?endpoint="+url.QueryEscape(endpoint), nil)
	if rec.Code != 204 {
		t.Fatalf("idempotent DELETE: %d %s", rec.Code, rec.Body)
	}
}

func TestRemindersValidationCSRFAndAuth(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	setup(t, c)

	// Invalid hour -> 422 invalid_input
	for _, badHour := range []int{-1, 24, 100} {
		rec := c.do("PUT", "/api/v1/me/reminders", map[string]any{"enabled": true, "hour": badHour})
		if rec.Code != 422 {
			t.Fatalf("hour=%d: got %d, want 422 (%s)", badHour, rec.Code, rec.Body)
		}
		if code := errCode(t, rec); code != "invalid_input" {
			t.Fatalf("hour=%d: code=%q, want invalid_input", badHour, code)
		}
	}

	// Invalid endpoint / keys -> 422 invalid_input
	badSubs := []map[string]any{
		{"endpoint": "ftp://invalid.example/1", "keys": map[string]string{"p256dh": "AAAA", "auth": "AAAA"}},
		{"endpoint": "not-a-url", "keys": map[string]string{"p256dh": "AAAA", "auth": "AAAA"}},
		{"endpoint": "https://push.example/1", "keys": map[string]string{"p256dh": "", "auth": "AAAA"}},
		{"endpoint": "https://push.example/1", "keys": map[string]string{"p256dh": "AAAA", "auth": "!!!notbase64!!!"}},
	}
	for i, body := range badSubs {
		rec := c.do("POST", "/api/v1/me/push-subscription", body)
		if rec.Code != 422 {
			t.Fatalf("badSub[%d]: got %d, want 422 (%s)", i, rec.Code, rec.Body)
		}
		if code := errCode(t, rec); code != "invalid_input" {
			t.Fatalf("badSub[%d]: code=%q, want invalid_input", i, code)
		}
	}

	// Missing CSRF on mutating routes -> 403
	savedCSRF := c.csrf
	c.csrf = ""
	if rec := c.do("PUT", "/api/v1/me/reminders", map[string]any{"enabled": true, "hour": 8}); rec.Code != 403 {
		t.Fatalf("PUT without CSRF: got %d, want 403", rec.Code)
	}
	if rec := c.do("POST", "/api/v1/me/push-subscription", map[string]any{"endpoint": "https://push.example/1", "keys": map[string]string{"p256dh": "AAAA", "auth": "AAAA"}}); rec.Code != 403 {
		t.Fatalf("POST without CSRF: got %d, want 403", rec.Code)
	}
	if rec := c.do("DELETE", "/api/v1/me/push-subscription?endpoint=https://push.example/1", nil); rec.Code != 403 {
		t.Fatalf("DELETE without CSRF: got %d, want 403", rec.Code)
	}
	c.csrf = savedCSRF

	// Unauthenticated -> 401
	anon := e.client(t)
	if rec := anon.do("GET", "/api/v1/me/reminders", nil); rec.Code != 401 {
		t.Fatalf("anon GET: got %d, want 401", rec.Code)
	}
}
