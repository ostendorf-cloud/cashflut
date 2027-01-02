# cashflut

The Cashflut API server and web app with an optional landing page and documentation site.

**Homepage:** <https://github.com/ostendorf-cloud/cashflut>

The chart installs the API server and the web app, each as a Deployment with a Service, and runs the database migration as a Job before an install and before an upgrade. Both probes are on, the containers are hardened by default, and the chart can create Ingresses or Gateway API HTTPRoutes, ServiceAccounts and NetworkPolicies. It installs no database and no sign-in provider: you need a PostgreSQL 18 database with the three roles of Cashflut and an OpenID Connect client. With `landing.enabled` it also installs the landing page, a static product page on a host of its own, which is off by default. Set `docs.enabled` to install the documentation site on its own host or under a path such as `/docs` on a shared host. It is off by default.

Create the namespace and the five Secrets. The values name them, and the chart never holds their content. The server connects as the role `cashflut_app`, its sign-in as the role `cashflut_accounts`, the migration as the owner of the database:

```sh
kubectl create namespace cashflut
kubectl --namespace cashflut create secret generic cashflut-database \
  --from-literal=url='postgres://cashflut_app:PASSWORD@db.example.com:5432/cashflut?sslmode=verify-full'
kubectl --namespace cashflut create secret generic cashflut-database-accounts \
  --from-literal=url='postgres://cashflut_accounts:PASSWORD@db.example.com:5432/cashflut?sslmode=verify-full'
kubectl --namespace cashflut create secret generic cashflut-database-owner \
  --from-literal=url='postgres://cashflut:PASSWORD@db.example.com:5432/cashflut?sslmode=verify-full'
kubectl --namespace cashflut create secret generic cashflut-oidc --from-literal=clientSecret=CLIENT_SECRET
kubectl --namespace cashflut create secret generic cashflut-key --from-literal=key="$(openssl rand -base64 32)"
```

