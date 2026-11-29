// Package tasks holds the household tasks and chores use cases.
package tasks

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"mealplan/internal/auth"
	"mealplan/internal/domain"
)

const (
	dateLayout  = "2006-01-02"
	maxTitleLen = 200
	maxDescLen  = 2000
)

// Repo definiuje operacje persystencji wymagane przez serwis zadań.
type Repo interface {
	InsertTask(ctx context.Context, t domain.Task) error
	TaskByID(ctx context.Context, householdID, id string) (domain.Task, error)
	ListTasks(ctx context.Context, householdID string, f domain.TaskFilter) ([]domain.Task, error)
	UpdateTask(ctx context.Context, t domain.Task) error
	CompleteTask(ctx context.Context, done domain.Task, next *domain.Task) error
	DeleteTask(ctx context.Context, householdID, id string) error
	IsHouseholdMember(ctx context.Context, householdID, userID string) (bool, error)
}

// CreateInput opisuje dane wejściowe do utworzenia zadania.
type CreateInput struct {
	Title              string
	Description        string
	AssigneeID         string
	DueDate            string
	Priority           domain.TaskPriority
	Category           domain.TaskCategory
	RecurrenceInterval int
	RecurrenceUnit     domain.RecurrenceUnit
}

// PatchInput opisuje częściową aktualizację zadania; pola nil pozostają bez zmian.
type PatchInput struct {
	Title              *string
	Description        *string
	AssigneeID         *string
	DueDate            *string
	Priority           *domain.TaskPriority
	Category           *domain.TaskCategory
	RecurrenceInterval *int
	RecurrenceUnit     *domain.RecurrenceUnit
	Status             *domain.TaskStatus
}

// Service realizuje logikę biznesową modułu zadań bez zależności od HTTP.
type Service struct {
	repo Repo
	now  func() time.Time
}

// New tworzy nowy serwis zadań. Gdy now jest nil, używa time.Now.
func New(repo Repo, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{repo: repo, now: now}
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{domain.ErrInvalid}, a...)...)
}

func parseDate(s string) (time.Time, error) {
	t, err := time.Parse(dateLayout, s)
	if err != nil || t.Format(dateLayout) != s {
		return time.Time{}, invalid("date must be in YYYY-MM-DD format")
	}
	return t.UTC(), nil
}

func validateTitle(raw string) (string, error) {
	if domain.HasControl(raw) {
		return "", invalid("title must not contain control characters")
	}
	t := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(t)
	if n < 1 || n > maxTitleLen {
		return "", invalid("title must be 1 to %d characters", maxTitleLen)
	}
	return t, nil
}

func validateDescription(raw string) (string, error) {
	if domain.HasControl(raw) {
		return "", invalid("description must not contain control characters")
	}
	d := strings.TrimSpace(raw)
	if utf8.RuneCountInString(d) > maxDescLen {
		return "", invalid("description must be at most %d characters", maxDescLen)
	}
	return d, nil
}

func validateRecurrence(interval int, unit domain.RecurrenceUnit) error {
	if interval == 0 && unit == "" {
		return nil
	}
	if interval <= 0 || unit == "" {
		return invalid("recurrenceInterval (> 0) and recurrenceUnit must both be set or both empty")
	}
	if !unit.Valid() {
		return invalid("recurrenceUnit must be day, week or month")
	}
	return nil
}

func (s *Service) validateAssignee(ctx context.Context, householdID, assigneeID string) error {
	if assigneeID == "" {
		return nil
	}
	ok, err := s.repo.IsHouseholdMember(ctx, householdID, assigneeID)
	if err != nil {
		return err
	}
	if !ok {
		return invalid("assignee must be a member of the household")
	}
	return nil
}

