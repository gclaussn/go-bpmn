package process

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/gclaussn/go-bpmn/cli/common"
	"github.com/gclaussn/go-bpmn/engine"
	"github.com/spf13/cobra"
)

//go:embed process.tpl
var processTemplate string

const (
	allColumns     = "id,bpmnCollaborationId,bpmnParticipantId,bpmnParticipantName,bpmnProcessId,createdAt,createdBy,parallelism,tagCount,version"
	defaultColumns = "id,bpmnProcessId,version,createdAt,createdBy,tagCount"
)

func NewCmd() *cobra.Command {
	c := cobra.Command{
		Use:   "process",
		Short: "Manage and query processes",
		RunE:  common.Help,
	}

	c.AddCommand(
		newCreateCmd(),
		newGetBpmnXmlCmd(),
		newQueryCmd(),
	)

	return &c
}

func newCreateCmd() *cobra.Command {
	var (
		bpmnFileName    string
		errorMap        = make(errorMap)
		escalationMap   = make(escalationMap)
		messageMap      = make(messageMap)
		signalMap       = make(signalMap)
		tagMap          = make(common.TagMap)
		timeMap         = make(timeMap)
		timeCycleMap    = make(timeCycleMap)
		timeDurationMap = make(timeDurationMap)

		cmd engine.CreateProcessCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "create",
		Short:       "Create a process",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			bpmnFile, err := os.Open(bpmnFileName)
			if err != nil {
				return fmt.Errorf("failed to open BPMN file %s: %v", bpmnFileName, err)
			}

			defer bpmnFile.Close()

			bpmnXml, err := io.ReadAll(bpmnFile)
			if err != nil {
				return fmt.Errorf("failed to read BPMN file %s: %v", bpmnFileName, err)
			}

			timers := slices.Concat(timeMap.Timers(), timeCycleMap.Timers(), timeDurationMap.Timers())

			slices.SortFunc(timers, func(a engine.TimerDefinition, b engine.TimerDefinition) int {
				return strings.Compare(a.BpmnElementId, b.BpmnElementId)
			})

			tags := make([]engine.Tag, 0, len(tagMap))
			for name, value := range tagMap {
				tags = append(tags, engine.Tag{
					Name:  name,
					Value: value,
				})
			}

			slices.SortFunc(tags, func(a engine.Tag, b engine.Tag) int {
				return strings.Compare(a.Name, b.Name)
			})

			e, workerId := common.GetEngineAndWorkerId(c)

			cmd.BpmnXml = string(bpmnXml)
			cmd.Errors = errorMap.Errors()
			cmd.Escalations = escalationMap.Escalations()
			cmd.Messages = messageMap.Messages()
			cmd.Signals = signalMap.Signals()
			cmd.Tags = tagMap.Tags()
			cmd.Timers = timers
			cmd.WorkerId = workerId

			process, err := e.CreateProcess(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, process, processTemplate)
		},
	}

	c.Flags().StringVar(&bpmnFileName, "bpmn-file", "", "Path to a BPMN XML file")

	c.Flags().StringVar(&cmd.BpmnProcessId, "bpmn-process-id", "", "ID of the process element within the BPMN XML")
	c.Flags().Var(&errorMap, "error", "Error event definition")
	c.Flags().Var(&escalationMap, "escalation", "Escalation event definition")
	c.Flags().Var(&messageMap, "message", "Message event definition")
	c.Flags().IntVar(&cmd.Parallelism, "parallelism", 0, "Maximum number of parallel process instances being executed")
	c.Flags().Var(&signalMap, "signal", "Signal event definition")
	c.Flags().VarP(&tagMap, "tag", "t", "Tags")
	c.Flags().Var(&timeMap, "time", "A point in time, when the timer event is triggered")
	c.Flags().Var(&timeCycleMap, "time-cycle", "CRON expression that specifies a cyclic timer event")
	c.Flags().Var(&timeDurationMap, "time-duration", "Duration until the timer event is triggered")
	c.Flags().StringVar(&cmd.Version, "version", "", "Any process version")

	formatter.Flag(&c)

	c.MarkFlagRequired("bpmn-process-id")
	c.MarkFlagRequired("bpmn-xml-file")
	c.MarkFlagRequired("version")

	c.MarkFlagFilename("bpmn-file", ".bpmn", ".bpmn20.xml", ".xml")

	return &c
}

