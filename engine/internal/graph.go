package internal

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/gclaussn/go-bpmn/engine"
	"github.com/gclaussn/go-bpmn/model"
	"github.com/jackc/pgx/v5/pgtype"
)

func newGraph(bpmnModel *model.Model, bpmnElements []*model.Element, elements []*ElementEntity) (graph, error) {
	if len(bpmnElements) == 0 {
		return graph{}, errors.New("expected BPMN elements not to be empty")
	}
	if len(bpmnElements) != len(elements) {
		return graph{}, fmt.Errorf("expected number of BPMN elements and entities to be equal: %d != %d", len(bpmnElements), len(elements))
	}

	elementMap := make(map[string]*ElementEntity, len(elements))
	for _, element := range elements {
		elementMap[element.BpmnElementId] = element
	}

	processElement := bpmnElements[0]
	if processElement.Type != model.ElementProcess {
		return graph{}, errors.New("expected process")
	}

	nodes := make(map[string]node, len(bpmnElements))
	for _, bpmnElement := range bpmnElements {
		element, ok := elementMap[bpmnElement.Id]
		if !ok {
			return graph{}, fmt.Errorf("BPMN element %s has no entity", bpmnElement.Id)
		}

		var boundaryEvents []*model.Element
		if isTaskOrScope(bpmnElement.Type) {
			boundaryEvents = bpmnModel.AttachedTo(bpmnElement.Id)
		}

		nodes[bpmnElement.Id] = node{
			id:              element.Id,
			bpmnElement:     bpmnElement,
			boundaryEvents:  boundaryEvents,
			isMultiInstance: element.IsMultiInstance,
		}
	}

	return graph{
		model:          bpmnModel,
		nodes:          nodes,
		processElement: processElement,
	}, nil
}

type graph struct {
	model          *model.Model
	nodes          map[string]node // mapping between BPMN element IDs and nodes
	processElement *model.Element  // root element
}

