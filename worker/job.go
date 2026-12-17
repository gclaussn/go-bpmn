package worker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gclaussn/go-bpmn/engine"
)

// NewJobError creates a job error with a retry limit of 0 and no retry timer.
// When a job error is returned from a job handler, the job is completed with an error.
//
// Since retry limit is 0, a job completion will cause an incident.
func NewJobError(err error) error {
	return jobError{err: err}
}

// NewJobErrorWithRetry creates a job error with a retry limit and no retry timer.
// When a job error is returned from a job handler, the job is completed with an error.
//
// Since there is no retry timer, a retry job becomes immediately due.
func NewJobErrorWithRetry(err error, retryLimit int) error {
	return jobError{
		err:        err,
		retryLimit: retryLimit,
	}
}

// NewJobErrorWithRetryTimer creates a job error with a retry limit and a retry timer.
// When a job error is returned from a job handler, the job is completed with an error.
func NewJobErrorWithRetryTimer(err error, retryLimit int, retryTimer engine.ISO8601Duration) error {
	return jobError{
		err:        err,
		retryLimit: retryLimit,
		retryTimer: retryTimer,
	}
}

func newJobExecutor(w *Worker) *jobExecutor {
	tickerCtx, tickerCancel := context.WithCancel(context.Background())

	return &jobExecutor{
		w: w,

		tickerCtx:    tickerCtx,
		tickerCancel: tickerCancel,
		ticker:       time.NewTicker(w.options.JobExecutorInterval),

		locked: make(chan uint64),
	}
}

// JobMux is a multiplexer to register job handlers for BPMN elements of a process.
// During job execution, a worker matches a job's BPMN element ID against the registered handlers.
// A matched handler is called in the context of a locked job.
type JobMux map[string]func(*JobContext) (*engine.JobCompletion, error)

// CallProcess calls a sub (child) process.
//
// Applicable for BPMN elements of type call activity.
func (m JobMux) CallProcess(bpmnElementId string, jobHandler func(jc *JobContext) (CalledProcess, error)) {
	m[bpmnElementId] = func(jc *JobContext) (*engine.JobCompletion, error) {
		if err := ensureJobType(jc.Job.Type, engine.JobCallProcess); err != nil {
			return nil, err
		}

		calledProcess, err := jobHandler(jc)
		if err != nil {
			return nil, err
		}

		variables, err := jc.w.encodeProcessVariables(calledProcess.Variables.variables)
		if err != nil {
			return nil, err
		}

		return &engine.JobCompletion{
			CalledProcess: &engine.CalledProcess{
				BpmnProcessId:  calledProcess.BpmnProcessId,
				CorrelationKey: calledProcess.CorrelationKey,
				Tags:           calledProcess.Tags,
				Variables:      variables,
				Version:        calledProcess.Version,
			},
		}, nil
	}
}

// EndMultiInstance ends a multi-instance and allows to aggregate result variables.
//
// Applicable for multi-instance tasks, sub-processes and call activities.
func (m JobMux) EndMultiInstance(bpmnElementId string, jobHandler func(jc *JobContext) error) {
	m[bpmnElementId+":endMultiInstance"] = func(jc *JobContext) (*engine.JobCompletion, error) {
		if err := ensureJobType(jc.Job.Type, engine.JobEndMultiInstance); err != nil {
			return nil, err
		}

		if err := jobHandler(jc); err != nil {
			return nil, err
		}

		return nil, nil
	}
}

// EvaluateExclusiveGateway evaluates a BPMN element ID to continue with after an exclusive gateway.
//
// Applicable for BPMN elements of type exclusive gateway.
func (m JobMux) EvaluateExclusiveGateway(bpmnElementId string, jobHandler func(jc *JobContext) (string, error)) {
	m[bpmnElementId] = func(jc *JobContext) (*engine.JobCompletion, error) {
		if err := ensureJobType(jc.Job.Type, engine.JobEvaluateExclusiveGateway); err != nil {
			return nil, err
		}

		bpmnElementId, err := jobHandler(jc)
		if err != nil {
			return nil, err
		}

		return &engine.JobCompletion{
			ExclusiveGatewayDecision: bpmnElementId,
		}, nil
	}
}

