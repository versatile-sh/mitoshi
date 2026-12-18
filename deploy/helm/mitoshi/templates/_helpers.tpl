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

{{- define "mitoshi.image" -}}
{{- if .Values.image.digest -}}
{{- printf "%s@%s" .Values.image.repository .Values.image.digest -}}
{{- else -}}
{{- printf "%s:%s" .Values.image.repository (.Values.image.tag | default .Chart.AppVersion) -}}
{{- end -}}
{{- end -}}

{{- define "mitoshi.secretChecksum" -}}
{{- $names := list .Values.secrets.envSecretName .Values.secrets.privateKeySecretName -}}
{{- $sums := list -}}
{{- range $names -}}
{{- $s := lookup "v1" "Secret" $.Release.Namespace . -}}
{{- $sums = append $sums (($s.data | default dict) | toJson | sha256sum) -}}
{{- end -}}
{{- $sums | join "" | sha256sum -}}
{{- end -}}
