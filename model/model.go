package model

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
)

func New(bpmnXmlReader io.Reader) (*Model, error) {
	var (
		definitions       Definitions
		definitionsParsed bool

		elements      []*Element
		sequenceFlows []*SequenceFlow

		element *Element

		isBoundaryEvent   bool
		isLoopCardinality bool
		isTimeCycle       bool
		isTimeDate        bool
		isTimeDuration    bool

		isIncoming bool
		isOutgoing bool

		multiInstance *MultiInstance
	)

	startElement := func(elementType ElementType, attributes []xml.Attr) {
		newElement := &Element{
			Id:   getAttrValue(attributes, "id"),
			Name: getAttrValue(attributes, "name"),
			Type: elementType,
		}

		if element != nil {
			newElement.Parent = element
			element.Children = append(element.Children, newElement)
		}

		element = newElement
		elements = append(elements, element)
	}

	endElement := func() {
		element = element.Parent
	}

	sequenceFlowById := func(id string) *SequenceFlow {
		for _, sequenceFlow := range sequenceFlows {
			if sequenceFlow.Id == id {
				return sequenceFlow
			}
		}

		sequenceFlow := &SequenceFlow{Id: id}
		sequenceFlows = append(sequenceFlows, sequenceFlow)
		return sequenceFlow
	}

	decoder := xml.NewDecoder(bpmnXmlReader)

	count := 0
	for {
		token, err := decoder.Token()
		if token == nil || err == io.EOF {
			if count == 0 {
				return nil, errors.New("XML is empty")
			}
			break
		} else if err != nil {
			return nil, fmt.Errorf("failed to decode XML: %v", err)
		}

		count++

		switch t := token.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "boundaryEvent":
				cancelActivity, _ := strconv.ParseBool(getAttrValueWithDefault(t.Attr, "cancelActivity", "true"))

				startElement(0, t.Attr) // unknown type
				element.Model = BoundaryEvent{
					AttachedTo:     &Element{Id: getAttrValue(t.Attr, "attachedToRef")},
					CancelActivity: cancelActivity,
				}

				isBoundaryEvent = true
			case "businessRuleTask":
				startElement(ElementBusinessRuleTask, t.Attr)
				element.Model = Task{}
			case "callActivity":
				startElement(ElementCallActivity, t.Attr)
				element.Model = CallActivity{CalledElement: getAttrValue(t.Attr, "calledElement")}
			case "collaboration":
				definitions.Collaboration = &Collaboration{Id: getAttrValue(t.Attr, "id")}
			case "definitions":
				definitions.Id = getAttrValue(t.Attr, "id")
				definitionsParsed = true
			case "endEvent":
				startElement(ElementNoneEndEvent, t.Attr)
				element.Model = EndEvent{}
			case "error":
				bpmnErrorId := getAttrValue(t.Attr, "id")
				bpmnError := definitions.errorById(bpmnErrorId)
				bpmnError.Name = getAttrValue(t.Attr, "name")
				bpmnError.Code = getAttrValue(t.Attr, "errorCode")
			case "errorEventDefinition":
				if element == nil {
					continue
				}

				if isBoundaryEvent {
					element.Type = ElementErrorBoundaryEvent
				} else if element.Type == ElementNoneEndEvent {
					element.Type = ElementErrorEndEvent
				}

				eventDefinition := EventDefinition{Id: getAttrValue(t.Attr, "id")}

				if bpmnErrorId := getAttrValue(t.Attr, "errorRef"); bpmnErrorId != "" {
					eventDefinition.Error = definitions.errorById(bpmnErrorId)
				}

				switch model := element.Model.(type) {
				case BoundaryEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				case EndEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				}
			case "escalation":
				escalationId := getAttrValue(t.Attr, "id")
				escalation := definitions.escalationById(escalationId)
				escalation.Name = getAttrValue(t.Attr, "name")
				escalation.Code = getAttrValue(t.Attr, "escalationCode")
			case "escalationEventDefinition":
				if element == nil {
					continue
				}

				switch element.Type {
				case 0:
					element.Type = ElementEscalationBoundaryEvent
				case ElementNoneEndEvent:
					element.Type = ElementEscalationEndEvent
				case ElementNoneThrowEvent:
					element.Type = ElementEscalationThrowEvent
				}

				eventDefinition := EventDefinition{Id: getAttrValue(t.Attr, "id")}

				if escalationId := getAttrValue(t.Attr, "escalationRef"); escalationId != "" {
					eventDefinition.Escalation = definitions.escalationById(escalationId)
				}

				switch model := element.Model.(type) {
				case BoundaryEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				case EndEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				case ThrowEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				}
			case "eventBasedGateway":
				startElement(ElementEventBasedGateway, t.Attr)
			case "exclusiveGateway":
				startElement(ElementExclusiveGateway, t.Attr)
				element.Model = ExclusiveGateway{Default: getAttrValue(t.Attr, "default")}
			case "inclusiveGateway":
				startElement(ElementInclusiveGateway, t.Attr)
				element.Model = InclusiveGateway{Default: getAttrValue(t.Attr, "default")}
			case "incoming":
				isIncoming = true
			case "intermediateCatchEvent":
				startElement(0, t.Attr) // unknown type
				element.Model = CatchEvent{}
			case "intermediateThrowEvent":
				startElement(ElementNoneThrowEvent, t.Attr)
				element.Model = ThrowEvent{}
			case "linkEventDefinition":
				if element == nil {
					continue
				}

				if element.Type == ElementNoneThrowEvent {
					element.Type = ElementLinkThrowEvent
				} else {
					element.Type = ElementLinkCatchEvent
				}

				eventDefinition := EventDefinition{
					Id: getAttrValue(t.Attr, "id"),

					Link: &Link{Name: getAttrValue(t.Attr, "name")},
				}

				switch model := element.Model.(type) {
				case CatchEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				case ThrowEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				}
			case "loopCardinality":
				isLoopCardinality = true
			case "manualTask":
				startElement(ElementManualTask, t.Attr)
			case "message":
				messageId := getAttrValue(t.Attr, "id")
				message := definitions.messageById(messageId)
				message.Name = getAttrValue(t.Attr, "name")
			case "messageEventDefinition":
				if element == nil {
					continue
				}

				if isBoundaryEvent {
					element.Type = ElementMessageBoundaryEvent
				} else if element.Type == ElementNoneStartEvent {
					element.Type = ElementMessageStartEvent
				} else if element.Type == ElementNoneEndEvent {
					element.Type = ElementMessageEndEvent
				} else if element.Type == ElementNoneThrowEvent {
					element.Type = ElementMessageThrowEvent
				} else {
					element.Type = ElementMessageCatchEvent
				}

				eventDefinition := EventDefinition{Id: getAttrValue(t.Attr, "id")}

				if messageId := getAttrValue(t.Attr, "messageRef"); messageId != "" {
					eventDefinition.Message = definitions.messageById(messageId)
				}

				switch model := element.Model.(type) {
				case BoundaryEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				case CatchEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				case StartEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				}
			case "multiInstanceLoopCharacteristics":
				if element == nil {
					continue
				}

				isSequential, _ := strconv.ParseBool(getAttrValue(t.Attr, "isSequential"))

				multiInstance = &MultiInstance{IsSequential: isSequential}

				switch element.Type {
				case
					ElementBusinessRuleTask,
					ElementReceiveTask,
					ElementScriptTask,
					ElementSendTask,
					ElementServiceTask,
					ElementUserTask:
					task := element.Model.(Task)
					task.MultiInstance = multiInstance
					element.Model = task
				case ElementCallActivity:
					callActivity := element.Model.(CallActivity)
					callActivity.MultiInstance = multiInstance
					element.Model = callActivity
				case ElementSubProcess:
					subProcess := element.Model.(SubProcess)
					subProcess.MultiInstance = multiInstance
					element.Model = subProcess
				}
			case "outgoing":
				isOutgoing = true
			case "parallelGateway":
				startElement(ElementParallelGateway, t.Attr)
			case "participant":
				if definitions.Collaboration == nil {
					continue
				}

				processRef := getAttrValue(t.Attr, "processRef")

				var process *Element
				if processRef != "" {
					process = &Element{Id: processRef}
				}

				collaboration := definitions.Collaboration
				collaboration.Participants = append(collaboration.Participants, &Participant{
					Id:      getAttrValue(t.Attr, "id"),
					Name:    getAttrValue(t.Attr, "name"),
					Process: process,
				})
			case "process":
				isExecutable, _ := strconv.ParseBool(getAttrValue(t.Attr, "isExecutable"))

				startElement(ElementProcess, t.Attr)
				element.Model = Process{IsExecutable: isExecutable}

				definitions.Processes = append(definitions.Processes, element)
			case "receiveTask":
				var message *Message
				if messageId := getAttrValue(t.Attr, "messageRef"); messageId != "" {
					message = definitions.messageById(messageId)
				}

				startElement(ElementReceiveTask, t.Attr)
				element.Model = Task{Message: message}
			case "scriptTask":
				startElement(ElementScriptTask, t.Attr)
				element.Model = Task{}
			case "sendTask":
				startElement(ElementSendTask, t.Attr)
				element.Model = Task{}
			case "serviceTask":
				startElement(ElementServiceTask, t.Attr)
				element.Model = Task{}
			case "signal":
				signalId := getAttrValue(t.Attr, "id")
				signal := definitions.signalById(signalId)
				signal.Name = getAttrValue(t.Attr, "name")
			case "signalEventDefinition":
				if element == nil {
					continue
				}

				if isBoundaryEvent {
					element.Type = ElementSignalBoundaryEvent
				} else if element.Type == ElementNoneStartEvent {
					element.Type = ElementSignalStartEvent
				} else if element.Type == ElementNoneEndEvent {
					element.Type = ElementSignalEndEvent
				} else if element.Type == ElementNoneThrowEvent {
					element.Type = ElementSignalThrowEvent
				} else {
					element.Type = ElementSignalCatchEvent
				}

				eventDefinition := EventDefinition{Id: getAttrValue(t.Attr, "id")}

				if signalId := getAttrValue(t.Attr, "signalRef"); signalId != "" {
					eventDefinition.Signal = definitions.signalById(signalId)
				}

				switch model := element.Model.(type) {
				case BoundaryEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				case CatchEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				case EndEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				case StartEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				case ThrowEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				}
			case "startEvent":
				startElement(ElementNoneStartEvent, t.Attr)
				element.Model = StartEvent{}
			case "subProcess":
				triggeredByEvent, _ := strconv.ParseBool(getAttrValue(t.Attr, "triggeredByEvent"))

				startElement(ElementSubProcess, t.Attr)
				element.Model = SubProcess{TriggeredByEvent: triggeredByEvent}
			case "task":
				startElement(ElementTask, t.Attr)
			case "timerEventDefinition":
				if element == nil {
					continue
				}

				if isBoundaryEvent {
					element.Type = ElementTimerBoundaryEvent
				} else if element.Type == ElementNoneStartEvent {
					element.Type = ElementTimerStartEvent
				} else {
					element.Type = ElementTimerCatchEvent
				}

				eventDefinition := EventDefinition{Id: getAttrValue(t.Attr, "id")}

				switch model := element.Model.(type) {
				case BoundaryEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				case CatchEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				case StartEvent:
					model.EventDefinition = eventDefinition
					element.Model = model
				}
			case "timeCycle":
				isTimeCycle = true
			case "timeDate":
				isTimeDate = true
			case "timeDuration":
				isTimeDuration = true
			case "userTask":
				startElement(ElementUserTask, t.Attr)
				element.Model = Task{}
			default:
				if err := decoder.Skip(); err != nil {
					return nil, fmt.Errorf("failed to skip XML element: %v", err)
				}
			}
		case xml.CharData:
			switch {
			case element == nil:
				continue // skip unknown element
			case isIncoming:
				sequenceFlow := sequenceFlowById(string(t))
				sequenceFlow.Target = element
				element.Incoming = append(element.Incoming, sequenceFlow)
			case isOutgoing:
				sequenceFlow := sequenceFlowById(string(t))
				sequenceFlow.Source = element
				element.Outgoing = append(element.Outgoing, sequenceFlow)
			case isLoopCardinality:
				if multiInstance == nil {
					continue
				}

				loopCardinality, _ := strconv.ParseInt(string(t), 10, 32)
				multiInstance.LoopCardinality = int(loopCardinality)
			case isTimeCycle || isTimeDate || isTimeDuration:
				var timer *Timer
				switch {
				case isTimeCycle:
					timer = &Timer{TimeCycle: string(t)}
				case isTimeDate:
					timer = &Timer{Time: string(t)}
				case isTimeDuration:
					timer = &Timer{TimeDuration: string(t)}
				}

				switch model := element.Model.(type) {
				case BoundaryEvent:
					model.EventDefinition.Timer = timer
					element.Model = model
				case CatchEvent:
					model.EventDefinition.Timer = timer
					element.Model = model
				case StartEvent:
					model.EventDefinition.Timer = timer
					element.Model = model
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "boundaryEvent":
				if element.Type == 0 {
					return nil, fmt.Errorf("failed to determine type of boundary event %s", element.Id)
				}

				isBoundaryEvent = false
				endElement()
			case "incoming":
				isIncoming = false
			case "intermediateCatchEvent":
				if element.Type == 0 {
					return nil, fmt.Errorf("failed to determine type of intermediate catch event %s", element.Id)
				}

				endElement()
			case "outgoing":
				isOutgoing = false
			case "loopCardinality":
				isLoopCardinality = false
			case "multiInstanceLoopCharacteristics":
				multiInstance = nil
			case "timeCycle":
				isTimeCycle = false
			case "timeDate":
				isTimeDate = false
			case "timeDuration":
				isTimeDuration = false
			case
				"businessRuleTask",
				"callActivity",
				"endEvent",
				"eventBasedGateway",
				"exclusiveGateway",
				"inclusiveGateway",
				"intermediateThrowEvent",
				"manualTask",
				"parallelGateway",
				"process",
				"receiveTask",
				"scriptTask",
				"sendTask",
				"serviceTask",
				"startEvent",
				"subProcess",
				"task",
				"userTask":
				endElement()
			}
		}
	}

	if !definitionsParsed {
		return nil, errors.New("no definitions found")
	}

	model := Model{
		Definitions: &definitions,

		Elements:      elements,
		SequenceFlows: sequenceFlows,
	}

	collaboration := definitions.Collaboration
	if collaboration != nil {
		for _, participant := range collaboration.Participants {
			if participant.Process == nil {
				continue
			}

			// replace placeholder with actual process
			participant.Process = model.ProcessById(participant.Process.Id)
		}
	}

	for _, element := range model.Elements {
		switch element.Type {
		case
			ElementErrorBoundaryEvent,
			ElementEscalationBoundaryEvent,
			ElementMessageBoundaryEvent,
			ElementSignalBoundaryEvent,
			ElementTimerBoundaryEvent:
			// resolve "attached to" placeholder
			boundaryEvent := element.Model.(BoundaryEvent)

			attachedTo := model.ElementById(boundaryEvent.AttachedTo.Id)
			if attachedTo != nil {
				model.attachments = append(model.attachments, attachment{
					Id:      attachedTo.Id,
					Element: element,
				})
			}

			boundaryEvent.AttachedTo = attachedTo
			element.Model = boundaryEvent
		}
	}

	return &model, nil
}

