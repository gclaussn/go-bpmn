package internal

import (
	"testing"
	"time"

	"github.com/gclaussn/go-bpmn/engine"
	"github.com/gclaussn/go-bpmn/model"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContinueExecution(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	t.Run("start event", func(t *testing.T) {
		// given
		graph := mustCreateGraph(t, "start-end.bpmn", "startEndTest")

		scope := graph.createProcessScope(&ProcessInstanceEntity{})

		t.Run("scope QUEUED", func(t *testing.T) {
			// given
			scope.State = engine.InstanceQueued

			execution := &ElementInstanceEntity{
				BpmnElementId:   "startEvent",
				BpmnElementType: model.ElementNoneStartEvent,

				parent: &scope,
			}

			// when
			executions1, err := graph.continueExecution(&scope, execution)

			// then
			require.NoError(err)
			require.Len(executions1, 0)

			assert.Equal(engine.InstanceQueued, execution.State)

			// when
			scope.State = engine.InstanceStarted

			executions2, err := graph.continueExecution(&scope, execution)

			// then
			require.NoError(err)
			require.Len(executions2, 1)

			assert.Equal(engine.InstanceCompleted, execution.State)

			assert.Equal("endEvent", executions2[0].BpmnElementId)
			assert.Equal(model.ElementNoneEndEvent, executions2[0].BpmnElementType)
			assert.Equal(&scope, executions2[0].parent)
			assert.Nil(executions2[0].prev)
		})
	})

	t.Run("service task with boundary event", func(t *testing.T) {
		// given
		graph := mustCreateGraph(t, "event/error-boundary.bpmn", "errorBoundaryTest")

		scope := graph.createProcessScope(&ProcessInstanceEntity{})

		t.Run("scope STARTED", func(t *testing.T) {
			// given
			scope.State = engine.InstanceStarted

			execution := &ElementInstanceEntity{
				BpmnElementId:   "serviceTask",
				BpmnElementType: model.ElementServiceTask,

				parent: &scope,
			}

			// when
			executions1, err := graph.continueExecution(&scope, execution)

			// then
			require.NoError(err)
			require.Len(executions1, 1)

			assert.Equal(engine.InstanceCreated, execution.State)
			assert.Equal(-1, execution.ExecutionCount)

			assert.Equal("errorBoundaryEvent", executions1[0].BpmnElementId)
			assert.Equal(model.ElementErrorBoundaryEvent, executions1[0].BpmnElementType)
			assert.Equal(&scope, executions1[0].parent)
			assert.Equal(execution, executions1[0].prev)

			// when
			executions2, err := graph.continueExecution(&scope, executions1[0])

			// then
			require.NoError(err)
			require.Len(executions2, 0)

			assert.Equal(engine.InstanceCreated, executions1[0].State)
		})

		t.Run("scope SUSPENDED", func(t *testing.T) {
			// given
			scope.State = engine.InstanceSuspended

			execution := &ElementInstanceEntity{
				BpmnElementId:   "serviceTask",
				BpmnElementType: model.ElementServiceTask,

				parent: &scope,
			}

			// when
			executions1, err := graph.continueExecution(&scope, execution)

			// then
			require.NoError(err)
			require.Len(executions1, 0)

			assert.Equal(engine.InstanceSuspended, execution.State)
			assert.Equal(0, execution.ExecutionCount)

			// given
			scope.State = engine.InstanceStarted

			// when
			executions2, err := graph.continueExecution(&scope, execution)

			// then
			require.NoError(err)
			require.Len(executions2, 1)

			assert.Equal(engine.InstanceCreated, execution.State)
			assert.Equal(-1, execution.ExecutionCount)

			assert.Equal("errorBoundaryEvent", executions2[0].BpmnElementId)
			assert.Equal(model.ElementErrorBoundaryEvent, executions2[0].BpmnElementType)
			assert.Equal(&scope, executions2[0].parent)
			assert.Equal(execution, executions2[0].prev)

			// when
			executions3, err := graph.continueExecution(&scope, execution)

			// then
			require.NoError(err)
			require.Len(executions3, 0)

			assert.Equal(engine.InstanceCreated, execution.State)
			assert.Equal(-1, execution.ExecutionCount)
		})

		t.Run("with event definition", func(t *testing.T) {
			// given
			graph.setEventDefinitions([]EventDefinitionEntity{
				{BpmnElementId: "errorBoundaryEvent", ErrorCode: pgtype.Text{String: "TEST_CODE"}},
			})

			scope := graph.createProcessScope(&ProcessInstanceEntity{})

			scope.State = engine.InstanceStarted

			execution := &ElementInstanceEntity{
				BpmnElementId:   "serviceTask",
				BpmnElementType: model.ElementServiceTask,

				parent: &scope,
			}

			// when
			executions, err := graph.continueExecution(&scope, execution)

			// then
			require.NoError(err)
			require.Len(executions, 1)

			assert.Equal(engine.InstanceStarted, execution.State)
			assert.Equal(0, execution.ExecutionCount)

			assert.Equal("errorBoundaryEvent", executions[0].BpmnElementId)
			assert.Equal(model.ElementErrorBoundaryEvent, executions[0].BpmnElementType)
		})
	})

	t.Run("created service task with boundary event", func(t *testing.T) {
		// given
		graph := mustCreateGraph(t, "event/error-boundary.bpmn", "errorBoundaryTest")

		scope := graph.createProcessScope(&ProcessInstanceEntity{})

		t.Run("scope STARTED", func(t *testing.T) {
			// given
			scope.State = engine.InstanceStarted

			execution := &ElementInstanceEntity{
				BpmnElementId:   "serviceTask",
				BpmnElementType: model.ElementServiceTask,
				State:           engine.InstanceCreated,

				parent: &scope,
			}

			// when
			executions, err := graph.continueExecution(&scope, execution)

			// then
			require.NoError(err)
			require.Len(executions, 0)

			assert.Equal(engine.InstanceStarted, execution.State)
			assert.Equal(0, execution.ExecutionCount)
		})

		t.Run("scope STARTED, but not all boundary events defined", func(t *testing.T) {
			// given
			scope.State = engine.InstanceStarted

			execution := &ElementInstanceEntity{
				BpmnElementId:   "serviceTask",
				BpmnElementType: model.ElementServiceTask,
				ExecutionCount:  -1,
				State:           engine.InstanceCreated,

				parent: &scope,
			}

			// when
			executions, err := graph.continueExecution(&scope, execution)

			// then
			require.NoError(err)
			require.Len(executions, 0)

			assert.Equal(engine.InstanceCreated, execution.State)
			assert.Equal(-1, execution.ExecutionCount)
		})

		t.Run("scope SUSPENDED, but not all boundary events defined", func(t *testing.T) {
			// given
			scope.State = engine.InstanceSuspended

			execution := &ElementInstanceEntity{
				BpmnElementId:   "serviceTask",
				BpmnElementType: model.ElementServiceTask,
				ExecutionCount:  -1,
				State:           engine.InstanceCreated,

				parent: &scope,
			}

			// when
			executions1, err := graph.continueExecution(&scope, execution)

			// then
			require.NoError(err)
			require.Len(executions1, 0)

			assert.Equal(engine.InstanceCreated, execution.State)
			assert.Equal(-1, execution.ExecutionCount)

			// when
			scope.State = engine.InstanceStarted

			executions2, err := graph.continueExecution(&scope, execution)

			// then
			require.NoError(err)
			require.Len(executions2, 0)

			assert.Equal(engine.InstanceCreated, execution.State)
			assert.Equal(-1, execution.ExecutionCount)
		})
	})

	t.Run("timer catch event", func(t *testing.T) {
		// given
		graph := mustCreateGraph(t, "event/timer-catch.bpmn", "timerCatchTest")

		scope := graph.createProcessScope(&ProcessInstanceEntity{})

		t.Run("scope STARTED", func(t *testing.T) {
			// given
			scope.State = engine.InstanceStarted

			execution := &ElementInstanceEntity{
				BpmnElementId:   "startEvent",
				BpmnElementType: model.ElementNoneStartEvent,

				parent: &scope,
			}

			// when
			executions1, err := graph.continueExecution(&scope, execution)

			// then
			require.NoError(err)
			require.Len(executions1, 1)

			timerCatchEvent := executions1[0]

			assert.Equal("timerCatchEvent", timerCatchEvent.BpmnElementId)
			assert.Equal(model.ElementTimerCatchEvent, timerCatchEvent.BpmnElementType)

			// when
			executions2, err := graph.continueExecution(&scope, timerCatchEvent)

			// then
			require.NoError(err)
			require.Len(executions2, 0)

			assert.Equal(engine.InstanceCreated, timerCatchEvent.State)

			// given
			timerCatchEvent.Context = pgtype.Text{String: "", Valid: true}

			// when
			executions3, err := graph.continueExecution(&scope, timerCatchEvent)

			// then
			require.NoError(err)
			require.Len(executions3, 0)

			assert.Equal(engine.InstanceStarted, timerCatchEvent.State)
		})
	})

	t.Run("sub-process", func(t *testing.T) {
		// given
		graph := mustCreateGraph(t, "sub-process/start-end.bpmn", "startEndTest")

		scope := graph.createProcessScope(&ProcessInstanceEntity{})

		t.Run("scope SUSPENDED", func(t *testing.T) {
			// given
			scope.State = engine.InstanceSuspended

			execution := &ElementInstanceEntity{
				BpmnElementId:   "subProcess",
				BpmnElementType: model.ElementSubProcess,

				parent: &scope,
			}

			// when
			executions1, err := graph.continueExecution(&scope, execution)

			// then
			require.NoError(err)
			require.Len(executions1, 0)

			assert.Equal(engine.InstanceSuspended, execution.State)

			// when
			scope.State = engine.InstanceStarted

			executions2, err := graph.continueExecution(&scope, execution)

			// then
			require.NoError(err)
			require.Len(executions2, 1)

			assert.Equal(engine.InstanceStarted, execution.State)

			assert.Equal("subProcessStartEvent", executions2[0].BpmnElementId)
			assert.Equal(execution, executions2[0].parent)
		})

		t.Run("scope SUSPENDED when sub-process CREATED", func(t *testing.T) {
			// given
			scope.State = engine.InstanceSuspended

			execution := &ElementInstanceEntity{
				BpmnElementId:   "subProcess",
				BpmnElementType: model.ElementSubProcess,
				State:           engine.InstanceCreated,

				parent: &scope,
			}

			// when
			executions1, err := graph.continueExecution(&scope, execution)

			// then
			require.NoError(err)
			require.Len(executions1, 1)

			assert.Equal(engine.InstanceSuspended, execution.State)

			assert.Equal("subProcessStartEvent", executions1[0].BpmnElementId)
			assert.Equal(execution, executions1[0].parent)
		})
	})
}

func TestCreateExecution(t *testing.T) {
	assert := assert.New(t)

	t.Run("create execution", func(t *testing.T) {
		// given
		graph := mustCreateGraph(t, "task/service.bpmn", "serviceTest")

		startEvent := graph.nodes["startEvent"]

		processInstance := ProcessInstanceEntity{
			Partition: time.Now(),
			Id:        10,

			ProcessId: 1,
		}

		scope := ElementInstanceEntity{
			Partition: processInstance.Partition,
			Id:        100,

			ProcessId:         processInstance.ProcessId,
			ProcessInstanceId: processInstance.Id,

			BpmnElementId: "serviceTest",
			State:         engine.InstanceStarted,
		}

		// when
		execution, err := graph.createExecution(&scope)
		if err != nil {
			t.Fatalf("failed to create execution: %v", err)
		}

		// then
		assert.Equal(ElementInstanceEntity{
			Partition: processInstance.Partition,

			ElementId:         startEvent.id,
			ProcessId:         processInstance.ProcessId,
			ProcessInstanceId: processInstance.Id,

			BpmnElementId:   startEvent.bpmnElement.Id,
			BpmnElementType: startEvent.bpmnElement.Type,

			parent: &scope,
		}, execution)
	})

	t.Run("returns error when none start event not exists", func(t *testing.T) {
		// given
		graph := mustCreateGraph(t, "empty.bpmn", "emptyTest")

		scope := ElementInstanceEntity{BpmnElementId: "emptyTest", State: engine.InstanceStarted}

		// when
		execution, err := graph.createExecution(&scope)

		// then
		assert.Equal(engine.MapInstanceState(""), execution.State)
		assert.Contains(err.Error(), "has no none start event")
	})
}

func TestCreateProcessScope(t *testing.T) {
	assert := assert.New(t)

	// given
	graph := mustCreateGraph(t, "task/service.bpmn", "serviceTest")

	node := graph.nodes["serviceTest"]

	processInstance := ProcessInstanceEntity{
		Partition: time.Now(),
		Id:        10,

		ProcessId: 1,

		CreatedAt: time.Now(),
		CreatedBy: "test",
		State:     engine.InstanceStarted,
	}

	// when
	scope := graph.createProcessScope(&processInstance)

	// then
	assert.Equal(ElementInstanceEntity{
		Partition: processInstance.Partition,

		ElementId:         node.id,
		ProcessId:         processInstance.ProcessId,
		ProcessInstanceId: processInstance.Id,

		BpmnElementId:   node.bpmnElement.Id,
		BpmnElementType: node.bpmnElement.Type,
		CreatedAt:       processInstance.CreatedAt,
		CreatedBy:       processInstance.CreatedBy,
		State:           engine.InstanceStarted,
	}, scope)
}

func TestJoinParallelGateway(t *testing.T) {
	assert := assert.New(t)

	graph := mustCreateGraph(t, "gateway/parallel-service-tasks.bpmn", "parallelServiceTasksTest")

	t.Run("no join when there is only one execution", func(t *testing.T) {
		// given
		executions := []*ElementInstanceEntity{{}}

		// when
		joinedExecutions, err := graph.joinParallelGateway(executions)
		if err != nil {
			t.Fatalf("failed to join parallel gateways: %v", err)
		}

		// then
		assert.Empty(joinedExecutions)
	})

	t.Run("returns error when BPMN process has no such element", func(t *testing.T) {
		// given
		executions := []*ElementInstanceEntity{
			{BpmnElementId: "not-existing-a"},
			{BpmnElementId: "not-existing-b"},
		}

		// when
		joinedExecutions, err := graph.joinParallelGateway(executions)

		// then
		assert.Empty(joinedExecutions)
		assert.Contains(err.Error(), "not-existing-a")
	})

	t.Run("returns error when BPMN element is not a joining parallel gateway", func(t *testing.T) {
		// given
		executions := []*ElementInstanceEntity{
			{BpmnElementId: "fork", ElementId: 3},
			{BpmnElementId: "join", ElementId: 6},
		}

		// when
		joinedExecutions, err := graph.joinParallelGateway(executions)

		// then
		assert.Empty(joinedExecutions)
		assert.Contains(err.Error(), "not a joining parallel gateway")
	})

	t.Run("returns error when not all executions have the same element ID", func(t *testing.T) {
		// given
		executions := []*ElementInstanceEntity{
			{BpmnElementId: "join", ElementId: 6},
			{BpmnElementId: "fork", ElementId: 3},
		}

		// when
		joinedExecutions, err := graph.joinParallelGateway(executions)

		// then
		assert.Empty(joinedExecutions)
		assert.Contains(err.Error(), "6")
	})

	t.Run("no join when not all incoming sequence flows satisfied", func(t *testing.T) {
		// given
		executions := []*ElementInstanceEntity{
			{Id: 1, BpmnElementId: "join", ElementId: 6, PrevElementId: pgtype.Int4{Int32: 4}, State: engine.InstanceStarted},
			{Id: 2, BpmnElementId: "join", ElementId: 6, PrevElementId: pgtype.Int4{Int32: 4}, State: engine.InstanceStarted},
		}

		// when
		joinedExecutions, err := graph.joinParallelGateway(executions)
		if err != nil {
			t.Fatalf("failed to join parallel gateways: %v", err)
		}

		// then
		assert.Empty(joinedExecutions)
	})

	t.Run("join", func(t *testing.T) {
		// given
		executions := []*ElementInstanceEntity{
			{Id: 1, BpmnElementId: "join", ElementId: 6, PrevElementId: pgtype.Int4{Int32: 4}, State: engine.InstanceStarted},
			{Id: 2, BpmnElementId: "join", ElementId: 6, PrevElementId: pgtype.Int4{Int32: 4}, State: engine.InstanceStarted},
			{Id: 3, BpmnElementId: "join", ElementId: 6, PrevElementId: pgtype.Int4{Int32: 5}, State: engine.InstanceStarted},
		}

		// when
		joinedExecutions, err := graph.joinParallelGateway(executions)
		if err != nil {
			t.Fatalf("failed to join parallel gateways: %v", err)
		}

		// then
		assert.Len(joinedExecutions, 2)
		assert.Equal(int32(1), joinedExecutions[0].Id)
		assert.Equal(engine.InstanceStarted, joinedExecutions[0].State)
		assert.Equal(int32(3), joinedExecutions[1].Id)
		assert.Equal(engine.InstanceCompleted, joinedExecutions[1].State)
	})
}
