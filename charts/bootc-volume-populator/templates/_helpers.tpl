{{- define "bootc.name" -}}
{{- printf "%s-bootc" .Release.Name | trunc 50 | trimSuffix "-" -}}
{{- end -}}
{{- define "bootc.labels" -}}
app.kubernetes.io/name: bootc-volume-populator
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
{{- end -}}
