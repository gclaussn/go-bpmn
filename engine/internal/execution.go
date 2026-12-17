package internal

import (
	"fmt"
	"slices"

	"github.com/gclaussn/go-bpmn/engine"
	"github.com/gclaussn/go-bpmn/model"
	"github.com/jackc/pgx/v5/pgtype"
)

type executionContext struct {
	engineOrWorkerId string
	executions       []*ElementInstanceEntity // can contain nil values
	process          *ProcessEntity
	processInstance  *ProcessInstanceEntity
}

func (ec *executionContext) addExecution(execution *ElementInstanceEntity) {
	if execution.Id != 0 {
		// ensure that an existing execution is handled once
		for i, e := range ec.executions {
			if e != nil && e.Id == execution.Id {
				ec.executions[i] = nil
			}
		}
	}

	ec.executions = append(ec.executions, execution)
}

// continueExecutions continues each execution until a wait state is reached or no more outgoing sequence flows exist.
func (ec *executionContext) continueExecutions(ctx Context) error {
	graph := ec.process.graph

	var (
		i int

		nextExecutions []*ElementInstanceEntity
		err            error

		messageSubscriptionIds []int32 // element instance IDs of message subscriptions to cancel
		signalSubscriptionIds  []int32 // element instance IDs of signal subscriptions to cancel
	)

	for i < len(ec.executions) {
		execution := ec.executions[i]

		i++

		if execution.ExecutionCount > 0 {
			continue // skip scope
		}

		scope, err := ec.findScope(ctx, execution)
		if err != nil {
			return err
		}

		// continue execution
		if execution.IsMultiInstance {
			nextExecutions, err = graph.continueMultiInstanceExecution(scope, execution)
		} else {
			nextExecutions, err = graph.continueExecution(scope, execution)
		}
		if err != nil {
			return engine.Error{
				Type:   engine.ErrorProcessModel,
				Title:  "failed to continue execution",
				Detail: err.Error(),
			}
		}

		ec.executions = append(ec.executions, nextExecutions...)

		if execution.State == engine.InstanceCompleted && isTaskOrScope(execution.BpmnElementType) {
			node, _ := graph.node(execution.BpmnElementId)

			isMultiInstanceActivity := node.isMultiInstance && !execution.IsMultiInstance

			if isMultiInstanceActivity && getMultiInstance(node.bpmnElement).IsSequential { // sequential multi-instance activity
				// start next multi-instance activity, if available
				next, err := ctx.ElementInstances().SelectByPrevId(execution.Partition, execution.Id)
				if err != nil {
					return err
				}

				if len(next) != 0 {
					ec.addExecution(next[0])
				}
			}

			if !isMultiInstanceActivity && len(node.boundaryEvents) != 0 {
				// terminate attached boundary events
				boundaryEvents, err := ctx.ElementInstances().SelectByPrevId(execution.Partition, execution.Id)
				if err != nil {
					return err
				}

				for _, boundaryEvent := range boundaryEvents {
					boundaryEvent.State = engine.InstanceTerminated
					ec.addExecution(boundaryEvent)

					switch boundaryEvent.BpmnElementType {
					case model.ElementMessageBoundaryEvent:
						messageSubscriptionIds = append(messageSubscriptionIds, boundaryEvent.Id)
					case model.ElementSignalBoundaryEvent:
						signalSubscriptionIds = append(signalSubscriptionIds, boundaryEvent.Id)
					}
				}
			}
		}

		if scope.ExecutionCount == 0 {
			if scope.BpmnElementType == model.ElementProcess {
				scope.State = engine.InstanceCompleted

				// complete process instance
				ec.processInstance.State = engine.InstanceCompleted
			} else if scope.State == engine.InstanceStarted {
				ec.addExecution(scope)
			}
		}
	}

	var (
		entities []any // entities to insert
		idx      []int // indices of related executions
	)

	// create jobs and tasks
	for i, execution := range ec.executions {
		if execution == nil {
			continue
		}

		if execution.State != engine.InstanceCreated && execution.State != engine.InstanceStarted {
			continue
		}

		if execution.ExecutionCount != 0 {
			continue
		}

		if execution.Context.Valid {
			continue
		}

		var (
			jobType      engine.JobType
			taskType     engine.TaskType
			taskInstance Task
		)

		node, _ := graph.node(execution.BpmnElementId)

		switch execution.BpmnElementType {
		// task
		case
			model.ElementBusinessRuleTask,
			model.ElementScriptTask,
			model.ElementSendTask,
			model.ElementServiceTask:
			if execution.IsMultiInstance {
				if execution.State == engine.InstanceCreated {
					jobType = engine.JobStartMultiInstance
				} else {
					jobType = engine.JobEndMultiInstance
				}
			} else if execution.State == engine.InstanceStarted {
				jobType = engine.JobExecute
			}
		case model.ElementReceiveTask:
			if execution.IsMultiInstance {
				if execution.State == engine.InstanceCreated {
					jobType = engine.JobStartMultiInstance
				} else {
					jobType = engine.JobEndMultiInstance
				}
			} else if execution.prev == nil { // when sequential multi-instance is started, create job only for first sequential
				if node.eventDefinition == nil {
					jobType = engine.JobSubscribeMessage
				} else {
					jobType = engine.JobSetMessageCorrelationKey
				}
			}
		case model.ElementUserTask:
			if execution.IsMultiInstance {
				if execution.State == engine.InstanceCreated {
					jobType = engine.JobStartMultiInstance
				} else {
					jobType = engine.JobEndMultiInstance
				}
			} else if execution.State == engine.InstanceStarted {
				userTask := UserTaskEntity{
					Partition: execution.Partition,

					Revision: 1,

					ElementId:         execution.ElementId,
					ProcessId:         execution.ProcessId,
					ProcessInstanceId: execution.ProcessInstanceId,

					BpmnElementId:  execution.BpmnElementId,
					CorrelationKey: ec.processInstance.CorrelationKey,
					CreatedAt:      ctx.Time(),
					CreatedBy:      ec.engineOrWorkerId,
					State:          engine.UserTaskStarted,
					UpdatedAt:      ctx.Time(),
					UpdatedBy:      ec.engineOrWorkerId,
				}

				entities = append(entities, &userTask)
				idx = append(idx, i)
			}
		// call activity
		case model.ElementCallActivity:
			if execution.IsMultiInstance {
				if execution.State == engine.InstanceCreated {
					jobType = engine.JobStartMultiInstance
				} else {
					jobType = engine.JobEndMultiInstance
				}
			} else if execution.State == engine.InstanceStarted {
				jobType = engine.JobCallProcess

				execution.Context = ec.processInstance.CorrelationKey // needed for [engine.JobPassVariables] job, created when a child process instance ends
			}
		// sub-process
		case model.ElementSubProcess:
			if execution.IsMultiInstance {
				if execution.State == engine.InstanceCreated {
					jobType = engine.JobStartMultiInstance
				} else {
					jobType = engine.JobEndMultiInstance
				}
			} else if node.isMultiInstance && execution.State == engine.InstanceStarted {
				taskType = engine.TaskContinueExecution
				taskInstance = ContinueExecutionTask{}
			}
		// gateway
		case model.ElementEventBasedGateway:
			// nothing to do here
		case model.ElementExclusiveGateway:
			jobType = engine.JobEvaluateExclusiveGateway
		case model.ElementInclusiveGateway:
			jobType = engine.JobEvaluateInclusiveGateway
		case model.ElementParallelGateway:
			taskType = engine.TaskJoinParallelGateway
			taskInstance = JoinParallelGatewayTask{}
		// event
		case model.ElementErrorBoundaryEvent:
			if node.eventDefinition == nil {
				jobType = engine.JobSetErrorCode
			} else {
				execution.Context = pgtype.Text{String: node.eventDefinition.ErrorCode.String, Valid: true}
			}
		case model.ElementErrorEndEvent:
			if node.eventDefinition == nil {
				jobType = engine.JobSetErrorCode
			} else {
				taskType = engine.TaskTriggerEvent
				taskInstance = TriggerEventTask{}

				execution.Context = pgtype.Text{String: node.eventDefinition.ErrorCode.String, Valid: true}
			}
		case model.ElementEscalationBoundaryEvent:
			if node.eventDefinition == nil {
				jobType = engine.JobSetEscalationCode
			} else {
				execution.Context = pgtype.Text{String: node.eventDefinition.EscalationCode.String, Valid: true}
			}
		case model.ElementEscalationEndEvent, model.ElementEscalationThrowEvent:
			if node.eventDefinition == nil {
				jobType = engine.JobSetEscalationCode
			} else {
				taskType = engine.TaskTriggerEvent
				taskInstance = TriggerEventTask{}

				execution.Context = pgtype.Text{String: node.eventDefinition.EscalationCode.String, Valid: true}
			}
		case model.ElementMessageBoundaryEvent, model.ElementMessageCatchEvent:
			if node.eventDefinition == nil {
				jobType = engine.JobSubscribeMessage
			} else {
				jobType = engine.JobSetMessageCorrelationKey
			}
		case model.ElementSignalBoundaryEvent, model.ElementSignalCatchEvent:
			if node.eventDefinition == nil {
				jobType = engine.JobSubscribeSignal
			} else {
				signalSubscription := SignalSubscriptionEntity{
					Partition: execution.Partition,

					ElementId:         execution.ElementId,
					ProcessId:         execution.ProcessId,
					ProcessInstanceId: execution.ProcessInstanceId,

					BpmnElementId:   execution.BpmnElementId,
					BpmnElementType: execution.BpmnElementType,
					CreatedAt:       ctx.Time(),
					CreatedBy:       ec.engineOrWorkerId,
					Name:            node.eventDefinition.SignalName.String,
				}

				entities = append(entities, &signalSubscription)
				idx = append(idx, i)

				execution.Context = pgtype.Text{String: node.eventDefinition.SignalName.String, Valid: true}
			}
		case model.ElementSignalEndEvent, model.ElementSignalThrowEvent:
			if node.eventDefinition == nil {
				jobType = engine.JobSetSignalName
			} else {
				taskType = engine.TaskTriggerEvent
				taskInstance = TriggerEventTask{}

				execution.Context = pgtype.Text{String: node.eventDefinition.SignalName.String, Valid: true}
			}
		case model.ElementTimerBoundaryEvent, model.ElementTimerCatchEvent:
			if node.eventDefinition == nil {
				jobType = engine.JobSetTimer
			} else {
				timer := node.eventDefinition.Timer()

				taskType = engine.TaskTriggerEvent
				taskInstance = TriggerEventTask{Timer: timer}

				execution.Context = pgtype.Text{String: timer.String(), Valid: true}
			}
		case
			model.ElementMessageEndEvent,
			model.ElementMessageThrowEvent:
			jobType = engine.JobExecute
		default:
			return engine.Error{
				Type:   engine.ErrorBug,
				Title:  "failed to continue execution",
				Detail: fmt.Sprintf("BPMN element type %s is not supported", execution.BpmnElementType),
			}
		}

		if jobType != 0 {
			job := JobEntity{
				Partition: execution.Partition,

				ElementId:         execution.ElementId,
				ProcessId:         execution.ProcessId,
				ProcessInstanceId: execution.ProcessInstanceId,

				BpmnElementId:   execution.BpmnElementId,
				BpmnElementType: execution.BpmnElementType,
				CorrelationKey:  ec.processInstance.CorrelationKey,
				CreatedAt:       ctx.Time(),
				CreatedBy:       ec.engineOrWorkerId,
				DueAt:           ctx.Time(),
				State:           engine.WorkCreated,
				Type:            jobType,
			}

			entities = append(entities, &job)
			idx = append(idx, i)
		} else if taskType != 0 {
			task := TaskEntity{
				Partition: execution.Partition,

				ElementId:         pgtype.Int4{Int32: execution.ElementId, Valid: true},
				ProcessId:         pgtype.Int4{Int32: execution.ProcessId, Valid: true},
				ProcessInstanceId: pgtype.Int4{Int32: execution.ProcessInstanceId, Valid: true},

				BpmnElementId:   pgtype.Text{String: execution.BpmnElementId, Valid: true},
				BpmnElementType: execution.BpmnElementType,
				CreatedAt:       ctx.Time(),
				CreatedBy:       ec.engineOrWorkerId,
				DueAt:           ctx.Time(),
				State:           engine.WorkCreated,
				Type:            taskType,

				Instance: taskInstance,
			}

			switch execution.BpmnElementType {
			case
				model.ElementTimerBoundaryEvent,
				model.ElementTimerCatchEvent,
				model.ElementTimerStartEvent:
				timer := taskInstance.(TriggerEventTask).Timer

				dueAt, err := evaluateTimer(timer, ctx.Time())
				if err != nil {
					return fmt.Errorf("failed to evaluate timer: %v", err)
				}

				task.DueAt = dueAt
			}

			entities = append(entities, &task)
			idx = append(idx, i)
		}
	}

	// insert or update executions
	now := pgtype.Timestamp{Time: ctx.Time(), Valid: true}
	for _, execution := range ec.executions {
		if execution == nil {
			continue
		}

		switch execution.State {
		case engine.InstanceStarted:
			execution.StartedAt = now
		case engine.InstanceCompleted:
			execution.EndedAt = now

			if !execution.StartedAt.Valid {
				execution.StartedAt = now
			}
		case engine.InstanceTerminated:
			execution.EndedAt = now
		}

		if execution.Id == 0 {
			execution.CreatedAt = ctx.Time()
			execution.CreatedBy = ec.engineOrWorkerId

			parent := execution.parent
			if parent != nil {
				execution.ParentId = pgtype.Int4{Int32: parent.Id, Valid: true}
				execution.parent = nil
			}

			prev := execution.prev
			if prev != nil {
				execution.PrevId = pgtype.Int4{Int32: prev.Id, Valid: true}
				execution.prev = nil
			}

			if err := ctx.ElementInstances().Insert(execution); err != nil {
				return err
			}
		} else {
			execution.parent = nil

			if err := ctx.ElementInstances().Update(execution); err != nil {
				return err
			}
		}
	}

	// cancel message and signal subscriptions
	if len(messageSubscriptionIds) != 0 {
		messageSubscriptions, err := ctx.MessageSubscriptions().SelectByProcessInstance(ec.processInstance)
		if err != nil {
			return err
		}

		for _, messageSubscription := range messageSubscriptions {
			if !slices.Contains(messageSubscriptionIds, messageSubscription.ElementInstanceId) {
				continue
			}

			if err := ctx.MessageSubscriptions().Delete(messageSubscription); err != nil {
				return err
			}
		}
	}

	if len(signalSubscriptionIds) != 0 {
		signalSubscriptions, err := ctx.SignalSubscriptions().SelectByProcessInstance(ec.processInstance)
		if err != nil {
			return err
		}

		for _, signalSubscription := range signalSubscriptions {
			if !slices.Contains(signalSubscriptionIds, signalSubscription.ElementInstanceId) {
				continue
			}

			if err := ctx.SignalSubscriptions().Delete(signalSubscription); err != nil {
				return err
			}
		}
	}

	// insert entities (jobs, tasks, etc.)
	for i, entity := range entities {
		execution := ec.executions[idx[i]]

		switch entity := entity.(type) {
		case *JobEntity:
			entity.ElementInstanceId = execution.Id

			if err := ctx.Jobs().Insert(entity); err != nil {
				return err
			}
		case *TaskEntity:
			entity.ElementInstanceId = pgtype.Int4{Int32: execution.Id, Valid: true}

			if err := ctx.Tasks().Insert(entity); err != nil {
				return err
			}
		case *UserTaskEntity:
			entity.ElementInstanceId = execution.Id

			if err := ctx.UserTasks().Insert(entity); err != nil {
				return err
			}
		case *SignalSubscriptionEntity:
			entity.ElementInstanceId = execution.Id

			if err := ctx.SignalSubscriptions().Insert(entity); err != nil {
				return err
			}
		}
	}

	if ec.processInstance.State != engine.InstanceCompleted {
		return nil
	}

	if ec.processInstance.ParentId.Valid {
		var processScope *ElementInstanceEntity
		for _, execution := range ec.executions {
			if execution != nil && execution.BpmnElementType == model.ElementProcess {
				processScope = execution
			}
		}

		callActivityExecution, err := ctx.ElementInstances().Select(processScope.Partition, processScope.ParentId.Int32)
		if err != nil {
			return err
		}

		passVariablesJob := JobEntity{
			Partition: callActivityExecution.Partition,

			ElementId:         callActivityExecution.ElementId,
			ElementInstanceId: callActivityExecution.Id,
			ProcessId:         callActivityExecution.ProcessId,
			ProcessInstanceId: callActivityExecution.ProcessInstanceId,

			BpmnElementId:   callActivityExecution.BpmnElementId,
			BpmnElementType: callActivityExecution.BpmnElementType,
			CorrelationKey:  callActivityExecution.Context,
			CreatedAt:       ctx.Time(),
			CreatedBy:       ec.engineOrWorkerId,
			DueAt:           ctx.Time(),
			State:           engine.WorkCreated,
			Type:            engine.JobPassVariables,
		}

		if err := ctx.Jobs().Insert(&passVariablesJob); err != nil {
			return err
		}
	}

	// end process instance
	ec.processInstance.EndedAt = now

	if err := ctx.ProcessInstances().Update(ec.processInstance); err != nil {
		return err
	}

	if err := dequeueProcessInstance(ctx, ec.processInstance, ec.engineOrWorkerId); err != nil {
		return fmt.Errorf("failed to dequeue process instance: %v", err)
	}

	if !ec.processInstance.MessageId.Valid {
		return nil
	}

	message, err := ctx.Messages().Select(ec.processInstance.MessageId.Int64)
	if err != nil {
		return err
	}

	message.ExpiresAt = now
	return ctx.Messages().Update(message)
}

