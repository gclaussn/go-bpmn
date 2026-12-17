package model

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInvalidXml(t *testing.T) {
	if _, err := New(strings.NewReader("")); err == nil {
		t.Fatal("expected error when XML is empty")
	}

	if _, err := New(strings.NewReader("#")); err == nil {
		t.Fatal("expected error when XML is invalid")
	}

	if _, err := New(strings.NewReader("<process></process>")); err == nil {
		t.Fatal("expected error when XML contains no definitions")
	}

	if _, err := New(strings.NewReader("<definitions><process><x></y></process></definitions")); err == nil {
		t.Fatal("expected error when XML element could not be skipped")
	}
}

// TestNilSafety tests that an invalid BPMN model is not causing a nil reference runtime error.
func TestNilSafety(t *testing.T) {
	assert := assert.New(t)

	names := []string{
		"boundaryEvent",
		"businessRuleTask",
		"callActivity",
		"collaboration",
		"endEvent",
		"error",
		"errorEventDefinition",
		"escalation",
		"escalationEventDefinition",
		"eventBasedGateway",
		"exclusiveGateway",
		"inclusiveGateway",
		"incoming",
		"intermediateCatchEvent",
		"intermediateThrowEvent",
		"linkEventDefinition",
		"loopCardinality",
		"manualTask",
		"message",
		"messageEventDefinition",
		"multiInstanceLoopCharacteristics",
		"outgoing",
		"parallelGateway",
		"participant",
		"process",
		"scriptTask",
		"sendTask",
		"serviceTask",
		"signal",
		"signalEventDefinition",
		"startEvent",
		"subProcess",
		"task",
		"timerEventDefinition",
		"timeCycle",
		"timeDate",
		"timeDuration",
		"userTask",
	}

	var err error
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			xml := fmt.Sprintf("<%s></%s>", name, name)
			_, err = New(strings.NewReader(xml))
			assert.Error(err, name)
		})
	}

	_, err = New(strings.NewReader("<process><incoming>f1</incoming></process>"))
	assert.Error(err)
	_, err = New(strings.NewReader("<process><outgoing>f1</outgoing></process>"))
	assert.Error(err)
	_, err = New(strings.NewReader("<serviceTask><loopCardinality>2</loopCardinality></serviceTask>"))
	assert.Error(err)
	_, err = New(strings.NewReader("<serviceTask><timeCycle>0 * * * *</timeCycle></serviceTask>"))
	assert.Error(err)
	_, err = New(strings.NewReader("<serviceTask><timeDate>2099-01-02T10:11:12.987Z</timeDate></serviceTask>"))
	assert.Error(err)
	_, err = New(strings.NewReader("<serviceTask><timeDuration>PT1H</timeDuration></serviceTask>"))
	assert.Error(err)
}

func TestUnknownElement(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	// when
	model := mustCreateModel(t, "invalid/unknown-element.bpmn")

	// then
	assert.Equal("test", model.Definitions.Id)

	require.Len(model.Definitions.Processes, 1)

	processElement := model.Definitions.Processes[0]
	require.Len(processElement.Children, 2)
	require.Nil(processElement.ChildById("unknownElement"))

	startEvent := processElement.Children[0]
	require.Len(startEvent.Outgoing, 1)

	assert.NotNil(startEvent.Outgoing[0].Source)
	assert.Nil(startEvent.Outgoing[0].Target)

	endEvent := processElement.Children[1]
	require.Len(endEvent.Incoming, 1)

	assert.Nil(endEvent.Incoming[0].Source)
	assert.NotNil(endEvent.Incoming[0].Target)
}

func TestUnknownBoundaryEvent(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	fileName := "../test/bpmn/invalid/unknown-boundary-event.bpmn"

	bpmnFile, err := os.Open(fileName)
	if err != nil {
		t.Fatalf("failed to open BPMN file %s: %v", fileName, err)
	}

	defer bpmnFile.Close()

	_, err = New(bpmnFile)
	require.Error(err)
	assert.Contains(err.Error(), "unknownBoundaryEvent")
}

func TestUnknownCatchEvent(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	fileName := "../test/bpmn/invalid/unknown-catch-event.bpmn"

	bpmnFile, err := os.Open(fileName)
	if err != nil {
		t.Fatalf("failed to open BPMN file %s: %v", fileName, err)
	}

	defer bpmnFile.Close()

	_, err = New(bpmnFile)
	require.Error(err)
	assert.Contains(err.Error(), "unknownCatchEvent")
}

