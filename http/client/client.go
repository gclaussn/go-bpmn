package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gclaussn/go-bpmn/engine"
	"github.com/gclaussn/go-bpmn/http/common"
)

func New(url string, authorization string, customizers ...func(*Options)) (engine.Engine, error) {
	if url == "" {
		return nil, errors.New("URL is empty")
	}
	if authorization == "" {
		return nil, errors.New("authorization is empty")
	}

	options := NewOptions()
	for _, customizer := range customizers {
		customizer(&options)
	}

	if err := options.Validate(); err != nil {
		return nil, err
	}

	httpClient := http.Client{}

	if options.Configure != nil {
		options.Configure(&httpClient)
	}

	client := client{
		httpClient:    &httpClient,
		url:           url,
		authorization: authorization,
		options:       options,
	}

	return &client, nil
}

func NewOptions() Options {
	return Options{
		Timeout: 40 * time.Second,
	}
}

type Options struct {
	Timeout time.Duration // Time limit for requests made by the HTTP client, utilized when no external context is provided.

	// OnRequest is an optional function that accepts a [*http.Request]. It is called before a HTTP request is send.
	OnRequest func(*http.Request) error
	// OnResponse is an optional function that accepts a [*http.Response]. It is called after a HTTP response is returned.
	OnResponse func(*http.Response) error

	Configure func(*http.Client) // Optional function, used to configure the underlying HTTP client.
}

func (o Options) Validate() error {
	return nil
}

type client struct {
	httpClient    *http.Client
	url           string
	authorization string
	options       Options
}

func (c *client) CompleteJob(ctx context.Context, cmd engine.CompleteJobCmd) (engine.Job, error) {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	var job engine.Job
	path := resolve(common.PathJobsComplete, cmd.Partition, cmd.Id)
	if err := c.doPatch(ctx, path, cmd, &job); err != nil {
		return engine.Job{}, err
	}
	return job, nil
}

func (c *client) CreateProcess(ctx context.Context, cmd engine.CreateProcessCmd) (engine.Process, error) {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	var process engine.Process
	if err := c.doPost(ctx, common.PathProcesses, cmd, &process); err != nil {
		return engine.Process{}, err
	}
	return process, nil
}

func (c *client) CreateProcessInstance(ctx context.Context, cmd engine.CreateProcessInstanceCmd) (engine.ProcessInstance, error) {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	var processInstance engine.ProcessInstance
	if err := c.doPost(ctx, common.PathProcessInstances, cmd, &processInstance); err != nil {
		return engine.ProcessInstance{}, err
	}
	return processInstance, nil
}

func (c *client) CreateQuery() engine.Query {
	return &query{c: c}
}

func (c *client) ExecuteTasks(ctx context.Context, cmd engine.ExecuteTasksCmd) ([]engine.Task, []engine.Task, error) {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	var resBody common.ExecuteTasksRes
	if err := c.doPost(ctx, common.PathTasksExecute, cmd, &resBody); err != nil {
		return nil, nil, err
	}
	return resBody.CompletedTasks, resBody.FailedTasks, nil
}

func (c *client) GetBpmnXml(ctx context.Context, cmd engine.GetBpmnXmlCmd) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	path := strings.Replace(common.PathProcessesBpmnXml, "{id}", strconv.Itoa(int(cmd.ProcessId)), 1)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+path, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create GET request: %v", err)
	}

	if c.options.OnRequest != nil {
		if err := c.options.OnRequest(req); err != nil {
			return "", err
		}
	}

	req.Header.Add(common.HeaderAuthorization, c.authorization)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to execute GET %s: %v", c.url+path, err)
	}

	if c.options.OnResponse != nil {
		if err := c.options.OnResponse(res); err != nil {
			return "", err
		}
	}

	contentType := res.Header.Get(common.HeaderContentType)
	if contentType != common.ContentTypeXml {
		return "", decodeJSONResponseBody(res, nil)
	}

	defer res.Body.Close()

	b, err := io.ReadAll(res.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response body: %v", err)
	}

	return string(b), nil
}

