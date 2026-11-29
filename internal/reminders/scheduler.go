package reminders

import (
	"context"
	"sync"
	"time"
)

// Scheduler dispatches daily reminder digests once per day at each user's configured local hour.
// Sent state is kept in memory per calendar day; a server restart within the same hour may re-send.
type Scheduler struct {
	svc       *Service
	mu        sync.Mutex
	sentDate  string
	sentUsers map[string]struct{}
}

// NewScheduler creates a daily reminder scheduler backed by svc.
func NewScheduler(svc *Service) *Scheduler {
	return &Scheduler{
		svc:       svc,
		sentUsers: make(map[string]struct{}),
	}
}

// Run starts the minute-ticking scheduler loop until ctx is cancelled.
func (sc *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case t := <-ticker.C:
			tickCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			sc.Tick(tickCtx, t)
			cancel()
		}
	}
}

// Tick processes all enabled users whose configured hour matches now.Hour() and who have not been handled today.
func (sc *Scheduler) Tick(ctx context.Context, now time.Time) {
	local := now.Local()
	today := local.Format("2006-01-02")
	docEnd := local.AddDate(0, 0, docWindowDays).Format("2006-01-02")
	hour := local.Hour()

	targets, err := sc.svc.st.EnabledReminderTargetsAtHour(ctx, hour)
	if err != nil {
		if ctx.Err() == nil {
			sc.svc.log.Warn("reminder targets query failed", "err", err)
		}
		return
	}
	if len(targets) == 0 {
		return
	}

	keys, err := sc.svc.EnsureVAPIDKeys(ctx)
	if err != nil {
		if ctx.Err() == nil {
			sc.svc.log.Warn("reminder vapid keys failed", "err", err)
		}
		return
	}

	type digest struct {
		title string
		body  string
	}
	digestCache := make(map[string]digest)

	for _, target := range targets {
		if sc.alreadyHandled(today, target.UserID) {
			continue
		}

		d, ok := digestCache[target.HouseholdID]
		if !ok {
			data, err := sc.svc.st.ReminderDigestData(ctx, target.HouseholdID, today, docEnd)
			if err != nil {
				if ctx.Err() == nil {
					sc.svc.log.Warn("reminder digest query failed", "household_id", target.HouseholdID, "err", err)
				}
				continue
			}
			title, body := BuildDigest(data, today)
			d = digest{title: title, body: body}
			digestCache[target.HouseholdID] = d
		}

		if d.body == "" {
			sc.markHandled(today, target.UserID)
			continue
		}

		subs, err := sc.svc.st.ListPushSubscriptions(ctx, target.UserID)
		if err != nil {
			if ctx.Err() == nil {
				sc.svc.log.Warn("reminder subscriptions query failed", "user_id", target.UserID, "err", err)
			}
			continue
		}

		sentCount := 0
		removedCount := 0
		for _, sub := range subs {
			removed, err := sc.svc.SendNotification(ctx, sub, keys, d.title, d.body)
			if err != nil {
				sc.svc.log.Warn("reminder push failed", "user_id", target.UserID, "endpoint", sub.Endpoint, "err", err)
				continue
			}
			if removed {
				removedCount++
				continue
			}
			sentCount++
		}

		sc.svc.log.Info("reminder processed", "user_id", target.UserID, "subscriptions", len(subs), "sent", sentCount, "removed", removedCount)
		sc.markHandled(today, target.UserID)
	}
}

func (sc *Scheduler) alreadyHandled(today, userID string) bool {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	if sc.sentDate != today {
		sc.sentDate = today
		sc.sentUsers = make(map[string]struct{})
		return false
	}
	_, ok := sc.sentUsers[userID]
	return ok
}

func (sc *Scheduler) markHandled(today, userID string) {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	if sc.sentDate != today {
		sc.sentDate = today
		sc.sentUsers = make(map[string]struct{})
	}
	sc.sentUsers[userID] = struct{}{}
}