func TestServiceTask(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	// when
	model := mustCreateModel(t, "task/service.bpmn")

	// then
	processElement := model.ProcessById("serviceTest")
	require.NotNil(processElement)

	assert.Len(processElement.Children, 3)
	assert.Equal("serviceTest", processElement.Id)
	assert.Equal("", processElement.Name)
	assert.Equal(ElementProcess, processElement.Type)

	assert.Nil(processElement.Parent)

	assert.Empty(processElement.Incoming)
	assert.Empty(processElement.Outgoing)

	process := processElement.Model.(Process)
	assert.True(process.IsExecutable)

	startEvent := model.ElementById("startEvent")
	require.NotNil(startEvent)

	assert.Equal("startEvent", startEvent.Id)
	assert.Equal("", startEvent.Name)
	assert.Equal(ElementNoneStartEvent, startEvent.Type)

	assert.Equal(processElement, startEvent.Parent)
	assert.Empty(startEvent.Children)

	assert.Len(startEvent.Incoming, 0)
	assert.Len(startEvent.Outgoing, 1)

	serviceTask := model.ElementById("serviceTask")
	require.NotNil(serviceTask)

	assert.Equal("serviceTask", serviceTask.Id)
	assert.Equal("", serviceTask.Name)
	assert.Equal(ElementServiceTask, serviceTask.Type)

	assert.Equal(processElement, serviceTask.Parent)
	assert.Empty(serviceTask.Children)

	assert.Len(serviceTask.Incoming, 1)
	assert.Len(serviceTask.Outgoing, 1)

	endEvent := model.ElementById("endEvent")
	require.NotNil(endEvent)

	assert.Equal("endEvent", endEvent.Id)
	assert.Equal("", endEvent.Name)
	assert.Equal(ElementNoneEndEvent, endEvent.Type)

	assert.Equal(processElement, endEvent.Parent)
	assert.Empty(endEvent.Children)

	assert.Len(endEvent.Incoming, 1)
	assert.Len(endEvent.Outgoing, 0)

	assert.Equal(startEvent.Outgoing[0], serviceTask.Incoming[0])
	assert.Equal(serviceTask.Outgoing[0], endEvent.Incoming[0])

	sequenceFlow1 := startEvent.Outgoing[0]
	assert.Equal(startEvent, sequenceFlow1.Source)
	assert.Equal(serviceTask, sequenceFlow1.Target)

	sequenceFlow2 := endEvent.Incoming[0]
	assert.Equal(serviceTask, sequenceFlow2.Source)
	assert.Equal(endEvent, sequenceFlow2.Target)

	noneStartEvents := processElement.ChildrenByType(ElementNoneStartEvent)
	require.Len(noneStartEvents, 1)

	assert.Equal(noneStartEvents[0], startEvent)
}

func TestCollaboration(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	// when
	model := mustCreateModel(t, "collaboration.bpmn")

	// then
	collaboration := model.Definitions.Collaboration
	require.NotNil(collaboration)
	assert.Equal("collaboration", collaboration.Id)

	require.Len(collaboration.Participants, 3)

	assert.Equal("a", collaboration.Participants[0].Id)
	assert.Equal("participant a", collaboration.Participants[0].Name)
	require.NotNil(collaboration.Participants[0].Process)
	assert.Equal("collaborationATest", collaboration.Participants[0].Process.Id)
	assert.Equal(ElementProcess, collaboration.Participants[0].Process.Type)

	assert.Equal("b", collaboration.Participants[1].Id)
	assert.Equal("participant b", collaboration.Participants[1].Name)
	require.Nil(collaboration.Participants[1].Process)

	assert.Equal("c", collaboration.Participants[2].Id)
	assert.Equal("participant c", collaboration.Participants[2].Name)
	require.NotNil(collaboration.Participants[2].Process)
	assert.Equal("collaborationCTest", collaboration.Participants[2].Process.Id)
	assert.Equal(ElementProcess, collaboration.Participants[2].Process.Type)
}