func (c *client) GetElementVariables(ctx context.Context, cmd engine.GetElementVariablesCmd) ([]engine.ElementVariable, error) {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	path := resolve(common.PathElementInstancesVariables, cmd.Partition, cmd.ElementInstanceId)

	if cmd.ExcludeParentVariables || len(cmd.Names) != 0 {
		var queryBuilder strings.Builder
		queryBuilder.WriteRune('?')

		if cmd.ExcludeParentVariables {
			queryBuilder.WriteString(common.QueryExcludeParentVariables)
			queryBuilder.WriteRune('=')
			queryBuilder.WriteString(strconv.FormatBool(cmd.ExcludeParentVariables))
		}

		for _, name := range cmd.Names {
			if queryBuilder.Len() != 1 {
				queryBuilder.WriteRune('&')
			}

			queryBuilder.WriteString(common.QueryName)
			queryBuilder.WriteRune('=')
			queryBuilder.WriteString(name)
		}

		path += queryBuilder.String()
	}

	var resBody common.GetElementVariablesRes
	if err := c.doGet(ctx, path, &resBody); err != nil {
		return nil, err
	}

	return resBody.Variables, nil
}

func (c *client) GetInfo(ctx context.Context, cmd engine.GetInfoCmd) (engine.Info, error) {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	path := common.PathInfo
	if cmd.IncludeProcessCache {
		var queryBuilder strings.Builder
		queryBuilder.WriteRune('?')
		queryBuilder.WriteString(common.QueryIncludeProcessCache)
		queryBuilder.WriteRune('=')
		queryBuilder.WriteString(strconv.FormatBool(cmd.IncludeProcessCache))

		path += queryBuilder.String()
	}

	var info engine.Info
	if err := c.doGet(ctx, path, &info); err != nil {
		return engine.Info{}, err
	}

	return info, nil
}

func (c *client) GetProcessVariables(ctx context.Context, cmd engine.GetProcessVariablesCmd) ([]engine.ProcessVariable, error) {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	path := resolve(common.PathProcessInstancesVariables, cmd.Partition, cmd.ProcessInstanceId)

	if len(cmd.Names) != 0 {
		var queryBuilder strings.Builder
		queryBuilder.WriteRune('?')

		for _, name := range cmd.Names {
			if queryBuilder.Len() != 1 {
				queryBuilder.WriteRune('&')
			}

			queryBuilder.WriteString(common.QueryName)
			queryBuilder.WriteRune('=')
			queryBuilder.WriteString(name)
		}

		path += queryBuilder.String()
	}

	var resBody common.GetProcessVariablesRes
	if err := c.doGet(ctx, path, &resBody); err != nil {
		return nil, err
	}

	return resBody.Variables, nil
}

func (c *client) LockJobs(ctx context.Context, cmd engine.LockJobsCmd) ([]engine.LockedJob, error) {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	var resBody common.LockJobsRes
	if err := c.doPost(ctx, common.PathJobsLock, cmd, &resBody); err != nil {
		return nil, err
	}
	return resBody.Jobs, nil
}

func (c *client) ResolveIncident(ctx context.Context, cmd engine.ResolveIncidentCmd) error {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	path := resolve(common.PathIncidentsResolve, cmd.Partition, cmd.Id)
	return c.doPatch(ctx, path, cmd, nil)
}

func (c *client) ResumeProcessInstance(ctx context.Context, cmd engine.ResumeProcessInstanceCmd) error {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	path := resolve(common.PathProcessInstancesResume, cmd.Partition, cmd.Id)
	return c.doPatch(ctx, path, cmd, nil)
}

func (c *client) SendMessage(ctx context.Context, cmd engine.SendMessageCmd) (engine.Message, error) {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	var message engine.Message
	if err := c.doPost(ctx, common.PathMessages, cmd, &message); err != nil {
		return engine.Message{}, err
	}
	return message, nil
}

func (c *client) SendSignal(ctx context.Context, cmd engine.SendSignalCmd) (engine.Signal, error) {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	var signal engine.Signal
	if err := c.doPost(ctx, common.PathSignals, cmd, &signal); err != nil {
		return engine.Signal{}, err
	}
	return signal, nil
}

func (c *client) SetElementVariables(ctx context.Context, cmd engine.SetElementVariablesCmd) error {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	path := resolve(common.PathElementInstancesVariables, cmd.Partition, cmd.ElementInstanceId)
	return c.doPut(ctx, path, cmd, nil)
}

func (c *client) SetProcessVariables(ctx context.Context, cmd engine.SetProcessVariablesCmd) error {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	path := resolve(common.PathProcessInstancesVariables, cmd.Partition, cmd.ProcessInstanceId)
	return c.doPut(ctx, path, cmd, nil)
}

