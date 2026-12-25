{{/* Shared by the Deployment and the migration Job. */}}
{{- define "container" -}}
name: {{ .Release.Name }}
image: "{{ required "image.repository is required" .Values.image.repository }}:{{ required "image.tag is required" .Values.image.tag }}"
envFrom:
  - secretRef:
      name: {{ .Release.Name }}-env
{{- if or .Values.env .Values.tls }}
env:
  {{- range $name, $value := .Values.env }}
  - name: {{ $name }}
    value: {{ $value | quote }}
  {{- end }}
  {{- if .Values.tls }}
  # Also in the migration Job, which mounts nothing and calls nobody.
  - {name: GRPC_TLS_CERT, value: /tls/tls.crt}
  - {name: GRPC_TLS_KEY, value: /tls/tls.key}
  - {name: GRPC_TLS_CA, value: /tls/ca.crt}
  {{- end }}
{{- end }}
resources:
  requests: {cpu: 50m, memory: 64Mi}
  limits: {memory: {{ .Values.memory }}}
securityContext:
  allowPrivilegeEscalation: false
  readOnlyRootFilesystem: true
  capabilities: {drop: [ALL]}
{{- end }}

{{- define "podSecurity" -}}
automountServiceAccountToken: false
securityContext:
  runAsNonRoot: true
  seccompProfile: {type: RuntimeDefault}
{{- end }}
