package internal

import (
	"fmt"

	"github.com/gclaussn/go-bpmn/engine"
	"github.com/gclaussn/go-bpmn/model"
)

// validateProcess validates if the process and its elements can be executed.
// If the process is invalid, causes are returned.
func validateProcess(bpmnElements []*model.Element) ([]engine.ErrorCause, error) {
	if len(bpmnElements) == 0 {
		return nil, engine.Error{
			Type:   engine.ErrorBug,
			Title:  "failed to validate process",
			Detail: "expected BPMN elements not to be empty",
		}
	}

	processElement := bpmnElements[0]

	process, ok := processElement.Model.(model.Process)
	if !ok {
		return nil, engine.Error{
			Type:   engine.ErrorBug,
			Title:  "failed to validate process",
			Detail: "expected process",
		}
	}

	var causes []engine.ErrorCause

	if !process.IsExecutable {
		causes = append(causes, engine.ErrorCause{
			Pointer: elementPointer(processElement),
			Type:    "process",
			Detail:  fmt.Sprintf("process %s is not executable", processElement.Id),
		})
	}

	noneStartEvents := processElement.ChildrenByType(model.ElementNoneStartEvent)
	if len(noneStartEvents) > 1 {
		causes = append(causes, engine.ErrorCause{
			Pointer: elementPointer(processElement),
			Type:    "process",
			Detail:  fmt.Sprintf("process %s has multiple none start events", processElement.Id),
		})
	}

	var (
		linkCatchEvents []*model.Element
		linkThrowEvents []*model.Element
	)

	for _, bpmnElement := range bpmnElements {
		if bpmnElement.Id == "" {
			causes = append(causes, engine.ErrorCause{
				Pointer: elementPointer(bpmnElement),
				Type:    "element",
				Detail:  fmt.Sprintf("element of type %s has no ID", bpmnElement.Type),
			})
		}

		switch bpmnElement.Type {
		case model.ElementEventBasedGateway:
			if len(bpmnElement.Outgoing) < 2 {
				causes = append(causes, engine.ErrorCause{
					Pointer: elementPointer(bpmnElement),
					Type:    "element",
					Detail:  fmt.Sprintf("event-based gateway %s must have at least 2 outgoing sequence flows", bpmnElement.Id),
				})
			}

			for _, sequenceFlow := range bpmnElement.Outgoing {
				if sequenceFlow.Target == nil {
					continue
				}

				if isCatchEvent(sequenceFlow.Target.Type) {
					continue
				}

				causes = append(causes, engine.ErrorCause{
					Pointer: elementPointer(sequenceFlow.Target),
					Type:    "element",
					Detail:  fmt.Sprintf("event-based gateway %s cannot be followed by %s", bpmnElement.Id, sequenceFlow.Target.Type),
				})
			}
		case model.ElementExclusiveGateway:
			exclusivGateway := bpmnElement.Model.(model.ExclusiveGateway)
			if exclusivGateway.Default != "" {
				sequenceFlow := bpmnElement.OutgoingById(exclusivGateway.Default)
				if sequenceFlow == nil || sequenceFlow.Source != bpmnElement {
					causes = append(causes, engine.ErrorCause{
						Pointer: elementPointer(bpmnElement),
						Type:    "element",
						Detail:  fmt.Sprintf("exclusive gateway %s has no default sequence flow %s", bpmnElement.Id, exclusivGateway.Default),
					})
				}
			}
		case model.ElementInclusiveGateway:
			inclusiveGateway := bpmnElement.Model.(model.InclusiveGateway)
			if inclusiveGateway.Default != "" {
				sequenceFlow := bpmnElement.OutgoingById(inclusiveGateway.Default)
				if sequenceFlow == nil || sequenceFlow.Source != bpmnElement {
					causes = append(causes, engine.ErrorCause{
						Pointer: elementPointer(bpmnElement),
						Type:    "element",
						Detail:  fmt.Sprintf("inclusive gateway %s has no default sequence flow %s", bpmnElement.Id, inclusiveGateway.Default),
					})
				}
			}

			if len(bpmnElement.Incoming) > 1 {
				causes = append(causes, engine.ErrorCause{
					Pointer: elementPointer(bpmnElement),
					Type:    "element",
					Detail:  fmt.Sprintf("element %s is not supported: joining inclusive gateway", bpmnElement.Id),
				})
			}
		case model.ElementLinkCatchEvent:
			linkCatchEvents = append(linkCatchEvents, bpmnElement)
		case model.ElementLinkThrowEvent:
			linkThrowEvents = append(linkThrowEvents, bpmnElement)
		case model.ElementSubProcess:
			subProcess := bpmnElement.Model.(model.SubProcess)
			if subProcess.TriggeredByEvent {
				causes = append(causes, engine.ErrorCause{
					Pointer: elementPointer(bpmnElement),
					Type:    "element",
					Detail:  fmt.Sprintf("element %s is not supported: event sub-process", bpmnElement.Id),
				})
				break
			}

			for _, child := range bpmnElement.Children {
				switch child.Type {
				case
					model.ElementMessageStartEvent,
					model.ElementSignalStartEvent,
					model.ElementTimerStartEvent:
					causes = append(causes, engine.ErrorCause{
						Pointer: elementPointer(child),
						Type:    "element",
						Detail:  fmt.Sprintf("sub-process %s cannot be started by %s: not a none start event", bpmnElement.Id, child.Type),
					})
				}
			}

			noneStartEvents := bpmnElement.ChildrenByType(model.ElementNoneStartEvent)
			if len(noneStartEvents) != 1 {
				causes = append(causes, engine.ErrorCause{
					Pointer: elementPointer(bpmnElement),
					Type:    "element",
					Detail:  fmt.Sprintf("sub-process %s has no or multiple none start events", bpmnElement.Id),
				})
			}
		}

		if isBoundaryEvent(bpmnElement.Type) {
			boundaryEvent := bpmnElement.Model.(model.BoundaryEvent)
			if boundaryEvent.AttachedTo == nil {
				causes = append(causes, engine.ErrorCause{
					Pointer: elementPointer(bpmnElement),
					Type:    "element",
					Detail:  fmt.Sprintf("boundary event %s is not attached", bpmnElement.Id),
				})
			}
		}

		for _, sequenceFlow := range bpmnElement.Incoming {
			if sequenceFlow.Source == nil {
				causes = append(causes, engine.ErrorCause{
					Pointer: fmt.Sprintf("%s/%s", elementPointer(bpmnElement.Parent), sequenceFlow.Id),
					Type:    "sequence_flow",
					Detail:  fmt.Sprintf("sequence flow %s has no source element", sequenceFlow.Id),
				})
			}
		}
		for _, sequenceFlow := range bpmnElement.Outgoing {
			if sequenceFlow.Target == nil {
				causes = append(causes, engine.ErrorCause{
					Pointer: fmt.Sprintf("%s/%s", elementPointer(bpmnElement.Parent), sequenceFlow.Id),
					Type:    "sequence_flow",
					Detail:  fmt.Sprintf("sequence flow %s has no target element", sequenceFlow.Id),
				})
			}
		}
	}

	if len(linkCatchEvents) != 0 || len(linkThrowEvents) != 0 {
		linkCatchMap := make(map[string]*model.Element, len(linkCatchEvents))

		for _, linkCatchEvent := range linkCatchEvents {
			if len(linkCatchEvent.Incoming) != 0 {
				causes = append(causes, engine.ErrorCause{
					Pointer: elementPointer(linkCatchEvent),
					Type:    "element",
					Detail:  "link catch event must have no incoming sequence flow",
				})
			}

			linkName := linkCatchEvent.Model.(model.CatchEvent).EventDefinition.Link.Name
			if linkName == "" {
				causes = append(causes, engine.ErrorCause{
					Pointer: elementPointer(linkCatchEvent),
					Type:    "element",
					Detail:  "link name is empty",
				})
				continue
			}

			if _, ok := linkCatchMap[linkName]; ok {
				causes = append(causes, engine.ErrorCause{
					Pointer: elementPointer(linkCatchEvent),
					Type:    "element",
					Detail:  fmt.Sprintf("link name %s must be unique", linkName),
				})
				continue
			}

			linkCatchMap[linkName] = linkCatchEvent
		}

		for _, linkThrowEvent := range linkThrowEvents {
			if len(linkThrowEvent.Outgoing) != 0 {
				causes = append(causes, engine.ErrorCause{
					Pointer: elementPointer(linkThrowEvent),
					Type:    "element",
					Detail:  "link throw event must have no outgoing sequence flow",
				})
			}

			linkName := linkThrowEvent.Model.(model.ThrowEvent).EventDefinition.Link.Name
			if linkName == "" {
				causes = append(causes, engine.ErrorCause{
					Pointer: elementPointer(linkThrowEvent),
					Type:    "element",
					Detail:  "link name is empty",
				})
				continue
			}

			if linkCatchEvent, ok := linkCatchMap[linkName]; !ok {
				causes = append(causes, engine.ErrorCause{
					Pointer: elementPointer(linkThrowEvent),
					Type:    "element",
					Detail:  fmt.Sprintf("no link catch event defined for link name %s", linkName),
				})
			} else if linkCatchEvent.Parent.Id != linkThrowEvent.Parent.Id {
				causes = append(causes, engine.ErrorCause{
					Pointer: elementPointer(linkThrowEvent),
					Type:    "element",
					Detail:  fmt.Sprintf("no link catch event defined for link name %s in scope %s", linkName, linkThrowEvent.Parent.Id),
				})
			}
		}
	}

	return causes, nil
}
