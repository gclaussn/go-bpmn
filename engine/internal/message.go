package internal

import (
	"fmt"
	"time"

	"github.com/gclaussn/go-bpmn/engine"
	"github.com/gclaussn/go-bpmn/model"
	"github.com/jackc/pgx/v5/pgtype"
)

type MessageEntity struct {
	Id int64

	CorrelationKey string
	CreatedAt      time.Time
	CreatedBy      string
	ExpiresAt      pgtype.Timestamp
	IsConflict     bool
	IsCorrelated   bool
	Name           string
	UniqueKey      pgtype.Text
}

func (e MessageEntity) Message(now time.Time) engine.Message {
	var isExpired bool
	if !e.IsCorrelated && e.ExpiresAt.Valid {
		isExpired = !now.Before(e.ExpiresAt.Time)
	}

	return engine.Message{
		Id: e.Id,

		CorrelationKey: e.CorrelationKey,
		CreatedAt:      e.CreatedAt,
		CreatedBy:      e.CreatedBy,
		ExpiresAt:      e.ExpiresAt.Time,
		IsCorrelated:   e.IsCorrelated,
		IsExpired:      isExpired,
		Name:           e.Name,
		UniqueKey:      e.UniqueKey.String,
	}
}

type MessageRepository interface {
	Insert(*MessageEntity) error
	Select(id int64) (*MessageEntity, error)

	// SelectBuffered selects a buffered (not correlated and not expired) message by name and correlation key.
	//
	// If no such message exists, nil is returned.
	SelectBuffered(name string, correlationKey string, now time.Time) (*MessageEntity, error)

	Update(*MessageEntity) error

	Query(engine.MessageCriteria, engine.QueryOptions, time.Time) ([]engine.Message, error)
}

type MessageSubscriptionEntity struct {
	Id int64

	Partition time.Time // Partition of the related process and element instance

	ElementId         int32
	ElementInstanceId int32
	ProcessId         int32
	ProcessInstanceId int32

	BpmnElementId   string
	BpmnElementType model.ElementType
	CorrelationKey  string
	CreatedAt       time.Time
	CreatedBy       string
	Name            string
}

func (e MessageSubscriptionEntity) MessageSubscription() engine.MessageSubscription {
	return engine.MessageSubscription{
		Id: e.Id,

		Partition: engine.Partition(e.Partition),

		ElementId:         e.ElementId,
		ElementInstanceId: e.ElementInstanceId,
		ProcessId:         e.ProcessId,
		ProcessInstanceId: e.ProcessInstanceId,

		BpmnElementId:   e.BpmnElementId,
		BpmnElementType: e.BpmnElementType,
		CorrelationKey:  e.CorrelationKey,
		CreatedAt:       e.CreatedAt,
		CreatedBy:       e.CreatedBy,
		Name:            e.Name,
	}
}

type MessageSubscriptionRepository interface {
	Delete(*MessageSubscriptionEntity) error
	Insert(*MessageSubscriptionEntity) error

	// SelectByNameAndCorrelationKey selects a message subscription by name and correlation key.
	//
	// If no such message subscription exists, nil is returned.
	SelectByNameAndCorrelationKey(name string, correlationKey string) (*MessageSubscriptionEntity, error)

	SelectByProcessInstance(*ProcessInstanceEntity) ([]*MessageSubscriptionEntity, error)

	Query(engine.MessageSubscriptionCriteria, engine.QueryOptions) ([]engine.MessageSubscription, error)
}

type MessageVariableEntity struct {
	Id int64

	MessageId int64

	Encoding    pgtype.Text // NULL, when a process instance variable should be deleted
	IsEncrypted pgtype.Bool // NULL, when a process instance variable should be deleted
	Name        string
	Value       pgtype.Text // NULL, when a process instance variable should be deleted
}

type MessageVariableRepository interface {
	InsertBatch([]*MessageVariableEntity) error
	SelectByMessageId(messageId int64) ([]*MessageVariableEntity, error)
}

