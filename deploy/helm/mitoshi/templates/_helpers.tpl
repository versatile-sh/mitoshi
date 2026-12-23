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

{{- define "mitoshi.maxReplicas" -}}
{{- if .Values.autoscaling.enabled -}}
{{- max (int .Values.autoscaling.minReplicas) (int .Values.autoscaling.maxReplicas) -}}
{{- else -}}
{{- int .Values.replicaCount -}}
{{- end -}}
{{- end -}}

{{- define "mitoshi.guard" -}}
{{- $replicas := int (include "mitoshi.maxReplicas" .) -}}
{{- if .Values.autoscaling.enabled -}}
{{- if lt (int .Values.autoscaling.minReplicas) 1 -}}
{{- fail "autoscaling.minReplicas must be at least 1" -}}
{{- end -}}
{{- if lt (int .Values.autoscaling.maxReplicas) (int .Values.autoscaling.minReplicas) -}}
{{- fail "autoscaling.maxReplicas must not be below autoscaling.minReplicas" -}}
{{- end -}}
{{- if and (not (int .Values.autoscaling.targetCPUUtilizationPercentage)) (not (int .Values.autoscaling.targetMemoryUtilizationPercentage)) -}}
{{- fail "autoscaling needs targetCPUUtilizationPercentage or targetMemoryUtilizationPercentage" -}}
{{- end -}}
{{- if and (gt $replicas 1) (not .Values.ha.enabled) -}}
{{- fail "autoscaling above 1 replica needs ha.enabled=true: with local state each pod would poll GitHub on its own" -}}
{{- end -}}
{{- end -}}
{{- if lt (int .Values.terminationGracePeriodSeconds) (add (int .Values.preStop.sleepSeconds) 15) -}}
{{- fail "terminationGracePeriodSeconds must be at least preStop.sleepSeconds plus 15 (the server takes up to 13 seconds to stop)" -}}
{{- end -}}
{{- if .Values.networkPolicy.enabled -}}
{{- range $k := list "s3" "ai" "audit" -}}
{{- $r := index $.Values.networkPolicy $k -}}
{{- if and $r.enabled (not $r.peers) -}}
{{- fail (printf "networkPolicy.%s.enabled needs at least one entry in networkPolicy.%s.peers" $k $k) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- if gt $replicas 1 -}}
{{- if not .Values.ha.enabled -}}
{{- fail "replicaCount above 1 needs ha.enabled=true: with local state each pod would poll GitHub on its own" -}}
{{- end -}}
{{- if ne (dig "platform" "mode" "ha" .Values.config.extra) "ha" -}}
{{- fail "replicaCount above 1 needs platform.mode ha, which ha.enabled sets: remove config.extra.platform.mode, or each pod would poll GitHub on its own" -}}
{{- end -}}
{{- end -}}
{{- if and .Values.ha.enabled (not (hasPrefix "postgres" (toString .Values.config.store))) -}}
{{- fail "ha.enabled needs a Postgres config.store (postgres:// DSN): replicas must share one store" -}}
{{- end -}}
{{- if and .Values.migrations.job.enabled (ne .Values.migrations.mode "verify") -}}
{{- fail "migrations.job.enabled needs migrations.mode=verify so the pods do not also run DDL" -}}
{{- end -}}
{{- if not (has .Values.migrations.mode (list "auto" "verify" "off")) -}}
{{- fail "migrations.mode must be auto, verify or off" -}}
{{- end -}}
{{- end -}}

{{- define "mitoshi.trustedCAEnv" -}}
- name: SSL_CERT_FILE
  value: {{ printf "/etc/mitoshi-ca/%s" .Values.trustedCA.key | quote }}
{{- end -}}

{{- define "mitoshi.trustedCAMount" -}}
- name: trusted-ca
  mountPath: /etc/mitoshi-ca
  readOnly: true
{{- end -}}

{{- define "mitoshi.trustedCAVolume" -}}
- name: trusted-ca
  configMap:
    name: {{ .Values.trustedCA.configMap | quote }}
{{- end -}}
