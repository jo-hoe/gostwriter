# gostwriter

[![Chart Version](https://img.shields.io/github/v/release/jo-hoe/gostwriter?filter=gostwriter-*&label=chart)](https://jo-hoe.github.io/gostwriter) [![App Version](https://img.shields.io/github/v/release/jo-hoe/gostwriter?filter=v*&label=app)](https://github.com/jo-hoe/gostwriter/pkgs/container/gostwriter) ![Type: application](https://img.shields.io/badge/Type-application-informational?style=flat-square)

Helm chart for deploying Gostwriter

## Source Code

* <https://github.com/jo-hoe/gostwriter>

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| affinity | object | `{}` | Affinity rules for Pod scheduling |
| b2Secret | object | `{"applicationKeyBase64":"","create":false,"enabled":false,"keyIdBase64":"","name":"b2-credentials"}` | Shared B2 credentials Secret, for running gostwriter and backblaze-index-builder against the same bucket with one set of credentials. When enabled, the B2 auth values in the rendered config.yaml are replaced by ${B2_KEY_ID_BASE64} / ${B2_APPLICATION_KEY_BASE64} references, the pod mounts the Secret via envFrom, and gostwriter decodes the base64 values at load time. Leave disabled to keep B2 credentials inline in the config (target.b2.auth). |
| b2Secret.applicationKeyBase64 | string | `""` | base64-encoded B2 application key (only used when create is true) |
| b2Secret.create | bool | `false` | Create the shared Secret here. Set true on exactly one of the two charts (gostwriter / backblaze-index-builder); false on the other, which then only references it by name. |
| b2Secret.enabled | bool | `false` | Enable the shared B2 Secret mechanism (envFrom + ${...} in config) |
| b2Secret.keyIdBase64 | string | `""` | base64-encoded B2 key id (only used when create is true) |
| b2Secret.name | string | `"b2-credentials"` | Name of the shared Secret (must match across both charts) |
| configAsSecret | bool | `true` | Provide application configuration via file only (never env): By default, the chart renders the config as a Secret and mounts it at /app/config/config.yaml |
| configRaw | string | `""` | Or provide raw config.yaml content (string). Prefer helm --set-file configRaw=path/to/config.yaml |
| cronjob | object | `{"annotations":{},"args":[],"backoffLimit":1,"command":[],"concurrencyPolicy":"Forbid","enabled":false,"env":[],"failedJobsHistoryLimit":1,"image":{"pullPolicy":"","repository":"","tag":""},"labels":{},"resources":{},"schedule":"0 2 * * *","startingDeadlineSeconds":null,"successfulJobsHistoryLimit":1,"timeZone":""}` | Optional Kubernetes CronJob for scheduled tasks This chart does not define any default job logic. Configure command/args as needed. |
| cronjob.backoffLimit | int | `1` | Job backoff limit |
| cronjob.command | list | `[]` | Container command/args for the CronJob container (required for actual work) |
| cronjob.concurrencyPolicy | string | `"Forbid"` | Concurrency policy: Allow | Forbid | Replace |
| cronjob.enabled | bool | `false` | Enable rendering a CronJob resource |
| cronjob.env | list | `[]` | Optional environment variables for the CronJob container |
| cronjob.failedJobsHistoryLimit | int | `1` | How many failed jobs to keep |
| cronjob.image | object | `{"pullPolicy":"","repository":"","tag":""}` | Image overrides for CronJob (fallback to top-level image when empty) |
| cronjob.labels | object | `{}` | Additional labels/annotations for the CronJob |
| cronjob.resources | object | `{}` | Optional resource requests/limits |
| cronjob.schedule | string | `"0 2 * * *"` | Cron schedule (standard CRON format) |
| cronjob.startingDeadlineSeconds | string | `nil` | Starting deadline seconds for missed schedules (omit or set to null to disable) |
| cronjob.successfulJobsHistoryLimit | int | `1` | How many completed jobs to keep |
| cronjob.timeZone | string | `""` | Optional Kubernetes CronJob timezone (K8s v1.27+), e.g. "Europe/Berlin" When set, renders .spec.timeZone in the CronJob. |
| existingConfigSecret | string | `""` | Reference an existing Secret that contains a `config.yaml` key (overrides chart-generated Secret/ConfigMap) |
| fullnameOverride | string | `""` | Fully override the release name |
| image.pullPolicy | string | `"IfNotPresent"` |  |
| image.repository | string | `"ghcr.io/jo-hoe/gostwriter"` |  |
| image.tag | string | `""` |  |
| imagePullSecrets | list | `[]` | Secrets to use for pulling images (for private registries) |
| ingress.annotations | object | `{}` | Annotations to add to the Ingress |
| ingress.className | string | `""` | IngressClass name |
| ingress.enabled | bool | `false` | Enable Ingress |
| ingress.hosts | list | `[{"host":"gostwriter.local","paths":[{"path":"/","pathType":"Prefix"}]}]` | Ingress host definitions |
| ingress.tls | list | `[]` | TLS configuration for the Ingress |
| llm.anthropic.apiKey | string | `""` | API key for the endpoint (optional; a proxy may inject its own) |
| llm.anthropic.baseUrl | string | `"http://localhost:8900/anthropic"` | Base URL for the Anthropic Messages endpoint. Point this at a reverse proxy exposing an /anthropic route (e.g. http://localhost:8900/anthropic) or https://api.anthropic.com. |
| llm.anthropic.instructions | string | `""` | Optional instructions prompt override |
| llm.anthropic.maxTokens | int | `0` | Maximum tokens for responses (required by the API; 0 uses a 4096 default) |
| llm.anthropic.model | string | `"anthropic--claude-4.5-sonnet"` | Model name to use |
| llm.anthropic.systemPrompt | string | `""` | Optional system prompt override |
| llm.anthropic.temperature | int | `0` | Sampling temperature |
| llm.anthropic.timeout | string | `"0"` | HTTP client timeout for LLM requests (0 uses default of 5m) |
| llm.mock.delay | string | `"2s"` | Artificial delay for mock responses |
| llm.mock.prefix | string | `"Transcribed by Mock"` | Prefix added by the mock provider |
| llm.openai.apiKey | string | `""` | API key / bearer token for the endpoint (optional; a proxy may inject its own) |
| llm.openai.baseUrl | string | `"http://localhost:8900"` | Base URL for the OpenAI-compatible endpoint. Point this at a reverse proxy (e.g. http://localhost:8900) or https://api.openai.com. |
| llm.openai.instructions | string | `""` | Optional instructions prompt override |
| llm.openai.maxTokens | int | `0` | Maximum tokens for responses (0 uses provider default) |
| llm.openai.model | string | `"gpt-5"` | Model name to use. Must be a model served over the Responses API (the gpt-5 family, e.g. gpt-5, gpt-5.4, gpt-5.5). gpt-4.1 and gpt-5-mini are Chat Completions only and will not work here. |
| llm.openai.systemPrompt | string | `""` | Optional system prompt override |
| llm.openai.temperature | int | `0` | Sampling temperature |
| llm.openai.timeout | string | `"0"` | HTTP client timeout for LLM requests (0 uses default of 5m) |
| llm.provider | string | `"openai"` | Provider selection: "mock", "openai", or "anthropic". openai is the default and transcribes images and PDFs via the Responses API; anthropic transcribes images and PDFs natively via document blocks. |
| nameOverride | string | `""` | Partially override the chart name |
| nodeSelector | object | `{}` | Node selector for Pod assignment |
| persistence | object | `{"accessModes":["ReadWriteOnce"],"enabled":false,"existingClaim":"","size":"1Gi","storageClass":""}` | Persistence for /app/data (SQLite DB and git clone cache) |
| podAnnotations | object | `{}` | Annotations to add to the Pod |
| podLabels | object | `{}` | Additional labels to add to the Pod |
| podSecurityContext | object | `{}` | Pod-level security context |
| replicaCount | int | `1` | Number of desired pod replicas |
| resources | object | `{}` | Resource requests and limits for the container |
| securityContext | object | `{}` | Container-level security context |
| server | object | `{"address":":8080","apiKey":"","callbackBackoff":"2s","callbackRetries":3,"databasePath":"","idleTimeout":"60s","maxUploadSize":"10Mi","readTimeout":"15s","shutdownGrace":"15s","storageDir":"/app/data","workerCount":4,"writeTimeout":"5m"}` | Structured configuration rendered into config.yaml (used only when configRaw is empty) |
| server.address | string | `":8080"` | HTTP bind address |
| server.apiKey | string | `""` | Optional static API key required via X-API-Key header |
| server.callbackBackoff | string | `"2s"` | Base backoff duration between callback retries |
| server.callbackRetries | int | `3` | Number of times to retry webhook callbacks |
| server.databasePath | string | `""` | SQLite DB path; default storageDir/gostwriter.db if empty |
| server.idleTimeout | string | `"60s"` | Keep-alive idle timeout for connections (no effect on in-flight requests) |
| server.maxUploadSize | string | `"10Mi"` | Max allowed upload size (e.g., 10Mi, 20MB) |
| server.readTimeout | string | `"15s"` | Maximum time to read the entire request (headers + body) |
| server.shutdownGrace | string | `"15s"` | Grace period on shutdown to wait for workers to finish |
| server.storageDir | string | `"/app/data"` | Directory inside the container where data is stored (DB, git cache) |
| server.workerCount | int | `4` | Number of worker goroutines processing jobs |
| server.writeTimeout | string | `"5m"` | Maximum time to process and write the response for a request. A full transcription runs synchronously within this window, so it must exceed the slowest expected LLM response (reasoning models on large PDFs can take minutes); too low a value cancels in-flight transcriptions. |
| service.port | int | `80` | Service port |
| service.targetPort | int | `8080` | Target container port exposed by the application |
| service.type | string | `"ClusterIP"` | Kubernetes Service type |
| serviceAccount.annotations | object | `{}` | Annotations to add to the service account |
| serviceAccount.automount | bool | `true` | Automatically mount a ServiceAccount's API credentials |
| serviceAccount.create | bool | `true` | Specifies whether a service account should be created |
| serviceAccount.name | string | `""` | The name of the service account to use. If not set and create is true, a name is generated using the fullname template |
| target | object | `{"b2":{"archive":{"enabled":false,"linkInFrontmatter":true,"path":"inbox/originals/"},"auth":{"applicationKeyBase64":"","keyId":""},"basePath":"inbox/","bucketName":"my-letters-bucket","enabled":false,"endpointUrl":"","filenameTemplate":"{{ .Timestamp.Format \"20060102-150405\" }}-{{ .JobID }}.md","namingStrategy":"template","region":"us-west-004"},"github":{"apiBaseUrl":"https://api.github.com","archive":{"enabled":false,"linkInFrontmatter":true,"path":"originals/"},"auth":{"token":""},"authorEmail":"bot@example.com","authorName":"Gostwriter Bot","basePath":"inbox/","branch":"main","commitMessageTemplate":"Add transcription {{ .JobID }}","enabled":true,"filenameTemplate":"{{ .Timestamp.Format \"20060102-150405\" }}-{{ .JobID }}.md","frontmatter":{"enabled":false},"namingStrategy":"template","repositoryName":"yourrepo","repositoryOwner":"yourorg"}}` | Single target configuration (GitHub via REST API) IMPORTANT: For Kubernetes, do NOT use env expansion inside the config. Provide the token directly inside a Secret-backed config.yaml (via configRaw or existingConfigSecret). |
| target.b2.archive | object | `{"enabled":false,"linkInFrontmatter":true,"path":"inbox/originals/"}` | Archive the original uploaded document into the bucket. Off by default. |
| target.b2.archive.enabled | bool | `false` | Enable archiving of the original document |
| target.b2.archive.linkInFrontmatter | bool | `true` | Add an `original` field to the transcription frontmatter |
| target.b2.archive.path | string | `"inbox/originals/"` | Key prefix for originals (empty co-locates with the transcription) |
| target.b2.auth.applicationKeyBase64 | string | `""` | B2 application key, base64-encoded (S3 secret access key). Encoding avoids YAML/shell quoting issues when the key contains awkward characters. Generate with: printf %s "<key>" | base64 |
| target.b2.auth.keyId | string | `""` | B2 application key id (S3 access key id) |
| target.b2.basePath | string | `"inbox/"` | Key prefix within the bucket (empty means bucket root) |
| target.b2.bucketName | string | `"my-letters-bucket"` | B2 bucket name |
| target.b2.enabled | bool | `false` | Enable/disable the Backblaze B2 (S3-compatible) target |
| target.b2.endpointUrl | string | `""` | Optional S3 endpoint override (defaults to https://s3.<region>.backblazeb2.com) |
| target.b2.filenameTemplate | string | `"{{ .Timestamp.Format \"20060102-150405\" }}-{{ .JobID }}.md"` | Go text/template for the object key; has .Timestamp, .JobID, etc. |
| target.b2.namingStrategy | string | `"template"` | Naming strategy: "template" (default) or "ai" |
| target.b2.region | string | `"us-west-004"` | Region from the bucket's S3 endpoint, e.g. "us-west-004" |
| target.github | object | `{"apiBaseUrl":"https://api.github.com","archive":{"enabled":false,"linkInFrontmatter":true,"path":"originals/"},"auth":{"token":""},"authorEmail":"bot@example.com","authorName":"Gostwriter Bot","basePath":"inbox/","branch":"main","commitMessageTemplate":"Add transcription {{ .JobID }}","enabled":true,"filenameTemplate":"{{ .Timestamp.Format \"20060102-150405\" }}-{{ .JobID }}.md","frontmatter":{"enabled":false},"namingStrategy":"template","repositoryName":"yourrepo","repositoryOwner":"yourorg"}` | GitHub target configuration (REST API) |
| target.github.apiBaseUrl | string | `"https://api.github.com"` | Optional override for the GitHub API base URL (e.g., for GH Enterprise) |
| target.github.archive | object | `{"enabled":false,"linkInFrontmatter":true,"path":"originals/"}` | Archive the original uploaded document into the repository. Off by default. |
| target.github.archive.enabled | bool | `false` | Enable archiving of the original document |
| target.github.archive.linkInFrontmatter | bool | `true` | When true, adds an `original` field to the YAML frontmatter of the transcription pointing to the archived original. Has no effect when archive.enabled is false. Defaults to true so archiving always produces a discoverable link. |
| target.github.archive.path | string | `"originals/"` | Repository sub-path where originals are committed. Leave empty ("") to co-locate originals in the same folder as the transcription (basePath); originals keep the transcription's filename but their own extension. A Markdown original cannot share the transcription folder. |
| target.github.auth.token | string | `""` | Personal access token for GitHub REST API |
| target.github.authorEmail | string | `"bot@example.com"` | Commit author email used for the commit metadata |
| target.github.authorName | string | `"Gostwriter Bot"` | Commit author name used for the commit metadata |
| target.github.basePath | string | `"inbox/"` | Base path in the repository where files are written |
| target.github.branch | string | `"main"` | Branch to use for commits |
| target.github.commitMessageTemplate | string | `"Add transcription {{ .JobID }}"` | Go text/template for commit message |
| target.github.enabled | bool | `true` | Enable/disable the GitHub target |
| target.github.filenameTemplate | string | `"{{ .Timestamp.Format \"20060102-150405\" }}-{{ .JobID }}.md"` | Go text/template for filename; has .Timestamp, .JobID, etc. |
| target.github.frontmatter | object | `{"enabled":false}` | Prepend a YAML frontmatter block to each transcription with provenance fields (source, source_hash, transcriptionDate). Off by default. |
| target.github.frontmatter.enabled | bool | `false` | Enable frontmatter generation |
| target.github.namingStrategy | string | `"template"` | Naming strategy for the output file. "template" uses filenameTemplate (default behaviour). "ai" asks the LLM for a descriptive slug (reusing the transcription conversation for prompt-cache reuse) and prepends a full timestamp, producing "YYYYMMDD-HHMMSS-<slug>.md" with automatic collision avoidance. The "ai" strategy does not require filenameTemplate. |
| target.github.repositoryOwner | string | `"yourorg"` | GitHub repository owner and name |
| tolerations | list | `[]` | Tolerations for Pod assignment |
