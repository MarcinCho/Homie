package domain

import "time"

// DefaultReminderHour is the default local hour (0-23) for daily PWA reminders.
const DefaultReminderHour = 8

// ReminderSettings stores a user's daily reminder preferences.
type ReminderSettings struct {
	UserID    string
	Enabled   bool
	Hour      int
	UpdatedAt time.Time
}

// PushSubscription stores one Web Push subscription (device/browser) for a user.
type PushSubscription struct {
	ID        string
	UserID    string
	Endpoint  string
	P256dh    string
	Auth      string
	CreatedAt time.Time
}

// PushKeys stores the server's singleton VAPID P-256 keypair.
type PushKeys struct {
	PublicKey  string
	PrivateKey string
	CreatedAt  time.Time
}

// ReminderTarget identifies a user and household eligible for a scheduled reminder.
type ReminderTarget struct {
	UserID      string
	HouseholdID string
}

// ReminderDigestData holds all household items projected into a daily reminder digest.
type ReminderDigestData struct {
	Meals                []CalendarMeal
	TasksDueToday        []CalendarTask
	OverdueTasksCount    int
	PaymentsDueToday     []CalendarPayment
	OverduePaymentsCents int
	ExpiringDocuments    []CalendarDocument
	ExpiringWarranties   []CalendarAsset
}
