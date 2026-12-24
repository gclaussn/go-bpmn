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
{{- end}}

{{- if .HasSubCommands }}

Run '{{.CommandPath}} COMMAND --help' for more information on a command.
{{- end -}}
