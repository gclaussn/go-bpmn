package job

import (
	"context"

	"github.com/gclaussn/go-bpmn/cli/common"
	"github.com/gclaussn/go-bpmn/engine"
	"github.com/spf13/cobra"
)

func newCallProcessCmd(processVariables common.ProcessVariables, elementVariables common.ElementVariables) *cobra.Command {
	var (
		partition common.Partition

		calledProcess          engine.CalledProcess
		calledProcessTagMap    map[string]string
		calledProcessVariables = common.NewProcessVariables()
		completion             engine.JobCompletion

		cmd engine.CompleteJobCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "call-process",
		Short:       "Complete a job of type CALL_PROCESS",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			elementVariables, err := elementVariables.Variables()
			if err != nil {
				return err
			}

			processVariables, err := processVariables.Variables()
			if err != nil {
				return err
			}

			calledProcessVariables, err := calledProcessVariables.Variables()
			if err != nil {
				return err
			}

			calledProcess.Tags = common.Tags(calledProcessTagMap)
			calledProcess.Variables = calledProcessVariables

			completion.CalledProcess = &calledProcess

			e, workerId := common.GetEngineAndWorkerId(c)

			cmd.Partition = engine.Partition(partition)
			cmd.Completion = &completion
			cmd.ElementVariables = elementVariables
			cmd.ProcessVariables = processVariables
			cmd.WorkerId = workerId

			job, err := e.CompleteJob(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, job, jobTemplate)
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "Job partition")
	c.Flags().Int32VarP(&cmd.Id, "id", "i", 0, "Job ID")

	c.Flags().StringVar(&calledProcess.BpmnProcessId, "bpmn-process-id", "", "BPMN ID of the process to call")
	c.Flags().StringVar(&calledProcess.CorrelationKey, "correlation-key", "", "Optional key, used to correlate the child process instance with a business entity")
	c.Flags().StringToStringVar(&calledProcessTagMap, "tag", nil, "Tags to apply to the child process instance")
	c.Flags().Var(&calledProcessVariables.ValueMap, "variable", "Variables to set at child process instance scope\nValue, encoded as a string")
	c.Flags().Var(&calledProcessVariables.EncodingMap, "variable-encoding", "Value encoding - e.g. json")
	c.Flags().Var(&calledProcessVariables.EncryptedMap, "variable-encrypted", "Determines if a value is encrypted before it is stored")
	c.Flags().StringVar(&calledProcess.Version, "version", "", "Version of the process to call")

	flagCompleteVariables(&c, &elementVariables, &processVariables)

	formatter.Flag(&c)

	c.MarkFlagRequired("partition")
	c.MarkFlagRequired("id")

	return &c
}

func newEndMultiInstanceCmd(processVariables common.ProcessVariables, elementVariables common.ElementVariables) *cobra.Command {
	var (
		partition common.Partition

		cmd engine.CompleteJobCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "end-multi-instance",
		Short:       "Complete a job of type END_MULTI_INSTANCE",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			elementVariables, err := elementVariables.Variables()
			if err != nil {
				return err
			}

			processVariables, err := processVariables.Variables()
			if err != nil {
				return err
			}

			e, workerId := common.GetEngineAndWorkerId(c)

			cmd.Partition = engine.Partition(partition)
			cmd.ElementVariables = elementVariables
			cmd.ProcessVariables = processVariables
			cmd.WorkerId = workerId

			job, err := e.CompleteJob(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, job, jobTemplate)
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "Job partition")
	c.Flags().Int32VarP(&cmd.Id, "id", "i", 0, "Job ID")

	flagCompleteVariables(&c, &elementVariables, &processVariables)

	formatter.Flag(&c)

	c.MarkFlagRequired("partition")
	c.MarkFlagRequired("id")

	return &c
}