func (g graph) continueExecution(scope *ElementInstanceEntity, execution *ElementInstanceEntity) ([]*ElementInstanceEntity, error) {
	node, err := g.node(execution.BpmnElementId)
	if err != nil {
		return nil, err
	}

	if execution.State == engine.InstanceCompleted || execution.State == engine.InstanceTerminated {
		scope.ExecutionCount--
		return nil, nil // skip already completed or terminated execution
	}

	nextState := node.nextState(scope, execution)
	if execution.State == nextState {
		return nil, nil
	}

	execution.State = nextState

	if nextState == engine.InstanceCompleted {
		scope.ExecutionCount--

		if execution.BpmnElementType == model.ElementLinkThrowEvent {
			scopeNode, err := g.node(scope.BpmnElementId)
			if err != nil {
				return nil, err
			}

			throwName := node.bpmnElement.Model.(model.ThrowEvent).EventDefinition.Link.Name

			linkCatchEvents := scopeNode.bpmnElement.ChildrenByType(model.ElementLinkCatchEvent)

			executions := make([]*ElementInstanceEntity, 0, 1)
			for _, linkCatchEvent := range linkCatchEvents {
				catchName := linkCatchEvent.Model.(model.CatchEvent).EventDefinition.Link.Name

				if throwName == catchName {
					next, err := g.createExecutionAt(scope, linkCatchEvent.Id)
					if err != nil {
						return executions, err
					}

					executions = append(executions, &next)
					break
				}
			}

			return executions, nil
		}

		if node.isMultiInstance {
			return nil, nil // multi-instance activity does not take outgoing sequence flow
		}

		// take outgoing sequence flow
		outgoing := node.bpmnElement.Outgoing

		executions := make([]*ElementInstanceEntity, len(outgoing))
		for i, sequenceFlow := range outgoing {
			target := sequenceFlow.Target
			targetNode := g.nodes[target.Id]

			var prev *ElementInstanceEntity

			// determine if a previous execution should be set
			// if set, the next execution will be part of the "element_instance_prev_id_idx" index
			switch target.Type {
			case
				model.ElementParallelGateway:
				prev = execution
			}

			// start branch
			next := ElementInstanceEntity{
				Partition: scope.Partition,

				PrevElementId: pgtype.Int4{Int32: execution.ElementId, Valid: prev != nil},

				ElementId:         targetNode.id,
				ProcessId:         scope.ProcessId,
				ProcessInstanceId: scope.ProcessInstanceId,

				BpmnElementId:   target.Id,
				BpmnElementType: target.Type,
				IsMultiInstance: targetNode.isMultiInstance && !scope.IsMultiInstance,

				parent: scope,
				prev:   prev,
			}

			executions[i] = &next
		}

		scope.ExecutionCount += len(outgoing)
		return executions, nil
	}

	var executions []*ElementInstanceEntity

	if nextState == engine.InstanceCreated {
		if isTaskOrScope(execution.BpmnElementType) {
			if node.isMultiInstance {
				return nil, nil // multi-instance activity has no boundary events attached
			}

			executionCount := 0

			executions = make([]*ElementInstanceEntity, len(node.boundaryEvents))
			for i, boundaryEvent := range node.boundaryEvents {
				boundaryEventNode := g.nodes[boundaryEvent.Id]

				// start branch
				attached := ElementInstanceEntity{
					Partition: scope.Partition,

					PrevElementId: pgtype.Int4{Int32: execution.ElementId, Valid: true},

					ElementId:         boundaryEventNode.id,
					ProcessId:         scope.ProcessId,
					ProcessInstanceId: scope.ProcessInstanceId,

					BpmnElementId:   boundaryEvent.Id,
					BpmnElementType: boundaryEvent.Type,

					parent: scope,
					prev:   execution,
				}

				if boundaryEventNode.eventDefinition == nil || boundaryEvent.Type == model.ElementMessageBoundaryEvent {
					executionCount--
				}

				executions[i] = &attached
			}

			if executionCount == 0 && execution.BpmnElementType != model.ElementReceiveTask {
				execution.State = engine.InstanceStarted
			} else {
				execution.ExecutionCount = executionCount
			}

			scope.ExecutionCount += len(node.boundaryEvents)
		}

		if execution.BpmnElementType == model.ElementEventBasedGateway {
			executionCount := 0

			outgoing := node.bpmnElement.Outgoing

			executions = make([]*ElementInstanceEntity, len(outgoing))
			for i, sequenceFlow := range outgoing {
				target := sequenceFlow.Target
				targetNode := g.nodes[target.Id]

				// start branch
				next := ElementInstanceEntity{
					Partition: scope.Partition,

					PrevElementId: pgtype.Int4{Int32: execution.ElementId, Valid: true},

					ElementId:         targetNode.id,
					ProcessId:         scope.ProcessId,
					ProcessInstanceId: scope.ProcessInstanceId,

					BpmnElementId:   target.Id,
					BpmnElementType: target.Type,

					parent: scope,
					prev:   execution,
				}

				if targetNode.eventDefinition == nil || target.Type == model.ElementMessageBoundaryEvent {
					executionCount--
				}

				executions[i] = &next
			}

			if executionCount == 0 {
				execution.State = engine.InstanceStarted
			} else {
				execution.ExecutionCount = executionCount
			}

			scope.ExecutionCount += len(outgoing)
		}
	}

	if execution.State == engine.InstanceStarted {
		if execution.BpmnElementType == model.ElementSubProcess {
			if node.isMultiInstance {
				return nil, nil // create [engine.TaskContinueExecution] task
			}

			execution.State = scope.State // possible transition to suspended

			// start branch
			next, err := g.createExecution(execution)
			if err != nil {
				return nil, err
			}

			executions = append(executions, &next)
		}
	}

	return executions, nil
}

