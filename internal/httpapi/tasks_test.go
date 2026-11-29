package httpapi_test

import (
	"testing"
	"time"
)

type taskResp struct {
	ID                 string     `json:"id"`
	Title              string     `json:"title"`
	Description        string     `json:"description"`
	AssigneeID         *string    `json:"assigneeId"`
	DueDate            *string    `json:"dueDate"`
	Priority           string     `json:"priority"`
	Category           string     `json:"category"`
	RecurrenceInterval *int       `json:"recurrenceInterval"`
	RecurrenceUnit     *string    `json:"recurrenceUnit"`
	Status             string     `json:"status"`
	DoneAt             *time.Time `json:"doneAt"`
	DoneBy             *string    `json:"doneBy"`
	CreatedAt          time.Time  `json:"createdAt"`
	UpdatedAt          time.Time  `json:"updatedAt"`
	CreatedBy          *string    `json:"createdBy"`
}

type taskListResp struct {
	Items []taskResp `json:"items"`
}

func TestTasksCRUDEndToEndAndIsolation(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	setup(t, c)
	me := meID(t, c)
	other := e.secondHouseholdClient(t)
	otherID := meID(t, other)

	// Utworzenie zadania z walidacją obcego wykonawcy (422 invalid_input).
	if rec := c.do("POST", "/api/v1/tasks", map[string]any{
		"title":      "Obcy wykonawca",
		"assigneeId": otherID,
	}); rec.Code != 422 {
		t.Fatalf("foreign assignee: got %d %s, want 422", rec.Code, rec.Body)
	}

	// Utworzenie poprawnego zadania.
	rec := c.do("POST", "/api/v1/tasks", map[string]any{
		"title":              "Odkurzyć salon",
		"description":        "Pod kanapą też",
		"assigneeId":         me,
		"dueDate":            "2026-11-05",
		"priority":           "high",
		"category":           "chores",
		"recurrenceInterval": 1,
		"recurrenceUnit":     "week",
	})
	if rec.Code != 201 {
		t.Fatalf("create task: %d %s", rec.Code, rec.Body)
	}
	var created taskResp
	decode(t, rec, &created)
	if created.Status != "open" || created.Priority != "high" || created.Category != "chores" ||
		created.AssigneeID == nil || *created.AssigneeID != me ||
		created.RecurrenceInterval == nil || *created.RecurrenceInterval != 1 {
		t.Fatalf("unexpected created task: %+v", created)
	}

	// GET pojedynczego zadania.
	rec = c.do("GET", "/api/v1/tasks/"+created.ID, nil)
	if rec.Code != 200 {
		t.Fatalf("get task: %d %s", rec.Code, rec.Body)
	}

	// Izolacja gospodarstw: drugie gospodarstwo dostaje 404 i pustą listę.
	if rec := other.do("GET", "/api/v1/tasks/"+created.ID, nil); rec.Code != 404 {
		t.Fatalf("foreign get: got %d, want 404", rec.Code)
	}
	if rec := other.do("PATCH", "/api/v1/tasks/"+created.ID, map[string]any{"status": "done"}); rec.Code != 404 {
		t.Fatalf("foreign patch: got %d, want 404", rec.Code)
	}
	if rec := other.do("DELETE", "/api/v1/tasks/"+created.ID, nil); rec.Code != 404 {
		t.Fatalf("foreign delete: got %d, want 404", rec.Code)
	}
	var otherList taskListResp
	decode(t, other.do("GET", "/api/v1/tasks", nil), &otherList)
	if len(otherList.Items) != 0 {
		t.Fatalf("foreign list not empty: %+v", otherList.Items)
	}

	// PATCH done -> tworzy następne otwarte zadanie z dueDate = 2026-11-05 + 7 dni = 2026-11-12.
	rec = c.do("PATCH", "/api/v1/tasks/"+created.ID, map[string]any{"status": "done"})
	if rec.Code != 200 {
		t.Fatalf("patch done: %d %s", rec.Code, rec.Body)
	}
	var doneTask taskResp
	decode(t, rec, &doneTask)
	if doneTask.Status != "done" || doneTask.DoneAt == nil || doneTask.DoneBy == nil || *doneTask.DoneBy != me {
		t.Fatalf("unexpected done task: %+v", doneTask)
	}

	var openList taskListResp
	decode(t, c.do("GET", "/api/v1/tasks", nil), &openList)
	if len(openList.Items) != 1 || openList.Items[0].ID == created.ID {
		t.Fatalf("expected 1 new open task, got %+v", openList.Items)
	}
	next := openList.Items[0]
	if next.DueDate == nil || *next.DueDate != "2026-11-12" {
		t.Fatalf("next dueDate: got %v, want 2026-11-12", next.DueDate)
	}

	// PATCH reopen -> czyści doneAt i doneBy.
	rec = c.do("PATCH", "/api/v1/tasks/"+created.ID, map[string]any{"status": "open"})
	if rec.Code != 200 {
		t.Fatalf("patch reopen: %d %s", rec.Code, rec.Body)
	}
	var reopened taskResp
	decode(t, rec, &reopened)
	if reopened.Status != "open" || reopened.DoneAt != nil || reopened.DoneBy != nil {
		t.Fatalf("reopen did not clear done fields: %+v", reopened)
	}

	// DELETE.
	if rec := c.do("DELETE", "/api/v1/tasks/"+next.ID, nil); rec.Code != 204 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if rec := c.do("GET", "/api/v1/tasks/"+next.ID, nil); rec.Code != 404 {
		t.Fatalf("after delete get: got %d, want 404", rec.Code)
	}
}

