package calendar

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"mealplan/internal/domain"
)

func TestEscapeText(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"plain text", "plain text"},
		{"a, b; c\\d", `a\, b\; c\\d`},
		{"line1\nline2", `line1\nline2`},
		{"line1\r\nline2\rline3", `line1\nline2\nline3`},
		{`\,;\n`, `\\\,\;\\n`},
	}
	for _, tc := range cases {
		if got := EscapeText(tc.in); got != tc.want {
			t.Errorf("EscapeText(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFoldLine(t *testing.T) {
	short := strings.Repeat("a", 75)
	if got := FoldLine(short); got != short {
		t.Fatalf("75-byte line should not fold: got %q", got)
	}

	// Long ASCII line: check every physical line is <= 75 bytes and unfolds cleanly.
	longASCII := "SUMMARY:" + strings.Repeat("x", 200)
	folded := FoldLine(longASCII)
	lines := strings.Split(folded, crlf)
	if len(lines) < 3 {
		t.Fatalf("expected >= 3 folded lines, got %d", len(lines))
	}
	for i, l := range lines {
		if len(l) > 75 {
			t.Errorf("line %d exceeds 75 bytes (%d): %q", i, len(l), l)
		}
		if i > 0 && !strings.HasPrefix(l, " ") {
			t.Errorf("continuation line %d missing leading space: %q", i, l)
		}
	}
	unfolded := strings.ReplaceAll(folded, crlf+" ", "")
	if unfolded != longASCII {
		t.Errorf("unfolded = %q, want %q", unfolded, longASCII)
	}

	// Multi-byte UTF-8: Polish diacritics (2 bytes each) and 4-byte emoji.
	utfLine := "SUMMARY:" + strings.Repeat("zażółć gęślą jaźń 🍲 ", 8)
	foldedUTF := FoldLine(utfLine)
	for i, l := range strings.Split(foldedUTF, crlf) {
		if len(l) > 75 {
			t.Errorf("UTF line %d exceeds 75 bytes (%d): %q", i, len(l), l)
		}
		if !utf8.ValidString(l) {
			t.Errorf("UTF line %d is not valid UTF-8 (split mid-rune): %x", i, l)
		}
	}
	if got := strings.ReplaceAll(foldedUTF, crlf+" ", ""); got != utfLine {
		t.Errorf("unfolded UTF mismatch")
	}
}

func TestRenderICS(t *testing.T) {
	now := time.Date(2026, 11, 29, 10, 30, 0, 0, time.UTC)
	feed := domain.CalendarFeed{
		Meals: []domain.CalendarMeal{
			{ID: "m1", Date: "2026-11-29", Slot: domain.SlotLunch, Title: "Zupa, ogórkowa; z koperkiem", CookName: "Ala"},
			{ID: "m2", Date: "2026-11-30", Slot: domain.SlotBreakfast, Title: "Owsianka"},
		},
		Tasks: []domain.CalendarTask{
			{ID: "t1", Title: "Wynieść śmieci", DueDate: "2026-12-01", AssigneeName: "Jan"},
			{ID: "t2", Title: "Kupić żarówkę", DueDate: "2026-12-02"},
		},
		Payments: []domain.CalendarPayment{
			{ID: "p1", Title: "Czynsz", AmountCents: 245050, DueDate: "2026-12-10"},
		},
		Documents: []domain.CalendarDocument{
			{ID: "d1", Title: "OC samochodu\nToyota", ValidUntil: "2026-12-15"},
		},
		Assets: []domain.CalendarAsset{
			{ID: "a1", Name: "Telewizor Samsung 55", WarrantyUntil: "2026-12-20"},
		},
	}

	ics := RenderICS(feed, now)

	// Must end with CRLF and never contain bare LF.
	if !strings.HasSuffix(ics, crlf) {
		t.Fatal("ICS must end with CRLF")
	}
	stripped := strings.ReplaceAll(ics, crlf, "")
	if strings.Contains(stripped, "\n") || strings.Contains(stripped, "\r") {
		t.Fatal("ICS contains bare CR or LF")
	}

	// Unfold for content assertions.
	unfolded := strings.ReplaceAll(ics, crlf+" ", "")
	for _, want := range []string{
		"BEGIN:VCALENDAR\r\n",
		"VERSION:2.0\r\n",
		"PRODID:-//Homie//Homie Calendar//PL\r\n",
		"CALSCALE:GREGORIAN\r\n",
		"UID:homie-meal-m1@homie\r\n",
		"DTSTAMP:20261129T103000Z\r\n",
		"DTSTART;VALUE=DATE:20261129\r\n",
		`SUMMARY:Obiad: Zupa\, ogórkowa\; z koperkiem (gotuje: Ala)` + "\r\n",
		"UID:homie-meal-m2@homie\r\n",
		"SUMMARY:Śniadanie: Owsianka\r\n",
		"UID:homie-task-t1@homie\r\n",
		"SUMMARY:Zadanie: Wynieść śmieci (Jan)\r\n",
		"UID:homie-task-t2@homie\r\n",
		"SUMMARY:Zadanie: Kupić żarówkę\r\n",
		"UID:homie-payment-p1@homie\r\n",
		`SUMMARY:Do zapłacenia: Czynsz (2450\,50 PLN)` + "\r\n",
		"UID:homie-document-d1@homie\r\n",
		`SUMMARY:Wygasa: OC samochodu\nToyota` + "\r\n",
		"UID:homie-asset-a1@homie\r\n",
		"DTSTART;VALUE=DATE:20261220\r\n",
		"SUMMARY:Gwarancja wygasa: Telewizor Samsung 55\r\n",
		"END:VCALENDAR\r\n",
	} {
		if !strings.Contains(unfolded, want) {
			t.Errorf("missing %q in:\n%s", want, unfolded)
		}
	}
}
