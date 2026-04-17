package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type Repository struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) BeginTx(ctx context.Context) (pgx.Tx, error) {
	return r.pool.Begin(ctx)
}

func (r *Repository) Create(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	const query = `
		INSERT INTO tasks (title, description, due_date, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, title, due_date, description, status, created_at, updated_at
	`

	row := r.pool.QueryRow(ctx, query,
		task.Title, task.Description, task.DueDate,
		task.Status, task.CreatedAt, task.UpdatedAt)
	created, err := scanTask(row)
	if err != nil {
		return nil, err
	}

	return created, nil
}

func (r *Repository) CreateWithTx(ctx context.Context, tx pgx.Tx, task *taskdomain.Task) (*taskdomain.Task, error) {
	const query = `
        INSERT INTO tasks (title, description, due_date, status, created_at, updated_at)
        VALUES ($1, $2, $3, $4, $5, $6)
        RETURNING id, title, due_date, description, status, created_at, updated_at
    `

	row := tx.QueryRow(ctx, query,
		task.Title, task.Description, task.DueDate,
		task.Status, task.CreatedAt, task.UpdatedAt)
	created, err := scanTask(row)
	if err != nil {
		return nil, err
	}

	return created, nil
}

func (r *Repository) CreateRecurrenceWithTx(ctx context.Context, tx pgx.Tx, rec *taskdomain.Recurrence) (*taskdomain.Recurrence, error) {
	const query = `
        INSERT INTO task_recurrences (task_id, type, interval_days, day_of_month, dates, is_even)
        VALUES ($1, $2, $3, $4, $5, $6)
        RETURNING id, task_id, type, interval_days, day_of_month, dates, is_even
    `

	var dates interface{}
	if len(rec.Dates) > 0 {
		dates = rec.Dates
	}

	row := tx.QueryRow(ctx, query,
		rec.TaskID, rec.Type, rec.IntervalDays, rec.DayOfMonth,
		dates, rec.IsEven)
	created, err := scanRecurrence(row)
	if err != nil {
		return nil, err
	}

	return created, nil
}

func (r *Repository) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	const query = `
        SELECT 
            t.id, t.title, t.due_date, t.description, t.status, t.created_at, t.updated_at,
            r.id, r.task_id, r.type, r.interval_days, r.day_of_month, r.dates, r.is_even
        FROM tasks t
        LEFT JOIN task_recurrences r ON t.id = r.task_id
        WHERE t.id = $1
    `

	row := r.pool.QueryRow(ctx, query, id)
	task, err := scanTaskWithRecurrence(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, taskdomain.ErrNotFound
		}
		return nil, err
	}

	return task, nil
}

func (r *Repository) Update(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	fmt.Println(task.DueDate)
	const query = `
        UPDATE tasks
        SET title = $1,
            description = $2,
            due_date = $3,
            status = $4,
            updated_at = $5
        WHERE id = $6
        RETURNING id, title, due_date, description, status, created_at, updated_at
    `

	row := r.pool.QueryRow(ctx, query,
		task.Title, task.Description, task.DueDate,
		task.Status, task.UpdatedAt, task.ID)
	updated, err := scanTask(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, taskdomain.ErrNotFound
		}

		return nil, err
	}

	return updated, nil
}

func (r *Repository) UpdateWithTx(ctx context.Context, tx pgx.Tx, task *taskdomain.Task) (*taskdomain.Task, error) {
	const query = `
        UPDATE tasks
        SET title = $1,
            description = $2,
            due_date = $3,
            status = $4,
            updated_at = $5
        WHERE id = $6
        RETURNING id, title, due_date, description, status, created_at, updated_at
    `

	row := tx.QueryRow(ctx, query,
		task.Title, task.Description, task.DueDate,
		task.Status, task.UpdatedAt, task.ID)

	return scanTask(row)
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	const query = `DELETE FROM tasks WHERE id = $1`

	result, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return taskdomain.ErrNotFound
	}

	return nil
}