// Create tworzy nowe otwarte zadanie w gospodarstwie.
func (s *Service) Create(ctx context.Context, householdID, actorID string, in CreateInput) (domain.Task, error) {
	title, err := validateTitle(in.Title)
	if err != nil {
		return domain.Task{}, err
	}
	desc, err := validateDescription(in.Description)
	if err != nil {
		return domain.Task{}, err
	}
	if in.DueDate != "" {
		if _, err := parseDate(in.DueDate); err != nil {
			return domain.Task{}, err
		}
	}
	prio := in.Priority
	if prio == "" {
		prio = domain.TaskPriorityNormal
	}
	if !prio.Valid() {
		return domain.Task{}, invalid("priority must be low, normal or high")
	}
	cat := in.Category
	if cat == "" {
		cat = domain.TaskCategoryOther
	}
	if !cat.Valid() {
		return domain.Task{}, invalid("category must be chores, paperwork, maintenance, shopping or other")
	}
	if err := validateRecurrence(in.RecurrenceInterval, in.RecurrenceUnit); err != nil {
		return domain.Task{}, err
	}
	if err := s.validateAssignee(ctx, householdID, in.AssigneeID); err != nil {
		return domain.Task{}, err
	}

	now := s.now().UTC()
	t := domain.Task{
		ID:                 auth.NewID(),
		HouseholdID:        householdID,
		Title:              title,
		Description:        desc,
		AssigneeID:         in.AssigneeID,
		DueDate:            in.DueDate,
		Priority:           prio,
		Category:           cat,
		RecurrenceInterval: in.RecurrenceInterval,
		RecurrenceUnit:     in.RecurrenceUnit,
		Status:             domain.TaskStatusOpen,
		CreatedAt:          now,
		UpdatedAt:          now,
		CreatedBy:          actorID,
	}
	if err := s.repo.InsertTask(ctx, t); err != nil {
		return domain.Task{}, err
	}
	return t, nil
}

// Get zwraca pojedyncze zadanie gospodarstwa.
func (s *Service) Get(ctx context.Context, householdID, id string) (domain.Task, error) {
	return s.repo.TaskByID(ctx, householdID, id)
}

// List zwraca przefiltrowaną listę zadań gospodarstwa.
func (s *Service) List(ctx context.Context, householdID string, f domain.TaskFilter) ([]domain.Task, error) {
	switch f.Status {
	case "", string(domain.TaskStatusOpen), string(domain.TaskStatusDone), string(domain.TaskStatusCancelled), "all":
	default:
		return nil, invalid("status must be open, done, cancelled or all")
	}
	if f.Category != "" && !domain.TaskCategory(f.Category).Valid() {
		return nil, invalid("category must be chores, paperwork, maintenance, shopping or other")
	}
	if f.DueBefore != "" {
		if _, err := parseDate(f.DueBefore); err != nil {
			return nil, err
		}
	}
	if f.Overdue && f.Today == "" {
		f.Today = s.now().UTC().Format(dateLayout)
	}
	return s.repo.ListTasks(ctx, householdID, f)
}

