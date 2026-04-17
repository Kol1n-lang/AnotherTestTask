package task

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
		now:  func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) Create(ctx context.Context, input CreateInput) (*taskdomain.Task, error) {
	normalized, err := validateCreateInput(input)
	if err != nil {
		return nil, err
	}

	dueDate, err := time.Parse("2006-01-02", input.DueDate)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid due_date format", ErrInvalidInput)
	}

	model := &taskdomain.Task{
		Title:       normalized.Title,
		Description: normalized.Description,
		Status:      normalized.Status,
		DueDate:     dueDate,
		CreatedAt:   s.now(),
		UpdatedAt:   s.now(),
	}

	now := s.now()
	model.CreatedAt = now
	model.UpdatedAt = now

	if normalized.Recurrence == nil {
		return s.repo.Create(ctx, model)
	}

	slog.Info("creating recurring task", "type", normalized.Recurrence.Type)

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		slog.Error("failed to begin transaction", "error", err)
		return nil, fmt.Errorf("%w: failed to create task", ErrInternal)
	}
	defer tx.Rollback(ctx)

	createdTask, err := s.repo.CreateWithTx(ctx, tx, model)
	if err != nil {
		slog.Error("failed to begin transaction", "error", err)
		return nil, fmt.Errorf("%w: failed to create task", ErrInternal)
	}

	normalized.Recurrence.TaskID = createdTask.ID
	createdRecurrence, err := s.repo.CreateRecurrenceWithTx(ctx, tx, normalized.Recurrence)
	if err != nil {
		slog.Error("failed to begin transaction", "error", err)
		return nil, fmt.Errorf("%w: failed to create task", ErrInternal)
	}

	createdTask.Recurrence = createdRecurrence
	if err = tx.Commit(ctx); err != nil {
		slog.Error("failed to begin transaction", "error", err)
		return nil, fmt.Errorf("%w: failed to create task", ErrInternal)
	}

	return createdTask, nil
}

func (s *Service) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	return s.repo.GetByID(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, input UpdateInput) (*taskdomain.Task, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	normalized, err := validateUpdateInput(input)
	if err != nil {
		return nil, err
	}

	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if normalized.Title != nil {
		existing.Title = *normalized.Title
	}
	if normalized.Description != nil {
		existing.Description = *normalized.Description
	}
	if normalized.Status != nil {
		existing.Status = *normalized.Status
	}
	if normalized.DueDate != nil && *normalized.DueDate != "" {
		dueDate, _ := time.Parse("2006-01-02", *normalized.DueDate)
		existing.DueDate = dueDate
	}
	existing.UpdatedAt = s.now()

	if normalized.Recurrence == nil {
		updated, err := s.repo.Update(ctx, existing)
		if err != nil {
			return nil, err
		}
		recurrence, _ := s.repo.GetRecurrenceByTaskID(ctx, id)
		updated.Recurrence = recurrence
		return updated, nil
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to begin transaction", ErrInternal)
	}
	defer tx.Rollback(ctx)

	updated, err := s.repo.UpdateWithTx(ctx, tx, existing)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to update task", ErrInternal)
	}

	normalized.Recurrence.TaskID = updated.ID
	recurrence, err := s.repo.UpsertRecurrenceWithTx(ctx, tx, normalized.Recurrence)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to upsert recurrence", ErrInternal)
	}

	updated.Recurrence = recurrence

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("%w: failed to commit transaction", ErrInternal)
	}

	return updated, nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	return s.repo.Delete(ctx, id)
}

func (s *Service) List(ctx context.Context) ([]taskdomain.Task, error) {
	return s.repo.List(ctx)
}

func (s *Service) Complete(ctx context.Context, id int64) (*taskdomain.Task, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	task, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if task.Status == taskdomain.StatusDone {
		return nil, fmt.Errorf("%w: task already completed", ErrInvalidInput)
	}

	if task.Recurrence == nil {
		task.Status = taskdomain.StatusDone
		task.UpdatedAt = s.now()
		return s.repo.Update(ctx, task)
	}

	nextDueDate, err := s.calculateNextDueDate(task)
	if err != nil {
		return nil, err
	}

	task.DueDate = nextDueDate
	task.UpdatedAt = s.now()

	slog.Info("after update",
		"id", id,
		"new_due_date", task.DueDate)

	updated, err := s.repo.Update(ctx, task)

	slog.Info("after repo update",
		"due_date", nextDueDate)

	return updated, nil
}

