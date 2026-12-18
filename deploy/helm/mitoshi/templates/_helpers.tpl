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

{{- define "mitoshi.guard" -}}
{{- $replicas := int .Values.replicaCount -}}
{{- if gt $replicas 1 -}}
{{- if not .Values.ha.enabled -}}
{{- fail "replicaCount above 1 needs ha.enabled=true: with local state each pod would poll GitHub on its own" -}}
{{- end -}}
{{- if not (hasPrefix "postgres" (toString .Values.config.store)) -}}
{{- fail "ha.enabled needs a Postgres config.store (postgres:// DSN): replicas must share one store" -}}
{{- end -}}
{{- if not .Values.ha.leaderElection -}}
{{- fail "replicaCount above 1 needs ha.leaderElection=true, which is safe only on a server build with leader election and a shared queue (issues 149 and 155)" -}}
{{- end -}}
{{- end -}}
{{- if and .Values.migrations.job.enabled (ne .Values.migrations.mode "verify") -}}
{{- fail "migrations.job.enabled needs migrations.mode=verify so the pods do not also run DDL" -}}
{{- end -}}
{{- if not (has .Values.migrations.mode (list "auto" "verify" "off")) -}}
{{- fail "migrations.mode must be auto, verify or off" -}}
{{- end -}}
{{- end -}}