func SendMessage(ctx Context, cmd engine.SendMessageCmd) (engine.Message, error) {
	// encrypt variables
	encryption := ctx.Options().Encryption

	for _, variable := range cmd.Variables {
		if variable.Data == nil {
			continue
		}
		if err := encryption.EncryptData(variable.Data); err != nil {
			return engine.Message{}, fmt.Errorf("failed to encrypt variable %s: %v", variable.Name, err)
		}
	}

	// insert message
	expiresAt := ctx.Time()
	if !cmd.ExpirationTimer.IsZero() {
		v, err := evaluateTimer(cmd.ExpirationTimer, ctx.Time())
		if err != nil {
			return engine.Message{}, engine.Error{
				Type:   engine.ErrorValidation,
				Title:  "failed to evaluate expiration timer",
				Detail: err.Error(),
			}
		}

		expiresAt = v
	}

	message := &MessageEntity{
		CorrelationKey: cmd.CorrelationKey,
		CreatedAt:      ctx.Time(),
		CreatedBy:      cmd.WorkerId,
		ExpiresAt:      pgtype.Timestamp{Time: expiresAt, Valid: true},
		Name:           cmd.Name,
		UniqueKey:      pgtype.Text{String: cmd.UniqueKey, Valid: cmd.UniqueKey != ""},
	}

	// insert message
	if err := ctx.Messages().Insert(message); err != nil {
		return engine.Message{}, err
	}

	if message.IsConflict {
		return message.Message(ctx.Time()), nil
	}

	// insert message variables
	messageVariables := make([]*MessageVariableEntity, 0, len(cmd.Variables))
	messageVariableNames := make(map[string]bool, len(cmd.Variables))
	for _, variable := range cmd.Variables {
		if _, ok := messageVariableNames[variable.Name]; ok {
			continue // skip already processed variable
		}

		messageVariableNames[variable.Name] = true

		data := variable.Data
		if data == nil {
			messageVariables = append(messageVariables, &MessageVariableEntity{
				MessageId: message.Id,

				Name: variable.Name,
			})

			continue
		}

		messageVariables = append(messageVariables, &MessageVariableEntity{
			MessageId: message.Id,

			Encoding:    pgtype.Text{String: data.Encoding, Valid: true},
			IsEncrypted: pgtype.Bool{Bool: data.IsEncrypted, Valid: true},
			Name:        variable.Name,
			Value:       pgtype.Text{String: data.Value, Valid: true},
		})
	}

	if err := ctx.MessageVariables().InsertBatch(messageVariables); err != nil {
		return engine.Message{}, err
	}

	// find subscriber
	messageSubscription, eventDefinition, err := findMessageSubscriber(ctx, cmd)
	if err != nil {
		return engine.Message{}, err
	}

	if messageSubscription == nil && eventDefinition == nil {
		return message.Message(ctx.Time()), nil
	}

	// insert trigger event task
	var triggerEventTask *TaskEntity
	if messageSubscription != nil {
		triggerEventTask = &TaskEntity{
			Partition: messageSubscription.Partition,

			ElementId:         pgtype.Int4{Int32: messageSubscription.ElementId, Valid: true},
			ElementInstanceId: pgtype.Int4{Int32: messageSubscription.ElementInstanceId, Valid: true},
			ProcessId:         pgtype.Int4{Int32: messageSubscription.ProcessId, Valid: true},
			ProcessInstanceId: pgtype.Int4{Int32: messageSubscription.ProcessInstanceId, Valid: true},

			BpmnElementId:   pgtype.Text{String: messageSubscription.BpmnElementId, Valid: true},
			BpmnElementType: messageSubscription.BpmnElementType,
			CreatedAt:       message.CreatedAt,
			CreatedBy:       message.CreatedBy,
			DueAt:           message.CreatedAt,
			State:           engine.WorkCreated,
			Type:            engine.TaskTriggerEvent,

			Instance: TriggerEventTask{MessageId: message.Id},
		}

		// delete message subscription
		if err := ctx.MessageSubscriptions().Delete(messageSubscription); err != nil {
			return engine.Message{}, err
		}
	} else {
		triggerEventTask = &TaskEntity{
			Partition: ctx.Date(),

			ElementId: pgtype.Int4{Int32: eventDefinition.ElementId, Valid: true},
			ProcessId: pgtype.Int4{Int32: eventDefinition.ProcessId, Valid: true},

			BpmnElementId:   pgtype.Text{String: eventDefinition.BpmnElementId, Valid: true},
			BpmnElementType: eventDefinition.BpmnElementType,
			CreatedAt:       message.CreatedAt,
			CreatedBy:       message.CreatedBy,
			DueAt:           message.CreatedAt,
			State:           engine.WorkCreated,
			Type:            engine.TaskTriggerEvent,

			Instance: TriggerEventTask{MessageId: message.Id, Timer: cmd.ExpirationTimer},
		}
	}

	if err := ctx.Tasks().Insert(triggerEventTask); err != nil {
		return engine.Message{}, err
	}

	// update message
	message.ExpiresAt = pgtype.Timestamp{}
	message.IsCorrelated = true

	if err := ctx.Messages().Update(message); err != nil {
		return engine.Message{}, err
	}

	return message.Message(ctx.Time()), nil
}