// EvaluateInclusiveGateway evaluates BPMN element IDs to continue with after an inclusive gateway.
//
// Applicable for BPMN elements of type inclusive gateway.
func (m JobMux) EvaluateInclusiveGateway(bpmnElementId string, jobHandler func(jc *JobContext) ([]string, error)) {
	m[bpmnElementId] = func(jc *JobContext) (*engine.JobCompletion, error) {
		if err := ensureJobType(jc.Job.Type, engine.JobEvaluateInclusiveGateway); err != nil {
			return nil, err
		}

		bpmnElementIds, err := jobHandler(jc)
		if err != nil {
			return nil, err
		}

		return &engine.JobCompletion{
			InclusiveGatewayDecision: bpmnElementIds,
		}, nil
	}
}

// Execute executes a BPMN element.
//
// Applicable for BPMN element types:
//   - business rule task
//   - script task
//   - send task
//   - service task
//   - message end event
//   - message throw event
func (m JobMux) Execute(bpmnElementId string, jobHandler func(jc *JobContext) error) {
	m[bpmnElementId] = func(jc *JobContext) (*engine.JobCompletion, error) {
		if err := ensureJobType(jc.Job.Type, engine.JobExecute); err != nil {
			return nil, err
		}

		if err := jobHandler(jc); err != nil {
			return nil, err
		}

		return nil, nil
	}
}

// ExecuteAny handles jobs of any type. The job handler function allows to return a job-specific completion.
func (m JobMux) ExecuteAny(bpmnElementId string, jobHandler func(jc *JobContext) (*engine.JobCompletion, error)) {
	m[bpmnElementId] = func(jc *JobContext) (*engine.JobCompletion, error) {
		return jobHandler(jc)
	}
}

// PassVariables passes variables from a sub (child) process instance to a parent process instance.
//
// Applicable for BPMN elements of type call activity.
func (m JobMux) PassVariables(bpmnElementId string, jobHandler func(jc *JobContext, subProcessInstance engine.ProcessInstance) error) {
	m[bpmnElementId+":passVariables"] = func(jc *JobContext) (*engine.JobCompletion, error) {
		if err := ensureJobType(jc.Job.Type, engine.JobPassVariables); err != nil {
			return nil, err
		}

		query := jc.w.e.CreateQuery()

		elementInstances, err := query.QueryElementInstances(jc.ctx, engine.ElementInstanceCriteria{
			Partition: jc.Job.Partition,
			ParentId:  jc.Job.ElementInstanceId,
		})
		if err != nil {
			return nil, err
		}

		if len(elementInstances) == 0 {
			return nil, errors.New("failed to find sub element instance")
		}

		processInstances, err := query.QueryProcessInstances(jc.ctx, engine.ProcessInstanceCriteria{
			Partition: elementInstances[0].Partition,
			Id:        elementInstances[0].ProcessInstanceId,
		})
		if err != nil {
			return nil, err
		}

		if len(processInstances) == 0 {
			return nil, errors.New("failed to find sub process instance")
		}

		if err := jobHandler(jc, processInstances[0]); err != nil {
			return nil, err
		}

		return nil, nil
	}
}

// SetErrorCode sets a BPMN error code to be catched or thrown.
//
// Applicable for BPMN element types:
//   - error boundary event
//   - error end event
func (m JobMux) SetErrorCode(bpmnElementId string, jobHandler func(jc *JobContext) (string, error)) {
	m[bpmnElementId] = func(jc *JobContext) (*engine.JobCompletion, error) {
		if err := ensureJobType(jc.Job.Type, engine.JobSetErrorCode); err != nil {
			return nil, err
		}

		errorCode, err := jobHandler(jc)
		if err != nil {
			return nil, err
		}

		return &engine.JobCompletion{
			ErrorCode: errorCode,
		}, nil
	}
}

