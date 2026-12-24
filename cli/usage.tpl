{{if not .HasSubCommands -}}
Usage:  {{ .CommandPath}}{{if .LocalFlags.FlagUsages}} [OPTIONS]{{end}}
{{end -}}

{{if .HasSubCommands -}}
Usage:  {{ .CommandPath}}{{if .LocalFlags.FlagUsages}} [OPTIONS]{{end}} COMMAND
{{end -}}

{{- if .HasSubCommands}}
Commands:

  {{- range .Commands }}
    {{- if .IsAvailableCommand}}
  {{rpad .Name .NamePadding }} {{.Short}}
    {{- end}}
  {{- end}}
{{- end}}

{{- if and .LocalFlags.FlagUsages (ne .CommandPath .Root.CommandPath)}}
Options:
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}
{{- end}}

{{- if eq .CommandPath .Root.CommandPath}}

Global Options:
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}

Environment Variables:
  GO_BPMN_URL             URL of a process engine - e.g. http://localhost:8080
  GO_BPMN_AUTHORIZATION   Authorization string of an API key
  GO_BPMN_WORKER_ID       Worker ID (default "go-bpmn")
  GO_BPMN_TIMEOUT         Time limit for requests made by the HTTP client (default 40s)
  GO_BPMN_DEBUG           Log HTTP requests and responses

  GO_BPMN_HTTP_BASIC_AUTH_USERNAME   Username of an in-memory engine's basic authentication
  GO_BPMN_HTTP_BASIC_AUTH_PASSWORD   Password of an in-memory engine's basic authentication
{{- end}}

{{- if .HasSubCommands }}

Run '{{.CommandPath}} COMMAND --help' for more information on a command.
{{- end -}}
