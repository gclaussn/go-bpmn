package test

import (
	"testing"
)

func TestBpmn(t *testing.T) {
	engines, engineTypes := mustCreateEngines(t)
	for _, e := range engines {
		defer e.Shutdown()
	}

	t.Run("special", func(t *testing.T) {
		for i, e := range engines {
			specialTest := specialTest{e}

			t.Run(engineTypes[i]+"startEnd", specialTest.startEnd)
		}
	})

	t.Run("call activity", func(t *testing.T) {
		for i, e := range engines {
			callActivityTest := callActivityTest{e}

			t.Run(engineTypes[i]+"start end", callActivityTest.startEnd)
			t.Run(engineTypes[i]+"suspension and queueing", callActivityTest.suspensionAndQueueing)
			t.Run(engineTypes[i]+"called element", callActivityTest.calledElement)
			t.Run(engineTypes[i]+"called element latest", callActivityTest.calledElementLatest)

			t.Run(engineTypes[i]+"boundary event", callActivityTest.boundaryEvent)
			t.Run(engineTypes[i]+"boundary event with recursive terminiation", callActivityTest.boundaryEventWithRecursiveTermination)
			t.Run(engineTypes[i]+"execute with error code", callActivityTest.executeWithErrorCode)
			t.Run(engineTypes[i]+"error end", callActivityTest.errorEnd)
			t.Run(engineTypes[i]+"execute with escalation code", callActivityTest.executeWithEscalationCode)
			t.Run(engineTypes[i]+"execute with non-interrupting escalation code", callActivityTest.executeWithNonInterruptingEscalationCode)
			t.Run(engineTypes[i]+"escalation end", callActivityTest.escalationEnd)
			t.Run(engineTypes[i]+"escalation throw", callActivityTest.escalationThrow)

			t.Run(engineTypes[i]+"completes with error when process could not be found", callActivityTest.errorProcessNotFound)
			t.Run(engineTypes[i]+"completes with error when process has no none start event", callActivityTest.errorProcessHasNoNoneStart)

			t.Run(engineTypes[i]+"completes with error when called process version could not be found", callActivityTest.errorCalledProcessVersionNotFound)
			t.Run(engineTypes[i]+"completes with error when called process could not be found", callActivityTest.errorCalledProcessNotFound)
		}
	})

	t.Run("collaboration", func(t *testing.T) {
		for i, e := range engines {
			collaborationTest := collaborationTest{e}

			t.Run(engineTypes[i]+"start end", collaborationTest.startEnd)
		}
	})

	t.Run("error event", func(t *testing.T) {
		for i, e := range engines {
			errorEventTest := errorEventTest{e}

			t.Run(engineTypes[i]+"boundary", errorEventTest.boundary)
			t.Run(engineTypes[i]+"boundary with code", errorEventTest.boundaryWithCode)
			t.Run(engineTypes[i]+"boundary without code", errorEventTest.boundaryWithoutCode)
			t.Run(engineTypes[i]+"boundary terminated", errorEventTest.boundaryTerminated)
			t.Run(engineTypes[i]+"boundary not found", errorEventTest.boundaryNotFound)
			t.Run(engineTypes[i]+"boundary multiple", errorEventTest.boundaryMultiple)
			t.Run(engineTypes[i]+"boundary with event definition", errorEventTest.boundaryWithEventDefinition)
			t.Run(engineTypes[i]+"end", errorEventTest.end)
			t.Run(engineTypes[i]+"end none", errorEventTest.endNone)
		}
	})

	t.Run("escalation event", func(t *testing.T) {
		for i, e := range engines {
			escalationEventTest := escalationEventTest{e}

			t.Run(engineTypes[i]+"boundary", escalationEventTest.boundary)
			t.Run(engineTypes[i]+"boundary event definition", escalationEventTest.boundaryEventDefinition)
			t.Run(engineTypes[i]+"boundary non-interrupting", escalationEventTest.boundaryNonInterrupting)
			t.Run(engineTypes[i]+"end", escalationEventTest.end)
			t.Run(engineTypes[i]+"throw", escalationEventTest.throw)
		}
	})

	t.Run("event-based gateway", func(t *testing.T) {
		for i, e := range engines {
			exclusiveGatewayTest := eventBasedGatewayTest{e}

			t.Run(engineTypes[i]+"gateway", exclusiveGatewayTest.gateway)
			t.Run(engineTypes[i]+"gateway definition", exclusiveGatewayTest.gatewayDefinition)
		}
	})

	t.Run("exclusive gateway", func(t *testing.T) {
		for i, e := range engines {
			exclusiveGatewayTest := exclusiveGatewayTest{e}

			t.Run(engineTypes[i]+"gateway", exclusiveGatewayTest.gateway)
			t.Run(engineTypes[i]+"gateway default", exclusiveGatewayTest.gatewayDefault)

			t.Run(engineTypes[i]+"completes with error when none BPMN element ID set", exclusiveGatewayTest.errorNoBpmnElementId)
			t.Run(engineTypes[i]+"completes with error when sequence flow not exists", exclusiveGatewayTest.errorSequenceFlowNotExits)
		}
	})

	t.Run("inclusive gateway", func(t *testing.T) {
		for i, e := range engines {
			inclusiveGatewayTest := inclusiveGatewayTest{e}

			t.Run(engineTypes[i]+"gateway all", inclusiveGatewayTest.gatewayAll)
			t.Run(engineTypes[i]+"gateway one", inclusiveGatewayTest.gatewayOne)
			t.Run(engineTypes[i]+"gateway default", inclusiveGatewayTest.gatewayDefault)
			t.Run(engineTypes[i]+"gateway default implicit", inclusiveGatewayTest.gatewayDefaultImplicit)
			t.Run(engineTypes[i]+"gateway default explicit", inclusiveGatewayTest.gatewayDefaultExplicit)

			t.Run(engineTypes[i]+"completes with error when no BPMN element ID set", inclusiveGatewayTest.errorNoBpmnElementId)
			t.Run(engineTypes[i]+"completes with error when duplicate BPMN element ID set", inclusiveGatewayTest.errorDuplicateBpmnElementId)
			t.Run(engineTypes[i]+"completes with error when sequence flow not exists", inclusiveGatewayTest.errorSequenceFlowNotExits)
		}
	})

	t.Run("link event", func(t *testing.T) {
		for i, e := range engines {
			linkEventTest := linkEventTest{e}

			t.Run(engineTypes[i]+"link a", linkEventTest.linkA)
			t.Run(engineTypes[i]+"link b", linkEventTest.linkB)
			t.Run(engineTypes[i]+"link scope", linkEventTest.linkScope)
		}
	})

	t.Run("message event", func(t *testing.T) {
		for i, e := range engines {
			messageEventTest := messageEventTest{e}

			t.Run(engineTypes[i]+"boundary", messageEventTest.boundary)
			t.Run(engineTypes[i]+"boundary with message sent before", messageEventTest.boundaryMessageSentBefore)
			t.Run(engineTypes[i]+"boundary non-interrupting", messageEventTest.boundaryNonInterrupting)
			t.Run(engineTypes[i]+"boundary non-interrupting with message sent before", messageEventTest.boundaryNonInterruptingMessageSentBefore)
			t.Run(engineTypes[i]+"catch", messageEventTest.catch)
			t.Run(engineTypes[i]+"catchMessageSentBefore", messageEventTest.catchMessageSentBefore)
			t.Run(engineTypes[i]+"catch event definition", messageEventTest.catchDefinition)
			t.Run(engineTypes[i]+"end", messageEventTest.end)
			t.Run(engineTypes[i]+"start", messageEventTest.start)
			t.Run(engineTypes[i]+"startSingleton", messageEventTest.startSingleton)
			t.Run(engineTypes[i]+"start event definition", messageEventTest.startDefinition)
			t.Run(engineTypes[i]+"throw", messageEventTest.throw)
			t.Run(engineTypes[i]+"subscription cancelation", messageEventTest.subscriptionCancelation)
			t.Run(engineTypes[i]+"trigger event task cancelation", messageEventTest.triggerEventTaskCancelation)
		}
	})

	t.Run("multi-instance", func(t *testing.T) {
		for i, e := range engines {
			multiInstanceTest := multiInstanceTest{e}

			t.Run("parallel", func(t *testing.T) {
				t.Run(engineTypes[i]+"call activity", multiInstanceTest.parallelCallActivity)
				t.Run(engineTypes[i]+"receive task", multiInstanceTest.parallelReceiveTask)
				t.Run(engineTypes[i]+"service task", multiInstanceTest.parallelServiceTask)
				t.Run(engineTypes[i]+"sub-process", multiInstanceTest.parallelSubProcess)
				t.Run(engineTypes[i]+"user task", multiInstanceTest.parallelUserTask)

				t.Run(engineTypes[i]+"service task with loop cardinality 0", multiInstanceTest.parallelServiceTaskLoopCardinalityZero)
				t.Run(engineTypes[i]+"service task with defined loop cardinality", multiInstanceTest.parallelServiceTaskLoopCardinalityDefined)

				t.Run(engineTypes[i]+"call activity error boundary", multiInstanceTest.parallelCallActivityErrorBoundary)
				t.Run(engineTypes[i]+"call activity escalation boundary", multiInstanceTest.parallelCallActivityEscalationBoundary)

				t.Run(engineTypes[i]+"sub-process message boundary", multiInstanceTest.parallelSubProcessMessageBoundary)
				t.Run(engineTypes[i]+"sub-process suspension", multiInstanceTest.parallelSubProcessSuspension)
			})

			t.Run("sequential", func(t *testing.T) {
				t.Run(engineTypes[i]+"call activity", multiInstanceTest.sequentialCallActivity)
				t.Run(engineTypes[i]+"receive task", multiInstanceTest.sequentialReceiveTask)
				t.Run(engineTypes[i]+"service task", multiInstanceTest.sequentialServiceTask)
				t.Run(engineTypes[i]+"sub-process", multiInstanceTest.sequentialSubProcess)
				t.Run(engineTypes[i]+"user task", multiInstanceTest.sequentialUserTask)

				t.Run(engineTypes[i]+"call activity message boundary", multiInstanceTest.sequentialCallActivityMessageBoundary)
				t.Run(engineTypes[i]+"call activity message subscription cancelation", multiInstanceTest.sequentialCallActivityMessageSubscriptionCancelation)
			})
		}
	})

	t.Run("parallel gateway", func(t *testing.T) {
		for i, e := range engines {
			parallelGatewayTest := parallelGatewayTest{e}

			t.Run(engineTypes[i]+"gateway", parallelGatewayTest.gateway)
			t.Run(engineTypes[i]+"serviceTasks", parallelGatewayTest.serviceTasks)
		}
	})

	t.Run("receive task", func(t *testing.T) {
		for i, e := range engines {
			receiveTaskTest := receiveTaskTest{e}

			t.Run(engineTypes[i]+"start end", receiveTaskTest.startEnd)
			t.Run(engineTypes[i]+"definition", receiveTaskTest.definition)
			t.Run(engineTypes[i]+"error boundary", receiveTaskTest.errorBoundary)
			t.Run(engineTypes[i]+"subscription cancelation", receiveTaskTest.subscriptionCancelation)
		}
	})

	t.Run("signal event", func(t *testing.T) {
		for i, e := range engines {
			signalEventTest := signalEventTest{e}

			t.Run(engineTypes[i]+"boundary", signalEventTest.boundary)
			t.Run(engineTypes[i]+"boundary non-interrupting", signalEventTest.boundaryNonInterrupting)
			t.Run(engineTypes[i]+"catch", signalEventTest.catch)
			t.Run(engineTypes[i]+"catch event definition", signalEventTest.catchDefinition)
			t.Run(engineTypes[i]+"end", signalEventTest.end)
			t.Run(engineTypes[i]+"end event definition", signalEventTest.endDefinition)
			t.Run(engineTypes[i]+"start", signalEventTest.start)
			t.Run(engineTypes[i]+"start event definition", signalEventTest.startEventDefinition)
			t.Run(engineTypes[i]+"throw", signalEventTest.throw)
			t.Run(engineTypes[i]+"throw event definition", signalEventTest.throwDefinition)
			t.Run(engineTypes[i]+"subscription cancelation", signalEventTest.subscriptionCancelation)
			t.Run(engineTypes[i]+"trigger event task cancelation", signalEventTest.triggerEventTaskCancelation)
		}
	})

	t.Run("sub-process", func(t *testing.T) {
		for i, e := range engines {
			subProcessTest := subProcessTest{e}

			t.Run(engineTypes[i]+"start end", subProcessTest.startEnd)
			t.Run(engineTypes[i]+"boundary", subProcessTest.boundary)
			t.Run(engineTypes[i]+"boundary terminated", subProcessTest.boundaryTerminated)
			t.Run(engineTypes[i]+"nested", subProcessTest.nested)
			t.Run(engineTypes[i]+"nested termined", subProcessTest.nestedTerminated)
		}
	})

	t.Run("task", func(t *testing.T) {
		for i, e := range engines {
			taskTest := taskTest{e}

			t.Run(engineTypes[i]+"businessRule", taskTest.businessRule)
			t.Run(engineTypes[i]+"manual", taskTest.manual)
			t.Run(engineTypes[i]+"script", taskTest.script)
			t.Run(engineTypes[i]+"send", taskTest.send)
			t.Run(engineTypes[i]+"service", taskTest.service)
			t.Run(engineTypes[i]+"task", taskTest.task)

			t.Run(engineTypes[i]+"completes with error when no boundary event for error code exists", taskTest.errorBpmnErrorCodeNotSupported)
			t.Run(engineTypes[i]+"completes with error when no boundary event for esclation code exists", taskTest.errorBpmnEscalationCodeNotSupported)
		}
	})

	t.Run("user task", func(t *testing.T) {
		for i, e := range engines {
			userTaskTest := userTaskTest{e}

			t.Run(engineTypes[i]+"start end", userTaskTest.startEnd)
			t.Run(engineTypes[i]+"error boundary", userTaskTest.errorBoundary)
			t.Run(engineTypes[i]+"escalation boundary", userTaskTest.escalationBoundary)
			t.Run(engineTypes[i]+"escalation boundary non-interrupting", userTaskTest.escalationBoundaryNonInterrupting)
			t.Run(engineTypes[i]+"signal boundary", userTaskTest.signalBoundary)
		}
	})
}

