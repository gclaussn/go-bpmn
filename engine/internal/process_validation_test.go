package internal

import (
	"fmt"
	"testing"

	"github.com/gclaussn/go-bpmn/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateProcess(t *testing.T) {
	t.Run("returns cause when process is not executable", func(t *testing.T) {
		assert, require := assert.New(t), require.New(t)

		causes := mustValidateProcess(t, "invalid/process-not-executable.bpmn")
		require.Len(causes, 1)

		assert.Equal("/processNotExecutableTest", causes[0].Pointer)
		assert.NotEmpty(causes[0].Type)
		assert.Contains(causes[0].Detail, "not executable")
	})

	t.Run("returns cause when process has multiple none start events", func(t *testing.T) {
		assert, require := assert.New(t), require.New(t)

		causes := mustValidateProcess(t, "invalid/none-start-event-multiple.bpmn")
		require.Len(causes, 1)

		assert.Equal("/noneStartEventMultipleTest", causes[0].Pointer)
		assert.NotEmpty(causes[0].Type)
		assert.Contains(causes[0].Detail, "multiple none start events")
	})

	t.Run("returns cause when element has no ID", func(t *testing.T) {
		assert, require := assert.New(t), require.New(t)

		causes := mustValidateProcess(t, "start-end.bpmn", func(processElement *model.Element) {
			startEvent := processElement.ChildById("startEvent")
			startEvent.Id = ""
		})
		require.Len(causes, 1)

		assert.Equal("/startEndTest/", causes[0].Pointer)
		assert.NotEmpty(causes[0].Type)
		assert.Equal("element of type NONE_START_EVENT has no ID", causes[0].Detail)
	})

	t.Run("event-based gateway", func(t *testing.T) {
		t.Run("returns cause when only 1 outgoing sequence flow exists", func(t *testing.T) {
			assert, require := assert.New(t), require.New(t)

			causes := mustValidateProcess(t, "invalid/event-based-gateway-one.bpmn")
			require.Len(causes, 1)

			assert.Equal("/eventBasedGatewayOneTest/eventBasedGateway", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Equal("event-based gateway eventBasedGateway must have at least 2 outgoing sequence flows", causes[0].Detail)
		})

		t.Run("returns cause when not followed by catch event", func(t *testing.T) {
			assert, require := assert.New(t), require.New(t)

			causes := mustValidateProcess(t, "gateway/event-based.bpmn", func(processElement *model.Element) {
				messageCatchEvent := processElement.ChildById("messageCatchEvent")
				messageCatchEvent.Type = model.ElementMessageThrowEvent
			})
			require.Len(causes, 1)

			assert.Equal("/eventBasedTest/messageCatchEvent", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Equal("event-based gateway eventBasedGateway cannot be followed by MESSAGE_THROW_EVENT", causes[0].Detail)
		})
	})

	t.Run("exclusive gateway", func(t *testing.T) {
		t.Run("returns cause when default sequence flow not exists", func(t *testing.T) {
			assert, require := assert.New(t), require.New(t)

			causes := mustValidateProcess(t, "gateway/exclusive-default.bpmn", func(processElement *model.Element) {
				fork := processElement.ChildById("fork")
				fork.Model = model.ExclusiveGateway{
					Default: "notExisting",
				}
			})
			require.Len(causes, 1)

			assert.Equal("/exclusiveDefaultTest/fork", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Equal("exclusive gateway fork has no default sequence flow notExisting", causes[0].Detail)
		})

		t.Run("returns cause when default sequence flow is incoming", func(t *testing.T) {
			assert, require := assert.New(t), require.New(t)

			causes := mustValidateProcess(t, "gateway/exclusive-default.bpmn", func(processElement *model.Element) {
				fork := processElement.ChildById("fork")
				fork.Model = model.ExclusiveGateway{
					Default: "f1",
				}
			})
			require.Len(causes, 1)

			assert.Equal("/exclusiveDefaultTest/fork", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Equal("exclusive gateway fork has no default sequence flow f1", causes[0].Detail)
		})
	})

	t.Run("inclusive gateway", func(t *testing.T) {
		t.Run("returns cause when default sequence flow not exists", func(t *testing.T) {
			assert, require := assert.New(t), require.New(t)

			causes := mustValidateProcess(t, "gateway/inclusive-default.bpmn", func(processElement *model.Element) {
				fork := processElement.ChildById("fork")
				fork.Model = model.InclusiveGateway{
					Default: "notExisting",
				}
			})
			require.Len(causes, 1)

			assert.Equal("/inclusiveDefaultTest/fork", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Equal("inclusive gateway fork has no default sequence flow notExisting", causes[0].Detail)
		})

		t.Run("returns cause when default sequence flow is incoming", func(t *testing.T) {
			assert, require := assert.New(t), require.New(t)

			causes := mustValidateProcess(t, "gateway/inclusive-default.bpmn", func(processElement *model.Element) {
				fork := processElement.ChildById("fork")
				fork.Model = model.InclusiveGateway{
					Default: "f1",
				}
			})
			require.Len(causes, 1)

			assert.Equal("/inclusiveDefaultTest/fork", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Equal("inclusive gateway fork has no default sequence flow f1", causes[0].Detail)
		})

		t.Run("returns cause when process contains joining gateway", func(t *testing.T) {
			assert, require := assert.New(t), require.New(t)

			causes := mustValidateProcess(t, "invalid/inclusive-gateway-join.bpmn")
			require.Len(causes, 1)

			assert.Equal("/inclusiveGatewayJoinTest/join", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Contains(causes[0].Detail, "joining inclusive gateway")
		})
	})

	t.Run("sub-process", func(t *testing.T) {
		// given no none start event
		bpmnElements := []*model.Element{
			{
				Id:    "process",
				Type:  model.ElementProcess,
				Model: model.Process{IsExecutable: true},
			},
			{
				Id:    "subProcess",
				Type:  model.ElementSubProcess,
				Model: model.SubProcess{TriggeredByEvent: false},
			},
		}

		bpmnElements[1].Parent = bpmnElements[0]

		t.Run("returns cause when sub-process has not exactly one none start event", func(t *testing.T) {
			assert, require := assert.New(t), require.New(t)

			// when
			causes, err := validateProcess(bpmnElements)
			if err != nil {
				t.Fatalf("failed to validate BPMN process: %v", err)
			}

			// then
			require.Len(causes, 1)

			assert.Equal("/process/subProcess", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Contains(causes[0].Detail, "has no or multiple none start events")

			// given one none start event
			bpmnElements[1].Children = []*model.Element{
				{
					Id:   "subProcessStartEvent1",
					Type: model.ElementNoneStartEvent,
				},
			}

			// when
			causes, err = validateProcess(bpmnElements)
			if err != nil {
				t.Fatalf("failed to validate BPMN process: %v", err)
			}

			// then
			assert.Empty(causes)

			// given multiple none start events
			bpmnElements[1].Children = []*model.Element{
				{
					Id:   "subProcessStartEvent1",
					Type: model.ElementNoneStartEvent,
				},
				{
					Id:   "subProcessStartEvent2",
					Type: model.ElementNoneStartEvent,
				},
			}

			// when
			causes, err = validateProcess(bpmnElements)
			if err != nil {
				t.Fatalf("failed to validate BPMN process: %v", err)
			}

			// then
			require.Len(causes, 1)

			assert.Equal("/process/subProcess", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Contains(causes[0].Detail, "has no or multiple none start events")
		})

		t.Run("returns cause when sub-process has none start event", func(t *testing.T) {
			// given
			bpmnElements[1].Children = []*model.Element{
				{
					Id:   "subProcessStartEvent",
					Type: model.ElementNoneStartEvent,
				},
				{
					Id: "otherStartEvent",
				},
			}

			bpmnElements[1].Children[1].Parent = bpmnElements[1]

			i := 0
			for {
				i++

				elementType := model.ElementType(i)
				if elementType.String() == "" {
					break
				}

				switch elementType {
				case
					model.ElementMessageStartEvent,
					model.ElementSignalStartEvent,
					model.ElementTimerStartEvent:
				default:
					continue
				}

				t.Run(elementType.String(), func(t *testing.T) {
					assert, require := assert.New(t), require.New(t)

					// given
					bpmnElements[1].Children[1].Type = elementType

					// when
					causes, err := validateProcess(bpmnElements)
					if err != nil {
						t.Fatalf("failed to validate BPMN process: %v", err)
					}

					// then
					require.Len(causes, 1)

					assert.Equal("/process/subProcess/otherStartEvent", causes[0].Pointer)
					assert.NotEmpty(causes[0].Type)
					assert.Contains(causes[0].Detail, fmt.Sprintf("sub-process subProcess cannot be started by %s", elementType))
				})
			}
		})
	})

	t.Run("returns cause when sequence flow has no source or target", func(t *testing.T) {
		assert, require := assert.New(t), require.New(t)

		causes := mustValidateProcess(t, "invalid/unknown-element.bpmn")
		require.Len(causes, 2)

		assert.Equal("/unknownElementTest/f1", causes[0].Pointer)
		assert.NotEmpty(causes[0].Type)
		assert.Contains(causes[0].Detail, "no target element")

		assert.Equal("/unknownElementTest/f2", causes[1].Pointer)
		assert.NotEmpty(causes[1].Type)
		assert.Contains(causes[1].Detail, "no source element")
	})

	t.Run("link event", func(t *testing.T) {
		t.Run("returns cause when link catch event has incoming sequence flow", func(t *testing.T) {
			assert, require := assert.New(t), require.New(t)

			causes := mustValidateProcess(t, "event/link.bpmn", func(processElement *model.Element) {
				linkCatchEventA := processElement.ChildById("linkCatchEventA")
				linkCatchEventA.Incoming = []*model.SequenceFlow{
					{
						Source: processElement.ChildById("linkCatchEventB"),
						Target: linkCatchEventA,
					},
				}
			})
			require.Len(causes, 1)

			assert.Equal("/linkTest/linkCatchEventA", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Equal("link catch event must have no incoming sequence flow", causes[0].Detail)
		})

		t.Run("returns cause when link catch name is empty", func(t *testing.T) {
			assert, require := assert.New(t), require.New(t)

			causes := mustValidateProcess(t, "event/link.bpmn", func(processElement *model.Element) {
				linkCatchEventA := processElement.ChildById("linkCatchEventA")
				linkCatchEventA.Model = model.CatchEvent{
					EventDefinition: model.EventDefinition{
						Link: &model.Link{Name: ""},
					},
				}
			})
			require.Len(causes, 2)

			assert.Equal("/linkTest/linkCatchEventA", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Equal("link name is empty", causes[0].Detail)
		})

		t.Run("returns cause when link catch name not unique", func(t *testing.T) {
			assert, require := assert.New(t), require.New(t)

			causes := mustValidateProcess(t, "event/link.bpmn", func(processElement *model.Element) {
				linkCatchEventB := processElement.ChildById("linkCatchEventB")
				linkCatchEventB.Model = model.CatchEvent{
					EventDefinition: model.EventDefinition{
						Link: &model.Link{Name: "a"},
					},
				}
			})
			require.Len(causes, 2)

			assert.Equal("/linkTest/linkCatchEventB", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Equal("link name a must be unique", causes[0].Detail)
		})

		t.Run("returns cause when link throw event has outgoing sequence flow", func(t *testing.T) {
			assert, require := assert.New(t), require.New(t)

			causes := mustValidateProcess(t, "event/link.bpmn", func(processElement *model.Element) {
				linkThrowEventA := processElement.ChildById("linkThrowEventA")
				linkThrowEventA.Outgoing = []*model.SequenceFlow{
					{
						Source: linkThrowEventA,
						Target: processElement.ChildById("linkThrowEventB"),
					},
				}
			})
			require.Len(causes, 1)

			assert.Equal("/linkTest/linkThrowEventA", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Equal("link throw event must have no outgoing sequence flow", causes[0].Detail)
		})

		t.Run("returns cause when link throw name is empty", func(t *testing.T) {
			assert, require := assert.New(t), require.New(t)

			causes := mustValidateProcess(t, "event/link.bpmn", func(processElement *model.Element) {
				linkThrowEventA := processElement.ChildById("linkThrowEventA")
				linkThrowEventA.Model = model.ThrowEvent{
					EventDefinition: model.EventDefinition{
						Link: &model.Link{Name: ""},
					},
				}
			})
			require.Len(causes, 1)

			assert.Equal("/linkTest/linkThrowEventA", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Equal("link name is empty", causes[0].Detail)
		})

		t.Run("returns cause when no corresponding link catch event is defined", func(t *testing.T) {
			assert, require := assert.New(t), require.New(t)

			causes := mustValidateProcess(t, "event/link.bpmn", func(processElement *model.Element) {
				linkThrowEventB := processElement.ChildById("linkThrowEventB")
				linkThrowEventB.Model = model.ThrowEvent{
					EventDefinition: model.EventDefinition{
						Link: &model.Link{Name: "c"},
					},
				}
			})
			require.Len(causes, 1)

			assert.Equal("/linkTest/linkThrowEventB", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Equal("no link catch event defined for link name c", causes[0].Detail)
		})

		t.Run("returns cause when no corresponding link catch event is defined in scope", func(t *testing.T) {
			assert, require := assert.New(t), require.New(t)

			causes := mustValidateProcess(t, "event/link-scope.bpmn", func(processElement *model.Element) {
				subProcess := processElement.ChildById("subProcess")

				linkThrowEventB := subProcess.ChildById("linkThrowEventB")
				linkThrowEventB.Model = model.ThrowEvent{
					EventDefinition: model.EventDefinition{
						Link: &model.Link{Name: "a"},
					},
				}
			})
			require.Len(causes, 1)

			assert.Equal("/linkScopeTest/subProcess/linkThrowEventB", causes[0].Pointer)
			assert.NotEmpty(causes[0].Type)
			assert.Equal("no link catch event defined for link name a in scope subProcess", causes[0].Detail)
		})
	})
}
