package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"mealplan/internal/domain"
	"mealplan/internal/tasks"
)

type taskJSON struct {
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

func intPtr(n int) *int {
	if n <= 0 {
		return nil
	}
	return &n
}

func toTaskJSON(t domain.Task) taskJSON {
	return taskJSON{
		ID:                 t.ID,
		Title:              t.Title,
		Description:        t.Description,
		AssigneeID:         strPtr(t.AssigneeID),
		DueDate:            strPtr(t.DueDate),
		Priority:           string(t.Priority),
		Category:           string(t.Category),
		RecurrenceInterval: intPtr(t.RecurrenceInterval),
		RecurrenceUnit:     strPtr(string(t.RecurrenceUnit)),
		Status:             string(t.Status),
		DoneAt:             t.DoneAt,
		DoneBy:             strPtr(t.DoneBy),
		CreatedAt:          t.CreatedAt,
		UpdatedAt:          t.UpdatedAt,
		CreatedBy:          strPtr(t.CreatedBy),
	}
}

type taskCreateInJSON struct {
	Title              string  `json:"title"`
	Description        string  `json:"description"`
	AssigneeID         *string `json:"assigneeId"`
	DueDate            *string `json:"dueDate"`
	Priority           string  `json:"priority"`
	Category           string  `json:"category"`
	RecurrenceInterval *int    `json:"recurrenceInterval"`
	RecurrenceUnit     *string `json:"recurrenceUnit"`
}

func (in taskCreateInJSON) toInput() tasks.CreateInput {
	out := tasks.CreateInput{
		Title:       in.Title,
		Description: in.Description,
		Priority:    domain.TaskPriority(in.Priority),
		Category:    domain.TaskCategory(in.Category),
	}
	if in.AssigneeID != nil {
		out.AssigneeID = *in.AssigneeID
	}
	if in.DueDate != nil {
		out.DueDate = *in.DueDate
	}
	if in.RecurrenceInterval != nil {
		out.RecurrenceInterval = *in.RecurrenceInterval
	}
	if in.RecurrenceUnit != nil {
		out.RecurrenceUnit = domain.RecurrenceUnit(*in.RecurrenceUnit)
	}
	return out
}

// optString i optInt odróżniają pominięte pole JSON od wartości null/pustej w żądaniu PATCH.
type optString struct {
	set bool
	val string
}

func (o *optString) UnmarshalJSON(b []byte) error {
	o.set = true
	if string(b) == "null" {
		o.val = ""
		return nil
	}
	return json.Unmarshal(b, &o.val)
}

type optInt struct {
	set bool
	val int
}

func (o *optInt) UnmarshalJSON(b []byte) error {
	o.set = true
	if string(b) == "null" {
		o.val = 0
		return nil
	}
	return json.Unmarshal(b, &o.val)
}

type taskPatchInJSON struct {
	Title              optString `json:"title"`
	Description        optString `json:"description"`
	AssigneeID         optString `json:"assigneeId"`
	DueDate            optString `json:"dueDate"`
	Priority           optString `json:"priority"`
	Category           optString `json:"category"`
	RecurrenceInterval optInt    `json:"recurrenceInterval"`
	RecurrenceUnit     optString `json:"recurrenceUnit"`
	Status             optString `json:"status"`
}

func (in taskPatchInJSON) toInput() tasks.PatchInput {
	var out tasks.PatchInput
	if in.Title.set {
		out.Title = &in.Title.val
	}
	if in.Description.set {
		out.Description = &in.Description.val
	}
	if in.AssigneeID.set {
		out.AssigneeID = &in.AssigneeID.val
	}
	if in.DueDate.set {
		out.DueDate = &in.DueDate.val
	}
	if in.Priority.set {
		p := domain.TaskPriority(in.Priority.val)
		out.Priority = &p
	}
	if in.Category.set {
		c := domain.TaskCategory(in.Category.val)
		out.Category = &c
	}
	if in.RecurrenceInterval.set {
		out.RecurrenceInterval = &in.RecurrenceInterval.val
	}
	if in.RecurrenceUnit.set {
		u := domain.RecurrenceUnit(in.RecurrenceUnit.val)
		out.RecurrenceUnit = &u
	}
	if in.Status.set {
		st := domain.TaskStatus(in.Status.val)
		out.Status = &st
	}
	return out
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var overdue bool
	switch q.Get("overdue") {
	case "", "false":
		overdue = false
	case "true":
		overdue = true
	default:
		writeError(w, http.StatusUnprocessableEntity, "invalid_input", "overdue must be true or false")
		return
	}

	f := domain.TaskFilter{
		Status:     q.Get("status"),
		AssigneeID: q.Get("assignee_id"),
		Category:   q.Get("category"),
		DueBefore:  q.Get("due_before"),
		Overdue:    overdue,
	}
	items, err := s.deps.Tasks.List(r.Context(), principalFrom(r).HouseholdID, f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]taskJSON, 0, len(items))
	for _, it := range items {
		out = append(out, toTaskJSON(it))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var in taskCreateInJSON
	if !decode(w, r, &in) {
		return
	}
	p := principalFrom(r)
	t, err := s.deps.Tasks.Create(r.Context(), p.HouseholdID, p.UserID, in.toInput())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toTaskJSON(t))
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	t, err := s.deps.Tasks.Get(r.Context(), principalFrom(r).HouseholdID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toTaskJSON(t))
}

func (s *Server) handlePatchTask(w http.ResponseWriter, r *http.Request) {
	var in taskPatchInJSON
	if !decode(w, r, &in) {
		return
	}
	p := principalFrom(r)
	t, err := s.deps.Tasks.Patch(r.Context(), p.HouseholdID, r.PathValue("id"), p.UserID, in.toInput())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toTaskJSON(t))
}

func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	if err := s.deps.Tasks.Delete(r.Context(), principalFrom(r).HouseholdID, r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
