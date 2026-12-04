package internal

import (
	"context"
	"fmt"
	"time"

	"github.com/gclaussn/go-bpmn/engine"
	"github.com/gclaussn/go-bpmn/model"
	"github.com/jackc/pgx/v5/pgtype"
)

func NewTaskExecutor(interval time.Duration, taskLimit int) *TaskExecutor {
	tickerCtx, tickerCancel := context.WithCancel(context.Background())

	return &TaskExecutor{
		taskLimit: taskLimit,

		tickerCtx:    tickerCtx,
		tickerCancel: tickerCancel,
		ticker:       time.NewTicker(interval),

		locked: make(chan uint64),
	}
}

type Task interface {
	// Execute executes the task's logic, using the context of an entity.
	//
	// If [engine.Error] is returned, the task completes, but a retry task or an incident is created.
	// If a different error is returned, the task fails.
	Execute(Context, *TaskEntity) error
}

type TaskEntity struct {
	Partition time.Time
	Id        int32

	ElementId         pgtype.Int4
	ElementInstanceId pgtype.Int4
	ProcessId         pgtype.Int4
	ProcessInstanceId pgtype.Int4

	BpmnElementId   pgtype.Text
	BpmnElementType model.ElementType
	CompletedAt     pgtype.Timestamp
	CreatedAt       time.Time
	CreatedBy       string
	DueAt           time.Time
	Error           pgtype.Text
	LockedAt        pgtype.Timestamp
	LockedBy        pgtype.Text
	RetryCount      int
	SerializedTask  pgtype.Text
	State           engine.WorkState
	Type            engine.TaskType

	Instance Task // task instance that should be executed
}

func (e TaskEntity) Task() engine.Task {
	return engine.Task{
		Partition: engine.Partition(e.Partition),
		Id:        e.Id,

		ElementId:         e.ElementId.Int32,
		ElementInstanceId: e.ElementInstanceId.Int32,
		ProcessId:         e.ProcessId.Int32,
		ProcessInstanceId: e.ProcessInstanceId.Int32,

		BpmnElementId:   e.BpmnElementId.String,
		BpmnElementType: e.BpmnElementType,
		CompletedAt:     e.CompletedAt.Time,
		CreatedAt:       e.CreatedAt,
		CreatedBy:       e.CreatedBy,
		DueAt:           e.DueAt,
		Error:           e.Error.String,
		LockedAt:        e.LockedAt.Time,
		LockedBy:        e.LockedBy.String,
		RetryCount:      e.RetryCount,
		SerializedTask:  e.SerializedTask.String,
		State:           e.State,
		Type:            e.Type,
	}
}

type TaskExecutor struct {
	taskLimit int

	tickerCtx    context.Context
	tickerCancel context.CancelFunc
	ticker       *time.Ticker

	locked chan uint64 // used to communicate the number of locked tasks between goroutine and Stop
}

// Execute starts the task execution.
//
// Execute must be called exactly once.
func (e *TaskExecutor) Execute(
	lockTasks func(context.Context, engine.ExecuteTasksCmd) ([]*TaskEntity, error),
	executeTask func(context.Context, *TaskEntity) (engine.Task, error),
) {
	go func() {
		cmd := engine.ExecuteTasksCmd{Limit: e.taskLimit}

		var (
			lockedTasks []*TaskEntity
			failed      uint64
		)
		for {
			select {
			case <-e.ticker.C:
				lockedTasks, _ = lockTasks(e.tickerCtx, cmd)
			case <-e.tickerCtx.Done():
				e.locked <- failed
				return
			}

			for i, lockedTask := range lockedTasks {
				select {
				case <-e.tickerCtx.Done():
					e.locked <- uint64(len(lockedTasks)-i) + failed
					return
				default:
					_, err := executeTask(e.tickerCtx, lockedTask)
					if err != nil {
						failed++
					}
				}
			}
		}
	}()
}

// Stop ends the task execution and determines if tasks must be unlocked.
// An unlock must be performed, if at least one task failed, or was not executed due to stopping.
//
// Stop must be called exactly once.
func (e *TaskExecutor) Stop() bool {
	e.ticker.Stop()
	e.tickerCancel()

	locked := <-e.locked
	close(e.locked)
	return locked != 0
}

type TaskRepository interface {
	Insert(*TaskEntity) error
	InsertBatch([]*TaskEntity) error
	Select(partition time.Time, id int32) (*TaskEntity, error)
	Update(*TaskEntity) error

	Query(engine.TaskCriteria, engine.QueryOptions, time.Time) ([]engine.Task, error)

	Lock(cmd engine.ExecuteTasksCmd, lockedAt time.Time) ([]*TaskEntity, error)
	Unlock(cmd engine.UnlockTasksCmd, unlockedAt time.Time) (int, error)
}

// ExecuteTask executes the instance of a task.
//
// If the execution fails, a retry task is created. When all retries are depleted an incident is created.
func ExecuteTask(ctx Context, task *TaskEntity) error {
	isRetry := ctx.Options().TaskRetryLimit > task.RetryCount

	if task.Instance != nil {
		if err := task.Instance.Execute(ctx, task); err != nil {
			if _, ok := err.(engine.Error); ok {
				task.Error = pgtype.Text{String: err.Error(), Valid: true}
			} else {
				return err
			}
		}
	} else {
		// in case of an undefined task type or incomplete mapping - see engine/pg/task.go:taskRepository#Lock
		err := engine.Error{
			Type:   engine.ErrorBug,
			Title:  "failed to map task type",
			Detail: fmt.Sprintf("type %s is not supported", task.Type),
		}

		task.Error = pgtype.Text{String: err.Error(), Valid: true}
		isRetry = false
	}

	task.CompletedAt = pgtype.Timestamp{Time: ctx.Time(), Valid: true}

	if task.Error.Valid {
		if isRetry {
			task.State = engine.WorkCausedRetry
		} else {
			task.State = engine.WorkCausedIncident
		}
	} else if task.State == engine.WorkLocked {
		task.State = engine.WorkDone
	}

	if err := ctx.Tasks().Update(task); err != nil {
		return err
	}

	if !task.Error.Valid {
		return nil
	}

	if isRetry {
		retry := TaskEntity{
			Partition: task.Partition,

			ElementId:         task.ElementId,
			ElementInstanceId: task.ElementInstanceId,
			ProcessId:         task.ProcessId,
			ProcessInstanceId: task.ProcessInstanceId,

			BpmnElementId:   task.BpmnElementId,
			BpmnElementType: task.BpmnElementType,
			CreatedAt:       ctx.Time(),
			CreatedBy:       ctx.Options().EngineId,
			DueAt:           ctx.Time(),
			RetryCount:      task.RetryCount + 1,
			SerializedTask:  task.SerializedTask,
			State:           engine.WorkCreated,
			Type:            task.Type,

			Instance: task.Instance,
		}

		return ctx.Tasks().Insert(&retry)
	} else {
		incident := IncidentEntity{
			Partition: task.Partition,

			ElementId:         task.ElementId,
			ElementInstanceId: task.ElementInstanceId,
			ProcessId:         task.ProcessId,
			ProcessInstanceId: task.ProcessInstanceId,
			TaskId:            pgtype.Int4{Int32: task.Id, Valid: true},

			CreatedAt: ctx.Time(),
			CreatedBy: ctx.Options().EngineId,
		}

		return ctx.Incidents().Insert(&incident)
	}
}

func UnlockTasks(ctx Context, cmd engine.UnlockTasksCmd) (int, error) {
	return ctx.Tasks().Unlock(cmd, ctx.Time())
}