// Patch aktualizuje zadanie; przejście na status "done" ustawia done_at/done_by i dla
// zadań cyklicznych tworzy w tej samej transakcji następne otwarte zadanie.
func (s *Service) Patch(ctx context.Context, householdID, id, actorID string, in PatchInput) (domain.Task, error) {
	cur, err := s.repo.TaskByID(ctx, householdID, id)
	if err != nil {
		return domain.Task{}, err
	}
	prevStatus := cur.Status

	if in.Title != nil {
		t, err := validateTitle(*in.Title)
		if err != nil {
			return domain.Task{}, err
		}
		cur.Title = t
	}
	if in.Description != nil {
		d, err := validateDescription(*in.Description)
		if err != nil {
			return domain.Task{}, err
		}
		cur.Description = d
	}
	if in.AssigneeID != nil {
		if err := s.validateAssignee(ctx, householdID, *in.AssigneeID); err != nil {
			return domain.Task{}, err
		}
		cur.AssigneeID = *in.AssigneeID
	}
	if in.DueDate != nil {
		if *in.DueDate != "" {
			if _, err := parseDate(*in.DueDate); err != nil {
				return domain.Task{}, err
			}
		}
		cur.DueDate = *in.DueDate
	}
	if in.Priority != nil {
		if !in.Priority.Valid() {
			return domain.Task{}, invalid("priority must be low, normal or high")
		}
		cur.Priority = *in.Priority
	}
	if in.Category != nil {
		if !in.Category.Valid() {
			return domain.Task{}, invalid("category must be chores, paperwork, maintenance, shopping or other")
		}
		cur.Category = *in.Category
	}
	if in.RecurrenceInterval != nil {
		cur.RecurrenceInterval = *in.RecurrenceInterval
	}
	if in.RecurrenceUnit != nil {
		cur.RecurrenceUnit = *in.RecurrenceUnit
	}
	if err := validateRecurrence(cur.RecurrenceInterval, cur.RecurrenceUnit); err != nil {
		return domain.Task{}, err
	}
	if in.Status != nil {
		if !in.Status.Valid() {
			return domain.Task{}, invalid("status must be open, done or cancelled")
		}
		cur.Status = *in.Status
	}

	now := s.now().UTC()
	cur.UpdatedAt = now

	// Przejście na status "done" zapisuje metadane ukończenia i ewentualnie tworzy kolejną instancję.
	if cur.Status == domain.TaskStatusDone && prevStatus != domain.TaskStatusDone {
		cur.DoneAt = &now
		cur.DoneBy = actorID

		var next *domain.Task
		if cur.RecurrenceInterval > 0 && cur.RecurrenceUnit != "" {
			nextDue := nextDueDate(cur.DueDate, now, cur.RecurrenceInterval, cur.RecurrenceUnit)
			n := domain.Task{
				ID:                 auth.NewID(),
				HouseholdID:        cur.HouseholdID,
				Title:              cur.Title,
				Description:        cur.Description,
				AssigneeID:         cur.AssigneeID,
				DueDate:            nextDue,
				Priority:           cur.Priority,
				Category:           cur.Category,
				RecurrenceInterval: cur.RecurrenceInterval,
				RecurrenceUnit:     cur.RecurrenceUnit,
				Status:             domain.TaskStatusOpen,
				CreatedAt:          now,
				UpdatedAt:          now,
				CreatedBy:          actorID,
			}
			next = &n
		}
		if err := s.repo.CompleteTask(ctx, cur, next); err != nil {
			return domain.Task{}, err
		}
		return cur, nil
	}

	// Ponowne otwarcie lub anulowanie czyści ślad ukończenia.
	if cur.Status != domain.TaskStatusDone {
		cur.DoneAt = nil
		cur.DoneBy = ""
	}

	if err := s.repo.UpdateTask(ctx, cur); err != nil {
		return domain.Task{}, err
	}
	return cur, nil
}

// Delete usuwa zadanie należące do gospodarstwa.
func (s *Service) Delete(ctx context.Context, householdID, id string) error {
	return s.repo.DeleteTask(ctx, householdID, id)
}

// nextDueDate wylicza termin kolejnej instancji: max(dawny due, dziś) + interwał
// (albo dziś + interwał, gdy zadanie nie miało terminu).
func nextDueDate(curDue string, now time.Time, interval int, unit domain.RecurrenceUnit) string {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	base := today
	if curDue != "" {
		if parsed, err := parseDate(curDue); err == nil && parsed.After(today) {
			base = parsed
		}
	}
	return addInterval(base, interval, unit).Format(dateLayout)
}

func addInterval(base time.Time, interval int, unit domain.RecurrenceUnit) time.Time {
	switch unit {
	case domain.RecurrenceDay:
		return base.AddDate(0, 0, interval)
	case domain.RecurrenceWeek:
		return base.AddDate(0, 0, interval*7)
	case domain.RecurrenceMonth:
		y, m, d := base.Date()
		first := time.Date(y, m+time.Month(interval), 1, 0, 0, 0, 0, time.UTC)
		lastDay := first.AddDate(0, 1, -1).Day()
		if d > lastDay {
			d = lastDay
		}
		return time.Date(first.Year(), first.Month(), d, 0, 0, 0, 0, time.UTC)
	default:
		return base
	}
}
