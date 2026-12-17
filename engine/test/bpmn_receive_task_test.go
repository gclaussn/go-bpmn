package test

import (
	"context"
	"testing"

	"github.com/gclaussn/go-bpmn/engine"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type receiveTaskTest struct {
	e engine.Engine
}

func (x receiveTaskTest) startEnd(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	process := mustCreateProcess(t, x.e, "receive-task/start-end.bpmn", "receiveTaskStartEndTest")

	piAssert, psAssert := mustCreateProcessInstance(t, x.e, process)

	receiveTask := psAssert.IsWaitingAt("receiveTask")
	receiveTask.HasJob(engine.JobSubscribeMessage)
	receiveTask.CompleteJob(engine.CompleteJobCmd{
		Completion: &engine.JobCompletion{
			MessageCorrelationKey: "ck",
			MessageName:           t.Name(),
		},
	})

	_, err := x.e.SendMessage(context.Background(), engine.SendMessageCmd{
		CorrelationKey: "ck",
		Name:           t.Name(),
		WorkerId:       testWorkerId,
	})
	if err != nil {
		t.Fatalf("failed to send message: %v", err)
	}

	receiveTask.HasTask(engine.TaskTriggerEvent)
	receiveTask.ExecuteTask()

	piAssert.IsCompleted()

	elementInstances := piAssert.ElementInstances()
	require.Len(elementInstances, 4)

	assert.Equal("receiveTask", elementInstances[2].BpmnElementId)
	assert.Equal(engine.InstanceCompleted, elementInstances[2].State)
	assert.Equal("endEvent", elementInstances[3].BpmnElementId)
	assert.Equal(engine.InstanceCompleted, elementInstances[3].State)
}

func (x receiveTaskTest) definition(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	process := mustCreateProcess(t, x.e, "receive-task/definition.bpmn", "receiveTaskDefinitionTest")

	piAssert, psAssert := mustCreateProcessInstance(t, x.e, process)

	receiveTask := psAssert.IsWaitingAt("receiveTask")
	receiveTask.HasJob(engine.JobSetMessageCorrelationKey)
	receiveTask.CompleteJob(engine.CompleteJobCmd{
		Completion: &engine.JobCompletion{
			MessageCorrelationKey: "ck",
		},
	})

	_, err := x.e.SendMessage(context.Background(), engine.SendMessageCmd{
		CorrelationKey: "ck",
		Name:           "receiveTaskMessageName",
		WorkerId:       testWorkerId,
	})
	if err != nil {
		t.Fatalf("failed to send message: %v", err)
	}

	receiveTask.HasTask(engine.TaskTriggerEvent)
	receiveTask.ExecuteTask()

	piAssert.IsCompleted()

	elementInstances := piAssert.ElementInstances()
	require.Len(elementInstances, 4)

	assert.Equal("receiveTask", elementInstances[2].BpmnElementId)
	assert.Equal(engine.InstanceCompleted, elementInstances[2].State)
	assert.Equal("endEvent", elementInstances[3].BpmnElementId)
	assert.Equal(engine.InstanceCompleted, elementInstances[3].State)
}

func (x receiveTaskTest) errorBoundary(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	process := mustCreateProcess(t, x.e, "receive-task/error-boundary.bpmn", "receiveTaskErrorBoundaryTest")

	piAssert, psAssert := mustCreateProcessInstance(t, x.e, process)

	errorBoundaryEvent := psAssert.IsWaitingAt("errorBoundaryEvent")
	errorBoundaryEvent.HasJob(engine.JobSetErrorCode)
	errorBoundaryEvent.CompleteJob(engine.CompleteJobCmd{
		Completion: &engine.JobCompletion{
			ErrorCode: "TEST_CODE",
		},
	})

	receiveTask := psAssert.IsWaitingAt("receiveTask")
	receiveTask.HasJob(engine.JobSubscribeMessage)
	receiveTask.CompleteJob(engine.CompleteJobCmd{
		Completion: &engine.JobCompletion{
			ErrorCode: "TEST_CODE",
		},
	})

	piAssert.IsCompleted()

	elementInstances := piAssert.ElementInstances()
	require.Len(elementInstances, 5)

	assert.Equal("receiveTask", elementInstances[2].BpmnElementId)
	assert.Equal(engine.InstanceTerminated, elementInstances[2].State)
	assert.Equal("errorBoundaryEvent", elementInstances[3].BpmnElementId)
	assert.Equal(engine.InstanceCompleted, elementInstances[3].State)
	assert.Equal("errorEnd", elementInstances[4].BpmnElementId)
	assert.Equal(engine.InstanceCompleted, elementInstances[4].State)
}

func (x receiveTaskTest) subscriptionCancelation(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	process := mustCreateProcess(t, x.e, "receive-task/subscription-cancelation.bpmn", "receiveTaskSubscriptionCancelationTest", engine.CreateProcessCmd{
		Signals: []engine.SignalDefinition{
			{BpmnElementId: "signalBoundaryEvent", SignalName: t.Name()},
		},
	})

	piAssert, psAssert := mustCreateProcessInstance(t, x.e, process)

	receiveTask := psAssert.IsWaitingAt("receiveTask")
	receiveTask.HasJob(engine.JobSubscribeMessage)
	receiveTask.CompleteJob(engine.CompleteJobCmd{
		Completion: &engine.JobCompletion{
			MessageCorrelationKey: "ck",
			MessageName:           t.Name(),
		},
	})

	_, err := x.e.SendSignal(context.Background(), engine.SendSignalCmd{
		Name:     t.Name(),
		WorkerId: testWorkerId,
	})
	if err != nil {
		t.Fatalf("failed to send signal: %v", err)
	}

	signalBoundaryEvent := psAssert.IsWaitingAt("signalBoundaryEvent")
	signalBoundaryEvent.HasTask(engine.TaskTriggerEvent)
	signalBoundaryEvent.ExecuteTask()

	piAssert.IsCompleted()

	elementInstances := piAssert.ElementInstances()
	require.Len(elementInstances, 5)

	assert.Equal("receiveTask", elementInstances[2].BpmnElementId)
	assert.Equal(engine.InstanceTerminated, elementInstances[2].State)
	assert.Equal("signalBoundaryEvent", elementInstances[3].BpmnElementId)
	assert.Equal(engine.InstanceCompleted, elementInstances[3].State)
	assert.Equal("signalEnd", elementInstances[4].BpmnElementId)
	assert.Equal(engine.InstanceCompleted, elementInstances[4].State)

	messageSubscriptions, err := x.e.CreateQuery().QueryMessageSubscriptions(context.Background(), engine.MessageSubscriptionCriteria{
		Name: t.Name(),
	})
	if err != nil {
		t.Fatalf("failed to query message subscriptions: %v", err)
	}

	assert.Len(messageSubscriptions, 0)
}
