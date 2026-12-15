package pg

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gclaussn/go-bpmn/engine"
	"github.com/gclaussn/go-bpmn/engine/internal"
	"github.com/jackc/pgx/v5/pgxpool"
)

func New(databaseUrl string, customizers ...func(*Options)) (engine.Engine, error) {
	now := time.Now()

	if databaseUrl == "" {
		return nil, errors.New("database URL is empty")
	}

	options := NewOptions()
	for _, customizer := range customizers {
		customizer(&options)
	}

	if err := options.Validate(); err != nil {
		return nil, err
	}

	pgPoolConfig, err := pgxpool.ParseConfig(databaseUrl)
	if err != nil {
		return nil, fmt.Errorf("failed to parse database URL: %v", err)
	}

	if _, ok := pgPoolConfig.ConnConfig.RuntimeParams["application_name"]; !ok {
		pgPoolConfig.ConnConfig.RuntimeParams["application_name"] = options.EngineId
	}

	if databaseSchema, ok := pgPoolConfig.ConnConfig.RuntimeParams["search_path"]; ok {
		options.databaseSchema = databaseSchema
	}

	pgPoolCtx, pgPoolCancel := context.WithTimeout(context.Background(), options.TransactionTimeout)
	defer pgPoolCancel()

	pgPool, err := pgxpool.NewWithConfig(pgPoolCtx, pgPoolConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create database connection pool: %v", err)
	}

	pgCtxPoolSize := int(pgPoolConfig.MaxConns)
	pgCtxPool := make(chan *pgContext, pgCtxPoolSize)

	processCache := internal.NewProcessCache(
		options.ProcessCacheCapacity,
		options.ProcessCacheExpiration,
	)

	for range pgCtxPoolSize {
		pgCtxPool <- &pgContext{options: options, processCache: processCache}
	}

	acquireCtx, acquireCancel := context.WithCancel(context.Background())

	pgEngine := pgEngine{
		options: options,

		acquireCtx:    acquireCtx,
		acquireCancel: acquireCancel,

		pgCtxPool: pgCtxPool,
		pgPool:    pgPool,

		startTime:    now.UTC().Truncate(time.Millisecond),
		processCache: processCache,
	}

	if err := pgEngine.migrateAndPrepareDatabase(); err != nil {
		pgEngine.Shutdown()
		return nil, fmt.Errorf("failed to migrate and prepare database: %v", err)
	}

	if options.TaskExecutorEnabled {
		pgEngine.taskExecutor = internal.NewTaskExecutor(
			options.TaskExecutorInterval,
			options.TaskExecutorLimit,
		)

		pgEngine.taskExecutor.Execute(
			pgEngine.lockTasks,
			pgEngine.executeTask,
		)
	}

	return &pgEngine, nil
}

func NewOptions() Options {
	return Options{
		Options: engine.Options{
			DefaultQueryLimit:      1000,
			EngineId:               engine.DefaultEngineId,
			ProcessCacheCapacity:   100,
			ProcessCacheExpiration: 60 * time.Minute,
			TaskExecutorEnabled:    true,
			TaskExecutorInterval:   60 * time.Second,
			TaskExecutorLimit:      10,
			TaskRetryLimit:         0,
		},

		DropPartitionEnabled: true,
		TransactionTimeout:   30 * time.Second,

		databaseSchema: "public",
	}
}

type Options struct {
	engine.Options // Common options.

	DropPartitionEnabled bool
	TransactionTimeout   time.Duration // Time limit for database transactions.

	databaseSchema string // derived from database URL - see runtime parameter "search_path"
}

func (o Options) Validate() error {
	return o.Options.Validate()
}

type pgEngine struct {
	options Options

	acquireCtx    context.Context    // used to prevent the acquiring of a context, when the engine is shut down
	acquireCancel context.CancelFunc // invoked when a shutdown is initiated
	shutdownOnce  sync.Once          // used to prevent more than one shutdown

	pgCtxPool chan *pgContext
	pgPool    *pgxpool.Pool

	taskExecutor *internal.TaskExecutor

	setTimeMutex sync.Mutex    // used to call SetTime exclusively
	offset       time.Duration // engine time offset

	startTime    time.Time              // needed for GetInfo
	processCache *internal.ProcessCache // needed for GetInfo
}

func (e *pgEngine) migrateAndPrepareDatabase() error {
	return e.execute(func(pgCtx *pgContext) error {
		if err := migrateDatabase(pgCtx); err != nil {
			return fmt.Errorf("failed to migrate database: %v", err)
		}

		if err := prepareDatabase(pgCtx); err != nil {
			return fmt.Errorf("failed to prepare database: %v", err)
		}

		return nil
	})
}

func (e *pgEngine) lockTasks(ctx context.Context, cmd engine.ExecuteTasksCmd) ([]*internal.TaskEntity, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return nil, err
	}

	defer cancel()

	lockedTasks, err := pgCtx.Tasks().Lock(cmd, pgCtx.Time())
	if err := e.release(pgCtx, err); err != nil {
		if onFailure := pgCtx.options.OnTaskLockFailure; onFailure != nil {
			onFailure(err)
		}
		return nil, err
	}

	return lockedTasks, nil
}

