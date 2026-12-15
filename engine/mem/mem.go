package mem

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gclaussn/go-bpmn/engine"
	"github.com/gclaussn/go-bpmn/engine/internal"
)

func New(customizers ...func(*Options)) (engine.Engine, error) {
	now := time.Now()

	options := NewOptions()
	for _, customizer := range customizers {
		customizer(&options)
	}

	if err := options.Validate(); err != nil {
		return nil, err
	}

	ctx := newMemContext(options)

	memEngine := memEngine{
		options: options,

		ctx: ctx,

		startTime: now.UTC().Truncate(time.Millisecond),
	}

	if options.TaskExecutorEnabled {
		memEngine.taskExecutor = internal.NewTaskExecutor(
			options.TaskExecutorInterval,
			options.TaskExecutorLimit,
		)

		memEngine.taskExecutor.Execute(
			memEngine.lockTasks,
			memEngine.executeTask,
		)
	}

	return &memEngine, nil
}

func NewOptions() Options {
	return Options{
		Options: engine.Options{
			DefaultQueryLimit:      1000,
			EngineId:               engine.DefaultEngineId,
			ProcessCacheCapacity:   100,
			ProcessCacheExpiration: 60 * time.Minute,
			TaskExecutorEnabled:    false,
			TaskExecutorInterval:   60 * time.Second,
			TaskExecutorLimit:      10,
			TaskRetryLimit:         0,
		},
	}
}

type Options struct {
	engine.Options // Common options.
}

func (o Options) Validate() error {
	return o.Options.Validate()
}

type memEngine struct {
	options Options

	shutdownOnce sync.Once // used to prevent more than one shutdown

	ctxMutex   sync.RWMutex
	ctx        *memContext
	isReadLock bool

	offset       time.Duration
	taskExecutor *internal.TaskExecutor

	startTime time.Time // needed for GetInfo
}

func (e *memEngine) CompleteJob(_ context.Context, cmd engine.CompleteJobCmd) (engine.Job, error) {
	defer e.unlock()
	return internal.CompleteJob(e.wlock(), cmd)
}

func (e *memEngine) CreateProcess(_ context.Context, cmd engine.CreateProcessCmd) (engine.Process, error) {
	defer e.unlock()
	return internal.CreateProcess(e.wlock(), cmd)
}

func (e *memEngine) CreateProcessInstance(_ context.Context, cmd engine.CreateProcessInstanceCmd) (engine.ProcessInstance, error) {
	defer e.unlock()
	return internal.CreateProcessInstance(e.wlock(), cmd, nil, nil)
}

func (e *memEngine) CreateQuery() engine.Query {
	return &query{
		e: e,

		defaultQueryLimit: e.options.DefaultQueryLimit,
		options:           engine.QueryOptions{Limit: e.options.DefaultQueryLimit},
	}
}

func (e *memEngine) ExecuteTasks(ctx context.Context, cmd engine.ExecuteTasksCmd) ([]engine.Task, []engine.Task, error) {
	lockedTasks, err := e.lockTasks(ctx, cmd)
	if err != nil {
		return nil, nil, err
	}

	completedTasks := make([]engine.Task, 0, len(lockedTasks))
	failedTasks := make([]engine.Task, 0)

	var errs []error
	for _, lockedTask := range lockedTasks {
		task, err := e.executeTask(ctx, lockedTask)
		if err != nil {
			failedTasks = append(failedTasks, task)
			errs = append(errs, fmt.Errorf("failed to execute task %s: %v", task, err))
		} else {
			completedTasks = append(completedTasks, task)
		}
	}

	if len(errs) == 0 {
		return completedTasks, failedTasks, nil
	} else {
		return completedTasks, failedTasks, errors.Join(errs...)
	}
}

func (e *memEngine) GetBpmnXml(_ context.Context, cmd engine.GetBpmnXmlCmd) (string, error) {
	defer e.unlock()
	return internal.GetBpmnXml(e.rlock(), cmd)
}

func (e *memEngine) GetElementVariables(_ context.Context, cmd engine.GetElementVariablesCmd) ([]engine.ElementVariable, error) {
	defer e.unlock()
	return internal.GetElementVariables(e.rlock(), cmd)
}

func (e *memEngine) GetInfo(_ context.Context, cmd engine.GetInfoCmd) (engine.Info, error) {
	systemTime := time.Now().UTC().Truncate(time.Millisecond)
	engineTime := systemTime.Add(e.offset)

	var processCache *engine.ProcessCacheInfo
	if cmd.IncludeProcessCache {
		processCache = &engine.ProcessCacheInfo{
			Capacity: e.options.ProcessCacheCapacity,
			Size:     e.ctx.processCache.Size(),
		}
	}

	return engine.Info{
		EngineId:        e.options.EngineId,
		EngineStartTime: e.startTime,
		EngineTime:      engineTime,
		SystemTime:      systemTime,
		Version:         e.options.Version,

		ProcessCache: processCache,
	}, nil
}

func (e *memEngine) GetProcessVariables(_ context.Context, cmd engine.GetProcessVariablesCmd) ([]engine.ProcessVariable, error) {
	defer e.unlock()
	return internal.GetProcessVariables(e.rlock(), cmd)
}

