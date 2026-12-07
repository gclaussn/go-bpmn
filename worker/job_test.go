package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gclaussn/go-bpmn/engine"
	"github.com/stretchr/testify/assert"
)

type testJobExecutorEngine struct {
	engine.Engine

	tickerCtx    context.Context
	tickerCancel context.CancelFunc

	cancelLockJobs  bool
	failCompleteJob bool

	jobLimit int
}

func (e *testJobExecutorEngine) CompleteJob(ctx context.Context, cmd engine.CompleteJobCmd) (engine.Job, error) {
	select {
	case <-e.tickerCtx.Done():
		return engine.Job{}, errors.New("canceled")
	default:
		e.tickerCancel() // simulate cancelation after execution of #1 task
		if e.failCompleteJob {
			return engine.Job{}, errors.New("job failed")
		} else {
			return engine.Job{}, nil
		}
	}
}

func (e *testJobExecutorEngine) LockJobs(ctx context.Context, cmd engine.LockJobsCmd) ([]engine.LockedJob, error) {
	if e.tickerCtx == nil {
		e.jobLimit = cmd.Limit
		return nil, nil
	}

	if e.cancelLockJobs {
		e.tickerCancel() // simulate cancelation
	}

	select {
	case <-e.tickerCtx.Done():
		return nil, errors.New("canceled")
	default:
		return []engine.LockedJob{
			{ProcessId: 1, BpmnElementId: "a"},
			{ProcessId: 1, BpmnElementId: "a"},
			{ProcessId: 1, BpmnElementId: "a"},
		}, nil
	}
}

func TestJobExecutor(t *testing.T) {
	t.Run("new", func(t *testing.T) {
		assert := assert.New(t)

		// given
		e := &testJobExecutorEngine{}

		executor := newJobExecutor(&Worker{
			e: e,
			options: Options{
				JobExecutorInterval: time.Millisecond * 100,
				JobExecutorLimit:    10,
			},
		})

		// when
		executor.execute()
		time.Sleep(time.Second)
		count, err := executor.stop(context.Background())

		// then
		assert.Equal(10, e.jobLimit)
		assert.Equal(0, count)
		assert.NoError(err)
	})

	t.Run("cancel job lock", func(t *testing.T) {
		assert := assert.New(t)

		// given
		tickerCtx, tickerCancel := context.WithCancel(context.Background())

		c := make(chan time.Time)
		defer close(c)

		e := &testJobExecutorEngine{
			tickerCtx:    tickerCtx,
			tickerCancel: tickerCancel,

			cancelLockJobs: true,
		}

		executor := &jobExecutor{
			w: &Worker{e: e},

			tickerCtx:    tickerCtx,
			tickerCancel: tickerCancel,
			ticker:       &time.Ticker{C: c},

			locked: make(chan uint64),
		}

		// when
		executor.execute()
		c <- time.Now()

		// then
		locked := <-executor.locked
		assert.Equal(uint64(0), locked)
	})

	t.Run("cancel job execution", func(t *testing.T) {
		assert := assert.New(t)

		// given
		tickerCtx, tickerCancel := context.WithCancel(context.Background())

		c := make(chan time.Time)
		defer close(c)

		e := &testJobExecutorEngine{
			tickerCtx:    tickerCtx,
			tickerCancel: tickerCancel,
		}

		executor := &jobExecutor{
			w: &Worker{
				e: e,
				processHandles: map[int32]ProcessHandle{
					1: {
						mux: map[string]func(*JobContext) (*engine.JobCompletion, error){
							"a": func(jc *JobContext) (*engine.JobCompletion, error) {
								return nil, nil
							},
						},
					},
				},
			},

			tickerCtx:    tickerCtx,
			tickerCancel: tickerCancel,
			ticker:       &time.Ticker{C: c},

			locked: make(chan uint64),
		}

		// when
		executor.execute()
		c <- time.Now()

		// then
		locked := <-executor.locked
		assert.Equal(uint64(2), locked)
	})

	t.Run("cancel job execution and count failed jobs", func(t *testing.T) {
		assert := assert.New(t)

		// given
		tickerCtx, tickerCancel := context.WithCancel(context.Background())

		c := make(chan time.Time)
		defer close(c)

		e := &testJobExecutorEngine{
			tickerCtx:    tickerCtx,
			tickerCancel: tickerCancel,

			failCompleteJob: true,
		}

		executor := &jobExecutor{
			w: &Worker{
				e: e,
				processHandles: map[int32]ProcessHandle{
					1: {
						mux: map[string]func(*JobContext) (*engine.JobCompletion, error){
							"a": func(jc *JobContext) (*engine.JobCompletion, error) {
								return nil, nil
							},
						},
					},
				},
			},

			tickerCtx:    tickerCtx,
			tickerCancel: tickerCancel,
			ticker:       &time.Ticker{C: c},

			locked: make(chan uint64),
		}

		// when
		executor.execute()
		c <- time.Now()

		// then
		locked := <-executor.locked
		assert.Equal(uint64(3), locked)
	})
}