func (c *client) SetTime(ctx context.Context, cmd engine.SetTimeCmd) (time.Time, time.Time, error) {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	var resBody common.SetTimeRes
	if err := c.doPatch(ctx, common.PathTime, cmd, &resBody); err != nil {
		return time.Time{}, time.Time{}, err
	}
	return resBody.NewTime, resBody.OldTime, nil
}

func (c *client) SuspendProcessInstance(ctx context.Context, cmd engine.SuspendProcessInstanceCmd) error {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	path := resolve(common.PathProcessInstancesSuspend, cmd.Partition, cmd.Id)
	return c.doPatch(ctx, path, cmd, nil)
}

func (c *client) UnlockJobs(ctx context.Context, cmd engine.UnlockJobsCmd) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	var resBody common.CountRes
	if err := c.doPost(ctx, common.PathJobsUnlock, cmd, &resBody); err != nil {
		return -1, err
	}
	return resBody.Count, nil
}

func (c *client) UnlockTasks(ctx context.Context, cmd engine.UnlockTasksCmd) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	var resBody common.CountRes
	if err := c.doPost(ctx, common.PathTasksUnlock, cmd, &resBody); err != nil {
		return -1, err
	}
	return resBody.Count, nil
}

func (c *client) UpdateUserTask(ctx context.Context, cmd engine.UpdateUserTaskCmd) (engine.UserTask, error) {
	ctx, cancel := context.WithTimeout(ctx, c.options.Timeout)
	defer cancel()

	var userTask engine.UserTask
	path := resolve(common.PathUserTasksUpdate, cmd.Partition, cmd.Id)
	if err := c.doPatch(ctx, path, cmd, &userTask); err != nil {
		return engine.UserTask{}, err
	}
	return userTask, nil
}

func (c *client) Shutdown() {
	c.httpClient.CloseIdleConnections()
}

func (c *client) doGet(ctx context.Context, path string, resBody any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+path, nil)
	if err != nil {
		return fmt.Errorf("failed to create GET request: %v", err)
	}

	if c.options.OnRequest != nil {
		if err := c.options.OnRequest(req); err != nil {
			return err
		}
	}

	req.Header.Add(common.HeaderAuthorization, c.authorization)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to execute %v", err)
	}

	if c.options.OnResponse != nil {
		if err := c.options.OnResponse(res); err != nil {
			return err
		}
	}

	return decodeJSONResponseBody(res, &resBody)
}

func (c *client) doPatch(ctx context.Context, path string, reqBody any, resBody any) error {
	b, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("failed to create JSON request body: %v", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, c.url+path, bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("failed to create PATCH request: %v", err)
	}

	if c.options.OnRequest != nil {
		if err := c.options.OnRequest(req); err != nil {
			return err
		}
	}

	req.Header.Add(common.HeaderAuthorization, c.authorization)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to execute %v", err)
	}

	if c.options.OnResponse != nil {
		if err := c.options.OnResponse(res); err != nil {
			return err
		}
	}

	if resBody != nil {
		return decodeJSONResponseBody(res, &resBody)
	} else {
		return decodeJSONResponseBody(res, nil)
	}
}

func (c *client) doPost(ctx context.Context, path string, reqBody any, resBody any) error {
	b, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("failed to create JSON request body: %v", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+path, bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("failed to create POST request: %v", err)
	}

	if c.options.OnRequest != nil {
		if err := c.options.OnRequest(req); err != nil {
			return err
		}
	}

	req.Header.Add(common.HeaderAuthorization, c.authorization)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to execute %v", err)
	}

	if c.options.OnResponse != nil {
		if err := c.options.OnResponse(res); err != nil {
			return err
		}
	}

	return decodeJSONResponseBody(res, &resBody)
}

func (c *client) doPut(ctx context.Context, path string, reqBody any, resBody any) error {
	b, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("failed to create JSON request body: %v", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.url+path, bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("failed to create PUT request: %v", err)
	}

	if c.options.OnRequest != nil {
		if err := c.options.OnRequest(req); err != nil {
			return err
		}
	}

	req.Header.Add(common.HeaderAuthorization, c.authorization)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to execute %v", err)
	}

	if c.options.OnResponse != nil {
		if err := c.options.OnResponse(res); err != nil {
			return err
		}
	}

	if resBody != nil {
		return decodeJSONResponseBody(res, &resBody)
	} else {
		return decodeJSONResponseBody(res, nil)
	}
}