func findMessageSubscriber(ctx Context, cmd engine.SendMessageCmd) (*MessageSubscriptionEntity, *EventDefinitionEntity, error) {
	messageSubscription, err := ctx.MessageSubscriptions().SelectByNameAndCorrelationKey(cmd.Name, cmd.CorrelationKey)
	if err != nil {
		return nil, nil, err
	}

	if messageSubscription != nil {
		return messageSubscription, nil, nil
	}

	eventDefinition, ok, err := ctx.EventDefinitions().SelectByMessageName(cmd.Name)
	if err != nil {
		return nil, nil, err
	}

	if ok && eventDefinition.BpmnElementType == model.ElementMessageStartEvent {
		return nil, &eventDefinition, nil
	}

	return nil, nil, nil
}

func (ec *executionContext) subscribeMessage(ctx Context, job *JobEntity, jobCompletion *engine.JobCompletion) error {
	execution := ec.executions[1]

	node, err := ec.process.graph.node(execution.BpmnElementId)
	if err != nil {
		job.Error = pgtype.Text{String: err.Error(), Valid: true}
		return nil
	}

	var messageName string
	if job.Type == engine.JobSubscribeMessage {
		if jobCompletion == nil || jobCompletion.MessageCorrelationKey == "" || jobCompletion.MessageName == "" {
			job.Error = pgtype.Text{String: "expected a message name and correlation key", Valid: true}
			return nil
		}
		messageName = jobCompletion.MessageName
	} else {
		if jobCompletion == nil || jobCompletion.MessageCorrelationKey == "" {
			job.Error = pgtype.Text{String: "expected a message correlation key", Valid: true}
			return nil
		}
		messageName = node.eventDefinition.MessageName.String
	}

	var prev *ElementInstanceEntity
	if execution.PrevId.Valid { // boundary event or catch event next to event-based gateway
		prev, err = ctx.ElementInstances().Select(execution.Partition, execution.PrevId.Int32)
		if err != nil {
			return fmt.Errorf("failed to select previous element instance: %v", err)
		}
	}

	bufferedMessage, err := ctx.Messages().SelectBuffered(messageName, jobCompletion.MessageCorrelationKey, ctx.Time())
	if err != nil {
		return err
	}

	if bufferedMessage != nil {
		triggerEventTask := TaskEntity{
			Partition: execution.Partition,

			ElementId:         pgtype.Int4{Int32: execution.ElementId, Valid: true},
			ElementInstanceId: pgtype.Int4{Int32: execution.Id, Valid: true},
			ProcessId:         pgtype.Int4{Int32: execution.ProcessId, Valid: true},
			ProcessInstanceId: pgtype.Int4{Int32: execution.ProcessInstanceId, Valid: true},

			BpmnElementId:   pgtype.Text{String: execution.BpmnElementId, Valid: true},
			BpmnElementType: execution.BpmnElementType,
			CreatedAt:       ctx.Time(),
			CreatedBy:       ec.engineOrWorkerId,
			DueAt:           ctx.Time(),
			State:           engine.WorkCreated,
			Type:            engine.TaskTriggerEvent,

			Instance: TriggerEventTask{MessageId: bufferedMessage.Id},
		}

		if err := ctx.Tasks().Insert(&triggerEventTask); err != nil {
			return err
		}

		bufferedMessage.ExpiresAt = pgtype.Timestamp{}
		bufferedMessage.IsCorrelated = true

		if err := ctx.Messages().Update(bufferedMessage); err != nil {
			return err
		}

		if execution.BpmnElementType == model.ElementMessageBoundaryEvent {
			if interrupting := node.bpmnElement.Model.(model.BoundaryEvent).CancelActivity; !interrupting {
				prev.ExecutionCount++
				ec.addExecution(prev)
			}
		}
	} else {
		messageSubscription := MessageSubscriptionEntity{
			Partition: execution.Partition,

			ElementId:         execution.ElementId,
			ElementInstanceId: execution.Id,
			ProcessId:         execution.ProcessId,
			ProcessInstanceId: execution.ProcessInstanceId,

			BpmnElementId:   execution.BpmnElementId,
			BpmnElementType: execution.BpmnElementType,
			CorrelationKey:  jobCompletion.MessageCorrelationKey,
			CreatedAt:       ctx.Time(),
			CreatedBy:       ec.engineOrWorkerId,
			Name:            messageName,
		}

		if err := ctx.MessageSubscriptions().Insert(&messageSubscription); err != nil {
			return err
		}

		if prev != nil {
			prev.ExecutionCount++
			ec.addExecution(prev)
		}
	}

	execution.Context = pgtype.Text{String: messageName, Valid: true}
	return nil
}

