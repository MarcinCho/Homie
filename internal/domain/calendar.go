package domain

// CalendarMeal is one meal plan entry projected for the iCal feed.
type CalendarMeal struct {
	ID       string
	Date     string
	Slot     Slot
	Kind     EntryKind
	Title    string
	CookName string
}

// CalendarTask is an open task with a due date projected for the iCal feed.
type CalendarTask struct {
	ID           string
	Title        string
	DueDate      string
	AssigneeName string
}

// CalendarPayment is a pending payment with a due date projected for the iCal feed.
type CalendarPayment struct {
	ID          string
	Title       string
	AmountCents int
	DueDate     string
}

// CalendarDocument is a non-sensitive document with a valid_until date projected for the iCal feed.
type CalendarDocument struct {
	ID         string
	Title      string
	ValidUntil string
}

// CalendarAsset is an asset with a warranty_until date projected for the iCal feed and reminders.
type CalendarAsset struct {
	ID            string
	Name          string
	WarrantyUntil string
}

// CalendarFeed holds all household items within the feed date window.
type CalendarFeed struct {
	Meals     []CalendarMeal
	Tasks     []CalendarTask
	Payments  []CalendarPayment
	Documents []CalendarDocument
	Assets    []CalendarAsset
}
