package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"mealplan/internal/domain"
	"mealplan/internal/store"
)

func TestTaskCRUDAndIsolation(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	seedTwoHouseholds(t, s)

	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	taskA := domain.Task{
		ID:                 "t1",
		HouseholdID:        "hA",
		Title:              "Wynieść śmieci",
		Description:        "Segregowane i zmieszane",
		AssigneeID:         "uA",
		DueDate:            "2026-12-01",
		Priority:           domain.TaskPriorityHigh,
		Category:           domain.TaskCategoryChores,
		RecurrenceInterval: 7,
		RecurrenceUnit:     domain.RecurrenceDay,
		Status:             domain.TaskStatusOpen,
		CreatedAt:          now,
		UpdatedAt:          now,
		CreatedBy:          "uA",
	}
	if err := s.InsertTask(ctx, taskA); err != nil {
		t.Fatalf("insert: %v", err)
	}

	got, err := s.TaskByID(ctx, "hA", "t1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Title != "Wynieść śmieci" || got.AssigneeID != "uA" || got.RecurrenceInterval != 7 || got.RecurrenceUnit != domain.RecurrenceDay {
		t.Fatalf("unexpected task: %+v", got)
	}

	// Izolacja gospodarstw: hB nie widzi ani nie może modyfikować/usunąć zadania hA.
	if _, err := s.TaskByID(ctx, "hB", "t1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("foreign get: got %v, want ErrNotFound", err)
	}
	foreignUpdate := taskA
	foreignUpdate.HouseholdID = "hB"
	foreignUpdate.AssigneeID = "uB"
	if err := s.UpdateTask(ctx, foreignUpdate); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("foreign update: got %v, want ErrNotFound", err)
	}
	if err := s.DeleteTask(ctx, "hB", "t1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("foreign delete: got %v, want ErrNotFound", err)
	}

	// Przypisanie użytkownika z innego gospodarstwa jest odrzucane.
	badAssignee := taskA
	badAssignee.ID = "t-bad"
	badAssignee.AssigneeID = "uB"
	if err := s.InsertTask(ctx, badAssignee); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("foreign assignee insert: got %v, want ErrNotFound", err)
	}

	// Lista hB jest pusta, lista hA ma 1 zadanie.
	listB, err := s.ListTasks(ctx, "hB", domain.TaskFilter{})
	if err != nil || len(listB) != 0 {
		t.Fatalf("list hB: len=%d err=%v", len(listB), err)
	}
	listA, err := s.ListTasks(ctx, "hA", domain.TaskFilter{})
	if err != nil || len(listA) != 1 {
		t.Fatalf("list hA: len=%d err=%v", len(listA), err)
	}

	// Update + CompleteTask z następną instancją w jednej transakcji.
	doneAt := now.Add(time.Hour)
	doneTask := got
	doneTask.Status = domain.TaskStatusDone
	doneTask.DoneAt = &doneAt
	doneTask.DoneBy = "uA"
	doneTask.UpdatedAt = doneAt

	nextTask := domain.Task{
		ID:                 "t2",
		HouseholdID:        "hA",
		Title:              got.Title,
		Description:        got.Description,
		AssigneeID:         got.AssigneeID,
		DueDate:            "2026-12-08",
		Priority:           got.Priority,
		Category:           got.Category,
		RecurrenceInterval: got.RecurrenceInterval,
		RecurrenceUnit:     got.RecurrenceUnit,
		Status:             domain.TaskStatusOpen,
		CreatedAt:          doneAt,
		UpdatedAt:          doneAt,
		CreatedBy:          "uA",
	}
	if err := s.CompleteTask(ctx, doneTask, &nextTask); err != nil {
		t.Fatalf("complete: %v", err)
	}

	gotDone, err := s.TaskByID(ctx, "hA", "t1")
	if err != nil || gotDone.Status != domain.TaskStatusDone || gotDone.DoneBy != "uA" || gotDone.DoneAt == nil {
		t.Fatalf("done task: %+v err=%v", gotDone, err)
	}
	gotNext, err := s.TaskByID(ctx, "hA", "t2")
	if err != nil || gotNext.Status != domain.TaskStatusOpen || gotNext.DueDate != "2026-12-08" {
		t.Fatalf("next task: %+v err=%v", gotNext, err)
	}

	if err := s.DeleteTask(ctx, "hA", "t2"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := s.TaskByID(ctx, "hA", "t2"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("after delete: got %v, want ErrNotFound", err)
	}
}

func TestTaskListOrderingAndFilters(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	seedTwoHouseholds(t, s)

	base := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	items := []domain.Task{
		{ID: "no-due-old", HouseholdID: "hA", Title: "Bez terminu stary", Priority: domain.TaskPriorityLow, Category: domain.TaskCategoryOther, Status: domain.TaskStatusOpen, CreatedAt: base, UpdatedAt: base},
		{ID: "no-due-new", HouseholdID: "hA", Title: "Bez terminu nowy", Priority: domain.TaskPriorityLow, Category: domain.TaskCategoryOther, Status: domain.TaskStatusOpen, CreatedAt: base.Add(time.Minute), UpdatedAt: base},
		{ID: "due-later", HouseholdID: "hA", Title: "Później", DueDate: "2026-12-05", AssigneeID: "uA", Priority: domain.TaskPriorityNormal, Category: domain.TaskCategoryPaperwork, Status: domain.TaskStatusOpen, CreatedAt: base, UpdatedAt: base},
		{ID: "due-overdue", HouseholdID: "hA", Title: "Zaległe", DueDate: "2026-11-20", AssigneeID: "uA", Priority: domain.TaskPriorityHigh, Category: domain.TaskCategoryMaintenance, Status: domain.TaskStatusOpen, CreatedAt: base, UpdatedAt: base},
		{ID: "done-old", HouseholdID: "hA", Title: "Zrobione", DueDate: "2026-11-10", Priority: domain.TaskPriorityNormal, Category: domain.TaskCategoryChores, Status: domain.TaskStatusDone, CreatedAt: base, UpdatedAt: base},
	}
	for _, it := range items {
		if err := s.InsertTask(ctx, it); err != nil {
			t.Fatalf("insert %s: %v", it.ID, err)
		}
	}

	// Domyślnie: status=open, due_date NULLS LAST rosnąco, potem created_at DESC.
	open, err := s.ListTasks(ctx, "hA", domain.TaskFilter{})
	if err != nil {
		t.Fatal(err)
	}
	wantOrder := []string{"due-overdue", "due-later", "no-due-new", "no-due-old"}
	if len(open) != len(wantOrder) {
		t.Fatalf("open len=%d, want %d", len(open), len(wantOrder))
	}
	for i, id := range wantOrder {
		if open[i].ID != id {
			t.Errorf("pos %d: got %s, want %s", i, open[i].ID, id)
		}
	}

	// Overdue: due_date < Today i status = open.
	overdue, err := s.ListTasks(ctx, "hA", domain.TaskFilter{Overdue: true, Today: "2026-11-29"})
	if err != nil || len(overdue) != 1 || overdue[0].ID != "due-overdue" {
		t.Fatalf("overdue: %+v err=%v", overdue, err)
	}

	// DueBefore + Category.
	filtered, err := s.ListTasks(ctx, "hA", domain.TaskFilter{Status: "all", DueBefore: "2026-12-01", Category: "chores"})
	if err != nil || len(filtered) != 1 || filtered[0].ID != "done-old" {
		t.Fatalf("dueBefore+category: %+v err=%v", filtered, err)
	}
}
