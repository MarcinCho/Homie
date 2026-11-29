package httpapi_test

import (
	"context"
	"strings"
	"testing"
)

type calendarStatusResp struct {
	Active bool `json:"active"`
}

type calendarTokenResp struct {
	Token    string `json:"token"`
	FeedPath string `json:"feedPath"`
}

func uploadTestDoc(t *testing.T, c *client, title, validUntil string, sensitive bool) {
	t.Helper()
	fields := map[string]string{
		"title":    title,
		"category": "other",
	}
	if validUntil != "" {
		fields["validUntil"] = validUntil
	}
	if sensitive {
		fields["sensitive"] = "true"
	}
	rec := c.doMultipart("/api/v1/documents", fields, "doc.pdf", pdfContent(title))
	if rec.Code != 201 {
		t.Fatalf("upload doc %q: %d %s", title, rec.Code, rec.Body)
	}
}

func TestCalendarTokenLifecycleAndPermissions(t *testing.T) {
	e := newEnv(t)
	admin := e.client(t)
	setup(t, admin)
	member, _ := inviteMember(t, e, admin, "ola")
	other := e.secondHouseholdClient(t)

	// Member cannot read, rotate or revoke calendar token.
	if rec := member.do("GET", "/api/v1/household/calendar-token", nil); rec.Code != 403 {
		t.Fatalf("member GET status: got %d, want 403", rec.Code)
	}
	if rec := member.do("POST", "/api/v1/household/calendar-token", nil); rec.Code != 403 {
		t.Fatalf("member POST rotate: got %d, want 403", rec.Code)
	}
	if rec := member.do("DELETE", "/api/v1/household/calendar-token", nil); rec.Code != 403 {
		t.Fatalf("member DELETE revoke: got %d, want 403", rec.Code)
	}

	// Initially inactive.
	rec := admin.do("GET", "/api/v1/household/calendar-token", nil)
	if rec.Code != 200 {
		t.Fatalf("GET status: %d %s", rec.Code, rec.Body)
	}
	var st calendarStatusResp
	decode(t, rec, &st)
	if st.Active {
		t.Fatal("expected active=false initially")
	}

	// Rotate creates token and returns feedPath.
	rec = admin.do("POST", "/api/v1/household/calendar-token", nil)
	if rec.Code != 200 {
		t.Fatalf("POST rotate: %d %s", rec.Code, rec.Body)
	}
	var tok1 calendarTokenResp
	decode(t, rec, &tok1)
	if tok1.Token == "" || tok1.FeedPath != "/api/v1/calendar/"+tok1.Token+".ics" {
		t.Fatalf("unexpected token response: %+v", tok1)
	}

	// Status is now active (without exposing token).
	rec = admin.do("GET", "/api/v1/household/calendar-token", nil)
	decode(t, rec, &st)
	if !st.Active {
		t.Fatal("expected active=true")
	}
	if strings.Contains(rec.Body.String(), tok1.Token) {
		t.Fatal("GET status must not expose raw token")
	}

	// Second household status is still inactive.
	rec = other.do("GET", "/api/v1/household/calendar-token", nil)
	decode(t, rec, &st)
	if st.Active {
		t.Fatal("other household should have active=false")
	}

	// Public client (no cookies) can fetch feed with tok1.
	anon := e.client(t)
	if rec := anon.do("GET", tok1.FeedPath, nil); rec.Code != 200 {
		t.Fatalf("GET feed with tok1: %d %s", rec.Code, rec.Body)
	}

	// Rotating again invalidates tok1 and issues tok2.
	rec = admin.do("POST", "/api/v1/household/calendar-token", nil)
	if rec.Code != 200 {
		t.Fatalf("POST rotate 2: %d %s", rec.Code, rec.Body)
	}
	var tok2 calendarTokenResp
	decode(t, rec, &tok2)
	if tok2.Token == tok1.Token {
		t.Fatal("rotated token must differ")
	}
	if rec := anon.do("GET", tok1.FeedPath, nil); rec.Code != 404 {
		t.Fatalf("old token after rotation: got %d, want 404", rec.Code)
	}
	if rec := anon.do("GET", tok2.FeedPath, nil); rec.Code != 200 {
		t.Fatalf("new token after rotation: got %d, want 200", rec.Code)
	}

	// Revoking deletes token and returns 204; feed returns 404.
	if rec := admin.do("DELETE", "/api/v1/household/calendar-token", nil); rec.Code != 204 {
		t.Fatalf("DELETE revoke: %d %s", rec.Code, rec.Body)
	}
	if rec := anon.do("GET", tok2.FeedPath, nil); rec.Code != 404 {
		t.Fatalf("revoked token feed: got %d, want 404", rec.Code)
	}
	rec = admin.do("GET", "/api/v1/household/calendar-token", nil)
	decode(t, rec, &st)
	if st.Active {
		t.Fatal("expected active=false after revoke")
	}

	// Verify audit events were recorded.
	var rotCount, revCount int
	if err := e.st.DB().QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM audit_event WHERE type = 'calendar_token_rotated'`).Scan(&rotCount); err != nil || rotCount != 2 {
		t.Fatalf("audit rotated count = %d, err = %v", rotCount, err)
	}
	if err := e.st.DB().QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM audit_event WHERE type = 'calendar_token_revoked'`).Scan(&revCount); err != nil || revCount != 1 {
		t.Fatalf("audit revoked count = %d, err = %v", revCount, err)
	}
}