// SetEscalationCode sets a BPMN escalation code to be catched or thrown.
//
// Applicable for BPMN element types:
//   - escalation end event
//   - escalation boundary event
//   - escalation throw event
func (m JobMux) SetEscalationCode(bpmnElementId string, jobHandler func(jc *JobContext) (string, error)) {
	m[bpmnElementId] = func(jc *JobContext) (*engine.JobCompletion, error) {
		if err := ensureJobType(jc.Job.Type, engine.JobSetEscalationCode); err != nil {
			return nil, err
		}

		esclationCode, err := jobHandler(jc)
		if err != nil {
			return nil, err
		}

		return &engine.JobCompletion{
			EscalationCode: esclationCode,
		}, nil
	}
}

// SetMessageCorrelationKey sets a message correlation key, needed to subscribe to a message or correlate a buffered message.
//
// Applicable for BPMN element types:
//   - message boundary event
//   - message catch event
//   - receive task
func (m JobMux) SetMessageCorrelationKey(bpmnElementId string, jobHandler func(jc *JobContext) (string, error)) {
	m[bpmnElementId] = func(jc *JobContext) (*engine.JobCompletion, error) {
		if err := ensureJobType(jc.Job.Type, engine.JobSetMessageCorrelationKey); err != nil {
			return nil, err
		}

		messageCorrelationKey, err := jobHandler(jc)
		if err != nil {
			return nil, err
		}

		return &engine.JobCompletion{
			MessageCorrelationKey: messageCorrelationKey,
		}, nil
	}
}

// SetSignalName sets the name of a signal, which is sent when the event is triggered.
//
// Applicable for BPMN element types:
//   - signal end event
//   - signal throw event
func (m JobMux) SetSignalName(bpmnElementId string, jobHandler func(jc *JobContext) (string, error)) {
	m[bpmnElementId] = func(jc *JobContext) (*engine.JobCompletion, error) {
		if err := ensureJobType(jc.Job.Type, engine.JobSetSignalName); err != nil {
			return nil, err
		}

		signalName, err := jobHandler(jc)
		if err != nil {
			return nil, err
		}

		return &engine.JobCompletion{
			SignalName: signalName,
		}, nil
	}
}

// SetTimer sets a timer to wait for.
//
// Applicable for BPMN element types:
//   - timer boundary event
//   - timer catch event
func (m JobMux) SetTimer(bpmnElementId string, jobHandler func(jc *JobContext) (engine.Timer, error)) {
	m[bpmnElementId] = func(jc *JobContext) (*engine.JobCompletion, error) {
		if err := ensureJobType(jc.Job.Type, engine.JobSetTimer); err != nil {
			return nil, err
		}

		timer, err := jobHandler(jc)
		if err != nil {
			return nil, err
		}

		return &engine.JobCompletion{
			Timer: timer,
		}, nil
	}
}

// StartMultiInstance starts a multi-instance.
//
// Applicable for multi instance tasks, sub-processes and call activities.
func (m JobMux) StartMultiInstance(bpmnElementId string, jobHandler func(jc *JobContext) (engine.MultiInstance, error)) {
	m[bpmnElementId+":startMultiInstance"] = func(jc *JobContext) (*engine.JobCompletion, error) {
		if err := ensureJobType(jc.Job.Type, engine.JobStartMultiInstance); err != nil {
			return nil, err
		}

		multiInstance, err := jobHandler(jc)
		if err != nil {
			return nil, err
		}

		return &engine.JobCompletion{
			MultiInstance: &multiInstance,
		}, nil
	}
}

// SubscribeMessage subscribes to a message or correlates a buffered message.
//
// A job handler function must return message name and correlation key.
//
// Applicable for BPMN element types:
//   - message boundary event
//   - message catch event
//   - receive task
func (m JobMux) SubscribeMessage(bpmnElementId string, jobHandler func(jc *JobContext) (string, string, error)) {
	m[bpmnElementId] = func(jc *JobContext) (*engine.JobCompletion, error) {
		if err := ensureJobType(jc.Job.Type, engine.JobSubscribeMessage); err != nil {
			return nil, err
		}

		messageName, messageCorrelationKey, err := jobHandler(jc)
		if err != nil {
			return nil, err
		}

		return &engine.JobCompletion{
			MessageName:           messageName,
			MessageCorrelationKey: messageCorrelationKey,
		}, nil
	}
}