type Model struct {
	Definitions *Definitions

	Elements      []*Element
	SequenceFlows []*SequenceFlow

	attachments []attachment
}

// AttachedTo returns all boundary events that are attached to a specific task, sub process or call activity.
func (m *Model) AttachedTo(id string) []*Element {
	var elements []*Element
	for _, attachment := range m.attachments {
		if attachment.Id == id {
			elements = append(elements, attachment.Element)
		}
	}
	return elements
}

// ElementById returns the element with the given id, or nil, if no such element exists.
func (m *Model) ElementById(id string) *Element {
	for _, element := range m.Elements {
		if element.Id == id {
			return element
		}
	}
	return nil
}

// ElementsByProcessId returns all elements of a process, including the process element itself.
// If the process does not exist, nil is returned.
func (m *Model) ElementsByProcessId(processId string) []*Element {
	processElement := m.ProcessById(processId)
	if processElement == nil {
		return nil
	}

	elements := make([]*Element, 1, len(processElement.Children)+1)
	elements[0] = processElement

	i := 0
	for i < len(elements) {
		elements = append(elements, elements[i].Children...)
		i++
	}

	return elements
}

// ElementsByType returns all elements of the given type.
func (m *Model) ElementsByType(elementType ElementType) []*Element {
	var elements []*Element
	for _, element := range m.Elements {
		if element.Type == elementType {
			elements = append(elements, element)
		}
	}
	return elements
}

