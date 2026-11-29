package reminders

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"mealplan/internal/domain"
)

// BuildDigest formats a daily household reminder notification in Polish.
// Returns empty title and body when there is nothing to report so quiet days do not spam.
func BuildDigest(data domain.ReminderDigestData, today string) (title, body string) {
	var sections []string

	if len(data.Meals) > 0 {
		var lines []string
		lines = append(lines, "Posiłki:")
		for _, m := range data.Meals {
			line := fmt.Sprintf("- %s: %s", slotLabelPL(m.Slot), m.Title)
			if m.CookName != "" {
				line += fmt.Sprintf(" (gotuje: %s)", m.CookName)
			}
			lines = append(lines, line)
		}
		sections = append(sections, strings.Join(lines, "\n"))
	}

	if len(data.TasksDueToday) > 0 || data.OverdueTasksCount > 0 {
		var lines []string
		if len(data.TasksDueToday) > 0 {
			lines = append(lines, "Zadania na dziś:")
			for _, t := range data.TasksDueToday {
				line := "- " + t.Title
				if t.AssigneeName != "" {
					line += fmt.Sprintf(" (%s)", t.AssigneeName)
				}
				lines = append(lines, line)
			}
		}
		if data.OverdueTasksCount > 0 {
			lines = append(lines, fmt.Sprintf("Zaległe zadania: %d", data.OverdueTasksCount))
		}
		sections = append(sections, strings.Join(lines, "\n"))
	}

	if len(data.PaymentsDueToday) > 0 || data.OverduePaymentsCents > 0 {
		var lines []string
		if len(data.PaymentsDueToday) > 0 {
			lines = append(lines, "Płatności na dziś:")
			for _, p := range data.PaymentsDueToday {
				lines = append(lines, fmt.Sprintf("- %s (%s)", p.Title, formatAmountPLN(p.AmountCents)))
			}
		}
		if data.OverduePaymentsCents > 0 {
			lines = append(lines, fmt.Sprintf("Zaległe płatności: %s", formatAmountPLN(data.OverduePaymentsCents)))
		}
		sections = append(sections, strings.Join(lines, "\n"))
	}

	if len(data.ExpiringDocuments) > 0 {
		var lines []string
		lines = append(lines, "Wygasające dokumenty (7 dni):")
		for _, d := range data.ExpiringDocuments {
			lines = append(lines, fmt.Sprintf("- %s (do %s)", d.Title, d.ValidUntil))
		}
		sections = append(sections, strings.Join(lines, "\n"))
	}

	if len(data.ExpiringWarranties) > 0 {
		var lines []string
		lines = append(lines, "Gwarancje (7 dni):")
		for _, a := range data.ExpiringWarranties {
			lines = append(lines, fmt.Sprintf("- %s (do %s)", a.Name, a.WarrantyUntil))
		}
		sections = append(sections, strings.Join(lines, "\n"))
	}

	if len(sections) == 0 {
		return "", ""
	}

	title = fmt.Sprintf("Homie — przegląd dnia (%s)", today)
	return title, truncateUTF8(strings.Join(sections, "\n"), maxDigestBytes)
}

// maxDigestBytes: Web Push (RFC 8291) ogranicza payload do ~4 KiB. Przycinamy do
// bezpiecznego limitu, żeby jeden bardzo długi dzień nie zablokował powiadomienia.
const maxDigestBytes = 3500

// truncateUTF8 przcina tekst bez rocinania znaku UTF-8 i dokleja wielokropek.
func truncateUTF8(s string, max int) string {
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max] + "…"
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