func validateCreateInput(input CreateInput) (CreateInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)

	if input.Title == "" {
		return CreateInput{}, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}

	if input.Status == "" {
		input.Status = taskdomain.StatusNew
	}

	if !input.Status.Valid() {
		return CreateInput{}, fmt.Errorf("%w: invalid status", ErrInvalidInput)
	}

	if input.DueDate == "" {
		return CreateInput{}, fmt.Errorf("%w: due_date is required", ErrInvalidInput)
	}

	if _, err := time.Parse("2006-01-02", input.DueDate); err != nil {
		return CreateInput{}, fmt.Errorf("%w: invalid due_date format, expected YYYY-MM-DD", ErrInvalidInput)
	}

	if input.Recurrence != nil {
		if err := input.Recurrence.Validate(); err != nil {
			return CreateInput{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
	}

	return input, nil
}

func validateUpdateInput(input UpdateInput) (UpdateInput, error) {
	if input.Title != nil {
		trimmed := strings.TrimSpace(*input.Title)
		if trimmed == "" {
			return UpdateInput{}, fmt.Errorf("%w: title cannot be empty", ErrInvalidInput)
		}
		input.Title = &trimmed
	}

	if input.Description != nil {
		trimmed := strings.TrimSpace(*input.Description)
		input.Description = &trimmed
	}

	if input.Status != nil {
		if !input.Status.Valid() {
			return UpdateInput{}, fmt.Errorf("%w: invalid status. Allowed: new, in_progress, done", ErrInvalidInput)
		}
	}

	if input.DueDate != nil && *input.DueDate != "" {
		if _, err := time.Parse("2006-01-02", *input.DueDate); err != nil {
			return UpdateInput{}, fmt.Errorf("%w: invalid due_date format. Expected YYYY-MM-DD", ErrInvalidInput)
		}
	}

	if input.Recurrence != nil {
		if err := validateRecurrenceUpdate(input.Recurrence); err != nil {
			return UpdateInput{}, err
		}
	}

	return input, nil
}

func validateRecurrenceUpdate(rec *taskdomain.Recurrence) error {
	switch rec.Type {
	case taskdomain.RecurrenceDaily:
		if rec.IntervalDays == nil || *rec.IntervalDays < 1 {
			return fmt.Errorf("%w: interval_days is required for daily recurrence (minimum 1)", ErrInvalidInput)
		}
		if rec.DayOfMonth != nil {
			return fmt.Errorf("%w: day_of_month is not allowed for daily recurrence. Please check API documentation.", ErrInvalidInput)
		}
		if len(rec.Dates) > 0 {
			return fmt.Errorf("%w: dates is not allowed for daily recurrence. Please check API documentation.", ErrInvalidInput)
		}
		if rec.IsEven != nil {
			return fmt.Errorf("%w: is_even is not allowed for daily recurrence. Please check API documentation.", ErrInvalidInput)
		}
		rec.DayOfMonth = nil
		rec.Dates = nil
		rec.IsEven = nil

	case taskdomain.RecurrenceMonthly:
		if rec.DayOfMonth == nil || *rec.DayOfMonth < 1 || *rec.DayOfMonth > 31 {
			return fmt.Errorf("%w: day_of_month is required for monthly recurrence (1-31)", ErrInvalidInput)
		}
		if rec.IntervalDays != nil {
			return fmt.Errorf("%w: interval_days is not allowed for monthly recurrence. Please check API documentation.", ErrInvalidInput)
		}
		if len(rec.Dates) > 0 {
			return fmt.Errorf("%w: dates is not allowed for monthly recurrence. Please check API documentation.", ErrInvalidInput)
		}
		if rec.IsEven != nil {
			return fmt.Errorf("%w: is_even is not allowed for monthly recurrence. Please check API documentation.", ErrInvalidInput)
		}
		rec.IntervalDays = nil
		rec.Dates = nil
		rec.IsEven = nil

	case taskdomain.RecurrenceDates:
		if len(rec.Dates) == 0 {
			return fmt.Errorf("%w: dates array is required for dates recurrence (minimum 1 date)", ErrInvalidInput)
		}
		if rec.IntervalDays != nil {
			return fmt.Errorf("%w: interval_days is not allowed for dates recurrence. Please check API documentation.", ErrInvalidInput)
		}
		if rec.DayOfMonth != nil {
			return fmt.Errorf("%w: day_of_month is not allowed for dates recurrence. Please check API documentation.", ErrInvalidInput)
		}
		if rec.IsEven != nil {
			return fmt.Errorf("%w: is_even is not allowed for dates recurrence. Please check API documentation.", ErrInvalidInput)
		}
		for _, dateStr := range rec.Dates {
			if _, err := time.Parse("2006-01-02", dateStr); err != nil {
				return fmt.Errorf("%w: invalid date format in dates array. Expected YYYY-MM-DD", ErrInvalidInput)
			}
		}
		rec.IntervalDays = nil
		rec.DayOfMonth = nil
		rec.IsEven = nil

	case taskdomain.RecurrenceEven, taskdomain.RecurrenceOdd:
		if rec.IntervalDays != nil {
			return fmt.Errorf("%w: interval_days is not allowed for %s recurrence. Please check API documentation.", ErrInvalidInput, rec.Type)
		}
		if rec.DayOfMonth != nil {
			return fmt.Errorf("%w: day_of_month is not allowed for %s recurrence. Please check API documentation.", ErrInvalidInput, rec.Type)
		}
		if len(rec.Dates) > 0 {
			return fmt.Errorf("%w: dates is not allowed for %s recurrence. Please check API documentation.", ErrInvalidInput, rec.Type)
		}
		if rec.IsEven != nil {
			return fmt.Errorf("%w: is_even is not allowed for %s recurrence. Please check API documentation.", ErrInvalidInput, rec.Type)
		}
		rec.IntervalDays = nil
		rec.DayOfMonth = nil
		rec.Dates = nil
		rec.IsEven = nil

	default:
		return fmt.Errorf("%w: invalid recurrence type. Supported types: daily, monthly, dates, even, odd", ErrInvalidInput)
	}
	return nil
}

func (s *Service) calculateNextDueDate(task *taskdomain.Task) (time.Time, error) {
	rec := task.Recurrence

	switch rec.Type {
	case taskdomain.RecurrenceDaily:
		if rec.IntervalDays == nil {
			return time.Time{}, fmt.Errorf("%w: interval_days required", ErrInvalidInput)
		}
		return task.DueDate.AddDate(0, 0, *rec.IntervalDays), nil

	case taskdomain.RecurrenceMonthly:
		if rec.DayOfMonth == nil {
			return time.Time{}, fmt.Errorf("%w: day_of_month required", ErrInvalidInput)
		}
		next := task.DueDate.AddDate(0, 1, 0)
		return time.Date(next.Year(), next.Month(), *rec.DayOfMonth, 0, 0, 0, 0, next.Location()), nil

	case taskdomain.RecurrenceEven:
		return task.DueDate.AddDate(0, 0, 2), nil

	case taskdomain.RecurrenceOdd:
		return task.DueDate.AddDate(0, 0, 2), nil

	case taskdomain.RecurrenceDates:
		currentDateStr := task.DueDate.Format("2006-01-02")
		for i, dateStr := range rec.Dates {
			if dateStr == currentDateStr && i+1 < len(rec.Dates) {
				nextDate, err := time.Parse("2006-01-02", rec.Dates[i+1])
				if err != nil {
					return time.Time{}, err
				}
				return nextDate, nil
			}
		}
		task.Recurrence = nil
		task.Status = taskdomain.StatusDone
		return task.DueDate, nil

	default:
		return time.Time{}, fmt.Errorf("%w: unknown recurrence type", ErrInvalidInput)
	}
}