// subscribeMessageWhenReceiveTask performs message subscription for a receive task.
//
// Since an error or escalation boundary event can be attached to a receive task, [executionContext.execute] is called first.
// If the execution continues, but no boundary event is started, a message subscription is performed.
func (ec *executionContext) subscribeMessageWhenReceiveTask(ctx Context, job *JobEntity, jobCompletion *engine.JobCompletion, retryTimer engine.ISO8601Duration) (bool, error) {
	continueExecution, err := ec.execute(ctx, job, jobCompletion, retryTimer)
	if err != nil {
		return false, err
	}

	noBoundaryEventStarted := len(ec.executions) == 2

	if continueExecution && noBoundaryEventStarted {
		return true, ec.subscribeMessage(ctx, job, jobCompletion)
	} else {
		return continueExecution, nil
	}
}

func (ec *executionContext) triggerMessageBoundaryEvent(ctx Context, messageId int64, interrupting bool) error {
	execution := ec.executions[1]

	message, err := ctx.Messages().Select(messageId)
	if err != nil {
		return err
	}

	ec.engineOrWorkerId = message.CreatedBy

	newExecution, err := ec.startBoundaryEvent(ctx, interrupting)
	if err != nil {
		return err
	}

	if err := ec.continueExecutions(ctx); err != nil {
		if _, ok := err.(engine.Error); ok {
			return err
		} else {
			return fmt.Errorf("failed to continue executions %+v: %v", ec.executions, err)
		}
	}

	messageVariables, err := ctx.MessageVariables().SelectByMessageId(messageId)
	if err != nil {
		return err
	}

	for _, variable := range messageVariables {
		if !variable.Value.Valid {
			if err := ctx.Variables().Delete(&VariableEntity{ // with fields, needed for deletion
				Partition:         execution.Partition,
				ProcessInstanceId: execution.ProcessInstanceId,
				Name:              variable.Name,
			}); err != nil {
				return err
			}

			continue
		}

		if err := ctx.Variables().Insert(&VariableEntity{
			Partition: execution.Partition,

			ProcessId:         execution.ProcessId,
			ProcessInstanceId: execution.ProcessInstanceId,

			CreatedAt:   ctx.Time(),
			CreatedBy:   message.CreatedBy,
			Encoding:    variable.Encoding.String,
			IsEncrypted: variable.IsEncrypted.Bool,
			Name:        variable.Name,
			UpdatedAt:   ctx.Time(),
			UpdatedBy:   message.CreatedBy,
			Value:       variable.Value.String,
		}); err != nil {
			return err
		}
	}

	if newExecution != nil {
		bufferedMessage, err := ctx.Messages().SelectBuffered(message.Name, message.CorrelationKey, ctx.Time())
		if err != nil {
			return err
		}

		if bufferedMessage != nil {
			triggerEventTask := TaskEntity{
				Partition: newExecution.Partition,

				ElementId:         pgtype.Int4{Int32: newExecution.ElementId, Valid: true},
				ElementInstanceId: pgtype.Int4{Int32: newExecution.Id, Valid: true},
				ProcessId:         pgtype.Int4{Int32: newExecution.ProcessId, Valid: true},
				ProcessInstanceId: pgtype.Int4{Int32: newExecution.ProcessInstanceId, Valid: true},

				BpmnElementId:   pgtype.Text{String: newExecution.BpmnElementId, Valid: true},
				BpmnElementType: newExecution.BpmnElementType,
				CreatedAt:       ctx.Time(),
				CreatedBy:       ec.engineOrWorkerId,
				DueAt:           ctx.Time(),
				State:           engine.WorkCreated,
				Type:            engine.TaskTriggerEvent,

				Instance: TriggerEventTask{MessageId: bufferedMessage.Id},
			}

			if err := ctx.Tasks().Insert(&triggerEventTask); err != nil {
				return err
			}

			bufferedMessage.ExpiresAt = pgtype.Timestamp{}
			bufferedMessage.IsCorrelated = true

			if err := ctx.Messages().Update(bufferedMessage); err != nil {
				return err
			}
		} else {
			messageSubscription := MessageSubscriptionEntity{
				Partition: newExecution.Partition,

				ElementId:         newExecution.ElementId,
				ElementInstanceId: newExecution.Id,
				ProcessId:         newExecution.ProcessId,
				ProcessInstanceId: newExecution.ProcessInstanceId,

				BpmnElementId:   newExecution.BpmnElementId,
				BpmnElementType: newExecution.BpmnElementType,
				CorrelationKey:  message.CorrelationKey,
				CreatedAt:       ctx.Time(),
				CreatedBy:       ec.engineOrWorkerId,
				Name:            message.Name,
			}

			if err := ctx.MessageSubscriptions().Insert(&messageSubscription); err != nil {
				return err
			}
		}
	}

	event := EventEntity{
		Partition: execution.Partition,

		ElementInstanceId: execution.Id,

		CreatedAt:             ctx.Time(),
		CreatedBy:             message.CreatedBy,
		MessageCorrelationKey: pgtype.Text{String: message.CorrelationKey, Valid: true},
		MessageName:           pgtype.Text{String: message.Name, Valid: true},
	}

	if err := ctx.Events().Insert(&event); err != nil {
		return err
	}

	message.ExpiresAt = pgtype.Timestamp{Time: ctx.Time(), Valid: true}
	return ctx.Messages().Update(message)
}