// SubscribeSignal subscribes to a signal.
//
// A job handler function must return a signal name.
//
// Applicable for BPMN element types:
//   - signal boundary event
//   - signal catch event
func (m JobMux) SubscribeSignal(bpmnElementId string, jobHandler func(jc *JobContext) (string, error)) {
	m[bpmnElementId] = func(jc *JobContext) (*engine.JobCompletion, error) {
		if err := ensureJobType(jc.Job.Type, engine.JobSubscribeSignal); err != nil {
			return nil, err
		}

		signalName, err := jobHandler(jc)
		if err != nil {
			return nil, err
		}

		return &engine.JobCompletion{
			SignalName: signalName,
		}, nil
	}
}

// JobContext represents the execution context of a locked [engine.Job].
type JobContext struct {
	Job     engine.LockedJob // The locked job.
	Process engine.Process   // The related BPMN process.
	Element engine.Element   // The releated BPMN element.

	w   *Worker
	ctx context.Context

	processVariables ProcessVariables
	elementVariables ElementVariables
}

// Context returns the execution's context.
func (jc *JobContext) Context() context.Context {
	return jc.ctx
}

// ElementVariables gets variables of a job's element instance as well as direct and indirect parent element instances.
//
// names defines which variables to get. If empty, all variables are returned.
func (jc *JobContext) ElementVariables(names ...string) (ElementVariables, error) {
	elementVariables, err := jc.w.e.GetElementVariables(jc.ctx, engine.GetElementVariablesCmd{
		Partition:         jc.Job.Partition,
		ElementInstanceId: jc.Job.ElementInstanceId,

		Names: names,
	})
	if err != nil {
		return ElementVariables{}, err
	}

	variables := make([]ElementVariable, len(elementVariables))
	for i, variable := range elementVariables {
		variables[i] = ElementVariable{
			BpmnElementId: variable.BpmnElementId,
			Encoding:      variable.Data.Encoding,
			IsEncrypted:   variable.Data.IsEncrypted,
			IsEncoded:     true,
			Name:          variable.Name,
			Value:         variable.Data.Value,
		}
	}

	return ElementVariables{
		bpmnElementId: jc.Job.BpmnElementId,
		variables:     variables,
	}, nil
}

// Engine returns the worker's engine.
func (jc *JobContext) Engine() engine.Engine {
	return jc.w.e
}

// ProcessVariables gets variables of a job's process instance.
//
// names defines which variables to get. If empty, all variables are returned.
func (jc *JobContext) ProcessVariables(names ...string) (ProcessVariables, error) {
	processVariables, err := jc.w.e.GetProcessVariables(jc.ctx, engine.GetProcessVariablesCmd{
		Partition:         jc.Job.Partition,
		ProcessInstanceId: jc.Job.ProcessInstanceId,

		Names: names,
	})
	if err != nil {
		return ProcessVariables{}, err
	}

	variables := make([]ProcessVariable, len(processVariables))
	for i, variable := range processVariables {
		variables[i] = ProcessVariable{
			Encoding:    variable.Data.Encoding,
			IsEncrypted: variable.Data.IsEncrypted,
			IsEncoded:   true,
			Name:        variable.Name,
			Value:       variable.Data.Value,
		}
	}

	return ProcessVariables{variables: variables}, nil
}

// SetElementVariables sets element variables, which are applied when the related job is completed.
//
// Element variables set or delete variables at element instance scope.
func (jc *JobContext) SetElementVariables(elementVariables ElementVariables) {
	jc.elementVariables = elementVariables
}

// SetProcessVariables sets process variables, which are applied when the related job is completed.
//
// Process variables set or delete variables at process instance scope.
func (jc *JobContext) SetProcessVariables(processVariables ProcessVariables) {
	jc.processVariables = processVariables
}