func (r *Repository) UpsertRecurrenceWithTx(ctx context.Context, tx pgx.Tx, rec *taskdomain.Recurrence) (*taskdomain.Recurrence, error) {
	const query = `
        INSERT INTO task_recurrences (task_id, type, interval_days, day_of_month, dates, is_even)
        VALUES ($1, $2, $3, $4, $5, $6)
        ON CONFLICT (task_id) DO UPDATE SET
            type = EXCLUDED.type,
            interval_days = EXCLUDED.interval_days,
            day_of_month = EXCLUDED.day_of_month,
            dates = EXCLUDED.dates,
            is_even = EXCLUDED.is_even
        RETURNING id, task_id, type, interval_days, day_of_month, dates, is_even
    `

	dates := make([]time.Time, len(rec.Dates))
	for i, dateStr := range rec.Dates {
		t, err := time.Parse("2006-01-02", dateStr)
		if err != nil {
			return nil, err
		}
		dates[i] = t
	}

	row := tx.QueryRow(ctx, query,
		rec.TaskID, rec.Type, rec.IntervalDays, rec.DayOfMonth,
		dates, rec.IsEven)

	return scanRecurrence(row)
}

func (r *Repository) GetRecurrenceByTaskID(ctx context.Context, taskID int64) (*taskdomain.Recurrence, error) {
	const query = `
        SELECT id, task_id, type, interval_days, day_of_month, dates, is_even
        FROM task_recurrences
        WHERE task_id = $1
    `

	row := r.pool.QueryRow(ctx, query, taskID)
	rec, err := scanRecurrence(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return rec, nil
}

func (r *Repository) List(ctx context.Context) ([]taskdomain.Task, error) {
	const query = `
        SELECT 
            t.id, t.title, t.due_date, t.description, t.status, t.created_at, t.updated_at,
            r.id, r.task_id, r.type, r.interval_days, r.day_of_month, r.dates, r.is_even
        FROM tasks t
        LEFT JOIN task_recurrences r ON t.id = r.task_id
        ORDER BY t.id DESC
    `

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tasks := make([]taskdomain.Task, 0)

	for rows.Next() {
		task, err := scanTaskWithRecurrence(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, *task)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return tasks, nil
}

type taskScanner interface {
	Scan(dest ...any) error
}

func scanTask(scanner taskScanner) (*taskdomain.Task, error) {
	var (
		task   taskdomain.Task
		status string
	)

	if err := scanner.Scan(
		&task.ID,
		&task.Title,
		&task.DueDate,
		&task.Description,
		&status,
		&task.CreatedAt,
		&task.UpdatedAt,
	); err != nil {
		return nil, err
	}

	task.Status = taskdomain.Status(status)
	return &task, nil
}

func scanRecurrence(scanner taskScanner) (*taskdomain.Recurrence, error) {
	var rec taskdomain.Recurrence
	var dates pgtype.Array[pgtype.Date]

	if err := scanner.Scan(
		&rec.ID,
		&rec.TaskID,
		&rec.Type,
		&rec.IntervalDays,
		&rec.DayOfMonth,
		&dates,
		&rec.IsEven,
	); err != nil {
		return nil, err
	}

	if dates.Valid {
		rec.Dates = make([]string, len(dates.Elements))
		for i, elem := range dates.Elements {
			if elem.Valid {
				rec.Dates[i] = elem.Time.Format("2006-01-02")
			}
		}
	}

	return &rec, nil
}

func scanTaskWithRecurrence(scanner taskScanner) (*taskdomain.Task, error) {
	var task taskdomain.Task
	var status string
	var recID, recTaskID *int64
	var recType *string
	var recIntervalDays, recDayOfMonth *int
	var recDates pgtype.Array[pgtype.Date]
	var recIsEven *bool

	if err := scanner.Scan(
		&task.ID, &task.Title, &task.DueDate, &task.Description, &status, &task.CreatedAt, &task.UpdatedAt,
		&recID, &recTaskID, &recType, &recIntervalDays, &recDayOfMonth, &recDates, &recIsEven,
	); err != nil {
		return nil, err
	}

	task.Status = taskdomain.Status(status)

	if recID != nil {
		dates := make([]string, 0)
		if recDates.Valid {
			dates = make([]string, len(recDates.Elements))
			for i, elem := range recDates.Elements {
				if elem.Valid {
					dates[i] = elem.Time.Format("2006-01-02")
				}
			}
		}

		task.Recurrence = &taskdomain.Recurrence{
			ID:           *recID,
			TaskID:       *recTaskID,
			Type:         taskdomain.RecurrenceType(*recType),
			IntervalDays: recIntervalDays,
			DayOfMonth:   recDayOfMonth,
			Dates:        dates,
			IsEven:       recIsEven,
		}
	}

	return &task, nil
}