func TestErrorBoundaryEvent(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	// when
	model := mustCreateModel(t, "event/error-boundary.bpmn")

	// then
	processElement := model.ProcessById("errorBoundaryTest")
	require.NotNil(processElement)
	assert.Len(processElement.Children, 5)

	errorBoundaryEvent := processElement.ChildById("errorBoundaryEvent")
	require.NotNil(errorBoundaryEvent)

	assert.Equal(ElementErrorBoundaryEvent, errorBoundaryEvent.Type)

	assert.Len(errorBoundaryEvent.Incoming, 0)
	assert.Len(errorBoundaryEvent.Outgoing, 1)

	boundaryEvent := errorBoundaryEvent.Model.(BoundaryEvent)
	require.NotNil(boundaryEvent.AttachedTo)
	assert.Equal("serviceTask", boundaryEvent.AttachedTo.Id)
	assert.Equal(ElementServiceTask, boundaryEvent.AttachedTo.Type)
	assert.True(boundaryEvent.CancelActivity)

	assert.Equal("errorBoundaryEventDefinition", boundaryEvent.EventDefinition.Id)
	assert.Nil(boundaryEvent.EventDefinition.Error)
}

func TestErrorBoundaryEventDefinition(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	// when
	model := mustCreateModel(t, "event/error-boundary-definition.bpmn")

	// then
	processElement := model.ProcessById("errorBoundaryDefinitionTest")
	require.NotNil(processElement)
	assert.Len(processElement.Children, 5)

	errorBoundaryEvent := processElement.ChildById("errorBoundaryEvent")
	require.NotNil(errorBoundaryEvent)

	assert.Equal(ElementErrorBoundaryEvent, errorBoundaryEvent.Type)

	assert.Len(errorBoundaryEvent.Incoming, 0)
	assert.Len(errorBoundaryEvent.Outgoing, 1)

	boundaryEvent := errorBoundaryEvent.Model.(BoundaryEvent)
	require.NotNil(boundaryEvent.AttachedTo)
	assert.Equal("serviceTask", boundaryEvent.AttachedTo.Id)
	assert.Equal(ElementServiceTask, boundaryEvent.AttachedTo.Type)

	assert.Equal("errorBoundaryEventDefinition", boundaryEvent.EventDefinition.Id)
	require.NotNil(boundaryEvent.EventDefinition.Error)

	bpmnError := boundaryEvent.EventDefinition.Error
	assert.Equal("testError", bpmnError.Id)
	assert.Equal("testErrorName", bpmnError.Name)
	assert.Equal("testErrorCode", bpmnError.Code)
}

func TestEscalationBoundaryEventDefinition(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	// when
	model := mustCreateModel(t, "event/escalation-boundary-definition.bpmn")

	// then
	processElement := model.ProcessById("escalationBoundaryDefinitionTest")
	require.NotNil(processElement)

	escalationBoundaryEvent := processElement.ChildById("escalationBoundaryEvent")
	require.NotNil(escalationBoundaryEvent)

	boundaryEvent := escalationBoundaryEvent.Model.(BoundaryEvent)

	assert.Equal("escalationBoundaryEventDefinition", boundaryEvent.EventDefinition.Id)
	require.NotNil(boundaryEvent.EventDefinition.Escalation)

	escalation := boundaryEvent.EventDefinition.Escalation
	assert.Equal("testEscalation", escalation.Id)
	assert.Equal("testEscalationName", escalation.Name)
	assert.Equal("testEscalationCode", escalation.Code)
}

func TestEscalationBoundaryEventNonInterrupting(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	// when
	model := mustCreateModel(t, "event/escalation-boundary-non-interrupting.bpmn")

	// then
	processElement := model.ProcessById("escalationBoundaryNonInterruptingTest")
	require.NotNil(processElement)

	escalationBoundaryEvent := processElement.ChildById("escalationBoundaryEvent")
	require.NotNil(escalationBoundaryEvent)

	boundaryEvent := escalationBoundaryEvent.Model.(BoundaryEvent)
	assert.False(boundaryEvent.CancelActivity)
}

func TestMessageCatchEventDefinition(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	// when
	model := mustCreateModel(t, "event/message-catch-definition.bpmn")

	// then
	processElement := model.ProcessById("messageCatchDefinitionTest")
	require.NotNil(processElement)
	assert.Len(processElement.Children, 3)

	messageCatchEvent := processElement.ChildById("messageCatchEvent")
	require.NotNil(messageCatchEvent)

	assert.Equal(ElementMessageCatchEvent, messageCatchEvent.Type)

	catchEvent := messageCatchEvent.Model.(CatchEvent)

	eventDefinition := catchEvent.EventDefinition
	assert.Equal("messageCatchEventDefinition", eventDefinition.Id)
	require.NotNil(eventDefinition.Message)

	message := eventDefinition.Message
	assert.Equal("catchMessage", message.Id)
	assert.Equal("catchMessageName", message.Name)
}