// SubProcessVariables gets process variables of a sub (child) process instance.
//
// names defines which variables to get. If empty, all variables are returned.
func (jc *JobContext) SubProcessVariables(subProcessInstance engine.ProcessInstance, names ...string) (ProcessVariables, error) {
	processVariables, err := jc.w.e.GetProcessVariables(jc.ctx, engine.GetProcessVariablesCmd{
		Partition:         subProcessInstance.Partition,
		ProcessInstanceId: subProcessInstance.Id,

		Names: names,
	})
	if err != nil {
		return ProcessVariables{}, err
	}

	variables := make([]ProcessVariable, len(processVariables))
	for i, variable := range processVariables {
		variables[i] = ProcessVariable{
			Encoding:    variable.Data.Encoding,
			IsEncrypted: variable.Data.IsEncrypted,
			IsEncoded:   true,
			Name:        variable.Name,
			Value:       variable.Data.Value,
		}
	}

	return ProcessVariables{variables: variables}, nil
}

// CalledProcess defines the creation of a child process instance.
type CalledProcess struct {
	// BPMN ID of the process to call.
	BpmnProcessId string
	// Optional key, used to correlate the child process instance with a business entity.
	CorrelationKey string
	// Tags to apply to the child process instance.
	Tags []engine.Tag
	// Variables to set at child process instance scope.
	Variables ProcessVariables
	// Version of the process to call.
	Version string
}

type jobError struct {
	err        error
	retryLimit int
	retryTimer engine.ISO8601Duration
}

func (e jobError) Error() string {
	if e.err != nil {
		return e.err.Error()
	} else {
		return ""
	}
}

func (e jobError) Unwrap() error {
	return e.err
}

type jobExecutor struct {
	w *Worker

	tickerCtx    context.Context
	tickerCancel context.CancelFunc
	ticker       *time.Ticker

	locked chan uint64 // used to communicate the number of locked jobs between goroutine and stop
}

// execute starts the job execution.
//
// execute must be called exactly once.
func (e *jobExecutor) execute() {
	go func(w *Worker) {
		processIds := make([]int32, len(w.processHandles))

		i := 0
		for processId := range w.processHandles {
			processIds[i] = processId
			i++
		}

		lockJobsCmd := engine.LockJobsCmd{
			Limit:      w.options.JobExecutorLimit,
			ProcessIds: processIds,
			WorkerId:   w.id,
		}

		onLockFailure := w.options.OnJobLockFailure
		onExecutionFailure := w.options.OnJobExecutionFailure

		var (
			lockedJobs []engine.LockedJob
			err        error

			failed uint64
		)
		for {
			select {
			case <-e.ticker.C:
				lockedJobs, err = w.e.LockJobs(e.tickerCtx, lockJobsCmd)
				if err != nil && onLockFailure != nil {
					onLockFailure(err)
				}
			case <-e.tickerCtx.Done():
				e.locked <- failed
				return
			}

			for i, lockedJob := range lockedJobs {
				select {
				case <-e.tickerCtx.Done():
					e.locked <- uint64(len(lockedJobs)-i) + failed
					return
				default:
					_, err := w.ExecuteJob(e.tickerCtx, lockedJobs[i])
					if err != nil {
						failed++

						if onExecutionFailure != nil {
							onExecutionFailure(lockedJob, err)
						}
					}
				}
			}
		}
	}(e.w)
}

// stop ends the job execution and unlocks jobs.
// An unlock is be performed, if at least one job failed, or was not executed due to stopping.
//
// stop must be called exactly once.
func (e *jobExecutor) stop(ctx context.Context) (int, error) {
	e.ticker.Stop()
	e.tickerCancel()

	locked := <-e.locked
	close(e.locked)

	if locked == 0 {
		return 0, nil
	}

	return e.w.e.UnlockJobs(ctx, engine.UnlockJobsCmd{WorkerId: e.w.id})
}

func ensureJobType(actual engine.JobType, expected engine.JobType) error {
	if actual != expected {
		return fmt.Errorf("expected job type %s, but got %s", expected, actual)
	}
	return nil
}
