package user_task

import (
	"context"
	_ "embed"
	"strconv"

	"github.com/gclaussn/go-bpmn/cli/common"
	"github.com/gclaussn/go-bpmn/engine"
	"github.com/spf13/cobra"
)

//go:embed user_task.tpl
var userTaskTemplate string

const (
	allColumns     = "partition,id,revision,elementId,elementInstanceId,processId,processInstanceId,bpmnElementId,correlationKey,createdAt,createdBy,state,tagCount,updatedAt,updatedBy"
	defaultColumns = "partition,id,revision,processId,processInstanceId,createdAt,updatedAt,state"
)

func NewCmd() *cobra.Command {
	c := cobra.Command{
		Use:   "user-task",
		Short: "Update and query user tasks",
		RunE:  common.Help,
	}

	c.AddCommand(
		newUpdateCmd(),
		newQueryCmd(),
	)

	return &c
}

func newUpdateCmd() *cobra.Command {
	var (
		partition common.Partition

		elementVariables = common.NewElementVariables()
		processVariables = common.NewProcessVariables()
		tagMap           map[string]string

		cmd engine.UpdateUserTaskCmd

		formatter common.Formatter
	)

	c := cobra.Command{
		Use:         "update",
		Short:       "Update a user task",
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
			cmd.Tags = common.Tags(tagMap)
			cmd.WorkerId = workerId

			userTask, err := e.UpdateUserTask(context.Background(), cmd)
			if err != nil {
				return err
			}

			return formatter.Format(c, userTask, userTaskTemplate)
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "User task partition")
	c.Flags().Int32VarP(&cmd.Id, "id", "i", 0, "User task ID")

	c.Flags().IntVarP(&cmd.Revision, "revision", "r", 0, "User task revision that should be updated")

	c.Flags().Var(&elementVariables.ValueMap, "ev", "Variable to set or delete at element instance scope\nValue, encoded as a string")
	c.Flags().Var(&elementVariables.BpmnElementIdMap, "ev-bpmn-element-id", "BPMN element ID to determine a variable's scope")
	c.Flags().Var(&elementVariables.EncodingMap, "ev-encoding", "Value encoding - e.g. json")
	c.Flags().Var(&elementVariables.EncryptedMap, "ev-encrypted", "Determines if a value is encrypted before it is stored")
	c.Flags().StringVar(&cmd.ErrorCode, "error-code", "", "Code of a BPMN error, used to throw an error")
	c.Flags().StringVar(&cmd.EscalationCode, "escalation-code", "", "Code of a BPMN escalation, used to escalate a user task")
	c.Flags().BoolVar(&cmd.IsCompleted, "completed", false, "Determines if a user task is completed and the execution is continued")
	c.Flags().Var(&processVariables.ValueMap, "pv", "Variable to set or delete at process instance scope\nValue, encoded as a string")
	c.Flags().Var(&processVariables.EncodingMap, "pv-encoding", "Value encoding - e.g. json")
	c.Flags().Var(&processVariables.EncryptedMap, "pv-encrypted", "Determines if a value is encrypted before it is stored")
	c.Flags().StringToStringVarP(&tagMap, "tag", "t", nil, "Tags - for a tag deletion, no value must be provided")

	formatter.Flag(&c)

	c.MarkFlagRequired("partition")
	c.MarkFlagRequired("id")
	c.MarkFlagRequired("revision")

	return &c
}

func newQueryCmd() *cobra.Command {
	var (
		partition common.Partition
		tagMap    map[string]string

		criteria engine.UserTaskCriteria
		options  engine.QueryOptions
	)

	formatter := common.NewTableFormatter(allColumns, defaultColumns)

	c := cobra.Command{
		Use:         "query",
		Short:       "Query user tasks",
		Annotations: common.AnnotationEngineMap,
		RunE: func(c *cobra.Command, _ []string) error {
			criteria.Partition = engine.Partition(partition)
			criteria.Tags = common.Tags(tagMap)

			q := common.GetEngine(c).CreateQuery()
			q.SetOptions(options)

			results, err := q.QueryUserTasks(context.Background(), criteria)
			if err != nil {
				return err
			}

			if ok, err := formatter.Format(c, results, common.Rows(results)); ok || err != nil {
				return err
			}

			table := common.NewTable(allColumns)

			for _, result := range results {
				table.AddRow([]string{
					result.Partition.String(),
					common.FormatId(result.Id),

					strconv.Itoa(int(result.Revision)),

					common.FormatId(result.ElementId),
					common.FormatId(result.ElementInstanceId),
					common.FormatId(result.ProcessId),
					common.FormatId(result.ProcessInstanceId),

					result.BpmnElementId,
					result.CorrelationKey,
					common.FormatTime(result.CreatedAt),
					result.CreatedBy,
					result.State.String(),
					strconv.Itoa(len(result.Tags)),
					common.FormatTime(result.UpdatedAt),
					result.UpdatedBy,
				})
			}

			table.Format(c, formatter.SelectedColumns())
			return nil
		},
	}

	c.Flags().VarP(&partition, "partition", "p", "Partition filter")
	c.Flags().Int32VarP(&criteria.Id, "id", "i", 0, "User task filter")

	c.Flags().Int32Var(&criteria.ElementInstanceId, "element-instance-id", 0, "Element instance filter")
	c.Flags().Int32Var(&criteria.ProcessId, "process-id", 0, "Process filter")
	c.Flags().Int32Var(&criteria.ProcessInstanceId, "process-instance-id", 0, "Process instance filter")

	c.Flags().StringToStringVarP(&tagMap, "tag", "t", nil, "Tags, a user task must have, to be included")

	common.FlagQueryOptions(&c, &options)

	formatter.Flag(&c)

	return &c
}
