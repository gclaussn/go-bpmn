package cli

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/gclaussn/go-bpmn/cli/common"
	"github.com/gclaussn/go-bpmn/engine"
	"github.com/stretchr/testify/assert"
)

func TestExecute(t *testing.T) {
	assert := assert.New(t)

	execute := func(args ...string) (string, error) {
		buffer := bytes.NewBufferString("")

		cli := New("test-version")

		rootCmd := cli.RootCmd()
		rootCmd.SetArgs(args)
		rootCmd.SetErr(buffer)
		rootCmd.SetOut(buffer)

		err := rootCmd.Execute()

		return buffer.String(), err
	}

	t.Run("no arguments", func(t *testing.T) {
		out, err := execute()
		assert.Contains(out, "Usage:")
		assert.Nil(err)
	})

	t.Run("help command", func(t *testing.T) {
		out, err := execute("help")
		assert.Contains(out, `Error: unknown command "help"`)
		assert.NotNil(err)
	})

	t.Run("help flag", func(t *testing.T) {
		out, err := execute("-h")
		assert.Contains(out, "Usage:")
		assert.Nil(err)
	})

	subCommands := []string{
		"element",
		"element-instance",
		"incident",
		"job",
		"message",
		"process",
		"process-instance",
		"signal",
		"task",
		"user-task",
		"variable",
	}

	for _, subCommand := range subCommands {
		t.Run(subCommand+" help", func(t *testing.T) {
			out, err := execute(subCommand)
			assert.Contains(out, "Usage:")
			assert.Nil(err)
		})
	}

	t.Run("info help", func(t *testing.T) {
		out, err := execute("info", "-h")
		assert.Contains(out, "Usage:")
		assert.Nil(err)
	})

	t.Run("set-time help", func(t *testing.T) {
		out, err := execute("set-time", "-h")
		assert.Contains(out, "Usage:")
		assert.Nil(err)
	})

	t.Run("version", func(t *testing.T) {
		out, err := execute("version")
		assert.Contains(out, "test-version")
		assert.Nil(err)
	})
}

func TestInfo(t *testing.T) {
	e := &testEngineInfo{}

	ctx := common.SetEngineAndWorkerId(context.Background(), e, "")

	execute := func(ctx context.Context, args ...string) (string, error) {
		buffer := bytes.NewBufferString("")

		cmd := newGetInfoCmd()
		cmd.SetArgs(args)
		cmd.SetErr(buffer)
		cmd.SetOut(buffer)

		err := cmd.ExecuteContext(ctx)

		return buffer.String(), err
	}

	t.Run("execute", func(t *testing.T) {
		assert := assert.New(t)

		out, err := execute(ctx)
		assert.NoError(err)
		assert.Contains(out, "EngineId: test-engine")
		assert.Contains(out, "EngineStartTime: 2026-12-14T18:50:26Z")
		assert.Contains(out, "EngineTime: 2026-12-14T20:50:26Z")
		assert.Contains(out, "SystemTime: 2026-12-14T19:50:26Z")
		assert.Contains(out, "Version: test-version")
		assert.NotContains(out, "ProcessCache")
	})

	t.Run("execute with include process cache", func(t *testing.T) {
		assert := assert.New(t)

		out, err := execute(ctx, "--include-process-cache")
		assert.NoError(err)
		assert.Contains(out, "ProcessCache:")
		assert.Contains(out, "  Capacity: 10")
		assert.Contains(out, "  Size: 5")
	})
}

type testEngineInfo struct {
	engine.Engine
}

func (e *testEngineInfo) GetInfo(_ context.Context, cmd engine.GetInfoCmd) (engine.Info, error) {
	startTime, _ := time.Parse(time.RFC3339Nano, "2026-12-14T18:50:26.278Z")

	systemTime := startTime.Add(time.Hour * 1)
	engineTime := startTime.Add(time.Hour * 2)

	var processCache *engine.ProcessCacheInfo
	if cmd.IncludeProcessCache {
		processCache = &engine.ProcessCacheInfo{
			Capacity: 10,
			Size:     5,
		}
	}

	return engine.Info{
		EngineId:        "test-engine",
		EngineStartTime: startTime,
		EngineTime:      engineTime,
		SystemTime:      systemTime,
		Version:         "test-version",

		ProcessCache: processCache,
	}, nil
}
