{{- define "va.name" -}}
{{- .Chart.Name -}}
{{- end -}}

{{- define "va.fullname" -}}
{{- printf "%s-%s" .Release.Name .Chart.Name | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "va.labels" -}}
app.kubernetes.io/name: {{ include "va.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{- define "va.selector" -}}
app.kubernetes.io/name: {{ include "va.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}