func TestCalendarFeedContentIsolationAndWindow(t *testing.T) {
	e := newEnv(t)
	// e.clock.Now() is 2026-11-01 12:00:00 UTC.
	// Window is [2026-10-18, 2027-03-01].
	admin := e.client(t)
	setup(t, admin)
	adminID := meID(t, admin)
	other := e.secondHouseholdClient(t)

	// 1. Meal in window (with recipe and cook) + meal outside window (20 days ago: 2026-10-12).
	rec := admin.do("POST", "/api/v1/recipes", map[string]any{
		"title":        "Zupa ogórkowa, z koperkiem; domowa",
		"baseServings": 4,
		"ingredients":  []map[string]any{{"name": "ogórek", "quantity": 2, "unit": "szt"}},
		"steps":        []string{"Ugotuj"},
	})
	if rec.Code != 201 {
		t.Fatalf("create recipe: %d %s", rec.Code, rec.Body)
	}
	var rcp struct{ ID string }
	decode(t, rec, &rcp)

	if rec := admin.do("POST", "/api/v1/plan/2026-11-02/entries", map[string]any{
		"date": "2026-11-03", "slot": "lunch", "recipeId": rcp.ID, "servings": 2, "cookUserId": adminID,
	}); rec.Code != 201 {
		t.Fatalf("add plan entry in window: %d %s", rec.Code, rec.Body)
	}
	if rec := admin.do("POST", "/api/v1/plan/2026-10-12/entries", map[string]any{
		"date": "2026-10-12", "slot": "dinner", "freeText": "Stary posiłek sprzed 20 dni", "servings": 2,
	}); rec.Code != 201 {
		t.Fatalf("add old plan entry: %d %s", rec.Code, rec.Body)
	}

	// 2. Open task in window + done task (must be excluded) + out-of-window task.
	if rec := admin.do("POST", "/api/v1/tasks", map[string]any{
		"title": "Wynieść śmieci", "assigneeId": adminID, "dueDate": "2026-11-05",
	}); rec.Code != 201 {
		t.Fatalf("create task: %d %s", rec.Code, rec.Body)
	}
	rec = admin.do("POST", "/api/v1/tasks", map[string]any{
		"title": "Zadanie ukończone", "dueDate": "2026-11-05",
	})
	var doneTask struct{ ID string }
	decode(t, rec, &doneTask)
	if rec := admin.do("PATCH", "/api/v1/tasks/"+doneTask.ID, map[string]any{"status": "done"}); rec.Code != 200 {
		t.Fatalf("complete task: %d %s", rec.Code, rec.Body)
	}

	// 3. Pending payment in window + paid payment (must be excluded).
	if rec := admin.do("POST", "/api/v1/payments", map[string]any{
		"title": "Czynsz", "direction": "out", "amountCents": 12050, "dueDate": "2026-11-10",
	}); rec.Code != 201 {
		t.Fatalf("create payment: %d %s", rec.Code, rec.Body)
	}
	rec = admin.do("POST", "/api/v1/payments", map[string]any{
		"title": "Opłacony rachunek", "direction": "out", "amountCents": 5000, "dueDate": "2026-11-10",
	})
	var paidPay struct{ ID string }
	decode(t, rec, &paidPay)
	if rec := admin.do("PATCH", "/api/v1/payments/"+paidPay.ID, map[string]any{"status": "paid"}); rec.Code != 200 {
		t.Fatalf("pay payment: %d %s", rec.Code, rec.Body)
	}

	// 4. Non-sensitive document in window + sensitive document in window (MUST NOT leak!).
	uploadTestDoc(t, admin, "Ubezpieczenie mieszkania", "2026-12-01", false)
	uploadTestDoc(t, admin, "Tajny paszport", "2026-12-01", true)

	// 5. Other household's event (must not appear in admin's feed).
	if rec := other.do("POST", "/api/v1/tasks", map[string]any{
		"title": "Zadanie obcego domu", "dueDate": "2026-11-05",
	}); rec.Code != 201 {
		t.Fatalf("other task: %d %s", rec.Code, rec.Body)
	}

	// Generate token for household A.
	rec = admin.do("POST", "/api/v1/household/calendar-token", nil)
	var tokA calendarTokenResp
	decode(t, rec, &tokA)

	// Generate token for household B.
	rec = other.do("POST", "/api/v1/household/calendar-token", nil)
	var tokB calendarTokenResp
	decode(t, rec, &tokB)

	anon := e.client(t)

	// Invalid / missing .ics suffix -> 404 (never 401).
	for _, badPath := range []string{
		"/api/v1/calendar/invalid-token.ics",
		"/api/v1/calendar/" + tokA.Token,
		"/api/v1/calendar/.ics",
	} {
		if rec := anon.do("GET", badPath, nil); rec.Code != 404 {
			t.Fatalf("GET %s: got %d, want 404", badPath, rec.Code)
		}
	}

	// Fetch feed A twice and verify headers, CRLF, content, escaping, and stable UIDs.
	rec1 := anon.do("GET", tokA.FeedPath, nil)
	if rec1.Code != 200 {
		t.Fatalf("GET feed A: %d %s", rec1.Code, rec1.Body)
	}
	if ct := rec1.Header().Get("Content-Type"); ct != "text/calendar; charset=utf-8" {
		t.Fatalf("Content-Type = %q", ct)
	}
	if cc := rec1.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q", cc)
	}
	if xcto := rec1.Header().Get("X-Content-Type-Options"); xcto != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", xcto)
	}

	body1 := rec1.Body.String()
	if !strings.HasSuffix(body1, "\r\n") || strings.Contains(strings.ReplaceAll(body1, "\r\n", ""), "\n") {
		t.Fatal("feed must use CRLF line endings exclusively")
	}

	unfolded := strings.ReplaceAll(body1, "\r\n ", "")
	for _, want := range []string{
		"BEGIN:VCALENDAR\r\n",
		"PRODID:-//Homie//Homie Calendar//PL\r\n",
		"DTSTART;VALUE=DATE:20261103\r\n",
		`SUMMARY:Obiad: Zupa ogórkowa\, z koperkiem\; domowa (gotuje: Marc)` + "\r\n",
		"SUMMARY:Zadanie: Wynieść śmieci (Marc)\r\n",
		`SUMMARY:Do zapłacenia: Czynsz (120\,50 PLN)` + "\r\n",
		"SUMMARY:Wygasa: Ubezpieczenie mieszkania\r\n",
	} {
		if !strings.Contains(unfolded, want) {
			t.Errorf("feed A missing %q in:\n%s", want, unfolded)
		}
	}
	for _, forbid := range []string{
		"Tajny paszport",
		"Stary posiłek sprzed 20 dni",
		"Zadanie ukończone",
		"Opłacony rachunek",
		"Zadanie obcego domu",
	} {
		if strings.Contains(unfolded, forbid) {
			t.Errorf("feed A must not contain %q", forbid)
		}
	}

	// Stable UIDs across repeated requests.
	e.clock.Advance(5 * 60 * 1e9)
	rec2 := anon.do("GET", tokA.FeedPath, nil)
	if rec2.Code != 200 {
		t.Fatalf("GET feed A second time: %d", rec2.Code)
	}
	extractUIDs := func(ics string) []string {
		var uids []string
		for _, line := range strings.Split(strings.ReplaceAll(ics, "\r\n ", ""), "\r\n") {
			if strings.HasPrefix(line, "UID:") {
				uids = append(uids, line)
			}
		}
		return uids
	}
	u1, u2 := extractUIDs(body1), extractUIDs(rec2.Body.String())
	if len(u1) != 4 || strings.Join(u1, ",") != strings.Join(u2, ",") {
		t.Fatalf("UIDs not stable or count wrong: %v vs %v", u1, u2)
	}

	// Feed B sees only household B's event.
	recB := anon.do("GET", tokB.FeedPath, nil)
	if recB.Code != 200 {
		t.Fatalf("GET feed B: %d", recB.Code)
	}
	unfoldedB := strings.ReplaceAll(recB.Body.String(), "\r\n ", "")
	if !strings.Contains(unfoldedB, "Zadanie obcego domu") || strings.Contains(unfoldedB, "Czynsz") {
		t.Fatalf("feed B isolation failed:\n%s", unfoldedB)
	}
}