func (ec *executionContext) triggerMessageCatchEvent(ctx Context, messageId int64) error {
	execution := ec.executions[1]

	message, err := ctx.Messages().Select(messageId)
	if err != nil {
		return err
	}

	ec.engineOrWorkerId = message.CreatedBy

	if execution.PrevId.Valid && execution.BpmnElementType != model.ElementReceiveTask {
		ec.completeEventBasedGateay(ctx)
	}

	if err := ec.continueExecutions(ctx); err != nil {
		if _, ok := err.(engine.Error); ok {
			return err
		} else {
			return fmt.Errorf("failed to continue executions %+v: %v", ec.executions, err)
		}
	}

	messageVariables, err := ctx.MessageVariables().SelectByMessageId(messageId)
	if err != nil {
		return err
	}

	for _, variable := range messageVariables {
		if !variable.Value.Valid {
			if err := ctx.Variables().Delete(&VariableEntity{ // with fields, needed for deletion
				Partition:         execution.Partition,
				ProcessInstanceId: execution.ProcessInstanceId,
				Name:              variable.Name,
			}); err != nil {
				return err
			}

			continue
		}

		if err := ctx.Variables().Insert(&VariableEntity{
			Partition: execution.Partition,

			ProcessId:         execution.ProcessId,
			ProcessInstanceId: execution.ProcessInstanceId,

			CreatedAt:   ctx.Time(),
			CreatedBy:   message.CreatedBy,
			Encoding:    variable.Encoding.String,
			IsEncrypted: variable.IsEncrypted.Bool,
			Name:        variable.Name,
			UpdatedAt:   ctx.Time(),
			UpdatedBy:   message.CreatedBy,
			Value:       variable.Value.String,
		}); err != nil {
			return err
		}
	}

	event := EventEntity{
		Partition: execution.Partition,

		ElementInstanceId: execution.Id,

		CreatedAt:             ctx.Time(),
		CreatedBy:             message.CreatedBy,
		MessageCorrelationKey: pgtype.Text{String: message.CorrelationKey, Valid: true},
		MessageName:           pgtype.Text{String: message.Name, Valid: true},
	}

	if err := ctx.Events().Insert(&event); err != nil {
		return err
	}

	message.ExpiresAt = pgtype.Timestamp{Time: ctx.Time(), Valid: true}
	return ctx.Messages().Update(message)
}

