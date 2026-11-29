package calendar

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"mealplan/internal/domain"
)

const (
	crlf         = "\r\n"
	maxLineBytes = 75
)

type event struct {
	uid     string
	date    string // YYYY-MM-DD
	summary string
}

// RenderICS renders household calendar events as an RFC 5545 VCALENDAR document with CRLF line endings.
func RenderICS(feed domain.CalendarFeed, now time.Time) string {
	events := collectEvents(feed)
	dtstamp := now.UTC().Format("20060102T150405Z")

	var b strings.Builder
	writeLine(&b, "BEGIN:VCALENDAR")
	writeLine(&b, "VERSION:2.0")
	writeLine(&b, "PRODID:-//Homie//Homie Calendar//PL")
	writeLine(&b, "CALSCALE:GREGORIAN")

	for _, ev := range events {
		writeLine(&b, "BEGIN:VEVENT")
		writeLine(&b, "UID:"+ev.uid)
		writeLine(&b, "DTSTAMP:"+dtstamp)
		writeLine(&b, "DTSTART;VALUE=DATE:"+strings.ReplaceAll(ev.date, "-", ""))
		writeLine(&b, "SUMMARY:"+EscapeText(ev.summary))
		writeLine(&b, "END:VEVENT")
	}

	writeLine(&b, "END:VCALENDAR")
	return b.String()
}

func collectEvents(feed domain.CalendarFeed) []event {
	out := make([]event, 0, len(feed.Meals)+len(feed.Tasks)+len(feed.Payments)+len(feed.Documents)+len(feed.Assets))
	for _, m := range feed.Meals {
		summary := fmt.Sprintf("%s: %s", slotLabelPL(m.Slot), m.Title)
		if m.CookName != "" {
			summary += fmt.Sprintf(" (gotuje: %s)", m.CookName)
		}
		out = append(out, event{
			uid:     "homie-meal-" + m.ID + "@homie",
			date:    m.Date,
			summary: summary,
		})
	}
	for _, t := range feed.Tasks {
		summary := "Zadanie: " + t.Title
		if t.AssigneeName != "" {
			summary += fmt.Sprintf(" (%s)", t.AssigneeName)
		}
		out = append(out, event{
			uid:     "homie-task-" + t.ID + "@homie",
			date:    t.DueDate,
			summary: summary,
		})
	}
	for _, p := range feed.Payments {
		summary := fmt.Sprintf("Do zapłacenia: %s (%s)", p.Title, formatAmountPLN(p.AmountCents))
		out = append(out, event{
			uid:     "homie-payment-" + p.ID + "@homie",
			date:    p.DueDate,
			summary: summary,
		})
	}
	for _, d := range feed.Documents {
		out = append(out, event{
			uid:     "homie-document-" + d.ID + "@homie",
			date:    d.ValidUntil,
			summary: "Wygasa: " + d.Title,
		})
	}
	for _, a := range feed.Assets {
		out = append(out, event{
			uid:     "homie-asset-" + a.ID + "@homie",
			date:    a.WarrantyUntil,
			summary: "Gwarancja wygasa: " + a.Name,
		})
	}
	return out
}

func slotLabelPL(s domain.Slot) string {
	switch s {
	case domain.SlotBreakfast:
		return "Śniadanie"
	case domain.SlotLunch:
		return "Obiad"
	case domain.SlotDinner:
		return "Kolacja"
	case domain.SlotSnack:
		return "Przekąska"
	default:
		return string(s)
	}
}

func formatAmountPLN(cents int) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d,%02d PLN", sign, cents/100, cents%100)
}

// EscapeText escapes TEXT property values according to RFC 5545 section 3.3.11.
func EscapeText(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\n", `\n`)
	s = strings.ReplaceAll(s, ";", `\;`)
	s = strings.ReplaceAll(s, ",", `\,`)
	return s
}

// FoldLine folds a content line to at most 75 octets per RFC 5545 section 3.1,
// never splitting a multi-byte UTF-8 rune across a fold boundary.
func FoldLine(line string) string {
	if len(line) <= maxLineBytes {
		return line
	}
	var b strings.Builder
	b.Grow(len(line) + (len(line)/maxLineBytes)*3)
	curLen := 0
	for len(line) > 0 {
		_, rLen := utf8.DecodeRuneInString(line)
		if curLen+rLen > maxLineBytes {
			b.WriteString(crlf)
			b.WriteByte(' ')
			curLen = 1
		}
		b.WriteString(line[:rLen])
		curLen += rLen
		line = line[rLen:]
	}
	return b.String()
}

func writeLine(b *strings.Builder, line string) {
	b.WriteString(FoldLine(line))
	b.WriteString(crlf)
}
