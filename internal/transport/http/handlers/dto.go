package handlers

import (
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type taskMutationDTO struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Status      taskdomain.Status `json:"status"`
	DueDate     string            `json:"due_date"`
	Recurrence  *recurrenceDTO    `json:"recurrence,omitempty"`
}

type recurrenceDTO struct {
	Type         taskdomain.RecurrenceType `json:"type"`
	IntervalDays *int                      `json:"interval_days,omitempty"`
	DayOfMonth   *int                      `json:"day_of_month,omitempty"`
	Dates        []string                  `json:"dates,omitempty"`
	IsEven       *bool                     `json:"is_even,omitempty"`
}

type taskDTO struct {
	ID          int64                  `json:"id"`
	Title       string                 `json:"title"`
	Description string                 `json:"description"`
	Status      taskdomain.Status      `json:"status"`
	DueDate     string                 `json:"due_date"`
	Recurrence  *taskdomain.Recurrence `json:"recurrence,omitempty"`
	CreatedAt   time.Time              `json:"created_at"`
	UpdatedAt   time.Time              `json:"updated_at"`
}

type taskUpdateDTO struct {
	Title       *string            `json:"title,omitempty"`
	Description *string            `json:"description,omitempty"`
	Status      *taskdomain.Status `json:"status,omitempty"`
	DueDate     *string            `json:"due_date,omitempty"`
	Recurrence  *recurrenceDTO     `json:"recurrence,omitempty"`
}

func (d *recurrenceDTO) ToDomain() *taskdomain.Recurrence {
	if d == nil {
		return nil
	}

	return &taskdomain.Recurrence{
		Type:         d.Type,
		IntervalDays: d.IntervalDays,
		DayOfMonth:   d.DayOfMonth,
		Dates:        d.Dates,
		IsEven:       d.IsEven,
	}
}

func newTaskDTO(task *taskdomain.Task) taskDTO {
	return taskDTO{
		ID:          task.ID,
		Title:       task.Title,
		Description: task.Description,
		Status:      task.Status,
		DueDate:     task.DueDate.Format("2006-01-02"),
		Recurrence:  task.Recurrence,
		CreatedAt:   task.CreatedAt,
		UpdatedAt:   task.UpdatedAt,
	}
}
