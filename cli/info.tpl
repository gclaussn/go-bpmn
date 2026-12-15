EngineId: {{ .EngineId }}
EngineStartTime: {{ .EngineStartTime | formatTime }}
EngineTime: {{ .EngineTime | formatTime }}
SystemTime: {{ .SystemTime | formatTime }}
Version: {{ .Version }}
{{- if .ProcessCache }}
ProcessCache:
  Capacity: {{ .ProcessCache.Capacity }}
  Size: {{ .ProcessCache.Size }}
{{- end }}