func newEvaluateExclusiveGatewayCmd(processVariables common.ProcessVariables, elementVariables common.ElementVariables) *cobra.Command {
	var (
		partition common.Partition

		completion engine.JobCompletion

		cmd engine.CompleteJobCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "evaluate-exclusive-gateway",
		Short:       "Complete a job of type EVALUATE_EXCLUSIVE_GATEWAY",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			elementVariables, err := elementVariables.Variables()
			if err != nil {
				return err
			}

			processVariables, err := processVariables.Variables()
			if err != nil {
				return err
			}

			e, workerId := common.GetEngineAndWorkerId(c)

			cmd.Partition = engine.Partition(partition)
			cmd.Completion = &completion
			cmd.ElementVariables = elementVariables
			cmd.ProcessVariables = processVariables
			cmd.WorkerId = workerId

			job, err := e.CompleteJob(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, job, jobTemplate)
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "Job partition")
	c.Flags().Int32VarP(&cmd.Id, "id", "i", 0, "Job ID")

	c.Flags().StringVar(&completion.ExclusiveGatewayDecision, "decision", "", "Evaluated BPMN element ID to continue with after the exclusive gateway")

	flagCompleteVariables(&c, &elementVariables, &processVariables)

	formatter.Flag(&c)

	c.MarkFlagRequired("partition")
	c.MarkFlagRequired("id")
	c.MarkFlagRequired("decision")

	return &c
}

func newEvaluateInclusiveGatewayCmd(processVariables common.ProcessVariables, elementVariables common.ElementVariables) *cobra.Command {
	var (
		partition common.Partition

		completion engine.JobCompletion

		cmd engine.CompleteJobCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "evaluate-inclusive-gateway",
		Short:       "Complete a job of type EVALUATE_INCLUSIVE_GATEWAY",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			elementVariables, err := elementVariables.Variables()
			if err != nil {
				return err
			}

			processVariables, err := processVariables.Variables()
			if err != nil {
				return err
			}

			e, workerId := common.GetEngineAndWorkerId(c)

			cmd.Partition = engine.Partition(partition)
			cmd.Completion = &completion
			cmd.ElementVariables = elementVariables
			cmd.ProcessVariables = processVariables
			cmd.WorkerId = workerId

			job, err := e.CompleteJob(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, job, jobTemplate)
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "Job partition")
	c.Flags().Int32VarP(&cmd.Id, "id", "i", 0, "Job ID")

	c.Flags().StringSliceVar(&completion.InclusiveGatewayDecision, "decision", nil, "Evaluated BPMN element IDs to continue with after the inclusive gateway")

	flagCompleteVariables(&c, &elementVariables, &processVariables)

	formatter.Flag(&c)

	c.MarkFlagRequired("partition")
	c.MarkFlagRequired("id")
	c.MarkFlagRequired("decision")

	return &c
}

func newExecuteCmd(processVariables common.ProcessVariables, elementVariables common.ElementVariables) *cobra.Command {
	var (
		partition common.Partition

		completion engine.JobCompletion

		cmd engine.CompleteJobCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "execute",
		Short:       "Complete a job of type EXECUTE",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			elementVariables, err := elementVariables.Variables()
			if err != nil {
				return err
			}

			processVariables, err := processVariables.Variables()
			if err != nil {
				return err
			}

			e, workerId := common.GetEngineAndWorkerId(c)

			cmd.Partition = engine.Partition(partition)
			cmd.Completion = &completion
			cmd.ElementVariables = elementVariables
			cmd.ProcessVariables = processVariables
			cmd.WorkerId = workerId

			job, err := e.CompleteJob(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, job, jobTemplate)
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "Job partition")
	c.Flags().Int32VarP(&cmd.Id, "id", "i", 0, "Job ID")

	c.Flags().StringVar(&completion.ErrorCode, "error-code", "", "Code of a BPMN error to trigger")
	c.Flags().StringVar(&completion.EscalationCode, "escalation-code", "", "Code of a BPMN escalation to trigger")

	flagCompleteVariables(&c, &elementVariables, &processVariables)

	formatter.Flag(&c)

	c.MarkFlagRequired("partition")
	c.MarkFlagRequired("id")

	return &c
}

