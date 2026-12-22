{{- define "nalar.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "nalar.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- $name := default .Chart.Name .Values.nameOverride -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "nalar.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "nalar.labels" -}}
helm.sh/chart: {{ include "nalar.chart" . }}
{{ include "nalar.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{- define "nalar.selectorLabels" -}}
app.kubernetes.io/name: {{ include "nalar.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "nalar.serviceAccountName" -}}
{{- printf "%s" (include "nalar.fullname" .) -}}
{{- end -}}

{{- define "nalar.databaseSecretName" -}}
{{- if .Values.externalDatabase.existingSecret -}}
{{- .Values.externalDatabase.existingSecret -}}
{{- else -}}
{{- printf "%s-db" (include "nalar.fullname" .) -}}
{{- end -}}
{{- end -}}

{{- define "nalar.redisSecretName" -}}
{{- if .Values.externalRedis.existingSecret -}}
{{- .Values.externalRedis.existingSecret -}}
{{- else -}}
{{- printf "%s-redis" (include "nalar.fullname" .) -}}
{{- end -}}
{{- end -}}

{{- define "nalar.s3SecretName" -}}
{{- if .Values.externalS3.existingSecret -}}
{{- .Values.externalS3.existingSecret -}}
{{- else -}}
{{- printf "%s-s3" (include "nalar.fullname" .) -}}
{{- end -}}
{{- end -}}

{{- define "nalar.appSecretName" -}}
{{- if .Values.appSecret.existingSecret -}}
{{- .Values.appSecret.existingSecret -}}
{{- else -}}
{{- printf "%s-app" (include "nalar.fullname" .) -}}
{{- end -}}
{{- end -}}

{{- define "nalar.env" -}}
{{- range $k, $v := .Values.app.env }}
- name: {{ $k }}
  value: {{ $v | quote }}
{{- end }}
- name: DATABASE_URL
  valueFrom:
    secretKeyRef:
      name: {{ include "nalar.databaseSecretName" . }}
      key: database-url
- name: DATABASE_REPLICA_URL
  valueFrom:
    secretKeyRef:
      name: {{ include "nalar.databaseSecretName" . }}
      key: database-replica-url
      optional: true
- name: REDIS_ADDR
  valueFrom:
    secretKeyRef:
      name: {{ include "nalar.redisSecretName" . }}
      key: redis-addr
- name: REDIS_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ include "nalar.redisSecretName" . }}
      key: redis-password
      optional: true
- name: REDIS_DB
  valueFrom:
    secretKeyRef:
      name: {{ include "nalar.redisSecretName" . }}
      key: redis-db
      optional: true
- name: S3_ENDPOINT
  valueFrom:
    secretKeyRef:
      name: {{ include "nalar.s3SecretName" . }}
      key: s3-endpoint
- name: S3_ACCESS_KEY
  valueFrom:
    secretKeyRef:
      name: {{ include "nalar.s3SecretName" . }}
      key: s3-access-key
- name: S3_SECRET_KEY
  valueFrom:
    secretKeyRef:
      name: {{ include "nalar.s3SecretName" . }}
      key: s3-secret-key
- name: S3_BUCKET
  valueFrom:
    secretKeyRef:
      name: {{ include "nalar.s3SecretName" . }}
      key: s3-bucket
      optional: true
- name: S3_REGION
  valueFrom:
    secretKeyRef:
      name: {{ include "nalar.s3SecretName" . }}
      key: s3-region
      optional: true
- name: S3_USE_SSL
  valueFrom:
    secretKeyRef:
      name: {{ include "nalar.s3SecretName" . }}
      key: s3-use-ssl
      optional: true
- name: EXAM_EXO_SECRET
  valueFrom:
    secretKeyRef:
      name: {{ include "nalar.appSecretName" . }}
      key: exam-exo-secret
      optional: true
- name: METRICS_TOKEN
  valueFrom:
    secretKeyRef:
      name: {{ include "nalar.appSecretName" . }}
      key: metrics-token
      optional: true
- name: APP_KEY
  valueFrom:
    secretKeyRef:
      name: {{ include "nalar.appSecretName" . }}
      key: app-key
      optional: true
{{- end -}}
