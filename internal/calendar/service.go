package calendar

import (
	"context"
	"time"

	"mealplan/internal/auth"
	"mealplan/internal/domain"
	"mealplan/internal/store"
)

const (
	feedPastDays   = 14
	feedFutureDays = 120
)

type Service struct {
	st  *store.Store
	now func() time.Time
}

func New(st *store.Store, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{st: st, now: now}
}

func (s *Service) RotateToken(ctx context.Context, p auth.Principal) (string, error) {
	if p.Role != domain.RoleAdmin {
		return "", auth.ErrForbidden
	}
	raw, hash, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	now := s.now()
	if err := s.st.UpsertCalendarToken(ctx, p.HouseholdID, hash, now); err != nil {
		return "", err
	}
	_ = s.st.InsertAudit(ctx, domain.AuditEvent{
		ID:          auth.NewID(),
		HouseholdID: p.HouseholdID,
		UserID:      p.UserID,
		Type:        domain.AuditCalendarTokenRotated,
		At:          now,
	})
	return raw, nil
}

func (s *Service) RevokeToken(ctx context.Context, p auth.Principal) error {
	if p.Role != domain.RoleAdmin {
		return auth.ErrForbidden
	}
	if err := s.st.DeleteCalendarToken(ctx, p.HouseholdID); err != nil {
		return err
	}
	_ = s.st.InsertAudit(ctx, domain.AuditEvent{
		ID:          auth.NewID(),
		HouseholdID: p.HouseholdID,
		UserID:      p.UserID,
		Type:        domain.AuditCalendarTokenRevoked,
		At:          s.now(),
	})
	return nil
}

func (s *Service) TokenStatus(ctx context.Context, p auth.Principal) (bool, error) {
	if p.Role != domain.RoleAdmin {
		return false, auth.ErrForbidden
	}
	return s.st.HasCalendarToken(ctx, p.HouseholdID)
}

func (s *Service) FeedByToken(ctx context.Context, rawToken string) (string, error) {
	if rawToken == "" {
		return "", store.ErrNotFound
	}
	hash := auth.HashToken(rawToken)
	householdID, err := s.st.HouseholdByCalendarTokenHash(ctx, hash)
	if err != nil {
		return "", err
	}
	now := s.now().UTC()
	fromDate := now.AddDate(0, 0, -feedPastDays).Format("2006-01-02")
	toDate := now.AddDate(0, 0, feedFutureDays).Format("2006-01-02")
	feed, err := s.st.CalendarFeedData(ctx, householdID, fromDate, toDate)
	if err != nil {
		return "", err
	}
	return RenderICS(feed, now), nil
}
