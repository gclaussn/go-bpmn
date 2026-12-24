/*
go-bpmn is a command-line client for go-bpmn HTTP servers.

Usage:  go-bpmn [OPTIONS] COMMAND

Commands:

	element          Query elements
	element-instance Manage and query element instances
	incident         Resolve and query incidents
	info             Gets information about an engine
	job              Manage and query jobs
	message          Send messages, query messages and subscriptions
	process          Manage and query processes
	process-instance Manage and query process instances
	set-time         Increases the engine's time for testing purposes
	signal           Send signals and query signal subscriptions
	task             Manage and query tasks
	user-task        Update and query user tasks
	variable         Query variables
	version          Show version

Global Options:

	--debug              Log HTTP requests and responses
	--timeout duration   Time limit for requests made by the HTTP client (default 40s)
	--url string         HTTP server URL
	--worker-id string   Worker ID (default "go-bpmn")

Environment Variables:

	GO_BPMN_URL             URL of a process engine - e.g. http://localhost:8080
	GO_BPMN_AUTHORIZATION   Authorization string of an API key
	GO_BPMN_WORKER_ID       Worker ID (default "go-bpmn")
	GO_BPMN_TIMEOUT         Time limit for requests made by the HTTP client (default 40s)
	GO_BPMN_DEBUG           Log HTTP requests and responses

	GO_BPMN_HTTP_BASIC_AUTH_USERNAME   Username of an in-memory engine's basic authentication
	GO_BPMN_HTTP_BASIC_AUTH_PASSWORD   Password of an in-memory engine's basic authentication

Run 'go-bpmn COMMAND --help' for more information on a command.
*/
package main

import (
	"os"

	"github.com/gclaussn/go-bpmn/cli"
)

var (
	version = "unknown-version"
)

func main() {
	cli := cli.New(version)

	rootCmd := cli.RootCmd()
	rootCmd.SetOut(os.Stdout)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	} else {
		os.Exit(0)
	}
}
