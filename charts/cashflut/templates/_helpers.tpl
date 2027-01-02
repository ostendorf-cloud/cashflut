{{/* SPDX-License-Identifier: Elastic-2.0 */}}

{{- define "cashflut.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "cashflut.fullname" -}}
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

{{/* The name of the resources of a component. Argument: dict "root" . "component" "api" */}}
{{- define "cashflut.componentName" -}}
{{- printf "%s-%s" (include "cashflut.fullname" .root | trunc (sub 62 (len .component) | int) | trimSuffix "-") .component }}
{{- end }}

{{- define "cashflut.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* Selector labels. Argument: dict "root" . "component" "api" */}}
{{- define "cashflut.selectorLabels" -}}
app.kubernetes.io/name: {{ include "cashflut.name" .root }}
app.kubernetes.io/instance: {{ .root.Release.Name | quote }}
app.kubernetes.io/component: {{ .component }}
{{- end }}

{{/* The labels the chart sets itself. Argument: dict "root" . "component" "api" */}}
{{- define "cashflut.chartLabels" -}}
helm.sh/chart: {{ include "cashflut.chart" .root }}
{{ include "cashflut.selectorLabels" . }}
app.kubernetes.io/version: {{ .root.Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .root.Release.Service }}
{{- end }}

{{/*
Merges maps, a later one wins. Argument: a list of maps. Sprig's `merge` would replace an empty value.
*/}}
{{- define "cashflut.mergeMaps" -}}
{{- $merged := dict }}
{{- range . }}{{ range $key, $value := . }}{{ $_ := set $merged $key $value }}{{ end }}{{ end }}
{{- with $merged }}{{ toYaml . }}{{ end }}
{{- end }}

{{/*
All labels: `additionalLabels`, then the ones of the pod, then the ones of the chart, which win.
Argument: dict "root" . "component" "api", for a pod also "extra" with its pod labels.
*/}}
{{- define "cashflut.labels" -}}
{{- include "cashflut.mergeMaps" (list .root.Values.additionalLabels .extra (include "cashflut.chartLabels" . | fromYaml)) }}
{{- end }}

{{/*
All annotations: `additionalAnnotations`, then the ones of the pod or resource, which win. Empty without any.
Argument: dict "root" ., with "extra" for the annotations of the pod or resource.
*/}}
{{- define "cashflut.annotations" -}}
{{- include "cashflut.mergeMaps" (list .root.Values.additionalAnnotations .extra) }}
{{- end }}

{{/*
The image reference of a component: the digest when set, else the tag, which defaults to the appVersion.
Argument: dict "root" . "values" .Values.api
*/}}
{{- define "cashflut.image" -}}
{{- if .values.imageDigest -}}
{{ .values.imageRepository }}@{{ .values.imageDigest }}
{{- else -}}
{{ .values.imageRepository }}:{{ default .root.Chart.AppVersion .values.imageTag }}
{{- end -}}
{{- end }}

{{/* The name of the ServiceAccount of a component. Argument: dict "root" . "component" "api" "values" .Values.api */}}
{{- define "cashflut.serviceAccountName" -}}
{{- if .values.serviceAccountCreate -}}
{{- default (include "cashflut.componentName" .) .values.serviceAccountName }}
{{- else -}}
{{- default "default" .values.serviceAccountName }}
{{- end -}}
{{- end }}

{{/* Seconds an API pod gets to stop: the drain delay, the 25 seconds of the server and a margin. */}}
{{- define "cashflut.terminationGracePeriod" -}}
{{- add (int .Values.api.shutdownDrainSeconds) 30 -}}
{{- end }}

{{/*
The security context of a pod. With `hardeningEnabled` the fixed hardened context, else the value
`podSecurityContext`, which may be empty. Argument: the values of the component.
*/}}
{{- define "cashflut.podSecurityContext" -}}
{{- if .hardeningEnabled -}}
fsGroup: 65532
runAsGroup: 65532
runAsNonRoot: true
runAsUser: 65532
seccompProfile:
  type: RuntimeDefault
{{- else if .podSecurityContext -}}
{{ toYaml .podSecurityContext }}
{{- end -}}
{{- end }}

{{/*
The security context of a container. With `hardeningEnabled` the fixed hardened context, else the value
`securityContext`, which may be empty. Argument: the values of the component.
*/}}
{{- define "cashflut.securityContext" -}}
{{- if .hardeningEnabled -}}
allowPrivilegeEscalation: false
capabilities:
  drop:
  - ALL
readOnlyRootFilesystem: true
{{- else if .securityContext -}}
{{ toYaml .securityContext }}
{{- end -}}
{{- end }}

{{/*
The address of the API for both Deployments: `publicUrl`, or `appUrl` when it is empty or the same. An
API on another origin than the web app needs its own route, so a route to another host is an error.
*/}}
{{- define "cashflut.publicUrl" -}}
{{- $app := include "cashflut.appUrl" . -}}
{{- $public := trimSuffix "/" .Values.publicUrl -}}
{{- if or (not $public) (eq $public (trimSuffix "/" $app)) -}}
{{- $app -}}
{{- else -}}
{{- $api := .Values.api -}}
{{- if and (or $api.ingressEnabled $api.httpRouteEnabled) $api.ingressHost (ne (lower $api.ingressHost) (include "cashflut.hostOf" $public)) -}}
{{- fail "api.ingressHost must be the host of publicUrl" -}}
{{- end -}}
{{- $public -}}
{{- end -}}
{{- end }}

{{- define "cashflut.appUrl" -}}
{{- if .Values.appUrl -}}
{{- .Values.appUrl -}}
{{- else -}}
https://{{ required "set appUrl or app.ingressHost" .Values.app.ingressHost }}
{{- end -}}
{{- end }}

{{/* The scheduling of a pod. Argument: the values of the component. */}}
{{- define "cashflut.scheduling" -}}
{{- with .priorityClassName }}
priorityClassName: {{ . | quote }}
{{- end }}
{{- with .nodeSelector }}
nodeSelector:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .affinity }}
affinity:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .tolerations }}
tolerations:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}