// ProcessById returns the process with the given id, or nil, if no such process exists.
func (m *Model) ProcessById(id string) *Element {
	for i := range m.Definitions.Processes {
		if m.Definitions.Processes[i].Id == id {
			return m.Definitions.Processes[i]
		}
	}
	return nil
}

type Definitions struct {
	Id string

	Collaboration *Collaboration

	Errors      []*Error
	Escalations []*Escalation
	Messages    []*Message
	Processes   []*Element
	Signals     []*Signal
}

func (d *Definitions) errorById(id string) *Error {
	for _, bpmnError := range d.Errors {
		if bpmnError.Id == id {
			return bpmnError
		}
	}

	bpmnError := &Error{Id: id}
	d.Errors = append(d.Errors, bpmnError)
	return bpmnError
}

func (d *Definitions) escalationById(id string) *Escalation {
	for _, escalation := range d.Escalations {
		if escalation.Id == id {
			return escalation
		}
	}

	escalation := &Escalation{Id: id}
	d.Escalations = append(d.Escalations, escalation)
	return escalation
}

func (d *Definitions) messageById(id string) *Message {
	for _, message := range d.Messages {
		if message.Id == id {
			return message
		}
	}

	message := &Message{Id: id}
	d.Messages = append(d.Messages, message)
	return message
}

func (d *Definitions) signalById(id string) *Signal {
	for _, signal := range d.Signals {
		if signal.Id == id {
			return signal
		}
	}

	signal := &Signal{Id: id}
	d.Signals = append(d.Signals, signal)
	return signal
}

type Collaboration struct {
	Id           string
	Participants []*Participant
}

type Participant struct {
	Id      string
	Name    string
	Process *Element
}

type Error struct {
	Id   string
	Name string
	Code string
}

type Escalation struct {
	Id   string
	Name string
	Code string
}

// Link represents the attributes of a link event definition.
type Link struct {
	Name string
}

type Message struct {
	Id   string
	Name string
}

type Signal struct {
	Id   string
	Name string
}

// attachment represent an attached to relation between a boundary event and a task, sub process or call activity.
type attachment struct {
	Id      string   // ID of a task or sub process.
	Element *Element // The attached element.
}

func getAttrValue(attributes []xml.Attr, name string) string {
	for i := range attributes {
		if attributes[i].Name.Local == name {
			return attributes[i].Value
		}
	}
	return ""
}

func getAttrValueWithDefault(attributes []xml.Attr, name string, defaultValue string) string {
	if value := getAttrValue(attributes, name); value != "" {
		return value
	} else {
		return defaultValue
	}
}