// continueMultiInstanceExecution continues a multi-instance execution - not a multi-instance activity.
func (g graph) continueMultiInstanceExecution(scope *ElementInstanceEntity, execution *ElementInstanceEntity) ([]*ElementInstanceEntity, error) {
	node, err := g.node(execution.BpmnElementId)
	if err != nil {
		return nil, err
	}

	if execution.State == engine.InstanceTerminated {
		scope.ExecutionCount--
		return nil, nil // skip already terminated execution
	}

	nextState := node.nextMultiInstanceState(scope, execution)

	if execution.State == nextState {
		switch {
		case execution.State == engine.InstanceCreated && execution.ExecutionCount == 0:
			multiInstance := getMultiInstance(node.bpmnElement)
			if multiInstance.LoopCardinality > 0 {
				return g.startMultiInstance(execution, multiInstance.LoopCardinality, multiInstance.IsSequential)
			}
		case execution.State == engine.InstanceStarted && execution.Context.Valid:
			execution.Context = pgtype.Text{} // create [engine.JobEndMultiInstance] job
		}

		return nil, nil
	}

	execution.State = nextState

	if nextState == engine.InstanceCreated {
		executionCount := 0

		executions := make([]*ElementInstanceEntity, len(node.boundaryEvents))
		for i, boundaryEvent := range node.boundaryEvents {
			boundaryEventNode := g.nodes[boundaryEvent.Id]

			// start branch
			attached := ElementInstanceEntity{
				Partition: scope.Partition,

				PrevElementId: pgtype.Int4{Int32: execution.ElementId, Valid: true},

				ElementId:         boundaryEventNode.id,
				ProcessId:         scope.ProcessId,
				ProcessInstanceId: scope.ProcessInstanceId,

				BpmnElementId:   boundaryEvent.Id,
				BpmnElementType: boundaryEvent.Type,

				parent: scope,
				prev:   execution,
			}

			if boundaryEventNode.eventDefinition == nil || boundaryEvent.Type == model.ElementMessageBoundaryEvent {
				executionCount--
			}

			executions[i] = &attached
		}

		scope.ExecutionCount += len(node.boundaryEvents)

		if executionCount != 0 {
			execution.ExecutionCount = executionCount
			return executions, nil
		}

		multiInstance := getMultiInstance(node.bpmnElement)
		if multiInstance.LoopCardinality <= 0 {
			return executions, nil
		}

		multiInstanceActivities, err := g.startMultiInstance(execution, multiInstance.LoopCardinality, multiInstance.IsSequential)
		if err != nil {
			return nil, err
		}

		executions = append(executions, multiInstanceActivities...)
		return executions, nil
	}

	if nextState == engine.InstanceCompleted {
		scope.ExecutionCount--

		// take outgoing sequence flow
		outgoing := node.bpmnElement.Outgoing

		executions := make([]*ElementInstanceEntity, len(outgoing))
		for i, sequenceFlow := range outgoing {
			target := sequenceFlow.Target
			targetNode := g.nodes[target.Id]

			// start branch
			next := ElementInstanceEntity{
				Partition: scope.Partition,

				ElementId:         targetNode.id,
				ProcessId:         scope.ProcessId,
				ProcessInstanceId: scope.ProcessInstanceId,

				BpmnElementId:   target.Id,
				BpmnElementType: target.Type,
				IsMultiInstance: targetNode.isMultiInstance && !scope.IsMultiInstance,

				parent: scope,
			}

			executions[i] = &next
		}

		scope.ExecutionCount += len(outgoing)
		return executions, nil
	}

	return nil, nil
}

func (g graph) createExecution(scope *ElementInstanceEntity) (ElementInstanceEntity, error) {
	scopeNode, err := g.node(scope.BpmnElementId)
	if err != nil {
		return ElementInstanceEntity{}, err
	}

	var noneStartEvents []*model.Element
	switch scopeNode.bpmnElement.Type {
	case
		model.ElementProcess,
		model.ElementSubProcess:
		noneStartEvents = scopeNode.bpmnElement.ChildrenByType(model.ElementNoneStartEvent)
	}

	if len(noneStartEvents) == 0 {
		return ElementInstanceEntity{}, fmt.Errorf("scope %s has no none start event", scope.BpmnElementId)
	}

	node := g.nodes[noneStartEvents[0].Id]

	execution := ElementInstanceEntity{
		Partition: scope.Partition,

		ElementId:         node.id,
		ProcessId:         scope.ProcessId,
		ProcessInstanceId: scope.ProcessInstanceId,

		BpmnElementId:   noneStartEvents[0].Id,
		BpmnElementType: noneStartEvents[0].Type,

		parent: scope,
	}

	scope.ExecutionCount++

	return execution, nil
}

func (g graph) createExecutionAt(scope *ElementInstanceEntity, bpmnElementId string) (ElementInstanceEntity, error) {
	scopeNode, err := g.node(scope.BpmnElementId)
	if err != nil {
		return ElementInstanceEntity{}, err
	}

	node, err := g.node(bpmnElementId)
	if err != nil {
		return ElementInstanceEntity{}, err
	}

	if scope.IsMultiInstance {
		if bpmnElementId != scope.BpmnElementId {
			return ElementInstanceEntity{}, fmt.Errorf("multi-instance scope %s has no element %s", scope.BpmnElementId, bpmnElementId)
		}
	} else {
		if node.bpmnElement.Parent != scopeNode.bpmnElement {
			return ElementInstanceEntity{}, fmt.Errorf("scope %s has no element %s", scope.BpmnElementId, bpmnElementId)
		}
	}

	execution := ElementInstanceEntity{
		Partition: scope.Partition,

		ElementId:         node.id,
		ProcessId:         scope.ProcessId,
		ProcessInstanceId: scope.ProcessInstanceId,

		BpmnElementId:   node.bpmnElement.Id,
		BpmnElementType: node.bpmnElement.Type,
		IsMultiInstance: node.isMultiInstance && !scope.IsMultiInstance,

		parent: scope,
	}

	scope.ExecutionCount++

	return execution, nil
}