func newGetBpmnXmlCmd() *cobra.Command {
	var cmd engine.GetBpmnXmlCmd

	c := cobra.Command{
		Use:         "get-bpmn-xml",
		Short:       "Get BPMN XML",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			bpmnXml, err := common.GetEngine(c).GetBpmnXml(context.Background(), cmd)
			if err != nil {
				return err
			}

			c.Print(bpmnXml)
			return nil
		},
	}

	c.Flags().Int32VarP(&cmd.ProcessId, "id", "i", 0, "Process ID")

	c.MarkFlagRequired("id")

	return &c
}

func newQueryCmd() *cobra.Command {
	var (
		tagMap = make(common.TagMap)

		criteria engine.ProcessCriteria
		options  engine.QueryOptions
	)

	formatter := common.NewTableFormatter(allColumns, defaultColumns)

	c := cobra.Command{
		Use:         "query",
		Short:       "Query processes",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			criteria.Tags = tagMap.Tags()

			q := common.GetEngine(c).CreateQuery()
			q.SetOptions(options)

			results, err := q.QueryProcesses(context.Background(), criteria)
			if err != nil {
				return err
			}

			if ok, err := formatter.Format(c, results, common.Rows(results)); ok || err != nil {
				return err
			}

			table := common.NewTable(allColumns)

			for _, result := range results {
				table.AddRow([]string{
					common.FormatId(result.Id),

					result.BpmnCollaborationId,
					result.BpmnParticipantId,
					result.BpmnParticipantName,
					result.BpmnProcessId,
					common.FormatTime(result.CreatedAt),
					result.CreatedBy,
					strconv.Itoa(result.Parallelism),
					strconv.Itoa(len(result.Tags)),
					result.Version,
				})
			}

			table.Format(c, formatter.SelectedColumns())
			return nil
		},
	}

	c.Flags().Int32VarP(&criteria.Id, "id", "i", 0, "Process filter")

	c.Flags().VarP(&tagMap, "tag", "t", "Tags, a process must have, to be included")

	common.FlagQueryOptions(&c, &options)

	formatter.Flag(&c)

	return &c
}

// errorMap is a flag value for a mapping between BPMN element ID and error code.
type errorMap map[string]string

func (v errorMap) Set(s string) error {
	split := strings.SplitN(s, "=", 2)
	if len(split) == 2 {
		v[split[0]] = split[1]
	} else {
		v[split[0]] = ""
	}
	return nil
}

func (v errorMap) String() string {
	return "" // no default in usage
}

func (v errorMap) Errors() []engine.ErrorDefinition {
	errors := make([]engine.ErrorDefinition, 0, len(v))
	for bpmnElementId, errorCode := range v {
		errors = append(errors, engine.ErrorDefinition{
			BpmnElementId: bpmnElementId,
			ErrorCode:     errorCode,
		})
	}

	slices.SortFunc(errors, func(a engine.ErrorDefinition, b engine.ErrorDefinition) int {
		return strings.Compare(a.BpmnElementId, b.BpmnElementId)
	})

	return errors
}

func (v errorMap) Type() string {
	return "bpmnElementId=errorCode"
}

// escalationMap is a flag value for a mapping between BPMN element ID and escalation code.
type escalationMap map[string]string

func (v escalationMap) Set(s string) error {
	split := strings.SplitN(s, "=", 2)
	if len(split) == 2 {
		v[split[0]] = split[1]
	} else {
		v[split[0]] = ""
	}
	return nil
}

func (v escalationMap) String() string {
	return "" // no default in usage
}

func (v escalationMap) Escalations() []engine.EscalationDefinition {
	escalations := make([]engine.EscalationDefinition, 0, len(v))
	for bpmnElementId, escalationCode := range v {
		escalations = append(escalations, engine.EscalationDefinition{
			BpmnElementId:  bpmnElementId,
			EscalationCode: escalationCode,
		})
	}

	slices.SortFunc(escalations, func(a engine.EscalationDefinition, b engine.EscalationDefinition) int {
		return strings.Compare(a.BpmnElementId, b.BpmnElementId)
	})

	return escalations
}

func (v escalationMap) Type() string {
	return "bpmnElementId=escalationCode"
}

// messageMap is a flag value for a mapping between BPMN element ID and message name.
type messageMap map[string]string

func (v messageMap) Set(s string) error {
	split := strings.SplitN(s, "=", 2)
	if len(split) != 2 {
		return fmt.Errorf("BPMN element ID %s: message name is not set", split[0])
	}

	v[split[0]] = split[1]
	return nil
}

func (v messageMap) String() string {
	return "" // no default in usage
}