func (ec *executionContext) triggerMessageStartEvent(ctx Context, task *TaskEntity, messageId int64, expireMessage bool) error {
	message, err := ctx.Messages().Select(messageId)
	if err != nil {
		return err
	}

	var processInstance *ProcessInstanceEntity
	if task.ProcessInstanceId.Valid {
		processInstance, err = ctx.ProcessInstances().Select(task.Partition, task.ProcessInstanceId.Int32)
		if err != nil {
			return err
		}

		if processInstance.EndedAt.Valid {
			return nil
		}
	} else {
		processInstance = &ProcessInstanceEntity{
			Partition: task.Partition,

			MessageId: pgtype.Int8{Int64: message.Id, Valid: true},
			ProcessId: ec.process.Id,

			BpmnProcessId:  ec.process.BpmnProcessId,
			CorrelationKey: pgtype.Text{String: message.CorrelationKey, Valid: !expireMessage},
			CreatedAt:      ctx.Time(),
			CreatedBy:      message.CreatedBy,
			StartedAt:      pgtype.Timestamp{Time: ctx.Time(), Valid: true},
			State:          engine.InstanceStarted,
			Version:        ec.process.Version,
		}

		if err := ctx.ProcessInstances().Insert(processInstance); err != nil {
			return err
		}

		// set ID of inserted process instance for a possible retry
		task.ProcessInstanceId = pgtype.Int4{Int32: processInstance.Id, Valid: true}

		if err := enqueueProcessInstance(ctx, processInstance); err != nil {
			return fmt.Errorf("failed to enqueue process instance: %v", err)
		}
	}

	scope := ec.process.graph.createProcessScope(processInstance)

	execution, err := ec.process.graph.createExecutionAt(&scope, task.BpmnElementId.String)
	if err != nil {
		return engine.Error{
			Type:   engine.ErrorProcessModel,
			Title:  "failed to create execution",
			Detail: err.Error(),
		}
	}

	ec.processInstance = processInstance
	ec.addExecution(&scope)
	ec.addExecution(&execution)

	if err := ec.continueExecutions(ctx); err != nil {
		if _, ok := err.(engine.Error); ok {
			return err
		} else {
			return fmt.Errorf("failed to continue executions %+v: %v", ec.executions, err)
		}
	}

	task.ElementInstanceId = pgtype.Int4{Int32: execution.Id, Valid: true}

	messagesVariables, err := ctx.MessageVariables().SelectByMessageId(messageId)
	if err != nil {
		return err
	}

	for _, variable := range messagesVariables {
		if !variable.Value.Valid {
			continue
		}

		if err := ctx.Variables().Insert(&VariableEntity{
			Partition: processInstance.Partition,

			ProcessId:         processInstance.ProcessId,
			ProcessInstanceId: processInstance.Id,

			CreatedAt:   processInstance.CreatedAt,
			CreatedBy:   processInstance.CreatedBy,
			Encoding:    variable.Encoding.String,
			IsEncrypted: variable.IsEncrypted.Bool,
			Name:        variable.Name,
			UpdatedAt:   processInstance.CreatedAt,
			UpdatedBy:   processInstance.CreatedBy,
			Value:       variable.Value.String,
		}); err != nil {
			return err
		}
	}

	event := EventEntity{
		Partition: execution.Partition,

		ElementInstanceId: execution.Id,

		CreatedAt:             ctx.Time(),
		CreatedBy:             message.CreatedBy,
		MessageCorrelationKey: pgtype.Text{String: message.CorrelationKey, Valid: true},
		MessageName:           pgtype.Text{String: message.Name, Valid: true},
	}

	if err := ctx.Events().Insert(&event); err != nil {
		return err
	}

	if !expireMessage {
		return nil
	}

	message.ExpiresAt = pgtype.Timestamp{Time: ctx.Time(), Valid: true}
	return ctx.Messages().Update(message)
}