func (e *pgEngine) executeTask(ctx context.Context, lockedTask *internal.TaskEntity) (engine.Task, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return engine.Task{}, err
	}

	defer cancel()

	err = internal.ExecuteTask(pgCtx, lockedTask)

	task := lockedTask.Task()
	if err := e.release(pgCtx, err); err != nil {
		if onFailure := pgCtx.options.OnTaskExecutionFailure; onFailure != nil {
			onFailure(task, err)
		}
		return task, err
	}

	return task, nil
}

// execute acquires a pgContext, executes the given function and releases the pgContext.
func (e *pgEngine) execute(fn func(*pgContext) error) error {
	pgCtx, cancel, err := e.acquire(context.Background())
	if err != nil {
		return err
	}

	defer cancel()

	err = fn(pgCtx)
	return e.release(pgCtx, err)
}

func (e *pgEngine) acquire(ctx context.Context) (*pgContext, context.CancelFunc, error) {
	ctx, cancel := context.WithTimeout(ctx, e.options.TransactionTimeout)

	now := time.Now()

	select {
	case <-e.acquireCtx.Done():
		cancel()
		return nil, nil, e.acquireCtx.Err()
	case pgCtx := <-e.pgCtxPool:
		tx, err := e.pgPool.Begin(ctx)
		if err != nil {
			cancel()
			e.pgCtxPool <- pgCtx
			return nil, nil, err
		}

		// must be UTC and truncated to millis, since TIMESTAMP(3) is used
		// otherwise tests are flaky
		pgCtx.time = now.UTC().Add(e.offset).Truncate(time.Millisecond)

		pgCtx.tx = tx
		pgCtx.txCtx = ctx

		return pgCtx, cancel, nil
	}
}

func (e *pgEngine) release(pgCtx *pgContext, err error) error {
	if err != nil {
		_ = pgCtx.tx.Rollback(pgCtx.txCtx)
	} else {
		err = pgCtx.tx.Commit(pgCtx.txCtx)
	}

	pgCtx.tx = nil
	pgCtx.txCtx = nil

	e.pgCtxPool <- pgCtx
	return err
}

func (e *pgEngine) CompleteJob(ctx context.Context, cmd engine.CompleteJobCmd) (engine.Job, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return engine.Job{}, err
	}

	defer cancel()
	job, err := internal.CompleteJob(pgCtx, cmd)
	return job, e.release(pgCtx, err)
}

func (e *pgEngine) CreateProcess(ctx context.Context, cmd engine.CreateProcessCmd) (engine.Process, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return engine.Process{}, err
	}

	defer cancel()
	process, err := internal.CreateProcess(pgCtx, cmd)
	return process, e.release(pgCtx, err)
}

func (e *pgEngine) CreateProcessInstance(ctx context.Context, cmd engine.CreateProcessInstanceCmd) (engine.ProcessInstance, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return engine.ProcessInstance{}, err
	}

	defer cancel()
	processInstance, err := internal.CreateProcessInstance(pgCtx, cmd, nil, nil)
	return processInstance, e.release(pgCtx, err)
}

func (e *pgEngine) CreateQuery() engine.Query {
	return &query{
		e: e,

		defaultQueryLimit: e.options.DefaultQueryLimit,
		options:           engine.QueryOptions{Limit: e.options.DefaultQueryLimit},
	}
}

func (e *pgEngine) ExecuteTasks(ctx context.Context, cmd engine.ExecuteTasksCmd) ([]engine.Task, []engine.Task, error) {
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

func (e *pgEngine) GetBpmnXml(ctx context.Context, cmd engine.GetBpmnXmlCmd) (string, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return "", err
	}

	defer cancel()
	bpmnXml, err := internal.GetBpmnXml(pgCtx, cmd)
	return bpmnXml, e.release(pgCtx, err)
}

func (e *pgEngine) GetElementVariables(ctx context.Context, cmd engine.GetElementVariablesCmd) ([]engine.ElementVariable, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return nil, err
	}

	defer cancel()
	variables, err := internal.GetElementVariables(pgCtx, cmd)
	return variables, e.release(pgCtx, err)
}

