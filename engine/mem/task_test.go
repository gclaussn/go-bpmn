package mem

import (
	"context"
	"testing"
	"time"

	"github.com/gclaussn/go-bpmn/engine"
	"github.com/gclaussn/go-bpmn/engine/internal"
	"github.com/gclaussn/go-bpmn/model"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecuteTask(t *testing.T) {
	assert := assert.New(t)

	e := mustCreateEngine(t)
	defer e.Shutdown()

	memEngine := e.(*memEngine)

	t.Run("completes with error when instance is not mapped", func(t *testing.T) {
		// given
		entity := &internal.TaskEntity{
			ElementId:         pgtype.Int4{Int32: 2, Valid: true},
			ElementInstanceId: pgtype.Int4{Int32: 20, Valid: true},
			ProcessId:         pgtype.Int4{Int32: 1, Valid: true},
			ProcessInstanceId: pgtype.Int4{Int32: 10, Valid: true},

			RetryCount: 1,
			Type:       engine.TaskStartProcessInstance,
		}

		mustInsertEntities(t, e, []any{entity})

		// when
		ctx := memEngine.wlock()
		err := internal.ExecuteTask(ctx, entity)
		memEngine.unlock()

		// then
		assert.Nil(err)
		assert.True(entity.Error.Valid)
		assert.Equal("BUG: failed to map task type: type START_PROCESS_INSTANCE is not supported", entity.Error.String)
		assert.True(entity.CompletedAt.Valid)
		assert.NotZero(entity.CompletedAt.Time)
		assert.Equal(engine.WorkCausedIncident, entity.State)

		results, err := e.CreateQuery().QueryIncidents(context.Background(), engine.IncidentCriteria{TaskId: entity.Id})
		assert.Nil(err)
		assert.Len(results, 1)

		assert.Equal(engine.Partition(entity.Partition), results[0].Partition)

		assert.Equal(entity.ElementId.Int32, results[0].ElementId)
		assert.Equal(entity.ElementInstanceId.Int32, results[0].ElementInstanceId)
		assert.Equal(int32(0), results[0].JobId)
		assert.Equal(entity.ProcessId.Int32, results[0].ProcessId)
		assert.Equal(entity.ProcessInstanceId.Int32, results[0].ProcessInstanceId)
		assert.Equal(entity.Id, results[0].TaskId)

		assert.NotEmpty(results[0].CreatedAt)
		assert.Equal(engine.DefaultEngineId, results[0].CreatedBy)
	})

	t.Run("create retry task when completed with an error and retries left", func(t *testing.T) {
		// given
		entity := &internal.TaskEntity{
			ElementId:         pgtype.Int4{Int32: 2, Valid: true},
			ElementInstanceId: pgtype.Int4{Int32: 20, Valid: true},
			ProcessId:         pgtype.Int4{Int32: 1, Valid: true},
			ProcessInstanceId: pgtype.Int4{Int32: 10, Valid: true},

			BpmnElementId:  pgtype.Text{String: "test-element", Valid: true},
			RetryCount:     2,
			SerializedTask: pgtype.Text{String: "{...}", Valid: true},
			Type:           engine.TaskStartProcessInstance,

			Instance: dummyTask{},
		}

		mustInsertEntities(t, e, []any{entity})

		memEngine.ctx.options.TaskRetryLimit = 3

		// when
		ctx := memEngine.wlock()
		err := internal.ExecuteTask(ctx, entity)
		memEngine.unlock()

		// then
		assert.Nil(err)
		assert.True(entity.Error.Valid)
		assert.Equal("NOT_FOUND: dummy title: dummy detail", entity.Error.String)
		assert.True(entity.CompletedAt.Valid)
		assert.NotZero(entity.CompletedAt.Time)
		assert.Equal(engine.WorkCausedRetry, entity.State)

		results, err := e.CreateQuery().QueryTasks(context.Background(), engine.TaskCriteria{Id: entity.Id + 1})
		assert.Nil(err)
		assert.Len(results, 1)

		assert.Equal(engine.Partition(entity.Partition), results[0].Partition)

		assert.Equal(entity.ElementId.Int32, results[0].ElementId)
		assert.Equal(entity.ElementInstanceId.Int32, results[0].ElementInstanceId)
		assert.Equal(entity.ProcessId.Int32, results[0].ProcessId)
		assert.Equal(entity.ProcessInstanceId.Int32, results[0].ProcessInstanceId)

		assert.Equal(entity.BpmnElementId.String, results[0].BpmnElementId)
		assert.NotEmpty(results[0].CreatedAt)
		assert.Equal(engine.DefaultEngineId, results[0].CreatedBy)
		assert.Equal(entity.CompletedAt.Time, results[0].DueAt)
		assert.Equal(3, results[0].RetryCount)
		assert.Equal(entity.SerializedTask.String, results[0].SerializedTask)
		assert.Equal(engine.WorkDue, results[0].State)
		assert.Equal(entity.Type, results[0].Type)
	})
}

// !keep in sync with engine/pg/task_test.go
func TestLockTasks(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	e := mustCreateEngine(t)
	defer e.Shutdown()

	var (
		now       = time.Now().UTC().Truncate(time.Millisecond)
		date      = now.Truncate(24 * time.Hour)
		datePlus1 = date.AddDate(0, 0, 1)

		partitions = []time.Time{date, date, date, datePlus1, datePlus1, datePlus1, datePlus1}

		elementIds         = []int32{7, 6, 5, 4, 3, 2, 1}
		elementInstanceIds = []int32{1, 2, 3, 4, 5, 6, 7}
		processIds         = []int32{1, 1, 1, 2, 2, 3, 4}
		processInstanceIds = []int32{10, 10, 10, 20, 20, 30, 40}

		dueAts = []time.Time{
			now.Add(time.Minute * -5),
			now.Add(time.Minute * -4),
			now.Add(time.Minute * -3),
			now.Add(time.Minute * -2),
			now.Add(time.Minute * -1),
			now.Add(time.Second * -15),
			now.Add(time.Hour), // not due
		}

		types = []engine.TaskType{
			engine.TaskStartProcessInstance,
			engine.TaskJoinParallelGateway,
			engine.TaskStartProcessInstance,
			engine.TaskJoinParallelGateway,
			engine.TaskStartProcessInstance,
			engine.TaskJoinParallelGateway,
			engine.TaskStartProcessInstance,
		}

		instances = []internal.Task{
			internal.StartProcessInstanceTask{},
			internal.JoinParallelGatewayTask{},
			internal.StartProcessInstanceTask{},
			internal.JoinParallelGatewayTask{},
			internal.StartProcessInstanceTask{},
			internal.JoinParallelGatewayTask{},
			internal.StartProcessInstanceTask{},
		}
	)

	tasks := make([]*internal.TaskEntity, len(partitions))
	entities := make([]any, len(tasks))
	for i := range tasks {
		tasks[i] = &internal.TaskEntity{
			Partition: partitions[i],

			ElementId:         pgtype.Int4{Int32: elementIds[i], Valid: true},
			ElementInstanceId: pgtype.Int4{Int32: elementInstanceIds[i], Valid: true},
			ProcessId:         pgtype.Int4{Int32: processIds[i], Valid: true},
			ProcessInstanceId: pgtype.Int4{Int32: processInstanceIds[i], Valid: true},

			BpmnElementId:   pgtype.Text{String: "serviceTask", Valid: true},
			BpmnElementType: model.ElementServiceTask,
			DueAt:           dueAts[i],
			RetryCount:      1,
			State:           engine.WorkCreated,
			Type:            types[i],

			Instance: instances[i],
		}

		entities[i] = tasks[i]
	}

	mustInsertEntities(t, e, entities)

	lock := func(cmd engine.ExecuteTasksCmd) []engine.Task {
		memEngine := e.(*memEngine)

		ctx := memEngine.wlock()
		defer memEngine.unlock()

		entities, err := ctx.Tasks().Lock(cmd, ctx.Time())
		if err != nil {
			t.Fatalf("failed to lock tasks: %v", err)
		}

		lockedTasks := make([]engine.Task, len(entities))
		for i := range lockedTasks {
			lockedTasks[i] = entities[i].Task()
		}

		return lockedTasks
	}

	unlock := func() {
		_, err := e.UnlockTasks(context.Background(), engine.UnlockTasksCmd{
			EngineId: engine.DefaultEngineId,
			WorkerId: testWorkerId,
		})
		if err != nil {
			t.Fatalf("failed to unlock tasks: %v", err)
		}
	}

	var lockedTasks []engine.Task

	t.Run("limit", func(t *testing.T) {
		unlock()

		lockedTasks = lock(engine.ExecuteTasksCmd{})
		require.Len(lockedTasks, 1)
		assert.Equal(engine.Partition(date), lockedTasks[0].Partition)
		assert.Equal(tasks[0].Id, lockedTasks[0].Id)

		assert.Equal(tasks[0].ElementId.Int32, lockedTasks[0].ElementId)
		assert.Equal(tasks[0].ElementInstanceId.Int32, lockedTasks[0].ElementInstanceId)
		assert.Equal(tasks[0].ProcessId.Int32, lockedTasks[0].ProcessId)
		assert.Equal(tasks[0].ProcessInstanceId.Int32, lockedTasks[0].ProcessInstanceId)

		assert.Equal("serviceTask", lockedTasks[0].BpmnElementId)
		assert.Equal(model.ElementServiceTask, lockedTasks[0].BpmnElementType)
		assert.Equal(tasks[0].DueAt, lockedTasks[0].DueAt)
		assert.NotZero(lockedTasks[0].LockedAt)
		assert.Equal(engine.DefaultEngineId, lockedTasks[0].LockedBy)
		assert.Equal(1, lockedTasks[0].RetryCount)
		assert.Equal(tasks[0].Type, lockedTasks[0].Type)

		lockedTasks = lock(engine.ExecuteTasksCmd{Limit: 3})
		require.Len(lockedTasks, 3)
		assert.Equal(engine.Partition(date), lockedTasks[0].Partition)
		assert.Equal(tasks[1].Id, lockedTasks[0].Id)
		assert.Equal(engine.Partition(date), lockedTasks[1].Partition)
		assert.Equal(tasks[2].Id, lockedTasks[1].Id)
		assert.Equal(engine.Partition(datePlus1), lockedTasks[2].Partition)
		assert.Equal(tasks[3].Id, lockedTasks[2].Id)

		results, err := e.CreateQuery().QueryTasks(context.Background(), engine.TaskCriteria{
			Partition: lockedTasks[0].Partition,
			Id:        lockedTasks[0].Id,
		})
		if err != nil {
			t.Fatalf("failed to query tasks: %v", err)
		}

		require.Len(results, 1)

		assert.NotZero(results[0].LockedAt)
		assert.Equal(engine.DefaultEngineId, results[0].LockedBy)
		assert.Equal(engine.WorkLocked, lockedTasks[0].State)
	})

	t.Run("by partition", func(t *testing.T) {
		unlock()

		lockedTasks = lock(engine.ExecuteTasksCmd{Partition: engine.Partition(datePlus1), Limit: len(entities)})
		require.Len(lockedTasks, 3)

		assert.Equal(engine.Partition(datePlus1), lockedTasks[0].Partition)
		assert.Equal(tasks[3].Id, lockedTasks[0].Id)
		assert.Equal(engine.Partition(datePlus1), lockedTasks[1].Partition)
		assert.Equal(tasks[4].Id, lockedTasks[1].Id)
		assert.Equal(engine.Partition(datePlus1), lockedTasks[2].Partition)
		assert.Equal(tasks[5].Id, lockedTasks[2].Id)
	})

	t.Run("by partition and ID", func(t *testing.T) {
		unlock()

		lockedTasks = lock(engine.ExecuteTasksCmd{Partition: engine.Partition(date), Id: 2, Limit: len(entities)})
		require.Len(lockedTasks, 1)

		assert.Equal(int32(2), lockedTasks[0].Id)

		// when already locked
		lockedTasks = lock(engine.ExecuteTasksCmd{Partition: engine.Partition(date), Id: 2, Limit: len(entities)})
		require.Len(lockedTasks, 0)
	})

	t.Run("by process ID", func(t *testing.T) {
		unlock()

		lockedTasks = lock(engine.ExecuteTasksCmd{ProcessId: 2, Limit: len(partitions)})
		require.Len(lockedTasks, 2)

		assert.Equal(int32(2), lockedTasks[0].ProcessId)
		assert.Equal(int32(2), lockedTasks[1].ProcessId)
	})

	t.Run("by process instance ID", func(t *testing.T) {
		unlock()

		lockedTasks = lock(engine.ExecuteTasksCmd{ProcessInstanceId: 10, Limit: len(partitions)})
		require.Len(lockedTasks, 3)

		assert.Equal(int32(10), lockedTasks[0].ProcessInstanceId)
		assert.Equal(int32(10), lockedTasks[1].ProcessInstanceId)
		assert.Equal(int32(10), lockedTasks[2].ProcessInstanceId)
	})

	t.Run("by type", func(t *testing.T) {
		unlock()

		lockedTasks = lock(engine.ExecuteTasksCmd{Type: engine.TaskJoinParallelGateway, Limit: len(partitions)})
		require.Len(lockedTasks, 3)

		assert.Equal(engine.TaskJoinParallelGateway, lockedTasks[0].Type)
		assert.Equal(engine.TaskJoinParallelGateway, lockedTasks[1].Type)
		assert.Equal(engine.TaskJoinParallelGateway, lockedTasks[2].Type)
	})
}

// !keep in sync with engine/pg/task_test.go
func TestUnlockTasks(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	e := mustCreateEngine(t)
	defer e.Shutdown()

	var (
		now       = time.Now().UTC()
		date      = now.Truncate(24 * time.Hour)
		datePlus1 = date.AddDate(0, 0, 1)

		partitions = []time.Time{date, date, date, datePlus1, datePlus1}
	)

	tasks := make([]*internal.TaskEntity, len(partitions))
	entities := make([]any, len(tasks))
	for i := range tasks {
		tasks[i] = &internal.TaskEntity{
			Partition: partitions[i],

			State: engine.WorkCreated,
		}

		entities[i] = tasks[i]
	}

	mustInsertEntities(t, e, entities)

	lock := func() {
		memEngine := e.(*memEngine)

		ctx := memEngine.wlock()
		defer memEngine.unlock()

		if _, err := ctx.Tasks().Lock(engine.ExecuteTasksCmd{Limit: 100}, ctx.Time()); err != nil {
			t.Fatalf("failed to lock tasks: %v", err)
		}
	}

	unlock := func(cmd engine.UnlockTasksCmd) int {
		cmd.WorkerId = testWorkerId

		count, err := e.UnlockTasks(context.Background(), cmd)
		if err != nil {
			t.Fatalf("failed to unlock tasks: %v", err)
		}
		return count
	}

	var count int

	t.Run("by engine ID", func(t *testing.T) {
		lock()

		// when different engine ID is used
		count = unlock(engine.UnlockTasksCmd{EngineId: "different-engine"})
		assert.Equal(0, count)

		count = unlock(engine.UnlockTasksCmd{EngineId: engine.DefaultEngineId})
		assert.Equal(len(entities), count)

		// when already unlocked
		count = unlock(engine.UnlockTasksCmd{EngineId: engine.DefaultEngineId})
		assert.Equal(0, count)

		tasks, err := e.CreateQuery().QueryTasks(context.Background(), engine.TaskCriteria{})
		if err != nil {
			t.Fatalf("failed to query tasks: %v", err)
		}

		require.Len(tasks, len(entities))

		for _, task := range tasks {
			assert.Zero(task.LockedAt)
			assert.Empty(task.LockedBy)
			assert.Equal(engine.WorkDue, task.State)
		}
	})

	t.Run("by partition", func(t *testing.T) {
		lock()

		count = unlock(engine.UnlockTasksCmd{EngineId: engine.DefaultEngineId, Partition: engine.Partition(date)})
		assert.Equal(3, count)

		// when already unlocked
		count = unlock(engine.UnlockTasksCmd{EngineId: engine.DefaultEngineId, Partition: engine.Partition(date)})
		assert.Equal(0, count)
	})

	t.Run("by partition and ID", func(t *testing.T) {
		lock()

		count = unlock(engine.UnlockTasksCmd{EngineId: engine.DefaultEngineId, Partition: engine.Partition(date), Id: 3})
		assert.Equal(1, count)

		// when already unlocked
		count = unlock(engine.UnlockTasksCmd{EngineId: engine.DefaultEngineId, Partition: engine.Partition(date), Id: 3})
		assert.Equal(0, count)
	})

	t.Run("completed", func(t *testing.T) {
		lock()

		// simulate completion
		for i := range tasks {
			tasks[i].CompletedAt = pgtype.Timestamp{Time: now, Valid: true}
		}

		mustUpdateEntities(t, e, entities)

		count = unlock(engine.UnlockTasksCmd{EngineId: engine.DefaultEngineId})
		assert.Equal(0, count)
	})
}

type dummyTask struct {
}

func (t dummyTask) Execute(ctx internal.Context, task *internal.TaskEntity) error {
	return engine.Error{
		Type:   engine.ErrorNotFound,
		Title:  "dummy title",
		Detail: "dummy detail",
	}
}