{{/* The host of an address, without scheme, path and port. */}}
{{- define "cashflut.hostOf" -}}
{{- regexReplaceAll "^[a-z]+://([^/:]+).*$" . "${1}" | lower -}}
{{- end }}

{{/* The public address of the landing page. The chart refuses a landing page on the host of the API
or of the web app: each is a site of its own at the root of its host. */}}
{{- define "cashflut.landingUrl" -}}
{{- $values := .Values.landing -}}
{{- if not (or $values.publicUrl $values.ingressHost) -}}
{{- fail "landing.enabled needs landing.publicUrl or landing.ingressHost" -}}
{{- end -}}
{{- if and $values.ingressHost (or (eq $values.ingressHost (include "cashflut.hostOf" (include "cashflut.publicUrl" .))) (eq $values.ingressHost (include "cashflut.hostOf" (include "cashflut.appUrl" .))) (eq $values.ingressHost .Values.api.ingressHost) (eq $values.ingressHost .Values.app.ingressHost)) -}}
{{- fail "landing.ingressHost must differ from the host of the API and of the web app" -}}
{{- end -}}
{{- default (printf "https://%s" $values.ingressHost) $values.publicUrl -}}
{{- end }}

{{/* Format and validate both phrases even when the landing page is disabled. */}}
{{- define "cashflut.providerCountries" -}}
{{- $codes := .Values.landing.modelProvider.country -}}
{{- if kindIs "slice" $codes -}}
{{- $countries := .Files.Get "countries.json" | mustFromJson -}}
{{- range $locale := list "de-DE" "en-US" -}}
{{- $names := list -}}
{{- range $code := $codes -}}
{{- $name := dig $code $locale "" $countries | required "landing.modelProvider.country needs assigned ISO 3166-1 alpha-2 codes" -}}
{{- $names = append $names $name -}}
{{- end -}}
{{- $phrase := last $names -}}
{{- if gt (len $names) 1 -}}
{{- $english := ternary ", or " " or " (gt (len $names) 2) -}}
{{- $phrase = print (join ", " (initial $names)) (ternary " oder " $english (eq $locale "de-DE")) $phrase -}}
{{- end -}}
{{- if or (gt (len $phrase) 200) (not (regexMatch "^[A-Za-z0-9 _.,:@/+()!?#~*-]+$" $phrase)) (regexMatch "(?i)__ss_" $phrase) -}}
{{- fail (printf "landing.modelProvider.country exceeds staticServerText restrictions for %s" $locale) -}}
{{- end }}
- name: STATIC_SERVER_VAR_MODEL_PROVIDER_COUNTRY_{{ $locale | upper | replace "-" "_" }}
  value: {{ $phrase | quote }}
{{- end -}}
{{- end -}}
{{- end }}

{{/* The environment of the landing page, as the items of an env list. An empty docsUrl links the local
documentation when enabled. An empty legal address means no link. The server reads any value
of a switch as on, also "false", so a switch that is off sets no variable. A number of days that is
`0` sets no variable either. */}}
{{- define "cashflut.landingEnv" -}}
{{- $values := .Values.landing -}}
- name: STATIC_SERVER_LISTEN_ADDR
  value: ":8080"
- name: STATIC_SERVER_PUBLIC_URL
  value: {{ include "cashflut.landingUrl" . | quote }}