Adapt [the example values](ci/minimal-values.yaml) to your host and provider and save them as `my-values.yaml`. Add your verified email address to `api.allowedEmails`. Choose a chart that supports `api.accountsDatabaseUrlSecretName`. Version 0.5.0 lacks this setting. `<version>` is the number of a [release](https://github.com/ostendorf-cloud/cashflut/releases) without the `v`:

```sh
helm install cashflut oci://ghcr.io/ostendorf-cloud/charts/cashflut --version <version> \
  --namespace cashflut --values my-values.yaml --wait
helm test cashflut --namespace cashflut
```

The API answers on port 8080 and serves its metrics on port 9090, which the Service does not expose. Set `networkPolicyMetricsFrom` to let a scraper reach them.

An Ingress, gateway or proxy in front of the API has to let request bodies of 11 MiB through. Many controllers have a lower limit by default.

By default, the web app and the API share one host, the one of `appUrl`: the API takes `/v1`, the web app takes the rest. [The example values for one host](ci/one-host-values.yaml) show it. To give the API a host of its own, set `publicUrl` and `api.ingressHost`:

```yaml
appUrl: "https://app.example.com"
publicUrl: "https://api.example.com"
api:
  ingressEnabled: true
  ingressHost: "api.example.com"
app:
  ingressEnabled: true
  ingressHost: "app.example.com"
```

Both addresses need the same scheme and the same registrable domain, and both hosts need DNS and a TLS certificate. Before you change the host of an installation, follow the [steps to move the API](https://github.com/ostendorf-cloud/cashflut/blob/main/docs/05.operations/6.api-host.md): the redirect URIs change, and everybody signs in again. An upgrade from a version without the accounts of accounts-go follows the [steps for the switch](https://github.com/ostendorf-cloud/cashflut/blob/main/docs/05.operations/4.switch-to-shared-accounts.md).

Settings without a value of their own, such as the `OTEL_*` variables of OpenTelemetry, go into `api.extraEnv`.

## Source Code

* <https://github.com/ostendorf-cloud/cashflut>

## Requirements

Kubernetes: `>=1.30.0-0`

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| additionalAnnotations | object | `{}` | Annotations added to the metadata of every resource and of the pods. An annotation of the pod or resource wins on the same key. |
| additionalLabels | object | `{}` | Labels added to the metadata of every resource and of the pods. A label of the pod or of the chart wins on the same key. |
| api.accountsDatabaseUrlSecretKey | string | `"url"` | Key in that Secret. |
| api.accountsDatabaseUrlSecretName | string | `""` | Name of the existing Secret that holds the connection string of the role `cashflut_accounts`, which the sign-in uses (`CASHFLUT_ACCOUNTS_DATABASE_URL`). Required. |
| api.affinity | object | `{}` | Affinity of the pod. |
| api.aiAllowOwn | bool | `true` | Allow people and households to set their own model (`CASHFLUT_AI_ALLOW_OWN`). |
| api.aiDailyTokens | string | `""` | Tokens a day for the whole installation, 10000 to 1000000000 (`CASHFLUT_AI_DAILY_TOKENS`). Required with `api.aiUrl`. |
| api.aiModel | string | `""` | Name of the model (`CASHFLUT_AI_MODEL`). Required with `api.aiUrl`. |
| api.aiOperatorSubjects | string | `""` | Comma-separated space UUIDs allowed to use the operator model. Empty allows all (`CASHFLUT_AI_OPERATOR_SUBJECTS`). |
| api.aiReasoningEffort | string | `""` | Reasoning effort for questions and category suggestions (`CASHFLUT_AI_REASONING_EFFORT`). Leave empty to omit `reasoning_effort`. Choose a level your model supports from `none`, `minimal`, `low`, `medium`, `high`, `xhigh` or `max`. |
| api.aiSubjectDailyTokens | string | `""` | Daily operator tokens per space in UTC. Empty sets no space limit and zero denies use (`CASHFLUT_AI_SUBJECT_DAILY_TOKENS`). |
| api.aiTokenSecretKey | string | `"token"` | Key in that Secret. |
| api.aiTokenSecretName | string | `""` | Name of an existing Secret that holds the token of the server (`CASHFLUT_AI_TOKEN`). Empty sends none. |
| api.aiUrl | string | `""` | Address of an OpenAI-compatible server, before `/chat/completions` (`CASHFLUT_AI_URL`). Public addresses require HTTPS. Empty leaves only permitted own models. |
| api.allowedEmails | list | `[]` | E-mail addresses that may sign in (`CASHFLUT_ALLOWED_EMAILS`). Required. |
| api.allowedHosts | list | `[]` | Host names the API answers to besides the one of `publicUrl` (`CASHFLUT_ALLOWED_HOSTS`). |
| api.databaseUrlSecretKey | string | `"url"` | Key in that Secret. |
| api.databaseUrlSecretName | string | `""` | Name of the existing Secret that holds the connection string of the role `cashflut_app` (`CASHFLUT_DATABASE_URL`). Required. |
| api.encryptionKeySecretKey | string | `"key"` | Key in that Secret. |
| api.encryptionKeySecretName | string | `""` | Name of the existing Secret that holds the encryption key (`CASHFLUT_SECRETS_ENCRYPTION_KEY`), 32 random bytes in base64. Required. A new key makes every authenticator app and every stored bank key useless. |
| api.extraEnv | list | `[]` | More environment variables of the server, in the form of a container `env` list. An entry may use `valueFrom`. Settings without a value of their own go here, such as `CASHFLUT_ENABLEBANKING_URL`, `CASHFLUT_DB_WAIT` and the `OTEL_*` variables of OpenTelemetry. |
| api.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| api.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| api.hardeningEnabled | bool | `true` | Hardening of the pod and the container: non-root user 65532, read-only root file system, no capabilities, no privilege escalation and the seccomp profile `RuntimeDefault`. With `false` the chart uses `podSecurityContext` and `securityContext` as they are. |
| api.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| api.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute. The chart does not create the Gateway. It needs `api.ingressHost`. |
| api.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute. Required with `api.httpRouteEnabled`, for example `[{name: gateway, namespace: infra}]`. |
| api.imageDigest | string | `""` | Digest of the API image, for example `sha256:...`. It replaces the tag. |
| api.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the API image. |
| api.imageRepository | string | `"ghcr.io/ostendorf-cloud/cashflut-api"` | Repository of the API image. |
| api.imageTag | string | `""` | Tag of the API image. Empty means the `appVersion` of the chart. |
| api.ingressAnnotations | object | `{}` | Annotations of the Ingress, for example the ones of the certificate issuer. The Ingress has to let request bodies of 11 MiB through, so raise a lower limit of your controller here. |
| api.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| api.ingressEnabled | bool | `false` | Create an Ingress. It needs `api.ingressHost`. |
| api.ingressHost | string | `""` | Host name of the Ingress and the HTTPRoute: the host of `publicUrl`, or the one of `appUrl` when `publicUrl` is empty. |
| api.ingressPath | string | `"/v1"` | Path of the Ingress and the HTTPRoute. Everything a browser calls on the server is below `/v1`, so the API can share the host of the web app. |
| api.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| api.logLevel | string | `"info"` | Log level: `debug`, `info`, `warn` or `error` (`CASHFLUT_LOG_LEVEL`). The migration uses it too. |
| api.nodeSelector | object | `{}` | Node selector of the pod. |
| api.objectStoreAccessKeySecretKey | string | `"accessKey"` | Key of the access key in that Secret. |
| api.objectStoreBucket | string | `""` | Name of an existing bucket without versioning (`CASHFLUT_OBJECT_STORE_BUCKET`). Required with `api.objectStoreEndpoint`. |
| api.objectStoreEndpoint | string | `""` | Address of an S3 store for the receipts of the tax marks, the contract documents and the account pictures, such as `https://s3.example.com`, without a path (`CASHFLUT_OBJECT_STORE_ENDPOINT`). Empty stores no file. |
| api.objectStoreRegion | string | `""` | Region of the store (`CASHFLUT_OBJECT_STORE_REGION`). Empty uses the default of the server, `us-east-1`. |
| api.objectStoreSecretKeySecretKey | string | `"secretKey"` | Key of the secret key in that Secret. |
| api.objectStoreSecretName | string | `""` | Name of the existing Secret that holds the access key and the secret key of the store (`CASHFLUT_OBJECT_STORE_ACCESS_KEY`, `CASHFLUT_OBJECT_STORE_SECRET_KEY`). Required with `api.objectStoreEndpoint`. |
| api.oidcClientId | string | `""` | Client ID at the provider (`CASHFLUT_OIDC_CLIENT_ID`). Required. Its redirect URI is `publicUrl` plus `/v1/auth/callback`. Without `publicUrl`, it is `appUrl` plus that path. |
| api.oidcClientSecretKey | string | `"clientSecret"` | Key in that Secret. |
| api.oidcClientSecretName | string | `""` | Name of the existing Secret that holds the client secret of the provider (`CASHFLUT_OIDC_CLIENT_SECRET`). Required. |
| api.oidcIcon | string | `""` | Set to keycloak for a Keycloak issuer. |
| api.oidcIssuer | string | `""` | Issuer of the OpenID Connect provider, with `https` (`CASHFLUT_OIDC_ISSUER`). Required. |
| api.oidcName | string | `""` | Label on the sign-in button. Defaults to the issuer host. |
| api.podAnnotations | object | `{}` | Annotations of the pod. |
| api.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| api.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| api.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| api.replicaCount | int | `1` | Number of API pods. The state is in the database, so more than one works. The rate limits count per pod. |
| api.resources | object | `{}` | Resource requests and limits of the container. Empty by default, for example `{requests: {cpu: 50m, memory: 32Mi}, limits: {memory: 128Mi}}`. |
| api.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| api.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| api.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| api.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the resources of this component. |
| api.serviceAnnotations | object | `{}` | Annotations of the Service. |
| api.servicePort | int | `8080` | Port of the Service of the API. |
| api.serviceType | string | `"ClusterIP"` | Type of the Service. |
| api.sessionTtl | string | `""` | Lifetime of a session, for example `24h` (`CASHFLUT_SESSION_TTL`). Empty uses the default of the server, 7 days. |
| api.shutdownDrainSeconds | int | `5` | Seconds the server waits between failing `/readyz` and closing the listener (`CASHFLUT_SHUTDOWN_DRAIN_DELAY`), 0 to 60. The pod gets this plus 30 seconds to stop. |
| api.smtpFrom | string | `""` | Sender address with optional display name. |
| api.smtpHost | string | `""` | SMTP server. Leave the mail settings empty to disable delivery. |
| api.smtpPasswordSecretKey | string | `"password"` | Key of the SMTP password in that Secret. |
| api.smtpPasswordSecretName | string | `""` | Existing Secret for `CASHFLUT_SMTP_PASSWORD`. |
| api.smtpPort | string | `""` | SMTP port as a string, for example `"465"`. The server defaults to 587. |
| api.smtpTls | string | `""` | Use starttls (default) or tls for implicit TLS. |
| api.smtpUser | string | `""` | SMTP login. Requires a password. |
| api.tolerations | list | `[]` | Tolerations of the pod. |
| api.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| api.trustedProxyHeader | string | `""` | Header in which a trusted proxy sends the address of the client, for example `X-Forwarded-For` (`CASHFLUT_TRUSTED_PROXY_HEADER`). Empty uses the address of the connection. |
| api.vapidPrivateKeySecretKey | string | `"privateKey"` | Key in that Secret. |
| api.vapidPrivateKeySecretName | string | `""` | Name of the existing Secret that holds the private VAPID key (`CASHFLUT_VAPID_PRIVATE_KEY`). Required with `api.vapidPublicKey`. |
| api.vapidPublicKey | string | `""` | Public VAPID key in base64url (`CASHFLUT_VAPID_PUBLIC_KEY`). It switches notifications on. Empty sends none. |
| api.vapidSubject | string | `""` | Sender of the notifications, a `mailto:` or `https://` address (`CASHFLUT_VAPID_SUBJECT`). Required with `api.vapidPublicKey`. |
| app.affinity | object | `{}` | Affinity of the pod. |
| app.behindTlsProxy | bool | `true` | A proxy in front of the web app ends TLS (`STATIC_SERVER_BEHIND_TLS_PROXY`). |
| app.extraEnv | list | `[]` | More environment variables of the web app container, in the form of a container `env` list. |
| app.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| app.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| app.hardeningEnabled | bool | `true` | Hardening of the pod and the container: non-root user 65532, read-only root file system, no capabilities, no privilege escalation and the seccomp profile `RuntimeDefault`. With `false` the chart uses `podSecurityContext` and `securityContext` as they are. |
| app.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| app.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute. The chart does not create the Gateway. It needs `app.ingressHost`. |
| app.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute. Required with `app.httpRouteEnabled`, for example `[{name: gateway, namespace: infra}]`. |
| app.imageDigest | string | `""` | Digest of the web app image, for example `sha256:...`. It replaces the tag. |
| app.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the web app image. |
| app.imageRepository | string | `"ghcr.io/ostendorf-cloud/cashflut-app"` | Repository of the web app image. |
| app.imageTag | string | `""` | Tag of the web app image. Empty means the `appVersion` of the chart. |
| app.imprintUrl | string | `""` | Address of the imprint, which the web app links. Empty means no link. |
| app.ingressAnnotations | object | `{}` | Annotations of the Ingress, for example the ones of the certificate issuer. |
| app.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| app.ingressEnabled | bool | `false` | Create an Ingress. It needs `app.ingressHost`. |
| app.ingressHost | string | `""` | Host name of the Ingress and the HTTPRoute. |
| app.ingressPath | string | `"/"` | Path of the Ingress and the HTTPRoute. The address of the web app (`appUrl`) has no path, so keep `/`. |
| app.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| app.nodeSelector | object | `{}` | Node selector of the pod. |
| app.podAnnotations | object | `{}` | Annotations of the pod. |
| app.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| app.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| app.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| app.privacyUrl | string | `""` | Address of the privacy notice, which the web app links. Empty means no link. |
| app.replicaCount | int | `1` | Number of web app pods. |
| app.resources | object | `{}` | Resource requests and limits of the container. Empty by default, for example `{requests: {cpu: 50m, memory: 32Mi}, limits: {memory: 128Mi}}`. |
| app.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| app.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| app.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| app.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the resources of this component. |
| app.serviceAnnotations | object | `{}` | Annotations of the Service. |
| app.servicePort | int | `8080` | Port of the Service of the web app. |
| app.serviceType | string | `"ClusterIP"` | Type of the Service. |
| app.tolerations | list | `[]` | Tolerations of the pod. |
| app.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| appUrl | string | `""` | Address of the web app (`CASHFLUT_APP_URL`), with `https` and without a path. Empty means `https://` plus `app.ingressHost`. Passkeys are bound to its host name. |
| docs.affinity | object | `{}` | Affinity of the pod. |
| docs.behindTlsProxy | bool | `true` | A proxy in front of the documentation site ends TLS (`STATIC_SERVER_BEHIND_TLS_PROXY`). |
| docs.enabled | bool | `false` | Install the documentation site. It needs `docs.publicUrl` or `docs.ingressHost`. |
| docs.extraEnv | list | `[]` | More environment variables of the documentation site container, in the form of a container `env` list. |
| docs.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| docs.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| docs.hardeningEnabled | bool | `true` | Hardening of the pod and the container: non-root user 65532, read-only root file system, no capabilities, no privilege escalation and the seccomp profile `RuntimeDefault`. With `false` the chart uses `podSecurityContext` and `securityContext` as they are. |
| docs.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| docs.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute. The chart does not create the Gateway. It needs `docs.ingressHost`. |
| docs.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute. Required with `docs.httpRouteEnabled`, for example `[{name: gateway, namespace: infra}]`. |
| docs.imageDigest | string | `""` | Digest of the documentation site image, for example `sha256:...`. It replaces the tag. |
| docs.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the documentation site image. |
| docs.imageRepository | string | `"ghcr.io/ostendorf-cloud/cashflut-docs"` | Repository of the documentation site image. |
| docs.imageTag | string | `""` | Tag of the documentation site image. Empty means the `appVersion` of the chart. |
| docs.imprintUrl | string | `""` | Address of the imprint. Empty means no link. |
| docs.ingressAnnotations | object | `{}` | Annotations of the Ingress, for example the ones of the certificate issuer. |
| docs.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| docs.ingressEnabled | bool | `false` | Create an Ingress. It needs `docs.ingressHost`. |
| docs.ingressHost | string | `""` | Host name of the Ingress and the HTTPRoute. |
| docs.ingressPath | string | `"/"` | Path of the Ingress and the HTTPRoute. The site serves its pages below this path, so the proxy must keep it intact. Use a path such as `/docs` to share a host. |
| docs.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| docs.nodeSelector | object | `{}` | Node selector of the pod. |
| docs.podAnnotations | object | `{}` | Annotations of the pod. |
| docs.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| docs.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| docs.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| docs.privacyUrl | string | `""` | Address of the privacy notice. Empty means no link. |
| docs.publicUrl | string | `""` | Public address of the documentation site (`STATIC_SERVER_PUBLIC_URL`). Canonical links and the sitemap carry it. Empty means `https://` plus `docs.ingressHost` and `docs.ingressPath`. |
| docs.replicaCount | int | `1` | Number of documentation site pods. |
| docs.resources | object | `{}` | Resource requests and limits of the container. Empty by default, for example `{requests: {cpu: 50m, memory: 352Mi}, limits: {memory: 352Mi}}`. |
| docs.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| docs.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| docs.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| docs.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the resources of this component. |
| docs.serviceAnnotations | object | `{}` | Annotations of the Service. |
| docs.servicePort | int | `8080` | Port of the Service of the documentation site. |
| docs.serviceType | string | `"ClusterIP"` | Type of the Service. |
| docs.tolerations | list | `[]` | Tolerations of the pod. |
| docs.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| fullnameOverride | string | `""` | Replaces the base name of every resource. |
| imagePullSecrets | list | `[]` | Names of existing image pull Secrets, for example `[{name: registry-pull}]`. |
| landing.affinity | object | `{}` | Affinity of the pod. |
| landing.appUrl | string | `""` | Address of the web app that the page links. Empty means `appUrl` of the chart. |
| landing.behindTlsProxy | bool | `true` | A proxy in front of the landing page ends TLS (`STATIC_SERVER_BEHIND_TLS_PROXY`). |
| landing.docsUrl | string | `""` | Address of the documentation that the page links. With `docs.enabled`, an empty value uses the documentation site of this chart. Otherwise it keeps the image default, `https://docs.cashflut.de`. |
| landing.enabled | bool | `false` | Install the landing page. It needs `landing.publicUrl` or `landing.ingressHost`, on a host that neither the API nor the web app uses. |
| landing.extraEnv | list | `[]` | More environment variables of the landing page container, in the form of a container `env` list. |
| landing.extraVolumeMounts | list | `[]` | More volume mounts of the container, in the form of a container `volumeMounts` list. |
| landing.extraVolumes | list | `[]` | More volumes of the pod, in the form of a pod `volumes` list. |
| landing.hardeningEnabled | bool | `true` | Hardening of the pod and the container: non-root user 65532, read-only root file system, no capabilities, no privilege escalation and the seccomp profile `RuntimeDefault`. With `false` the chart uses `podSecurityContext` and `securityContext` as they are. |
| landing.httpRouteAnnotations | object | `{}` | Annotations of the HTTPRoute. |
| landing.httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute. The chart does not create the Gateway. It needs `landing.ingressHost`. |
| landing.httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute. Required with `landing.httpRouteEnabled`, for example `[{name: gateway, namespace: infra}]`. |
| landing.imageDigest | string | `""` | Digest of the landing page image, for example `sha256:...`. It replaces the tag. |
| landing.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the landing page image. |
| landing.imageRepository | string | `"ghcr.io/ostendorf-cloud/cashflut-landing"` | Repository of the landing page image. |
| landing.imageTag | string | `""` | Tag of the landing page image. Empty means the `appVersion` of the chart. |
| landing.imprintUrl | string | `""` | Address of the imprint that the footer links, for example the `/imprint` of this page. Empty means no link. |
| landing.ingressAnnotations | object | `{}` | Annotations of the Ingress, for example the ones of the certificate issuer. |
| landing.ingressClassName | string | `""` | Class of the Ingress. Empty uses the default class of the cluster. |
| landing.ingressEnabled | bool | `false` | Create an Ingress. It needs `landing.ingressHost`. |
| landing.ingressHost | string | `""` | Host name of the Ingress and the HTTPRoute. |
| landing.ingressPath | string | `"/"` | Path of the Ingress and the HTTPRoute. The page is served at the root of its host, so keep `/`. |
| landing.ingressTlsSecret | string | `""` | Name of the Secret with the TLS certificate. Empty creates no TLS section. |
| landing.modelProvider.country | string or list | `""` | Shown only with a provider name. Empty omits the country. Text such as `DE` appears unchanged in both languages. A nonempty list of assigned uppercase ISO 3166-1 alpha-2 codes such as `[DE, FI]` gives German and English names in order. Each phrase allows up to 200 ASCII letters, digits, spaces or `- _ . , : @ / + ( ) ! ? # ~ *`. The sequence `__ss_` is reserved in any case. |
| landing.modelProvider.name | string | `""` | Name of the provider, or your own when you run the model. Set it for an operator model. Empty hides the operator name but keeps the disclosure for own models. Up to 200 ASCII letters, digits, spaces or `- _ . , : @ / + ( ) ! ? # ~ *`. The sequence `__ss_` is reserved in any case. |
| landing.nodeSelector | object | `{}` | Node selector of the pod. |
| landing.operator.city | string | `""` | City. |
| landing.operator.contentResponsible | string | `""` | Person responsible for the content. |
| landing.operator.country | string | `""` | Country. |
| landing.operator.dataProtection | string | `""` | Data protection contact. |
| landing.operator.email | string | `""` | Email address. |
| landing.operator.name | string | `""` | Name of the operator. |
| landing.operator.phone | string | `""` | Phone number. |
| landing.operator.postalCode | string | `""` | Postal code. |
| landing.operator.register | string | `""` | Register entry. |
| landing.operator.representative | string | `""` | Person who represents the operator. |
| landing.operator.street | string | `""` | Street and house number. |
| landing.operator.vatId | string | `""` | VAT ID. |
| landing.podAnnotations | object | `{}` | Annotations of the pod. |
| landing.podLabels | object | `{}` | Labels of the pod, added to the labels of the chart. |
| landing.podSecurityContext | object | `{}` | Pod security context. Used only with `hardeningEnabled: false`. |
| landing.priorityClassName | string | `""` | Name of the PriorityClass of the pod. Empty sets none. |
| landing.privacyCloudflare | bool | `false` | The privacy page describes the proxy of Cloudflare. |
| landing.privacyFileStore | bool | `false` | The privacy page describes receipts, contract documents and account pictures. Set it when `api` has a file store. |
| landing.privacyHetznerDatabaseBackupDays | int | `0` | Longest time in days that a deleted record stays in the database backups at Hetzner Online GmbH in Germany. The privacy page then names these backups. `0` means no such text. |
| landing.privacyHetznerFileBackupDays | int | `0` | Longest time in days that a deleted or replaced receipt or contract document stays in copies at Hetzner Online GmbH in Germany that expire by themselves. The privacy page then names these copies. `0` means no such text. |
| landing.privacyHetznerFileLockDays | int | `0` | Days for which each copy of a receipt or contract document at Hetzner Online GmbH in Germany is locked, counted from the copy, when the copies stay until someone deletes them. The privacy page then names these copies. `0` means no such text. |
| landing.privacyHetznerHosting | bool | `false` | The privacy page says that the site runs on a rented server in the European Union. |
| landing.privacyHetznerMail | bool | `false` | The privacy page says that your mail server runs at Hetzner. |
| landing.privacyPush | bool | `false` | The privacy page describes push notifications. Set it when `api` has a VAPID pair. |
| landing.privacySelfHosting | bool | `false` | The privacy page says that you host on your own hardware in Germany. |
| landing.privacyUrl | string | `""` | Address of the privacy notice that the footer links, for example the `/privacy` of this page. Empty means no link. |
| landing.publicUrl | string | `""` | Public address of the landing page (`STATIC_SERVER_PUBLIC_URL`). Canonical links and the sitemap carry it. Empty means `https://` plus `landing.ingressHost`. |
| landing.replicaCount | int | `1` | Number of landing page pods. |
| landing.repositoryUrl | string | `""` | Address of the repository that the page links. Empty keeps the default of the image. |
| landing.resources | object | `{}` | Resource requests and limits of the container. Empty by default, for example `{requests: {cpu: 50m, memory: 32Mi}, limits: {memory: 128Mi}}`. |
| landing.securityContext | object | `{}` | Container security context. Used only with `hardeningEnabled: false`. |
| landing.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount. |
| landing.serviceAccountCreate | bool | `true` | Create a ServiceAccount. The pod mounts no token. |
| landing.serviceAccountName | string | `""` | Name of the ServiceAccount. Empty means the name of the resources of this component. |
| landing.serviceAnnotations | object | `{}` | Annotations of the Service. |
| landing.servicePort | int | `8080` | Port of the Service of the landing page. |
| landing.serviceType | string | `"ClusterIP"` | Type of the Service. |
| landing.tolerations | list | `[]` | Tolerations of the pod. |
| landing.topologySpreadConstraints | list | `[]` | Topology spread constraints of the pod. |
| migrate.databaseUrlSecretKey | string | `"url"` | Key in that Secret. |
| migrate.databaseUrlSecretName | string | `""` | Name of the existing Secret that holds the connection string of the owner of the database (`CASHFLUT_MIGRATE_DATABASE_URL`). Required. |
| migrate.deadlineSeconds | int | `240` | Seconds the Job may run. Keep it below the timeout of Helm, which is 5 minutes by default. |
| migrate.extraEnv | list | `[]` | More environment variables of the migration, in the form of a container `env` list, for example `CASHFLUT_DB_WAIT`. |
| migrate.importAccounts | bool | `false` | Import the people of a version before the accounts of accounts-go, after the migration (`cashflut import-accounts`). Switch it on for the one upgrade that has people to import, with the old server stopped. |
| migrate.resources | object | `{}` | Resource requests and limits of the container of the Job. |
| nameOverride | string | `""` | Replaces the chart name in resource names. |
| networkPolicyEnabled | bool | `false` | Create a NetworkPolicy for the API, the web app and each enabled site (landing page and documentation). The policies limit ingress only. |
| networkPolicyIngressFrom | list | `[]` | Peers that may reach the HTTP port, in the form of `NetworkPolicy` `from` entries. Empty allows every source. |
| networkPolicyMetricsFrom | list | `[]` | Peers that may reach the metrics port of the API, in the form of `NetworkPolicy` `from` entries. Empty creates no rule for the port, so no source may reach it. |
| publicUrl | string | `""` | Address of the API as browsers reach it (`CASHFLUT_PUBLIC_URL`), for example `https://api.example.com`, without a path. It has the scheme and the registrable domain of `appUrl`. The redirect URIs of the sign-in, the bank and the depot provider are on it. Empty means `appUrl`, so the web app and the API share one host. |
