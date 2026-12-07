Id: {{ .Id }}
CorrelationKey: {{ .CorrelationKey }}
CreatedAt: {{ .CreatedAt | formatTime }}
CreatedBy: {{ .CreatedBy }}
ExpiresAt: {{ .ExpiresAt | formatTime }}
IsCorrelated: {{ .IsCorrelated }}
IsExpired: {{ .IsExpired }}
Name: {{ .Name }}
UniqueKey: {{ .UniqueKey }}
