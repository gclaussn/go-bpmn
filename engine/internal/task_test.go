package internal

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gclaussn/go-bpmn/engine"
	"github.com/stretchr/testify/assert"
)

func TestTaskExecutor(t *testing.T) {
	t.Run("new", func(t *testing.T) {
		assert := assert.New(t)

		var taskLimit int

		// given
		executor := NewTaskExecutor(time.Millisecond*100, 10)

		lockTasks := func(_ context.Context, cmd engine.ExecuteTasksCmd) ([]*TaskEntity, error) {
			taskLimit = cmd.Limit
			return nil, nil
		}

		executeTask := func(_ context.Context, _ *TaskEntity) (engine.Task, error) {
			return engine.Task{}, nil
		}

		// when
		executor.Execute(lockTasks, executeTask)
		time.Sleep(time.Second)
		unlock := executor.Stop()

		// then
		assert.Equal(10, taskLimit)
		assert.False(unlock)
	})

	t.Run("cancel task lock", func(t *testing.T) {
		assert := assert.New(t)

		// given
		tickerCtx, tickerCancel := context.WithCancel(context.Background())

		c := make(chan time.Time)
		defer close(c)

		executor := &TaskExecutor{
			tickerCtx:    tickerCtx,
			tickerCancel: tickerCancel,
			ticker:       &time.Ticker{C: c},

			locked: make(chan uint64),
		}

		lockTasks := func(ctx context.Context, _ engine.ExecuteTasksCmd) ([]*TaskEntity, error) {
			tickerCancel() // simulate cancelation

			select {
			case <-tickerCtx.Done():
				return nil, errors.New("canceled")
			default:
				return []*TaskEntity{
					{},
					{},
				}, nil
			}
		}

		// when
		executor.Execute(lockTasks, nil)
		c <- time.Now()
		locked := <-executor.locked
		assert.Equal(uint64(0), locked)
	})

	t.Run("cancel task execution", func(t *testing.T) {
		assert := assert.New(t)

		// given
		tickerCtx, tickerCancel := context.WithCancel(context.Background())

		c := make(chan time.Time)
		defer close(c)

		executor := &TaskExecutor{
			tickerCtx:    tickerCtx,
			tickerCancel: tickerCancel,
			ticker:       &time.Ticker{C: c},

			locked: make(chan uint64),
		}

		lockTasks := func(ctx context.Context, _ engine.ExecuteTasksCmd) ([]*TaskEntity, error) {
			return []*TaskEntity{
				{},
				{},
				{},
			}, nil
		}

		executeTask := func(ctx context.Context, _ *TaskEntity) (engine.Task, error) {
			select {
			case <-tickerCtx.Done():
				return engine.Task{}, errors.New("canceled")
			default:
				tickerCancel() // simulate cancelation after execution of #1 task
				return engine.Task{}, nil
			}
		}

		// when
		executor.Execute(lockTasks, executeTask)
		c <- time.Now()
		locked := <-executor.locked
		assert.Equal(uint64(2), locked)
	})

	t.Run("cancel task execution and count failed tasks", func(t *testing.T) {
		assert := assert.New(t)

		// given
		tickerCtx, tickerCancel := context.WithCancel(context.Background())

		c := make(chan time.Time)
		defer close(c)

		executor := &TaskExecutor{
			tickerCtx:    tickerCtx,
			tickerCancel: tickerCancel,
			ticker:       &time.Ticker{C: c},

			locked: make(chan uint64),
		}

		lockTasks := func(ctx context.Context, _ engine.ExecuteTasksCmd) ([]*TaskEntity, error) {
			return []*TaskEntity{
				{},
				{},
				{},
			}, nil
		}

		executeTask := func(ctx context.Context, _ *TaskEntity) (engine.Task, error) {
			select {
			case <-tickerCtx.Done():
				return engine.Task{}, errors.New("canceled")
			default:
				tickerCancel() // simulate cancelation after execution of #1 task
				return engine.Task{}, errors.New("task failed")
			}
		}

		// when
		executor.Execute(lockTasks, executeTask)
		c <- time.Now()
		locked := <-executor.locked
		assert.Equal(uint64(3), locked)
	})
}