func (e *pgEngine) GetInfo(_ context.Context, cmd engine.GetInfoCmd) (engine.Info, error) {
	systemTime := time.Now().UTC().Truncate(time.Millisecond)
	engineTime := systemTime.Add(e.offset)

	var processCache *engine.ProcessCacheInfo
	if cmd.IncludeProcessCache {
		processCache = &engine.ProcessCacheInfo{
			Capacity: e.options.ProcessCacheCapacity,
			Size:     e.processCache.Size(),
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

func (e *pgEngine) GetProcessVariables(ctx context.Context, cmd engine.GetProcessVariablesCmd) ([]engine.ProcessVariable, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return nil, err
	}

	defer cancel()
	variables, err := internal.GetProcessVariables(pgCtx, cmd)
	return variables, e.release(pgCtx, err)
}

func (e *pgEngine) LockJobs(ctx context.Context, cmd engine.LockJobsCmd) ([]engine.LockedJob, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return nil, err
	}

	defer cancel()
	lockedJobs, err := internal.LockJobs(pgCtx, cmd)
	return lockedJobs, e.release(pgCtx, err)
}

func (e *pgEngine) ResolveIncident(ctx context.Context, cmd engine.ResolveIncidentCmd) error {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return err
	}

	defer cancel()
	err = internal.ResolveIncident(pgCtx, cmd)
	return e.release(pgCtx, err)
}

func (e *pgEngine) ResumeProcessInstance(ctx context.Context, cmd engine.ResumeProcessInstanceCmd) error {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return err
	}

	defer cancel()
	err = internal.ResumeProcessInstance(pgCtx, cmd)
	return e.release(pgCtx, err)
}

func (e *pgEngine) SendMessage(ctx context.Context, cmd engine.SendMessageCmd) (engine.Message, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return engine.Message{}, err
	}

	defer cancel()
	message, err := internal.SendMessage(pgCtx, cmd)
	return message, e.release(pgCtx, err)
}

func (e *pgEngine) SendSignal(ctx context.Context, cmd engine.SendSignalCmd) (engine.Signal, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return engine.Signal{}, err
	}

	defer cancel()
	signal, err := internal.SendSignal(pgCtx, cmd)
	return signal, e.release(pgCtx, err)
}

func (e *pgEngine) SetElementVariables(ctx context.Context, cmd engine.SetElementVariablesCmd) error {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return err
	}

	defer cancel()
	err = internal.SetElementVariables(pgCtx, cmd)
	return e.release(pgCtx, err)
}

func (e *pgEngine) SetProcessVariables(ctx context.Context, cmd engine.SetProcessVariablesCmd) error {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return err
	}

	defer cancel()
	err = internal.SetProcessVariables(pgCtx, cmd)
	return e.release(pgCtx, err)
}

func (e *pgEngine) SetTime(ctx context.Context, cmd engine.SetTimeCmd) (time.Time, time.Time, error) {
	e.setTimeMutex.Lock()
	defer e.setTimeMutex.Unlock()

	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}

	defer cancel()

	new, old, err := internal.SetTime(pgCtx, cmd)
	if err != nil {
		return time.Time{}, time.Time{}, e.release(pgCtx, err)
	}

	pgCtx.time = new

	err = prepareDatabase(pgCtx)
	if err := e.release(pgCtx, err); err != nil {
		return time.Time{}, time.Time{}, err
	}

	e.offset += new.Sub(old)
	return new, old, nil
}

func (e *pgEngine) SuspendProcessInstance(ctx context.Context, cmd engine.SuspendProcessInstanceCmd) error {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return err
	}

	defer cancel()
	err = internal.SuspendProcessInstance(pgCtx, cmd)
	return e.release(pgCtx, err)
}

func (e *pgEngine) UnlockJobs(ctx context.Context, cmd engine.UnlockJobsCmd) (int, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return -1, err
	}

	defer cancel()
	count, err := internal.UnlockJobs(pgCtx, cmd)
	return count, e.release(pgCtx, err)
}

func (e *pgEngine) UnlockTasks(ctx context.Context, cmd engine.UnlockTasksCmd) (int, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return -1, err
	}

	defer cancel()
	count, err := internal.UnlockTasks(pgCtx, cmd)
	return count, e.release(pgCtx, err)
}

func (e *pgEngine) UpdateUserTask(ctx context.Context, cmd engine.UpdateUserTaskCmd) (engine.UserTask, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return engine.UserTask{}, err
	}

	defer cancel()
	count, err := internal.UpdateUserTask(pgCtx, cmd)
	return count, e.release(pgCtx, err)
}

func (e *pgEngine) Shutdown() {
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

		e.acquireCancel()
		e.pgPool.Close()

		for len(e.pgCtxPool) > 0 {
			ctx := <-e.pgCtxPool
			ctx.processCache.Clear()
		}

		close(e.pgCtxPool)
	})
}

// API key manager

func (e *pgEngine) CreateApiKey(ctx context.Context, secretId string) (ApiKey, string, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return ApiKey{}, "", err
	}

	defer cancel()
	apiKey, authorization, err := createApiKey(pgCtx, secretId)
	return apiKey, authorization, e.release(pgCtx, err)
}

func (e *pgEngine) GetApiKey(ctx context.Context, authorization string) (ApiKey, error) {
	pgCtx, cancel, err := e.acquire(ctx)
	if err != nil {
		return ApiKey{}, err
	}

	defer cancel()
	apiKey, err := getApiKey(pgCtx, authorization)
	return apiKey, e.release(pgCtx, err)
}
