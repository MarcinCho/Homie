package tasks_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"mealplan/internal/domain"
	"mealplan/internal/store"
	"mealplan/internal/store/storetest"
	"mealplan/internal/tasks"
)

type taskFixture struct {
	st  *store.Store
	svc *tasks.Service
	now time.Time
}

func newFixture(t *testing.T) *taskFixture {
	t.Helper()
	st := store.New(storetest.Open(t))
	ctx := context.Background()
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

	if err := st.CreateHouseholdWithAdmin(ctx,
		domain.Household{ID: "h1", Name: "Dom", CreatedAt: now},
		domain.User{ID: "u1", Login: "ala", PasswordHash: "x", DisplayName: "Ala", CreatedAt: now},
		false,
	); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateHouseholdWithAdmin(ctx,
		domain.Household{ID: "h2", Name: "Obcy", CreatedAt: now},
		domain.User{ID: "u2", Login: "bob", PasswordHash: "x", DisplayName: "Bob", CreatedAt: now},
		false,
	); err != nil {
		t.Fatal(err)
	}

	f := &taskFixture{st: st, now: now}
	f.svc = tasks.New(st, func() time.Time { return f.now })
	return f
}

func TestCreateValidationAndForeignAssignee(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	cases := []struct {
		name string
		in   tasks.CreateInput
	}{
		{"empty title", tasks.CreateInput{Title: "   "}},
		{"title too long", tasks.CreateInput{Title: strings.Repeat("a", 201)}},
		{"title control char", tasks.CreateInput{Title: "abc\x00def"}},
		{"desc too long", tasks.CreateInput{Title: "Ok", Description: strings.Repeat("b", 2001)}},
		{"desc control char", tasks.CreateInput{Title: "Ok", Description: "a\x07b"}},
		{"bad due date", tasks.CreateInput{Title: "Ok", DueDate: "2026-02-30"}},
		{"bad priority", tasks.CreateInput{Title: "Ok", Priority: "urgent"}},
		{"bad category", tasks.CreateInput{Title: "Ok", Category: "work"}},
		{"interval without unit", tasks.CreateInput{Title: "Ok", RecurrenceInterval: 2}},
		{"unit without interval", tasks.CreateInput{Title: "Ok", RecurrenceUnit: domain.RecurrenceDay}},
		{"negative interval", tasks.CreateInput{Title: "Ok", RecurrenceInterval: -1, RecurrenceUnit: domain.RecurrenceDay}},
		{"bad unit", tasks.CreateInput{Title: "Ok", RecurrenceInterval: 1, RecurrenceUnit: "year"}},
		{"foreign assignee", tasks.CreateInput{Title: "Ok", AssigneeID: "u2"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := f.svc.Create(ctx, "h1", "u1", tc.in); !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("got %v, want domain.ErrInvalid", err)
			}
		})
	}
}

func TestRecurrenceDayWeekMonthAndAnchoring(t *testing.T) {
	ctx := context.Background()

	cases := []struct {
		name     string
		due      string
		interval int
		unit     domain.RecurrenceUnit
		wantDue  string
	}{
		{
			name:     "future due + day",
			due:      "2026-12-02",
			interval: 3,
			unit:     domain.RecurrenceDay,
			wantDue:  "2026-12-05",
		},
		{
			name:     "overdue anchors to today + week",
			due:      "2026-11-10",
			interval: 2,
			unit:     domain.RecurrenceWeek,
			wantDue:  "2026-12-13", // today (2026-11-29) + 14 dni
		},
		{
			name:     "no due anchors to today + month",
			due:      "",
			interval: 1,
			unit:     domain.RecurrenceMonth,
			wantDue:  "2026-12-29",
		},
		{
			name:     "month end clamps to feb 28",
			due:      "2027-01-31",
			interval: 1,
			unit:     domain.RecurrenceMonth,
			wantDue:  "2027-02-28",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			created, err := f.svc.Create(ctx, "h1", "u1", tasks.CreateInput{
				Title:              "Zadanie cykliczne",
				Description:        "Opis",
				AssigneeID:         "u1",
				DueDate:            tc.due,
				Priority:           domain.TaskPriorityHigh,
				Category:           domain.TaskCategoryMaintenance,
				RecurrenceInterval: tc.interval,
				RecurrenceUnit:     tc.unit,
			})
			if err != nil {
				t.Fatalf("create: %v", err)
			}

			doneStatus := domain.TaskStatusDone
			updated, err := f.svc.Patch(ctx, "h1", created.ID, "u1", tasks.PatchInput{Status: &doneStatus})
			if err != nil {
				t.Fatalf("patch done: %v", err)
			}
			if updated.Status != domain.TaskStatusDone || updated.DoneAt == nil || updated.DoneBy != "u1" {
				t.Fatalf("unexpected done state: %+v", updated)
			}

			openList, err := f.svc.List(ctx, "h1", domain.TaskFilter{Status: "open"})
			if err != nil {
				t.Fatal(err)
			}
			if len(openList) != 1 {
				t.Fatalf("expected 1 open next task, got %d", len(openList))
			}
			next := openList[0]
			if next.ID == created.ID {
				t.Fatal("next task must have a new ID")
			}
			if next.DueDate != tc.wantDue {
				t.Fatalf("next dueDate: got %q, want %q", next.DueDate, tc.wantDue)
			}
			if next.Title != created.Title || next.Description != created.Description ||
				next.AssigneeID != created.AssigneeID || next.Priority != created.Priority ||
				next.Category != created.Category || next.RecurrenceInterval != created.RecurrenceInterval ||
				next.RecurrenceUnit != created.RecurrenceUnit {
				t.Fatalf("next task did not inherit fields: %+v", next)
			}
		})
	}
}

func TestDoneReopenAndCancel(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	tk, err := f.svc.Create(ctx, "h1", "u1", tasks.CreateInput{
		Title:              "Opłacić rachunek",
		RecurrenceInterval: 1,
		RecurrenceUnit:     domain.RecurrenceMonth,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Done -> ustawia done_at/done_by i tworzy następną instancję.
	done := domain.TaskStatusDone
	tkDone, err := f.svc.Patch(ctx, "h1", tk.ID, "u1", tasks.PatchInput{Status: &done})
	if err != nil || tkDone.DoneAt == nil || tkDone.DoneBy != "u1" {
		t.Fatalf("done: %+v err=%v", tkDone, err)
	}

	// Reopen -> czyści done_at/done_by.
	open := domain.TaskStatusOpen
	reopened, err := f.svc.Patch(ctx, "h1", tk.ID, "u1", tasks.PatchInput{Status: &open})
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Status != domain.TaskStatusOpen || reopened.DoneAt != nil || reopened.DoneBy != "" {
		t.Fatalf("reopen did not clear done fields: %+v", reopened)
	}

	// Cancel -> status cancelled, nie tworzy nowej instancji.
	allBefore, _ := f.svc.List(ctx, "h1", domain.TaskFilter{Status: "all"})
	cancel := domain.TaskStatusCancelled
	cancelled, err := f.svc.Patch(ctx, "h1", tk.ID, "u1", tasks.PatchInput{Status: &cancel})
	if err != nil || cancelled.Status != domain.TaskStatusCancelled {
		t.Fatalf("cancel: %+v err=%v", cancelled, err)
	}
	allAfter, _ := f.svc.List(ctx, "h1", domain.TaskFilter{Status: "all"})
	if len(allAfter) != len(allBefore) {
		t.Fatalf("cancel must not create new task: before=%d after=%d", len(allBefore), len(allAfter))
	}
}