func TestReceiveTaskDefinition(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	// when
	model := mustCreateModel(t, "receive-task/definition.bpmn")

	// then
	processElement := model.ProcessById("receiveTaskDefinitionTest")
	require.NotNil(processElement)
	assert.Len(processElement.Children, 3)

	receiveTask := processElement.ChildById("receiveTask")
	require.NotNil(receiveTask)

	assert.Equal(ElementReceiveTask, receiveTask.Type)

	task := receiveTask.Model.(Task)
	require.NotNil(task.Message)

	message := task.Message
	assert.Equal("receiveTaskMessage", message.Id)
	assert.Equal("receiveTaskMessageName", message.Name)
}

func TestSignalCatchEventDefinition(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	// when
	model := mustCreateModel(t, "event/signal-catch-definition.bpmn")

	// then
	processElement := model.ProcessById("signalCatchDefinitionTest")
	require.NotNil(processElement)
	assert.Len(processElement.Children, 3)

	signalCatchEvent := processElement.ChildById("signalCatchEvent")
	require.NotNil(signalCatchEvent)

	assert.Equal(ElementSignalCatchEvent, signalCatchEvent.Type)

	catchEvent := signalCatchEvent.Model.(CatchEvent)

	eventDefinition := catchEvent.EventDefinition
	assert.Equal("signalCatchEventDefinition", eventDefinition.Id)
	require.NotNil(eventDefinition.Signal)

	signal := eventDefinition.Signal
	assert.Equal("catchSignal", signal.Id)
	assert.Equal("catchSignalName", signal.Name)
}

func TestTimerCatchEvent(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	// when
	model := mustCreateModel(t, "event/timer-catch.bpmn")

	// then
	processElement := model.ProcessById("timerCatchTest")
	require.NotNil(processElement)

	assert.Len(processElement.Children, 3)

	timerCatchEvent := model.ElementById("timerCatchEvent")
	require.NotNil(timerCatchEvent)

	assert.Equal(ElementTimerCatchEvent, timerCatchEvent.Type)

	assert.Equal(processElement, timerCatchEvent.Parent)

	assert.Len(timerCatchEvent.Incoming, 1)
	assert.Len(timerCatchEvent.Outgoing, 1)

	eventDefinition := timerCatchEvent.Model.(CatchEvent).EventDefinition
	assert.Nil(eventDefinition.Timer)
}

func TestTimerStartEvent(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	// when
	model := mustCreateModel(t, "event/timer-start.bpmn")

	// then
	processElement := model.ProcessById("timerStartTest")
	require.NotNil(processElement)

	assert.Len(processElement.Children, 2)

	timerStartEvent := model.ElementById("timerStartEvent")
	require.NotNil(timerStartEvent)

	assert.Equal(ElementTimerStartEvent, timerStartEvent.Type)

	assert.Equal(processElement, timerStartEvent.Parent)

	assert.Len(timerStartEvent.Incoming, 0)
	assert.Len(timerStartEvent.Outgoing, 1)
}

func TestSubProcess(t *testing.T) {
	assert, require := assert.New(t), require.New(t)

	// when
	model := mustCreateModel(t, "sub-process/start-end.bpmn")

	// then
	processElement := model.ProcessById("startEndTest")
	require.NotNil(processElement)

	assert.Len(processElement.Children, 3)

	subProcess := model.ElementById("subProcess")
	require.NotNil(subProcess)
	require.Len(subProcess.Children, 2)
	require.Len(subProcess.Incoming, 1)
	require.Len(subProcess.Outgoing, 1)

	assert.False(subProcess.Model.(SubProcess).TriggeredByEvent)

	subProcessStartEvent := subProcess.ChildById("subProcessStartEvent")
	require.NotNil(subProcessStartEvent)
	require.Len(subProcessStartEvent.Incoming, 0)
	require.Len(subProcessStartEvent.Outgoing, 1)

	subProcessEndEvent := subProcess.ChildById("subProcessEndEvent")
	require.NotNil(subProcessEndEvent)
	require.Len(subProcessEndEvent.Incoming, 1)
	require.Len(subProcessEndEvent.Outgoing, 0)

	assert.Equal(subProcessStartEvent.Outgoing[0], subProcessEndEvent.Incoming[0])
}