func (g graph) createProcessScope(processInstance *ProcessInstanceEntity) ElementInstanceEntity {
	node := g.nodes[g.processElement.Id]

	return ElementInstanceEntity{
		Partition: processInstance.Partition,

		ElementId:         node.id,
		ProcessId:         processInstance.ProcessId,
		ProcessInstanceId: processInstance.Id,

		BpmnElementId:   g.processElement.Id,
		BpmnElementType: g.processElement.Type,
		CreatedAt:       processInstance.CreatedAt,
		CreatedBy:       processInstance.CreatedBy,
		StartedAt:       processInstance.StartedAt,
		State:           processInstance.State,
	}
}

func (g graph) ensureSequenceFlow(sourceId string, targetId string) error {
	node, err := g.node(sourceId)
	if err != nil {
		return err
	}
	if node.bpmnElement.TargetById(targetId) == nil {
		return fmt.Errorf("element %s has no outgoing sequence flow to %s", sourceId, targetId)
	}
	return nil
}

func (g graph) joinParallelGateway(waiting []*ElementInstanceEntity) ([]*ElementInstanceEntity, error) {
	if len(waiting) < 2 {
		return nil, nil
	}

	node, err := g.node(waiting[0].BpmnElementId)
	if err != nil {
		return nil, err
	}

	incoming := node.bpmnElement.Incoming
	if node.bpmnElement.Type != model.ElementParallelGateway || len(incoming) < 2 {
		return nil, fmt.Errorf("element %s is not a joining parallel gateway", node.bpmnElement.Id)
	}

	for i := range waiting {
		if waiting[i].ElementId != node.id {
			return nil, fmt.Errorf("expected all waiting executions to have element ID %d", node.id)
		}
	}

	incomingIds := make(map[int32]int, len(incoming))
	for i := range incoming {
		sourceId := incoming[i].Source.Id
		sourceNode := g.nodes[sourceId]

		if count, ok := incomingIds[sourceNode.id]; ok {
			incomingIds[sourceNode.id] = count + 1
		} else {
			incomingIds[sourceNode.id] = 1
		}
	}

	var joined []*ElementInstanceEntity
	for i, execution := range waiting {
		count, ok := incomingIds[execution.PrevElementId.Int32]
		if !ok || count == 0 {
			continue
		}

		if i != 0 {
			execution.State = engine.InstanceCompleted
		}

		incomingIds[execution.PrevElementId.Int32] = count - 1
		joined = append(joined, execution)

		if len(joined) == len(incoming) {
			return joined, nil
		}
	}

	return nil, nil
}

func (g graph) node(bpmnElementId string) (node, error) {
	if node, ok := g.nodes[bpmnElementId]; ok {
		return node, nil
	} else {
		return node, fmt.Errorf("process %s has no element %s", g.processElement.Id, bpmnElementId)
	}
}

// setEventDefinitions enriches graph nodes by adding event definitions.
func (g graph) setEventDefinitions(eventDefinitions []EventDefinitionEntity) {
	for _, eventeventDefinition := range eventDefinitions {
		node, ok := g.nodes[eventeventDefinition.BpmnElementId]
		if !ok {
			continue
		}

		node.eventDefinition = &eventeventDefinition
		g.nodes[eventeventDefinition.BpmnElementId] = node
	}
}

func (g graph) startMultiInstance(execution *ElementInstanceEntity, loopCardinality int, isSequential bool) ([]*ElementInstanceEntity, error) {
	execution.State = engine.InstanceStarted
	execution.Context = pgtype.Text{String: strconv.Itoa(loopCardinality), Valid: true}

	if loopCardinality <= 0 {
		return nil, nil
	}

	multiInstanceActivities := make([]*ElementInstanceEntity, loopCardinality)

	var prev *ElementInstanceEntity
	for i := range loopCardinality {
		multiInstanceActivity, err := g.createExecutionAt(execution, execution.BpmnElementId)
		if err != nil {
			return nil, fmt.Errorf("failed to create execution at %s: %v", execution.BpmnElementId, err)
		}

		if isSequential {
			multiInstanceActivity.prev = prev
			prev = &multiInstanceActivity
		}

		multiInstanceActivities[i] = &multiInstanceActivity
	}

	return multiInstanceActivities, nil
}