func newPassVariablesCmd(processVariables common.ProcessVariables, elementVariables common.ElementVariables) *cobra.Command {
	var (
		partition common.Partition

		cmd engine.CompleteJobCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "pass-variables",
		Short:       "Complete a job of type PASS_VARIABLES",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			elementVariables, err := elementVariables.Variables()
			if err != nil {
				return err
			}

			processVariables, err := processVariables.Variables()
			if err != nil {
				return err
			}

			e, workerId := common.GetEngineAndWorkerId(c)

			cmd.Partition = engine.Partition(partition)
			cmd.ElementVariables = elementVariables
			cmd.ProcessVariables = processVariables
			cmd.WorkerId = workerId

			job, err := e.CompleteJob(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, job, jobTemplate)
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "Job partition")
	c.Flags().Int32VarP(&cmd.Id, "id", "i", 0, "Job ID")

	flagCompleteVariables(&c, &elementVariables, &processVariables)

	formatter.Flag(&c)

	c.MarkFlagRequired("partition")
	c.MarkFlagRequired("id")

	return &c
}

func newSetErrorCodeCmd(processVariables common.ProcessVariables, elementVariables common.ElementVariables) *cobra.Command {
	var (
		partition common.Partition

		completion engine.JobCompletion

		cmd engine.CompleteJobCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "set-error-code",
		Short:       "Complete a job of type SET_ERROR_CODE",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			elementVariables, err := elementVariables.Variables()
			if err != nil {
				return err
			}

			processVariables, err := processVariables.Variables()
			if err != nil {
				return err
			}

			e, workerId := common.GetEngineAndWorkerId(c)

			cmd.Partition = engine.Partition(partition)
			cmd.Completion = &completion
			cmd.ElementVariables = elementVariables
			cmd.ProcessVariables = processVariables
			cmd.WorkerId = workerId

			job, err := e.CompleteJob(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, job, jobTemplate)
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "Job partition")
	c.Flags().Int32VarP(&cmd.Id, "id", "i", 0, "Job ID")

	c.Flags().StringVar(&completion.ErrorCode, "code", "", "Code of a BPMN error to specify")

	flagCompleteVariables(&c, &elementVariables, &processVariables)

	formatter.Flag(&c)

	c.MarkFlagRequired("partition")
	c.MarkFlagRequired("id")
	c.MarkFlagRequired("code")

	return &c
}

func newSetEscalationCodeCmd(processVariables common.ProcessVariables, elementVariables common.ElementVariables) *cobra.Command {
	var (
		partition common.Partition

		completion engine.JobCompletion

		cmd engine.CompleteJobCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "set-escalation-code",
		Short:       "Complete a job of type SET_ESCALATION_CODE",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			elementVariables, err := elementVariables.Variables()
			if err != nil {
				return err
			}

			processVariables, err := processVariables.Variables()
			if err != nil {
				return err
			}

			e, workerId := common.GetEngineAndWorkerId(c)

			cmd.Partition = engine.Partition(partition)
			cmd.Completion = &completion
			cmd.ElementVariables = elementVariables
			cmd.ProcessVariables = processVariables
			cmd.WorkerId = workerId

			job, err := e.CompleteJob(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, job, jobTemplate)
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "Job partition")
	c.Flags().Int32VarP(&cmd.Id, "id", "i", 0, "Job ID")

	c.Flags().StringVar(&completion.EscalationCode, "code", "", "Code of a BPMN escalation to specify")

	flagCompleteVariables(&c, &elementVariables, &processVariables)

	formatter.Flag(&c)

	c.MarkFlagRequired("partition")
	c.MarkFlagRequired("id")
	c.MarkFlagRequired("code")

	return &c
}

func newSetMessageCorrelationKeyCmd(processVariables common.ProcessVariables, elementVariables common.ElementVariables) *cobra.Command {
	var (
		partition common.Partition

		completion engine.JobCompletion

		cmd engine.CompleteJobCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "set-message-correlation-key",
		Short:       "Complete a job of type SET_MESSAGE_CORRELATION_KEY",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			elementVariables, err := elementVariables.Variables()
			if err != nil {
				return err
			}

			processVariables, err := processVariables.Variables()
			if err != nil {
				return err
			}

			e, workerId := common.GetEngineAndWorkerId(c)

			cmd.Partition = engine.Partition(partition)
			cmd.Completion = &completion
			cmd.ElementVariables = elementVariables
			cmd.ProcessVariables = processVariables
			cmd.WorkerId = workerId

			job, err := e.CompleteJob(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, job, jobTemplate)
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "Job partition")
	c.Flags().Int32VarP(&cmd.Id, "id", "i", 0, "Job ID")

	c.Flags().StringVar(&completion.MessageCorrelationKey, "correlation-key", "", "Key, used to correlate a message subscription with a message")

	flagCompleteVariables(&c, &elementVariables, &processVariables)

	formatter.Flag(&c)

	c.MarkFlagRequired("partition")
	c.MarkFlagRequired("id")
	c.MarkFlagRequired("correlation-key")

	return &c
}

