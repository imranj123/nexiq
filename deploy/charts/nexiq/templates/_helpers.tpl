{{/*
Names. The full name is the release name, plus the chart name unless the
release name already contains it, cut to 63 characters for DNS labels.
Component objects add a suffix, so the base keeps room for it.
*/}}
{{- define "nexiq.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "nexiq.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 50 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 50 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 50 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{- define "nexiq.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* Labels on every object. */}}
{{- define "nexiq.labels" -}}
helm.sh/chart: {{ include "nexiq.chart" . }}
{{ include "nexiq.selectorLabels" . }}
app.kubernetes.io/version: {{ include "nexiq.version" . | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/part-of: nexiq
{{- end }}

{{- define "nexiq.selectorLabels" -}}
app.kubernetes.io/name: {{ include "nexiq.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/* Labels of one component; call with (dict "root" $ "component" "api"). */}}
{{- define "nexiq.componentLabels" -}}
{{ include "nexiq.labels" .root }}
app.kubernetes.io/component: {{ .component }}
{{- end }}

{{- define "nexiq.componentSelectorLabels" -}}
{{ include "nexiq.selectorLabels" .root }}
app.kubernetes.io/component: {{ .component }}
{{- end }}

{{/* The release being deployed: the image tag, or the appVersion it defaults to. */}}
{{- define "nexiq.version" -}}
{{- .Values.image.tag | default (printf "v%s" .Chart.AppVersion) | trunc 63 }}
{{- end }}

{{/* The media worker's image: nexiq-media-worker of the same version. */}}
{{- define "nexiq.mediaImage" -}}
{{- $i := .Values.mediaWorker.image }}
{{- $repo := $i.repository }}
{{- if .Values.image.registry }}
{{- $repo = printf "%s/%s" .Values.image.registry $i.repository }}
{{- end }}
{{- if $i.digest }}
{{- printf "%s@%s" $repo $i.digest }}
{{- else }}
{{- printf "%s:%s" $repo ($i.tag | default (include "nexiq.version" .)) }}
{{- end }}
{{- end }}

{{/* The image reference; a digest wins over the tag. */}}
{{- define "nexiq.image" -}}
{{- $repo := .Values.image.repository }}
{{- if .Values.image.registry }}
{{- $repo = printf "%s/%s" .Values.image.registry .Values.image.repository }}
{{- end }}
{{- if .Values.image.digest }}
{{- printf "%s@%s" $repo .Values.image.digest }}
{{- else }}
{{- printf "%s:%s" $repo (include "nexiq.version" .) }}
{{- end }}
{{- end }}

{{- define "nexiq.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "nexiq.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/*
The Secret holding the secret environment variables, or "" when the only
secret is a database URL referenced by database.secretKeyRef.
*/}}
{{- define "nexiq.secretName" -}}
{{- if .Values.secrets.externalSecret.enabled }}
{{- printf "%s-env" (include "nexiq.fullname" .) }}
{{- else if .Values.secrets.existingSecret }}
{{- .Values.secrets.existingSecret }}
{{- else if not .Values.database.secretKeyRef.name }}
{{- fail "no database credentials: set secrets.existingSecret, enable secrets.externalSecret, or set database.secretKeyRef" }}
{{- end }}
{{- end }}

{{/* The secret parts of a container's environment. */}}
{{- define "nexiq.secretEnvFrom" -}}
{{- with include "nexiq.secretName" . }}
- secretRef:
    name: {{ . }}
{{- end }}
{{- end }}

{{- define "nexiq.databaseEnv" -}}
{{- with .Values.database.secretKeyRef }}
{{- if .name }}
- name: NEXIQ_DATABASE_URL
  valueFrom:
    secretKeyRef:
      name: {{ .name }}
      key: {{ required "database.secretKeyRef.key is required" .key }}
{{- end }}
{{- end }}
{{- end }}

{{/* The domain, required once anything routes to it. */}}
{{- define "nexiq.domain" -}}
{{- required "domain is required when edge.enabled is true" .Values.domain }}
{{- end }}

{{/*
Shutdown timing of one component; call with (dict "c" .Values.api). The
process must finish its whole shutdown within NEXIQ_SHUTDOWN_TIMEOUT, and
Kubernetes must not kill it before: the grace period adds time to flush
traces and exit.
*/}}
{{- define "nexiq.shutdownTimeout" -}}
{{- add .c.shutdown.delaySeconds (.c.shutdown.drainSeconds | default 0) .c.shutdown.finishSeconds }}
{{- end }}

{{- define "nexiq.terminationGrace" -}}
{{- add (include "nexiq.shutdownTimeout" .) 10 }}
{{- end }}

{{/*
The Deployment of one component. Call with
(dict "root" $ "component" "api" "c" .Values.api "public" true).
*/}}
{{- define "nexiq.deployment" -}}
{{- $root := .root }}
{{- $c := .c }}
{{- $fullname := include "nexiq.fullname" $root }}
apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ $fullname }}-{{ .component }}
  namespace: {{ $root.Release.Namespace }}
  labels:
    {{- include "nexiq.componentLabels" . | nindent 4 }}
spec:
  {{- if not (and (hasKey $c "autoscaling") $c.autoscaling.enabled) }}
  replicas: {{ $c.replicas }}
  {{- end }}
  revisionHistoryLimit: 5
  selector:
    matchLabels:
      {{- include "nexiq.componentSelectorLabels" . | nindent 6 }}
  strategy:
    type: RollingUpdate
    rollingUpdate:
      # Never below the desired count; the gateway replaces one pod at a time
      # so each drain lands on pods that are already up.
      maxUnavailable: 0
      maxSurge: {{ if eq .component "gateway" }}1{{ else }}25%{{ end }}
  template:
    metadata:
      labels:
        {{- include "nexiq.componentSelectorLabels" . | nindent 8 }}
        app.kubernetes.io/version: {{ include "nexiq.version" $root | quote }}
        {{- with $c.podLabels }}
        {{- toYaml . | nindent 8 }}
        {{- end }}
      annotations:
        checksum/config: {{ include (print $root.Template.BasePath "/configmap.yaml") $root | sha256sum }}
        {{- with $c.podAnnotations }}
        {{- toYaml . | nindent 8 }}
        {{- end }}
    spec:
      serviceAccountName: {{ include "nexiq.serviceAccountName" $root }}
      automountServiceAccountToken: false
      enableServiceLinks: false
      {{- with $root.Values.imagePullSecrets }}
      imagePullSecrets:
        {{- toYaml . | nindent 8 }}
      {{- end }}
      {{- with $c.priorityClassName }}
      priorityClassName: {{ . }}
      {{- end }}
      terminationGracePeriodSeconds: {{ include "nexiq.terminationGrace" (dict "c" $c) }}
      securityContext:
        {{- toYaml $root.Values.podSecurityContext | nindent 8 }}
      containers:
        - name: {{ .component }}
          image: {{ .image | default (include "nexiq.image" $root) }}
          imagePullPolicy: {{ $root.Values.image.pullPolicy }}
          args: [{{ .component | quote }}]
          ports:
            {{- if .public }}
            - name: http
              containerPort: 8787
              protocol: TCP
            {{- end }}
            - name: admin
              containerPort: 9090
              protocol: TCP
          envFrom:
            - configMapRef:
                name: {{ $fullname }}-config
            {{- with include "nexiq.secretEnvFrom" $root | trim }}{{ . | nindent 12 }}{{ end }}
          env:
            {{- with include "nexiq.databaseEnv" $root | trim }}{{ . | nindent 12 }}{{ end }}
            - name: POD_NAME
              valueFrom:
                fieldRef:
                  fieldPath: metadata.name
            - name: NEXIQ_INSTANCE_ID
              value: $(POD_NAME)
            - name: NEXIQ_DATABASE_MAX_CONNS
              value: {{ $c.databaseMaxConns | quote }}
            - name: NEXIQ_SHUTDOWN_DELAY
              value: {{ printf "%ds" (int $c.shutdown.delaySeconds) | quote }}
            - name: NEXIQ_GATEWAY_DRAIN
              value: {{ printf "%ds" (int ($c.shutdown.drainSeconds | default 0)) | quote }}
            - name: NEXIQ_SHUTDOWN_TIMEOUT
              value: {{ printf "%ss" (include "nexiq.shutdownTimeout" (dict "c" $c)) | quote }}
            {{- if $root.Values.config.otel.endpoint }}
            - name: OTEL_RESOURCE_ATTRIBUTES
              value: {{ printf "deployment.environment.name=%s,k8s.namespace.name=%s,k8s.deployment.name=%s-%s,k8s.pod.name=$(POD_NAME)" $root.Values.config.env $root.Release.Namespace $fullname .component | quote }}
            {{- end }}
            {{- with $c.extraEnv }}
            {{- toYaml . | nindent 12 }}
            {{- end }}
          # /livez only says the process is up: a database outage must not
          # restart every pod. /readyz checks the database, the schema and,
          # on the gateway, the device bus.
          livenessProbe:
            httpGet:
              path: /livez
              port: admin
            periodSeconds: 10
            timeoutSeconds: 3
            failureThreshold: 3
          readinessProbe:
            httpGet:
              path: /readyz
              port: admin
            periodSeconds: 5
            timeoutSeconds: 3
            failureThreshold: 2
          resources:
            {{- toYaml $c.resources | nindent 12 }}
          securityContext:
            {{- toYaml $root.Values.securityContext | nindent 12 }}
          volumeMounts:
            - name: tmp
              mountPath: /tmp
      volumes:
        - name: tmp
          emptyDir:
            sizeLimit: {{ $c.workDirSize | default "64Mi" }}
      {{- with $c.nodeSelector }}
      nodeSelector:
        {{- toYaml . | nindent 8 }}
      {{- end }}
      {{- with $c.tolerations }}
      tolerations:
        {{- toYaml . | nindent 8 }}
      {{- end }}
      {{- with $c.affinity }}
      affinity:
        {{- toYaml . | nindent 8 }}
      {{- end }}
      topologySpreadConstraints:
        {{- if $c.topologySpreadConstraints }}
        {{- toYaml $c.topologySpreadConstraints | nindent 8 }}
        {{- else }}
        {{- range list "topology.kubernetes.io/zone" "kubernetes.io/hostname" }}
        - maxSkew: 1
          topologyKey: {{ . }}
          whenUnsatisfiable: ScheduleAnyway
          labelSelector:
            matchLabels:
              {{- include "nexiq.componentSelectorLabels" $ | nindent 14 }}
          matchLabelKeys: [pod-template-hash]
        {{- end }}
        {{- end }}
{{- end }}

{{/* The PodDisruptionBudget of one component; same arguments as nexiq.deployment. */}}
{{- define "nexiq.pdb" -}}
{{- if .c.pdb.enabled }}
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: {{ include "nexiq.fullname" .root }}-{{ .component }}
  namespace: {{ .root.Release.Namespace }}
  labels:
    {{- include "nexiq.componentLabels" . | nindent 4 }}
spec:
  maxUnavailable: {{ .c.pdb.maxUnavailable }}
  # A crash-looping pod must not block node drains.
  unhealthyPodEvictionPolicy: AlwaysAllow
  selector:
    matchLabels:
      {{- include "nexiq.componentSelectorLabels" . | nindent 6 }}
{{- end }}
{{- end }}

{{/* The HorizontalPodAutoscaler of one component; same arguments. */}}
{{- define "nexiq.hpa" -}}
{{- if .c.autoscaling.enabled }}
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: {{ include "nexiq.fullname" .root }}-{{ .component }}
  namespace: {{ .root.Release.Namespace }}
  labels:
    {{- include "nexiq.componentLabels" . | nindent 4 }}
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: {{ include "nexiq.fullname" .root }}-{{ .component }}
  minReplicas: {{ .c.autoscaling.minReplicas }}
  maxReplicas: {{ .c.autoscaling.maxReplicas }}
  metrics:
    - type: Resource
      resource:
        name: cpu
        target:
          type: Utilization
          averageUtilization: {{ .c.autoscaling.targetCPUUtilizationPercentage }}
  {{- with .c.autoscaling.behavior }}
  behavior:
    {{- toYaml . | nindent 4 }}
  {{- end }}
{{- end }}
{{- end }}

{{/* The Service of one component; call with (dict "root" $ "component" "api" "c" .Values.api "public" true). */}}
{{- define "nexiq.service" -}}
apiVersion: v1
kind: Service
metadata:
  name: {{ include "nexiq.fullname" .root }}-{{ .component }}
  namespace: {{ .root.Release.Namespace }}
  labels:
    {{- include "nexiq.componentLabels" . | nindent 4 }}
  {{- with (.c.service | default dict).annotations }}
  annotations:
    {{- toYaml . | nindent 4 }}
  {{- end }}
spec:
  type: ClusterIP
  selector:
    {{- include "nexiq.componentSelectorLabels" . | nindent 4 }}
  ports:
    {{- if .public }}
    - name: http
      port: 8787
      targetPort: http
      protocol: TCP
    {{- end }}
    # Probes and metrics; the network policy limits who may reach it.
    - name: admin
      port: 9090
      targetPort: admin
      protocol: TCP
{{- end }}

{{/* The shared, non-secret settings, as ConfigMap data (or a Job's env). */}}
{{- define "nexiq.configEnv" -}}
NEXIQ_ENV: {{ .Values.config.env | quote }}
NEXIQ_LOG_LEVEL: {{ .Values.config.logLevel | quote }}
NEXIQ_LOG_FORMAT: {{ .Values.config.logFormat | quote }}
{{- with .Values.domain }}
NEXIQ_BASE_DOMAIN: {{ . | quote }}
{{- end }}
{{- with .Values.config.mailFrom }}
NEXIQ_MAIL_FROM: {{ . | quote }}
{{- end }}
{{- with .Values.storage }}
{{- with .endpoint }}
NEXIQ_S3_ENDPOINT: {{ . | quote }}
{{- end }}
{{- with .publicEndpoint }}
NEXIQ_S3_PUBLIC_ENDPOINT: {{ . | quote }}
{{- end }}
NEXIQ_S3_REGION: {{ .region | quote }}
{{- with .bucket }}
NEXIQ_S3_BUCKET: {{ . | quote }}
{{- end }}
NEXIQ_S3_PATH_STYLE: {{ .pathStyle | toString | quote }}
{{- end }}
{{- with .Values.config.trustedProxies }}
NEXIQ_TRUSTED_PROXIES: {{ join "," . | quote }}
{{- end }}
{{- with .Values.billing }}
NEXIQ_BILLING_CURRENCY: {{ .currency | quote }}
{{- with .provider }}
NEXIQ_BILLING_PROVIDER: {{ . | quote }}
{{- end }}
{{- with .appScheme }}
NEXIQ_MOBILE_APP_SCHEME: {{ . | quote }}
{{- end }}
NEXIQ_STRIPE_TAX: {{ .stripeTax | toString | quote }}
NEXIQ_SIGNUP_ENABLED: {{ .signup.enabled | toString | quote }}
{{- with .signup.turnstileSiteKey }}
NEXIQ_TURNSTILE_SITE_KEY: {{ . | quote }}
{{- end }}
{{- with .signup.termsVersion }}
NEXIQ_TERMS_VERSION: {{ . | quote }}
{{- end }}
{{- end }}
{{- with .Values.ble.grantKeyId }}
NEXIQ_BLE_GRANT_KEY_ID: {{ . | quote }}
{{- end }}
{{- with .Values.security }}
NEXIQ_HSTS_PRELOAD: {{ .hstsPreload | toString | quote }}
{{- with .contact }}
NEXIQ_SECURITY_CONTACT: {{ . | quote }}
{{- end }}
{{- with .policyUrl }}
NEXIQ_SECURITY_POLICY_URL: {{ . | quote }}
{{- end }}
{{- end }}
{{- with .Values.mobile }}
{{- with .ios.minimum }}
NEXIQ_MOBILE_MIN_IOS: {{ . | quote }}
{{- end }}
{{- with .ios.latest }}
NEXIQ_MOBILE_LATEST_IOS: {{ . | quote }}
{{- end }}
{{- with .ios.storeUrl }}
NEXIQ_MOBILE_IOS_STORE_URL: {{ . | quote }}
{{- end }}
{{- with .android.minimum }}
NEXIQ_MOBILE_MIN_ANDROID: {{ . | quote }}
{{- end }}
{{- with .android.latest }}
NEXIQ_MOBILE_LATEST_ANDROID: {{ . | quote }}
{{- end }}
{{- with .android.storeUrl }}
NEXIQ_MOBILE_ANDROID_STORE_URL: {{ . | quote }}
{{- end }}
{{- end }}
{{- with .Values.config.otel.endpoint }}
OTEL_EXPORTER_OTLP_ENDPOINT: {{ . | quote }}
OTEL_TRACES_SAMPLER: parentbased_traceidratio
OTEL_TRACES_SAMPLER_ARG: {{ $.Values.config.otel.sampleRatio | toString | quote }}
{{- end }}
{{- range $k, $v := .Values.config.extraEnv }}
{{ $k }}: {{ $v | toString | quote }}
{{- end }}
{{- end }}