type node struct {
	id              int32 // ID of the related ElementEntity
	bpmnElement     *model.Element
	boundaryEvents  []*model.Element
	eventDefinition *EventDefinitionEntity
	isMultiInstance bool
}

// nextState determines the next state of an execution, depending on:
//   - current scope and execution state
//   - BPMN element type
//   - event definition
//   - multi-instance indicator
func (n node) nextState(scope *ElementInstanceEntity, execution *ElementInstanceEntity) engine.InstanceState {
	if scope.State == engine.InstanceQueued {
		return engine.InstanceQueued
	}

	if execution.State == engine.InstanceStarted {
		return engine.InstanceCompleted
	}

	if scope.State == engine.InstanceSuspended {
		switch execution.BpmnElementType {
		case
			model.ElementErrorEndEvent,
			model.ElementEscalationEndEvent,
			model.ElementEscalationThrowEvent,
			model.ElementMessageCatchEvent,
			model.ElementSignalEndEvent,
			model.ElementSignalCatchEvent,
			model.ElementSignalThrowEvent,
			model.ElementTimerCatchEvent:
			if execution.Context.Valid {
				return engine.InstanceStarted
			} else {
				return engine.InstanceSuspended
			}
		default:
			if execution.State == 0 {
				return engine.InstanceSuspended
			}
		}
	}

	if isTaskOrScope(execution.BpmnElementType) || execution.BpmnElementType == model.ElementEventBasedGateway {
		if n.isMultiInstance { // multi-instance activity
			if execution.BpmnElementType == model.ElementReceiveTask && !execution.Context.Valid {
				return engine.InstanceCreated
			} else if execution.State == engine.InstanceCreated {
				return engine.InstanceStarted // next sequential
			} else if execution.prev == nil {
				return engine.InstanceStarted // parallel or first sequential
			} else {
				return engine.InstanceCreated // remaining sequential
			}
		}

		switch {
		case execution.State == 0:
			return engine.InstanceCreated
		case execution.State == engine.InstanceSuspended:
			return engine.InstanceCreated
		case execution.ExecutionCount < 0: // not all boundary or catch events defined yet
			return engine.InstanceCreated
		default:
			return engine.InstanceStarted
		}
	}

	if isBoundaryEvent(execution.BpmnElementType) {
		return engine.InstanceCreated
	}

	if isCatchEvent(execution.BpmnElementType) && execution.PrevElementId.Valid { // catch event related to event-based gateway
		return engine.InstanceCreated
	}

	if execution.State == engine.InstanceCreated {
		return engine.InstanceStarted
	}

	switch execution.BpmnElementType {
	// gateway
	case
		model.ElementExclusiveGateway,
		model.ElementInclusiveGateway:
		if len(n.bpmnElement.Outgoing) > 1 {
			return engine.InstanceStarted
		} else {
			return engine.InstanceCompleted
		}
	case model.ElementParallelGateway:
		if len(n.bpmnElement.Incoming) > 1 {
			return engine.InstanceStarted
		} else {
			return engine.InstanceCompleted
		}
	// event
	case model.ElementMessageCatchEvent:
		return engine.InstanceCreated
	case
		model.ElementMessageEndEvent,
		model.ElementMessageThrowEvent:
		return engine.InstanceStarted
	case
		model.ElementErrorEndEvent,
		model.ElementEscalationEndEvent,
		model.ElementEscalationThrowEvent,
		model.ElementSignalCatchEvent,
		model.ElementSignalEndEvent,
		model.ElementSignalThrowEvent,
		model.ElementTimerCatchEvent:
		if n.eventDefinition == nil {
			return engine.InstanceCreated
		} else {
			return engine.InstanceStarted
		}
	default:
		return engine.InstanceCompleted // no behavior (pass through element)
	}
}

// nextMultiInstanceState determines the next state of a multi-instance execution - not a multi-instance activity.
func (n node) nextMultiInstanceState(scope *ElementInstanceEntity, execution *ElementInstanceEntity) engine.InstanceState {
	switch execution.State {
	case 0:
		if scope.State == engine.InstanceSuspended {
			return engine.InstanceSuspended
		} else {
			return engine.InstanceCreated
		}
	case engine.InstanceStarted:
		if execution.Context.Valid {
			return engine.InstanceStarted
		} else {
			return engine.InstanceCompleted
		}
	default:
		return engine.InstanceCreated
	}
}