func (v messageMap) Messages() []engine.MessageDefinition {
	messages := make([]engine.MessageDefinition, 0, len(v))
	for bpmnElementId, messageName := range v {
		messages = append(messages, engine.MessageDefinition{
			BpmnElementId: bpmnElementId,
			MessageName:   messageName,
		})
	}

	slices.SortFunc(messages, func(a engine.MessageDefinition, b engine.MessageDefinition) int {
		return strings.Compare(a.BpmnElementId, b.BpmnElementId)
	})

	return messages
}

func (v messageMap) Type() string {
	return "bpmnElementId=messageName"
}

// signalMap is a flag value for a mapping between BPMN element ID and signal name.
type signalMap map[string]string

func (v signalMap) Set(s string) error {
	split := strings.SplitN(s, "=", 2)
	if len(split) != 2 {
		return fmt.Errorf("BPMN element ID %s: signal name is not set", split[0])
	}

	v[split[0]] = split[1]
	return nil
}

func (v signalMap) String() string {
	return "" // no default in usage
}

func (v signalMap) Signals() []engine.SignalDefinition {
	signals := make([]engine.SignalDefinition, 0, len(v))
	for bpmnElementId, signalName := range v {
		signals = append(signals, engine.SignalDefinition{
			BpmnElementId: bpmnElementId,
			SignalName:    signalName,
		})
	}

	slices.SortFunc(signals, func(a engine.SignalDefinition, b engine.SignalDefinition) int {
		return strings.Compare(a.BpmnElementId, b.BpmnElementId)
	})

	return signals
}

func (v signalMap) Type() string {
	return "bpmnElementId=signalName"
}

// timeMap is a flag value for a mapping between BPMN element ID and [common.Time].
type timeMap map[string]common.Time

func (v timeMap) Set(s string) error {
	split := strings.SplitN(s, "=", 2)
	if len(split) != 2 {
		return fmt.Errorf("BPMN element ID %s: time is not set", split[0])
	}

	var value common.Time
	if err := value.Set(split[1]); err != nil {
		return fmt.Errorf("BPMN element ID %s: %v", split[0], err)
	}

	v[split[0]] = value
	return nil
}

func (v timeMap) String() string {
	return "" // no default in usage
}

func (v timeMap) Timers() []engine.TimerDefinition {
	timers := make([]engine.TimerDefinition, 0, len(v))
	for bpmnElementId, value := range v {
		timers = append(timers, engine.TimerDefinition{
			BpmnElementId: bpmnElementId,
			Timer:         engine.Timer{Time: value.Time()},
		})
	}

	return timers
}

func (v timeMap) Type() string {
	return "bpmnElementId=time"
}

// timeCycleMap is a flag value for a mapping between BPMN element ID and time cycle.
type timeCycleMap map[string]string

func (v timeCycleMap) Set(s string) error {
	split := strings.SplitN(s, "=", 2)
	if len(split) != 2 {
		return fmt.Errorf("BPMN element ID %s: time cycle is not set", split[0])
	}

	v[split[0]] = split[1]
	return nil
}

func (v timeCycleMap) String() string {
	return "" // no default in usage
}

func (v timeCycleMap) Timers() []engine.TimerDefinition {
	timers := make([]engine.TimerDefinition, 0, len(v))
	for bpmnElementId, v := range v {
		timers = append(timers, engine.TimerDefinition{
			BpmnElementId: bpmnElementId,
			Timer:         engine.Timer{TimeCycle: v},
		})
	}

	return timers
}

func (v timeCycleMap) Type() string {
	return "bpmnElementId=timeCycle"
}

// timeDurationMap is a flag value for a mapping between BPMN element ID and [common.ISO8601Duration].
type timeDurationMap map[string]common.ISO8601Duration

func (v timeDurationMap) Set(s string) error {
	split := strings.SplitN(s, "=", 2)
	if len(split) != 2 {
		return fmt.Errorf("BPMN element ID %s: time duration is not set", split[0])
	}

	var value common.ISO8601Duration
	if err := value.Set(split[1]); err != nil {
		return fmt.Errorf("BPMN element ID %s: %v", split[0], err)
	}

	v[split[0]] = value
	return nil
}

func (v timeDurationMap) String() string {
	return "" // no default in usage
}

func (v timeDurationMap) Timers() []engine.TimerDefinition {
	timers := make([]engine.TimerDefinition, 0, len(v))
	for bpmnElementId, value := range v {
		timers = append(timers, engine.TimerDefinition{
			BpmnElementId: bpmnElementId,
			Timer:         engine.Timer{TimeDuration: engine.ISO8601Duration(value)},
		})
	}

	return timers
}

func (v timeDurationMap) Type() string {
	return "bpmnElementId=iso8601Duration"
}
