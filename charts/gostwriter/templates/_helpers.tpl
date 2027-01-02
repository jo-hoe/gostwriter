{{- define "gostwriter.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "gostwriter.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- $name := include "gostwriter.name" . -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "gostwriter.chart" -}}
{{ .Chart.Name }}-{{ .Chart.Version | replace "+" "_" }}
{{- end -}}

{{- define "gostwriter.labels" -}}
helm.sh/chart: {{ include "gostwriter.chart" . }}
app.kubernetes.io/name: {{ include "gostwriter.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/version: {{ default .Chart.AppVersion .Values.image.tag | quote }}
{{- end -}}

{{- define "gostwriter.selectorLabels" -}}
app.kubernetes.io/name: {{ include "gostwriter.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "gostwriter.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- if .Values.serviceAccount.name -}}
{{- .Values.serviceAccount.name -}}
{{- else -}}
{{- include "gostwriter.fullname" . -}}
{{- end -}}
{{- else -}}
default
{{- end -}}
{{- end -}}

{{- define "gostwriter.secretEnvName" -}}
{{- if .Values.existingSecret -}}
{{- .Values.existingSecret -}}
{{- else -}}
{{- $secretEnv := .Values.secretEnv | default dict -}}
{{- if $secretEnv.name -}}
{{- $secretEnv.name -}}
{{- else -}}
{{- printf "%s-env" (include "gostwriter.fullname" .) -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- /*
Name of the shared B2 credentials Secret. Defaults to "b2-credentials" so it can
be referenced identically across the gostwriter and backblaze-index-builder
charts. Override via .Values.b2Secret.name.
*/ -}}
{{- define "gostwriter.b2SecretName" -}}
{{- $b2 := .Values.b2Secret | default dict -}}
{{- default "b2-credentials" $b2.name -}}
{{- end -}}