func newSetSignalNameCmd(processVariables common.ProcessVariables, elementVariables common.ElementVariables) *cobra.Command {
	var (
		partition common.Partition

		completion engine.JobCompletion

		cmd engine.CompleteJobCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "set-signal-name",
		Short:       "Complete a job of type SET_SIGNAL_NAME",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			elementVariables, err := elementVariables.Variables()
			if err != nil {
				return err
			}

			processVariables, err := processVariables.Variables()
			if err != nil {
				return err
			}

			e, workerId := common.GetEngineAndWorkerId(c)

			cmd.Partition = engine.Partition(partition)
			cmd.Completion = &completion
			cmd.ElementVariables = elementVariables
			cmd.ProcessVariables = processVariables
			cmd.WorkerId = workerId

			job, err := e.CompleteJob(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, job, jobTemplate)
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "Job partition")
	c.Flags().Int32VarP(&cmd.Id, "id", "i", 0, "Job ID")

	c.Flags().StringVar(&completion.SignalName, "name", "", "Name of the signal to send")

	flagCompleteVariables(&c, &elementVariables, &processVariables)

	formatter.Flag(&c)

	c.MarkFlagRequired("partition")
	c.MarkFlagRequired("id")
	c.MarkFlagRequired("name")

	return &c
}

func newSetTimerCmd(processVariables common.ProcessVariables, elementVariables common.ElementVariables) *cobra.Command {
	var (
		partition common.Partition

		completion engine.JobCompletion
		timer      common.Timer

		cmd engine.CompleteJobCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "set-timer",
		Short:       "Complete a job of type SET_TIMER",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			elementVariables, err := elementVariables.Variables()
			if err != nil {
				return err
			}

			processVariables, err := processVariables.Variables()
			if err != nil {
				return err
			}

			completion.Timer = timer.Timer()

			e, workerId := common.GetEngineAndWorkerId(c)

			cmd.Partition = engine.Partition(partition)
			cmd.Completion = &completion
			cmd.ElementVariables = elementVariables
			cmd.ProcessVariables = processVariables
			cmd.WorkerId = workerId

			job, err := e.CompleteJob(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, job, jobTemplate)
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "Job partition")
	c.Flags().Int32VarP(&cmd.Id, "id", "i", 0, "Job ID")

	c.Flags().Var(&timer.Time, "time", "A point in time, when the timer event is triggered")
	c.Flags().StringVar(&timer.TimeCycle, "time-cycle", "", "CRON expression that specifies a cyclic trigger")
	c.Flags().Var(&timer.TimeDuration, "time-duration", "Duration until the timer event is triggered")

	flagCompleteVariables(&c, &elementVariables, &processVariables)

	formatter.Flag(&c)

	c.MarkFlagRequired("partition")
	c.MarkFlagRequired("id")

	return &c
}

func newStartMultiInstanceCmd(processVariables common.ProcessVariables, elementVariables common.ElementVariables) *cobra.Command {
	var (
		partition common.Partition

		completion    engine.JobCompletion
		multiInstance engine.MultiInstance

		cmd engine.CompleteJobCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "start-multi-instance",
		Short:       "Complete a job of type START_MULTI_INSTANCE",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			elementVariables, err := elementVariables.Variables()
			if err != nil {
				return err
			}

			processVariables, err := processVariables.Variables()
			if err != nil {
				return err
			}

			completion.MultiInstance = &multiInstance

			e, workerId := common.GetEngineAndWorkerId(c)

			cmd.Partition = engine.Partition(partition)
			cmd.Completion = &completion
			cmd.ElementVariables = elementVariables
			cmd.ProcessVariables = processVariables
			cmd.WorkerId = workerId

			job, err := e.CompleteJob(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, job, jobTemplate)
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "Job partition")
	c.Flags().Int32VarP(&cmd.Id, "id", "i", 0, "Job ID")

	c.Flags().IntVar(&multiInstance.LoopCardinality, "loop-cardinality", 0, "Number of multi-instance activities to create")

	flagCompleteVariables(&c, &elementVariables, &processVariables)

	formatter.Flag(&c)

	c.MarkFlagRequired("partition")
	c.MarkFlagRequired("id")
	c.MarkFlagRequired("loop-cardinality")

	return &c
}