func mapMessageEventDefinitions(
	eventDefinitions []EventDefinitionEntity,
	causes []engine.ErrorCause,
	messageDefinitions []engine.MessageDefinition,
	messageEvents []*model.Element,
	processElement *model.Element,
) ([]EventDefinitionEntity, []engine.ErrorCause) {
	messageNames := make(map[string]string, len(messageDefinitions))
	for _, messageDefinition := range messageDefinitions {
		var messageEvent *model.Element
		for _, e := range messageEvents {
			if e.Id == messageDefinition.BpmnElementId {
				messageEvent = e
				break
			}
		}

		switch {
		case messageEvent == nil:
			causes = append(causes, engine.ErrorCause{
				Pointer: elementPointer(processElement),
				Type:    "message_event",
				Detail:  fmt.Sprintf("process %s has no message event %s", processElement.Id, messageDefinition.BpmnElementId),
			})
		case messageEvent.Type == model.ElementMessageThrowEvent || messageEvent.Type == model.ElementMessageEndEvent:
			// ignored, because message throw and end events are executed (type [engine.JobExecute])
		default:
			messageNames[messageDefinition.BpmnElementId] = messageDefinition.MessageName
		}
	}

	startMessageNames := make(map[string]bool)
	for _, messageEvent := range messageEvents {
		messageName, ok := messageNames[messageEvent.Id]
		if ok && messageName == "" {
			causes = append(causes, engine.ErrorCause{
				Pointer: elementPointer(messageEvent),
				Type:    "message_event",
				Detail:  "message name is empty",
			})
			continue
		}

		if !ok {
			var message *model.Message
			if messageEvent.Type == model.ElementReceiveTask {
				message = messageEvent.Model.(model.Task).Message
			} else {
				message = getEventDefinition(messageEvent).Message
			}

			if message != nil {
				messageName = message.Name
			}
		}

		if messageEvent.Type == model.ElementMessageStartEvent {
			if messageName == "" {
				causes = append(causes, engine.ErrorCause{
					Pointer: elementPointer(messageEvent),
					Type:    "message_event",
					Detail:  fmt.Sprintf("no message name defined for element %s", messageEvent.Id),
				})
				continue
			}

			// start message must be unique within process
			if _, ok := startMessageNames[messageName]; ok {
				causes = append(causes, engine.ErrorCause{
					Pointer: elementPointer(messageEvent),
					Type:    "message_event",
					Detail:  fmt.Sprintf("start message name %s must be unique", messageName),
				})
				continue
			}

			startMessageNames[messageName] = true
		}

		if !ok && messageName != "" {
			messageNames[messageEvent.Id] = messageName
		}
	}

	for bpmnElementId, messageName := range messageNames {
		eventDefinitions = append(eventDefinitions, EventDefinitionEntity{
			BpmnElementId: bpmnElementId,
			MessageName:   pgtype.Text{String: messageName, Valid: true},
		})
	}

	return eventDefinitions, causes
}