func TestTasksFilters(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	setup(t, c)
	me := meID(t, c)
	// fakeClock startuje 2026-11-01.
	mustCreate := func(body map[string]any) taskResp {
		rec := c.do("POST", "/api/v1/tasks", body)
		if rec.Code != 201 {
			t.Fatalf("create: %d %s", rec.Code, rec.Body)
		}
		var out taskResp
		decode(t, rec, &out)
		return out
	}

	overdue := mustCreate(map[string]any{"title": "Zaległe", "dueDate": "2026-10-30", "category": "paperwork", "assigneeId": me})
	soon := mustCreate(map[string]any{"title": "Wkrótce", "dueDate": "2026-11-03", "category": "shopping"})
	done := mustCreate(map[string]any{"title": "Gotowe", "dueDate": "2026-10-20", "category": "chores"})
	if rec := c.do("PATCH", "/api/v1/tasks/"+done.ID, map[string]any{"status": "done"}); rec.Code != 200 {
		t.Fatalf("mark done: %d", rec.Code)
	}

	// Domyślna lista (open): overdue, soon.
	var list taskListResp
	decode(t, c.do("GET", "/api/v1/tasks", nil), &list)
	if len(list.Items) != 2 || list.Items[0].ID != overdue.ID || list.Items[1].ID != soon.ID {
		t.Fatalf("default list: %+v", list.Items)
	}

	// Filtr status=done.
	decode(t, c.do("GET", "/api/v1/tasks?status=done", nil), &list)
	if len(list.Items) != 1 || list.Items[0].ID != done.ID {
		t.Fatalf("status=done: %+v", list.Items)
	}

	// Filtr status=all.
	decode(t, c.do("GET", "/api/v1/tasks?status=all", nil), &list)
	if len(list.Items) != 3 {
		t.Fatalf("status=all: got %d, want 3", len(list.Items))
	}

	// Filtr assignee_id.
	decode(t, c.do("GET", "/api/v1/tasks?assignee_id="+me, nil), &list)
	if len(list.Items) != 1 || list.Items[0].ID != overdue.ID {
		t.Fatalf("assignee_id: %+v", list.Items)
	}

	// Filtr category.
	decode(t, c.do("GET", "/api/v1/tasks?category=shopping", nil), &list)
	if len(list.Items) != 1 || list.Items[0].ID != soon.ID {
		t.Fatalf("category: %+v", list.Items)
	}

	// Filtr due_before.
	decode(t, c.do("GET", "/api/v1/tasks?due_before=2026-11-01", nil), &list)
	if len(list.Items) != 1 || list.Items[0].ID != overdue.ID {
		t.Fatalf("due_before: %+v", list.Items)
	}

	// Filtr overdue=true.
	decode(t, c.do("GET", "/api/v1/tasks?overdue=true", nil), &list)
	if len(list.Items) != 1 || list.Items[0].ID != overdue.ID {
		t.Fatalf("overdue=true: %+v", list.Items)
	}

	// Niepoprawny parametr overdue.
	if rec := c.do("GET", "/api/v1/tasks?overdue=maybe", nil); rec.Code != 422 {
		t.Fatalf("bad overdue: got %d, want 422", rec.Code)
	}
}
