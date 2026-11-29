package domain

import "time"

// TaskPriority określa priorytet zadania domowego.
type TaskPriority string

const (
	TaskPriorityLow    TaskPriority = "low"
	TaskPriorityNormal TaskPriority = "normal"
	TaskPriorityHigh   TaskPriority = "high"
)

func (p TaskPriority) Valid() bool {
	return p == TaskPriorityLow || p == TaskPriorityNormal || p == TaskPriorityHigh
}

// TaskCategory określa kategorię zadania domowego.
type TaskCategory string

const (
	TaskCategoryChores      TaskCategory = "chores"
	TaskCategoryPaperwork   TaskCategory = "paperwork"
	TaskCategoryMaintenance TaskCategory = "maintenance"
	TaskCategoryShopping    TaskCategory = "shopping"
	TaskCategoryOther       TaskCategory = "other"
)

func (c TaskCategory) Valid() bool {
	return c == TaskCategoryChores ||
		c == TaskCategoryPaperwork ||
		c == TaskCategoryMaintenance ||
		c == TaskCategoryShopping ||
		c == TaskCategoryOther
}

// TaskStatus określa stan cyklu życia zadania.
type TaskStatus string

const (
	TaskStatusOpen      TaskStatus = "open"
	TaskStatusDone      TaskStatus = "done"
	TaskStatusCancelled TaskStatus = "cancelled"
)

func (s TaskStatus) Valid() bool {
	return s == TaskStatusOpen || s == TaskStatusDone || s == TaskStatusCancelled
}

// RecurrenceUnit określa jednostkę interwału cykliczności zadania.
type RecurrenceUnit string

const (
	RecurrenceDay   RecurrenceUnit = "day"
	RecurrenceWeek  RecurrenceUnit = "week"
	RecurrenceMonth RecurrenceUnit = "month"
)

func (u RecurrenceUnit) Valid() bool {
	return u == RecurrenceDay || u == RecurrenceWeek || u == RecurrenceMonth
}

// Task reprezentuje pojedyncze zadanie lub obowiązek domowy.
type Task struct {
	ID                 string
	HouseholdID        string
	Title              string
	Description        string
	AssigneeID         string
	DueDate            string // "" albo YYYY-MM-DD
	Priority           TaskPriority
	Category           TaskCategory
	RecurrenceInterval int            // 0 oznacza brak cykliczności
	RecurrenceUnit     RecurrenceUnit // "" oznacza brak cykliczności
	Status             TaskStatus
	DoneAt             *time.Time
	DoneBy             string
	CreatedAt          time.Time
	UpdatedAt          time.Time
	CreatedBy          string
}

// TaskFilter opisuje kryteria filtrowania listy zadań.
type TaskFilter struct {
	Status     string // open | done | cancelled | all (puste = open)
	AssigneeID string
	Category   string
	DueBefore  string // YYYY-MM-DD
	Overdue    bool
	Today      string // YYYY-MM-DD, używane przy Overdue
}