func newSubscribeMessageCmd(processVariables common.ProcessVariables, elementVariables common.ElementVariables) *cobra.Command {
	var (
		partition common.Partition

		completion engine.JobCompletion

		cmd engine.CompleteJobCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "subscribe-message",
		Short:       "Complete a job of type SUBSCRIBE_MESSAGE",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			elementVariables, err := elementVariables.Variables()
			if err != nil {
				return err
			}

			processVariables, err := processVariables.Variables()
			if err != nil {
				return err
			}

			e, workerId := common.GetEngineAndWorkerId(c)

			cmd.Partition = engine.Partition(partition)
			cmd.Completion = &completion
			cmd.ElementVariables = elementVariables
			cmd.ProcessVariables = processVariables
			cmd.WorkerId = workerId

			job, err := e.CompleteJob(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, job, jobTemplate)
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "Job partition")
	c.Flags().Int32VarP(&cmd.Id, "id", "i", 0, "Job ID")

	c.Flags().StringVar(&completion.MessageCorrelationKey, "correlation-key", "", "Key, used to correlate a message subscription with a message")
	c.Flags().StringVar(&completion.MessageName, "name", "", "Name of the message to subscribe to")

	flagCompleteVariables(&c, &elementVariables, &processVariables)

	formatter.Flag(&c)

	c.MarkFlagRequired("partition")
	c.MarkFlagRequired("id")
	c.MarkFlagRequired("correlation-key")
	c.MarkFlagRequired("name")

	return &c
}

func newSubscribeSignalCmd(processVariables common.ProcessVariables, elementVariables common.ElementVariables) *cobra.Command {
	var (
		partition common.Partition

		completion engine.JobCompletion

		cmd engine.CompleteJobCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "subscribe-signal",
		Short:       "Complete a job of type SUBSCRIBE_SIGNAL",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			elementVariables, err := elementVariables.Variables()
			if err != nil {
				return err
			}

			processVariables, err := processVariables.Variables()
			if err != nil {
				return err
			}

			e, workerId := common.GetEngineAndWorkerId(c)

			cmd.Partition = engine.Partition(partition)
			cmd.Completion = &completion
			cmd.ElementVariables = elementVariables
			cmd.ProcessVariables = processVariables
			cmd.WorkerId = workerId

			job, err := e.CompleteJob(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, job, jobTemplate)
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "Job partition")
	c.Flags().Int32VarP(&cmd.Id, "id", "i", 0, "Job ID")

	c.Flags().StringVar(&completion.SignalName, "name", "", "Name of the signal to subscribe to")

	flagCompleteVariables(&c, &elementVariables, &processVariables)

	formatter.Flag(&c)

	c.MarkFlagRequired("partition")
	c.MarkFlagRequired("id")
	c.MarkFlagRequired("name")

	return &c
}

func flagCompleteVariables(cmd *cobra.Command, elementVariables *common.ElementVariables, processVariables *common.ProcessVariables) {
	cmd.Flags().Var(&elementVariables.ValueMap, "ev", "Variable to set or delete at element instance scope\nValue, encoded as a string")
	cmd.Flags().Var(&elementVariables.BpmnElementIdMap, "ev-bpmn-element-id", "BPMN element ID to determine a variable's scope")
	cmd.Flags().Var(&elementVariables.EncodingMap, "ev-encoding", "Value encoding - e.g. json")
	cmd.Flags().Var(&elementVariables.EncryptedMap, "ev-encrypted", "Determines if a value is encrypted before it is stored")

	cmd.Flags().Var(&processVariables.ValueMap, "pv", "Variable to set or delete at process instance scope\nValue, encoded as a string")
	cmd.Flags().Var(&processVariables.EncodingMap, "pv-encoding", "Value encoding - e.g. json")
	cmd.Flags().Var(&processVariables.EncryptedMap, "pv-encrypted", "Determines if a value is encrypted before it is stored")
}
