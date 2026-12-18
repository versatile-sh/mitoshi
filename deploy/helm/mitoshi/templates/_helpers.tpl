{{- define "mitoshi.name" -}}
{{- .Chart.Name -}}
{{- end -}}

{{- define "mitoshi.fullname" -}}
{{- printf "%s-%s" .Release.Name .Chart.Name | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "mitoshi.labels" -}}
app.kubernetes.io/name: {{ include "mitoshi.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{- define "mitoshi.selector" -}}
app.kubernetes.io/name: {{ include "mitoshi.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}
