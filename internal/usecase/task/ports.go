package task

import (
	"context"

	taskdomain "example.com/taskservice/internal/domain/task"
	"github.com/jackc/pgx/v5"
)

type Repository interface {
	BeginTx(ctx context.Context) (pgx.Tx, error)

	CreateWithTx(ctx context.Context, tx pgx.Tx, task *taskdomain.Task) (*taskdomain.Task, error)
	CreateRecurrenceWithTx(ctx context.Context, tx pgx.Tx, rec *taskdomain.Recurrence) (*taskdomain.Recurrence, error)
	UpdateWithTx(ctx context.Context, tx pgx.Tx, task *taskdomain.Task) (*taskdomain.Task, error)
	UpsertRecurrenceWithTx(ctx context.Context, tx pgx.Tx, rec *taskdomain.Recurrence) (*taskdomain.Recurrence, error)

	Create(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error)
	GetByID(ctx context.Context, id int64) (*taskdomain.Task, error)
	Update(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error)
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context) ([]taskdomain.Task, error)
	GetRecurrenceByTaskID(ctx context.Context, taskID int64) (*taskdomain.Recurrence, error)
}

type Usecase interface {
	Create(ctx context.Context, input CreateInput) (*taskdomain.Task, error)
	GetByID(ctx context.Context, id int64) (*taskdomain.Task, error)
	Update(ctx context.Context, id int64, input UpdateInput) (*taskdomain.Task, error)
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context) ([]taskdomain.Task, error)
	Complete(ctx context.Context, id int64) (*taskdomain.Task, error)
}

type CreateInput struct {
	Title       string
	Description string
	Status      taskdomain.Status
	DueDate     string
	Recurrence  *taskdomain.Recurrence
}

type UpdateInput struct {
	Title       *string
	Description *string
	Status      *taskdomain.Status
	DueDate     *string
	Recurrence  *taskdomain.Recurrence
}