func (e *memEngine) LockJobs(_ context.Context, cmd engine.LockJobsCmd) ([]engine.LockedJob, error) {
	defer e.unlock()
	return internal.LockJobs(e.wlock(), cmd)
}

func (e *memEngine) ResolveIncident(_ context.Context, cmd engine.ResolveIncidentCmd) error {
	defer e.unlock()
	return internal.ResolveIncident(e.wlock(), cmd)
}

func (e *memEngine) ResumeProcessInstance(_ context.Context, cmd engine.ResumeProcessInstanceCmd) error {
	defer e.unlock()
	return internal.ResumeProcessInstance(e.wlock(), cmd)
}

func (e *memEngine) SendMessage(_ context.Context, cmd engine.SendMessageCmd) (engine.Message, error) {
	defer e.unlock()
	return internal.SendMessage(e.wlock(), cmd)
}

func (e *memEngine) SendSignal(_ context.Context, cmd engine.SendSignalCmd) (engine.Signal, error) {
	defer e.unlock()
	return internal.SendSignal(e.wlock(), cmd)
}

func (e *memEngine) SetElementVariables(_ context.Context, cmd engine.SetElementVariablesCmd) error {
	defer e.unlock()
	return internal.SetElementVariables(e.wlock(), cmd)
}

func (e *memEngine) SetProcessVariables(_ context.Context, cmd engine.SetProcessVariablesCmd) error {
	defer e.unlock()
	return internal.SetProcessVariables(e.wlock(), cmd)
}

func (e *memEngine) SetTime(_ context.Context, cmd engine.SetTimeCmd) (time.Time, time.Time, error) {
	defer e.unlock()
	new, old, err := internal.SetTime(e.wlock(), cmd)
	if err == nil {
		e.offset += new.Sub(old)
	}
	return new, old, err
}

func (e *memEngine) SuspendProcessInstance(_ context.Context, cmd engine.SuspendProcessInstanceCmd) error {
	defer e.unlock()
	return internal.SuspendProcessInstance(e.wlock(), cmd)
}

func (e *memEngine) UnlockJobs(_ context.Context, cmd engine.UnlockJobsCmd) (int, error) {
	defer e.unlock()
	return internal.UnlockJobs(e.wlock(), cmd)
}

func (e *memEngine) UnlockTasks(_ context.Context, cmd engine.UnlockTasksCmd) (int, error) {
	defer e.unlock()
	return internal.UnlockTasks(e.wlock(), cmd)
}

func (e *memEngine) UpdateUserTask(_ context.Context, cmd engine.UpdateUserTaskCmd) (engine.UserTask, error) {
	defer e.unlock()
	return internal.UpdateUserTask(e.wlock(), cmd)
}

func (e *memEngine) Shutdown() {
	e.shutdownOnce.Do(func() {
		if e.taskExecutor != nil {
			unlockTasks := e.taskExecutor.Stop()
			if unlockTasks {
				_, _ = e.UnlockTasks(context.Background(), engine.UnlockTasksCmd{
					EngineId: e.options.EngineId,
					WorkerId: e.options.EngineId,
				})
			}
		}

		e.ctx.clear()
	})
}

func (e *memEngine) lockTasks(_ context.Context, cmd engine.ExecuteTasksCmd) ([]*internal.TaskEntity, error) {
	defer e.unlock()
	memCtx := e.wlock()

	lockedTasks, err := memCtx.Tasks().Lock(cmd, memCtx.Time())
	if err != nil {
		if onFailure := memCtx.options.OnTaskLockFailure; onFailure != nil {
			onFailure(err)
		}
		return nil, err
	}

	return lockedTasks, nil
}

func (e *memEngine) executeTask(_ context.Context, lockedTask *internal.TaskEntity) (engine.Task, error) {
	defer e.unlock()
	memCtx := e.wlock()

	err := internal.ExecuteTask(memCtx, lockedTask)

	task := lockedTask.Task()
	if err != nil {
		if onFailure := memCtx.options.OnTaskExecutionFailure; onFailure != nil {
			onFailure(task, err)
		}
		return task, err
	}

	return task, nil
}

func (e *memEngine) rlock() *memContext {
	now := time.Now()

	e.ctxMutex.RLock()
	e.isReadLock = true

	// must be UTC and truncated to millis (see engine/pg/pg.go:pgEngineWithContext#require)
	e.ctx.time = now.UTC().Add(e.offset).Truncate(time.Millisecond)

	return e.ctx
}

func (e *memEngine) wlock() *memContext {
	now := time.Now()

	e.ctxMutex.Lock()
	e.isReadLock = false

	// must be UTC and truncated to millis (see engine/pg/pg.go:pgEngineWithContext#require)
	e.ctx.time = now.UTC().Add(e.offset).Truncate(time.Millisecond)

	return e.ctx
}

func (e *memEngine) unlock() {
	if e.isReadLock {
		e.ctxMutex.RUnlock()
	} else {
		e.ctxMutex.Unlock()
	}
}
