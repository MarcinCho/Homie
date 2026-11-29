package domain

import (
	"fmt"
	"time"
)

// AddMonthsClamped dodaje miesiące do daty, przycinając dzień miesiąca do
// ostatniego dnia wyniku (31 sty + 1 mies. → 28/29 lut). Jedna wersja dla
// gwarancji (assets), płatności (finance) i wszędzie tam, gdzie liczony jest
// następny termin miesięczny — wcześniej każda domena trzymała własną kopię.
func AddMonthsClamped(d time.Time, months int) time.Time {
	y, m, day := d.Date()
	total := y*12 + int(m) - 1 + months
	ny := total / 12
	nm := time.Month(total%12 + 1)
	lastDay := time.Date(ny, nm+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(ny, nm, day, 0, 0, 0, 0, time.UTC)
}

// FormatPLN zapisuje grosze jako kwotę PLN z przecinkiem ("12,50 PLN");
// wartości ujemne z minusem. Jedna wersja dla kanału iCal i porannego
// przeglądu — wcześniej były dwie identyczne kopie.
func FormatPLN(cents int) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d,%02d PLN", sign, cents/100, cents%100)
}
