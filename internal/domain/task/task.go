package task

import (
	"errors"
	"time"
)

type Status string
type RecurrenceType string

const (
	StatusNew        Status = "new"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"

	RecurrenceDaily   RecurrenceType = "daily"
	RecurrenceMonthly RecurrenceType = "monthly"
	RecurrenceDates   RecurrenceType = "dates"
	RecurrenceEven    RecurrenceType = "even"
	RecurrenceOdd     RecurrenceType = "odd"
)

type Task struct {
	ID          int64       `json:"id"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Status      Status      `json:"status"`
	DueDate     time.Time   `json:"due_date"`
	Recurrence  *Recurrence `json:"recurrence,omitempty"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

type Recurrence struct {
	ID           int64          `json:"id"`
	TaskID       int64          `json:"task_id"`
	Type         RecurrenceType `json:"type"`
	IntervalDays *int           `json:"interval_days,omitempty"`
	DayOfMonth   *int           `json:"day_of_month,omitempty"`
	Dates        []string       `json:"dates,omitempty"`
	IsEven       *bool          `json:"is_even,omitempty"`
}

func (s Status) Valid() bool {
	switch s {
	case StatusNew, StatusInProgress, StatusDone:
		return true
	default:
		return false
	}
}

func (r *Recurrence) Validate() error {
	switch r.Type {
	case RecurrenceDaily:
		if r.IntervalDays == nil || *r.IntervalDays < 1 {
			return errors.New("interval_days is required for daily recurrence (minimum 1)")
		}
		if r.DayOfMonth != nil {
			return errors.New("day_of_month is not allowed for daily recurrence. Please check API documentation.")
		}
		if len(r.Dates) > 0 {
			return errors.New("dates is not allowed for daily recurrence. Please check API documentation.")
		}
		if r.IsEven != nil {
			return errors.New("is_even is not allowed for daily recurrence. Please check API documentation.")
		}
		r.DayOfMonth = nil
		r.Dates = nil
		r.IsEven = nil

	case RecurrenceMonthly:
		if r.DayOfMonth == nil || *r.DayOfMonth < 1 || *r.DayOfMonth > 31 {
			return errors.New("day_of_month is required for monthly recurrence (1-31)")
		}
		if r.IntervalDays != nil {
			return errors.New("interval_days is not allowed for monthly recurrence. Please check API documentation.")
		}
		if len(r.Dates) > 0 {
			return errors.New("dates is not allowed for monthly recurrence. Please check API documentation.")
		}
		if r.IsEven != nil {
			return errors.New("is_even is not allowed for monthly recurrence. Please check API documentation.")
		}
		r.IntervalDays = nil
		r.Dates = nil
		r.IsEven = nil

	case RecurrenceDates:
		if len(r.Dates) == 0 {
			return errors.New("dates array is required for dates recurrence (minimum 1 date)")
		}
		if r.IntervalDays != nil {
			return errors.New("interval_days is not allowed for dates recurrence. Please check API documentation.")
		}
		if r.DayOfMonth != nil {
			return errors.New("day_of_month is not allowed for dates recurrence. Please check API documentation.")
		}
		if r.IsEven != nil {
			return errors.New("is_even is not allowed for dates recurrence. Please check API documentation.")
		}
		r.IntervalDays = nil
		r.DayOfMonth = nil
		r.IsEven = nil

	case RecurrenceEven, RecurrenceOdd:
		if r.IntervalDays != nil {
			return errors.New("interval_days is not allowed for even/odd recurrence. Please check API documentation.")
		}
		if r.DayOfMonth != nil {
			return errors.New("day_of_month is not allowed for even/odd recurrence. Please check API documentation.")
		}
		if len(r.Dates) > 0 {
			return errors.New("dates is not allowed for even/odd recurrence. Please check API documentation.")
		}
		r.IntervalDays = nil
		r.DayOfMonth = nil
		r.Dates = nil
		r.IsEven = nil

	default:
		return errors.New("invalid recurrence type. Supported types: daily, monthly, dates, even, odd")
	}
	return nil
}