// findScope finds and returns the parent execution.
func (ec *executionContext) findScope(ctx Context, execution *ElementInstanceEntity) (*ElementInstanceEntity, error) {
	if execution.parent != nil {
		return execution.parent, nil
	}

	parentId := execution.ParentId.Int32

	// find scope within executions
	for _, scope := range ec.executions {
		if scope != nil && scope.Id == parentId {
			execution.parent = scope
			return scope, nil
		}
	}

	// find scope within repository
	scope, err := ctx.ElementInstances().Select(execution.Partition, parentId)
	if err != nil {
		return nil, err
	}

	execution.parent = scope
	ec.addExecution(scope)
	return scope, nil
}

func (ec *executionContext) handleJob(ctx Context, job *JobEntity, cmd engine.CompleteJobCmd) error {
	jobCompletion := cmd.Completion

	continueExecution := true

	var err error
	switch job.Type {
	case engine.JobCallProcess:
		continueExecution = false
		err = ec.callProcess(ctx, job, jobCompletion)
	case engine.JobEndMultiInstance:
		// nothing to do here
	case engine.JobEvaluateExclusiveGateway:
		err = ec.evaluateExclusiveGateway(job, jobCompletion)
	case engine.JobEvaluateInclusiveGateway:
		err = ec.evaluateInclusiveGateway(job, jobCompletion)
	case engine.JobExecute:
		continueExecution, err = ec.execute(ctx, job, jobCompletion, cmd.RetryTimer)
	case engine.JobPassVariables:
		// nothing to do here
	case engine.JobSetErrorCode:
		err = ec.setErrorCode(ctx, job, jobCompletion)
	case engine.JobSetEscalationCode:
		err = ec.setEscalationCode(ctx, job, jobCompletion)
	case engine.JobSetSignalName:
		err = ec.setSignalName(ctx, job, jobCompletion)
	case engine.JobSetTimer:
		err = ec.setTimer(ctx, job, jobCompletion)
	case engine.JobStartMultiInstance:
		continueExecution = false
		err = ec.startMultiInstance(ctx, job, jobCompletion)
	case engine.JobSubscribeMessage, engine.JobSetMessageCorrelationKey:
		if job.BpmnElementType == model.ElementReceiveTask {
			continueExecution, err = ec.subscribeMessageWhenReceiveTask(ctx, job, jobCompletion, cmd.RetryTimer)
		} else {
			err = ec.subscribeMessage(ctx, job, jobCompletion)
		}
	case engine.JobSubscribeSignal:
		err = ec.subscribeSignal(ctx, job, jobCompletion)
	}

	if err != nil {
		if _, ok := err.(engine.Error); ok {
			job.Error = pgtype.Text{String: err.Error(), Valid: true}
		} else {
			return err
		}
	}
	if !continueExecution || job.Error.Valid {
		return nil
	}

	if err := ec.continueExecutions(ctx); err != nil {
		if _, ok := err.(engine.Error); ok {
			job.Error = pgtype.Text{String: err.Error(), Valid: true}
		} else {
			return fmt.Errorf("failed to continue executions %+v: %v", ec.executions, err)
		}
	}

	return nil
}

func (ec *executionContext) handleUserTask(ctx Context, userTask *UserTaskEntity, cmd engine.UpdateUserTaskCmd) error {
	continueExecution := false

	var err error
	switch {
	case cmd.IsCompleted:
		continueExecution = true
		userTask.State = engine.UserTaskCompleted
	case cmd.ErrorCode != "":
		continueExecution, err = ec.throwError(ctx, cmd.ErrorCode)
		if continueExecution || ec.processInstance.State == engine.InstanceTerminated {
			userTask.State = engine.UserTaskTerminated
		}
	case cmd.EscalationCode != "":
		continueExecution, err = ec.escalateUserTask(ctx, userTask, cmd.EscalationCode)
	}

	if err != nil {
		return err
	}
	if !continueExecution {
		return nil
	}

	if err := ec.continueExecutions(ctx); err != nil {
		if _, ok := err.(engine.Error); ok {
			return err
		} else {
			return fmt.Errorf("failed to continue executions %+v: %v", ec.executions, err)
		}
	}

	return nil
}