func TestBpmnTimerEvent(t *testing.T) {
	t.Run("boundary", func(t *testing.T) {
		engines, engineTypes := mustCreateEngines(t)
		for _, e := range engines {
			defer e.Shutdown()
		}

		for i, e := range engines {
			timerEventTest := timerEventTest{e}

			t.Run(engineTypes[i], timerEventTest.boundary)
		}
	})

	t.Run("boundary event definition", func(t *testing.T) {
		engines, engineTypes := mustCreateEngines(t)
		for _, e := range engines {
			defer e.Shutdown()
		}

		for i, e := range engines {
			timerEventTest := timerEventTest{e}

			t.Run(engineTypes[i], timerEventTest.boundaryDefinition)
		}
	})

	t.Run("boundary with timer", func(t *testing.T) {
		engines, engineTypes := mustCreateEngines(t)
		for _, e := range engines {
			defer e.Shutdown()
		}

		for i, e := range engines {
			timerEventTest := timerEventTest{e}

			t.Run(engineTypes[i], timerEventTest.boundaryWithTimer)
		}
	})

	t.Run("boundary non-interrupting", func(t *testing.T) {
		engines, engineTypes := mustCreateEngines(t)
		for _, e := range engines {
			defer e.Shutdown()
		}

		for i, e := range engines {
			timerEventTest := timerEventTest{e}

			t.Run(engineTypes[i], timerEventTest.boundaryNonInterrupting)
		}
	})

	t.Run("catch", func(t *testing.T) {
		engines, engineTypes := mustCreateEngines(t)
		for _, e := range engines {
			defer e.Shutdown()
		}

		for i, e := range engines {
			timerEventTest := timerEventTest{e}

			t.Run(engineTypes[i], timerEventTest.catch)
		}
	})

	t.Run("catch event definition", func(t *testing.T) {
		engines, engineTypes := mustCreateEngines(t)
		for _, e := range engines {
			defer e.Shutdown()
		}

		for i, e := range engines {
			timerEventTest := timerEventTest{e}

			t.Run(engineTypes[i], timerEventTest.catchDefinition)
		}
	})

	t.Run("catch with timer", func(t *testing.T) {
		engines, engineTypes := mustCreateEngines(t)
		for _, e := range engines {
			defer e.Shutdown()
		}

		for i, e := range engines {
			timerEventTest := timerEventTest{e}

			t.Run(engineTypes[i], timerEventTest.catchWithTimer)
		}
	})

	t.Run("start", func(t *testing.T) {
		engines, engineTypes := mustCreateEngines(t)
		for _, e := range engines {
			defer e.Shutdown()
		}

		for i, e := range engines {
			timerEventTest := timerEventTest{e}

			t.Run(engineTypes[i], timerEventTest.start)
		}
	})

	t.Run("start event definition", func(t *testing.T) {
		engines, engineTypes := mustCreateEngines(t)
		for _, e := range engines {
			defer e.Shutdown()
		}

		for i, e := range engines {
			timerEventTest := timerEventTest{e}

			t.Run(engineTypes[i], timerEventTest.startDefinition)
		}
	})
}