- name: STATIC_SERVER_VAR_APP_URL
  value: {{ default (include "cashflut.appUrl" .) $values.appUrl | quote }}
{{- $docsUrl := $values.docsUrl }}
{{- if and (not $docsUrl) .Values.docs.enabled }}
{{- $docsUrl = include "cashflut.docsUrl" . }}
{{- end }}
{{- with $docsUrl }}
- name: STATIC_SERVER_VAR_DOCS_URL
  value: {{ . | quote }}
{{- end }}
{{- range $key := list "repositoryUrl" "imprintUrl" "privacyUrl" }}
{{- with index $values $key }}
- name: STATIC_SERVER_VAR_{{ $key | snakecase | upper }}
  value: {{ . | quote }}
{{- end }}
{{- end }}
{{- range $key := list "privacySelfHosting" "privacyHetznerHosting" "privacyCloudflare" "privacyHetznerMail" "privacyFileStore" "privacyPush" }}
{{- if index $values $key }}
- name: STATIC_SERVER_VAR_{{ $key | snakecase | upper }}
  value: "true"
{{- end }}
{{- end }}
{{- range $key := list "privacyHetznerDatabaseBackupDays" "privacyHetznerFileBackupDays" "privacyHetznerFileLockDays" }}
{{- with index $values $key }}
- name: STATIC_SERVER_VAR_{{ $key | snakecase | upper }}
  value: {{ . | int | quote }}
{{- end }}
{{- end }}
{{- with $values.modelProvider.name }}
- name: STATIC_SERVER_VAR_MODEL_PROVIDER_NAME
  value: {{ . | quote }}
{{- end }}
{{- with $values.modelProvider.country }}
{{- if kindIs "string" . }}
- name: STATIC_SERVER_VAR_MODEL_PROVIDER_COUNTRY
  value: {{ . | quote }}
{{- else }}
{{- $.providerCountries }}
{{- end }}
{{- end }}
{{- range $field := list "name" "street" "postalCode" "city" "email" "country" "phone" "representative" "register" "vatId" "contentResponsible" "dataProtection" }}
{{- with index $values.operator $field }}
- name: STATIC_SERVER_VAR_OPERATOR_{{ $field | snakecase | upper }}
  value: {{ . | quote }}
{{- end }}
{{- end }}
- name: STATIC_SERVER_BEHIND_TLS_PROXY
  value: {{ $values.behindTlsProxy | quote }}
{{- end }}

{{/* The public address of the documentation, without a slash at the end. At the root of its host the
documentation needs a host of its own. Below a path it may share one. */}}
{{- define "cashflut.docsUrl" -}}
{{- $values := .Values.docs -}}
{{- if not (or $values.publicUrl $values.ingressHost) -}}
{{- fail "docs.enabled needs docs.publicUrl or docs.ingressHost" -}}
{{- end -}}
{{- $path := trimSuffix "/" $values.ingressPath -}}
{{- $url := trimSuffix "/" (default (printf "https://%s%s" $values.ingressHost $path) $values.publicUrl) -}}
{{- if and (or $values.ingressEnabled $values.httpRouteEnabled) (ne $path (regexReplaceAll "^https?://[^/]+" $url "")) -}}
{{- fail "docs.ingressPath must be the path of docs.publicUrl" -}}
{{- end -}}
{{- if and $values.ingressHost (not $path) -}}
{{- $hosts := list .Values.api.ingressHost .Values.app.ingressHost (include "cashflut.hostOf" (include "cashflut.publicUrl" .)) (include "cashflut.hostOf" (include "cashflut.appUrl" .)) -}}
{{- if .Values.landing.enabled -}}
{{- $hosts = append (append $hosts .Values.landing.ingressHost) (include "cashflut.hostOf" (include "cashflut.landingUrl" .)) -}}
{{- end -}}
{{- if has $values.ingressHost $hosts -}}
{{- fail "docs.ingressHost must differ from the host of the API, the web app and the landing page, or docs.ingressPath must be a path of its own" -}}
{{- end -}}
{{- end -}}
{{- $url -}}
{{- end }}

{{/* The environment of the documentation, as the items of an env list. A legal address that is empty
means no link. */}}
{{- define "cashflut.docsEnv" -}}
{{- $values := .Values.docs -}}
- name: STATIC_SERVER_LISTEN_ADDR
  value: ":8080"
- name: STATIC_SERVER_PUBLIC_URL
  value: {{ include "cashflut.docsUrl" . | quote }}
{{- range $key := list "imprintUrl" "privacyUrl" }}
{{- with index $values $key }}
- name: STATIC_SERVER_VAR_{{ $key | snakecase | upper }}
  value: {{ . | quote }}
{{- end }}
{{- end }}
- name: STATIC_SERVER_BEHIND_TLS_PROXY
  value: {{ $values.behindTlsProxy | quote }}
{{- end }}

{{/* An HTTPRoute needs a parent to attach to. */}}
{{- define "cashflut.parentRefs" -}}
{{- if not .values.httpRouteParentRefs -}}
{{- fail (printf "%s.httpRouteEnabled needs %s.httpRouteParentRefs" .component .component) -}}
{{- end -}}
{{- toYaml .values.httpRouteParentRefs -}}
{{- end }}
