{{- define "ella-psap.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "ella-psap.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{- define "ella-psap.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "ella-psap.selectorLabels" -}}
app.kubernetes.io/name: {{ include "ella-psap.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "ella-psap.labels" -}}
helm.sh/chart: {{ include "ella-psap.chart" . }}
{{ include "ella-psap.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/component: psap
app.kubernetes.io/part-of: ella-networks
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "ella-psap.headlessServiceName" -}}
{{- printf "%s-headless" (include "ella-psap.fullname" .) | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "ella-psap.sipServiceName" -}}
{{- printf "%s-sip" (include "ella-psap.fullname" .) | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "ella-psap.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "ella-psap.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{- define "ella-psap.image" -}}
{{- if .Values.image.digest }}
{{- printf "%s@%s" .Values.image.repository .Values.image.digest }}
{{- else }}
{{- printf "%s:%s" .Values.image.repository (default .Chart.AppVersion .Values.image.tag) }}
{{- end }}
{{- end }}

{{- define "ella-psap.config" -}}
{{- $user := deepCopy .Values.config }}
{{- $base := dict
  "element_id" (printf "%s.%s.svc.cluster.local" (include "ella-psap.fullname" .) .Release.Namespace)
  "db" (dict "path" "/data/psap.db")
  "api" (dict "address" "0.0.0.0" "port" 5040)
}}
{{- if not (dig "sip" "addresses" nil $user) }}
{{- $_ := set $base "sip" (dict "name" .Values.sip.interface) }}
{{- end }}
{{- if .Values.api.tls.secretName }}
{{- $_ := set $base.api "tls" (dict "cert" "/tls/api/tls.crt" "key" "/tls/api/tls.key") }}
{{- end }}
{{- toYaml (mustMergeOverwrite $base $user) }}
{{- end }}

{{- define "ella-psap.apiScheme" -}}
{{- if .Values.api.tls.secretName }}HTTPS{{ else }}HTTP{{ end }}
{{- end }}
