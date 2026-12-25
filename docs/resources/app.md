---
page_title: "DigitalOcean: digitalocean_app"
subcategory: "App Platform"
---

# digitalocean_app

Provides a DigitalOcean App resource.

## Example Usage

To create an app, provide a [DigitalOcean app spec](https://docs.digitalocean.com/products/app-platform/reference/app-spec/) specifying the app's components.

### Basic Example

```hcl
resource "digitalocean_app" "golang-sample" {
  spec {
    name   = "golang-sample"
    region = "ams"

    service {
      name               = "go-service"
      instance_count     = 1
      instance_size_slug = "apps-s-1vcpu-1gb"

      git {
        repo_clone_url = "https://github.com/digitalocean/sample-golang.git"
        branch         = "main"
      }
    }
  }
}
```

### Static Site Example

```hcl
resource "digitalocean_app" "static-site-example" {
  spec {
    name   = "static-site-example"
    region = "ams"

    static_site {
      name          = "sample-jekyll"
      build_command = "bundle exec jekyll build -d ./public"
      output_dir    = "/public"

      git {
        repo_clone_url = "https://github.com/digitalocean/sample-jekyll.git"
        branch         = "main"
      }
    }
  }
}
```

### Multiple Components Example

```hcl
resource "digitalocean_app" "mono-repo-example" {
  spec {
    name   = "mono-repo-example"
    region = "ams"
    domain {
      name = "foo.example.com"
    }

    alert {
      rule = "DEPLOYMENT_FAILED"

      # Setup alert destination (optional)
      # If left empty, email will be set to the team's default email
      destinations {
        emails = ["team.member1@org.com", "team.member2@org.com"]
        slack_webhooks {
          channel = "@user1"
          url     = "https://hooks.slack.com/slack-url"
        }
      }
    }

    # Build a Go project in the api/ directory that listens on port 3000
    # and serves it at https://foo.example.com/api
    service {
      name               = "go-api"
      instance_count     = 2
      instance_size_slug = "apps-s-1vcpu-1gb"

      github {
        branch         = "main"
        deploy_on_push = true
        repo           = "username/repo"
      }

      source_dir = "api/"
      http_port  = 3000

      alert {
        value    = 75
        operator = "GREATER_THAN"
        window   = "TEN_MINUTES"
        rule     = "CPU_UTILIZATION"

        # Setup alert destination (optional)
        # If left empty, email will be set to the team's default email
        destinations {
          emails = ["team.member1@org.com", "team.member2@org.com"]
          slack_webhooks {
            channel = "@user1"
            url     = "https://hooks.slack.com/slack-url"
          }
        }
      }

      log_destination {
        name = "MyLogs"
        papertrail {
          endpoint = "syslog+tls://example.com:12345"
        }
      }

      run_command = "bin/api"
    }

    # Builds a static site in the project's root directory
    # and serves it at https://foo.example.com/
    static_site {
      name          = "web"
      build_command = "npm run build"

      bitbucket {
        branch         = "main"
        deploy_on_push = true
        repo           = "username/repo"
      }
    }

    database {
      name       = "starter-db"
      engine     = "PG"
      production = false
    }

    ingress {
      rule {
        component {
          name = "api"
        }
        match {
          path {
            prefix = "/api"
          }
        }
      }

      rule {
        component {
          name = "web"
        }

        match {
          path {
            prefix = "/"
          }
        }
      }
    }

    vpc {
      id = "c22d8f48-4bc4-49f5-8ca0-58e7164427ac"
    }
  }
}
```

### Log Destination Example with Opensearch

```hcl
resource "digitalocean_app" "golang-sample" {
  spec {
    name   = "golang-sample"
    region = "ams"

    service {
      name               = "go-service"
      instance_count     = 1
      instance_size_slug = "apps-s-1vcpu-1gb"

      git {
        repo_clone_url = "https://github.com/digitalocean/sample-golang.git"
        branch         = "main"
      }

      log_destination {
        name = "MyLogs"
        open_search {
          endpoint = "https://something:1234"
          basic_auth {
            user     = "user"
            password = "hi"
          }
        }
      }
    }
  }
}
```

### Edge Controls Example

```hcl
resource "digitalocean_app" "golang-sample" {
  spec {
    name                            = "golang-sample"
    region                          = "ams"
    disable_edge_cache              = true
    disable_email_obfuscation       = false
    enhanced_threat_control_enabled = true

    service {
      name               = "go-service"
      instance_count     = 1
      instance_size_slug = "apps-s-1vcpu-1gb"

      git {
        repo_clone_url = "https://github.com/digitalocean/sample-golang.git"
        branch         = "main"
      }
    }
  }
}
```

### Maintenance Example

```hcl
resource "digitalocean_app" "maintenance-example" {
  spec {
    name   = "maintenance-example"
    region = "ams"

    # Enable maintenance mode with a custom offline page
    maintenance {
      enabled          = true
      offline_page_url = "https://example.com/maintenance.html"
    }

    service {
      name               = "go-service"
      instance_count     = 1
      instance_size_slug = "apps-s-1vcpu-1gb"

      git {
        repo_clone_url = "https://github.com/digitalocean/sample-golang.git"
        branch         = "main"
      }
    }
  }
}
```

### Secret Environment Variable Example

`secret_env` keeps the value out of the Terraform state. Change `value_wo_version` to send a new value. Pass the value through an ephemeral variable to also keep it out of saved plan files.

```hcl
variable "api_token" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "digitalocean_app" "secret-env-example" {
  spec {
    name   = "secret-env-example"
    region = "ams"

    service {
      name               = "go-service"
      instance_count     = 1
      instance_size_slug = "apps-s-1vcpu-1gb"

      secret_env {
        key              = "API_TOKEN"
        value_wo         = var.api_token
        value_wo_version = 1
        scope            = "RUN_TIME"
      }

      git {
        repo_clone_url = "https://github.com/digitalocean/sample-golang.git"
        branch         = "main"
      }
    }
  }
}
```
## Argument Reference

The following arguments are supported:

- `spec` - (Required) A DigitalOcean App spec describing the app.

* `name` - (Required) The name of the app. Must be unique across all apps in the same account.
* `region` - The slug for the DigitalOcean data center region hosting the app.
* `disable_edge_cache` - A boolean indicating whether to disable the edge cache for this app. Default: `false`. Available only for non-static sites. Requires custom domains and applies to all the domains of the app.
* `disable_email_obfuscation` - A boolean indicating whether to disable email obfuscation for this app. Default: `false`. Requires custom domains and applies to all the domains of the app.
* `enhanced_threat_control_enabled` - A boolean, when set to `true`, enables enhanced analyzing of incoming traffic to prevent layer 7 DDoS attacks. Default: `false`. Requires custom domains and applies to all the domains of the app.
* `features` - A list of the features applied to the app. The default buildpack can be overridden here. List of available buildpacks can be found using the [doctl CLI](https://docs.digitalocean.com/reference/doctl/reference/apps/list-buildpacks/)
* `domain` - Describes a domain where the application will be made available.
  - `name` - The hostname for the domain.
  - `type` - The domain type, which can be one of the following:
    - `DEFAULT`: The default .ondigitalocean.app domain assigned to this app.
    - `PRIMARY`: The primary domain for this app that is displayed as the default in the control panel, used in bindable environment variables, and any other places that reference an app's live URL. Only one domain may be set as primary.
    - `ALIAS`: A non-primary domain.
  - `wildcard` - A boolean indicating whether the domain includes all sub-domains, in addition to the given domain.
  - `zone` - If the domain uses DigitalOcean DNS and you would like App Platform to automatically manage it for you, set this to the name of the domain on your account.
* `env` - Describes an app-wide environment variable made available to all components.
  - `key` - The name of the environment variable.
  - `value` - The value of the environment variable. Stored in the Terraform state, also for `SECRET` variables; use `secret_env` to avoid that.
  - `scope` - The visibility scope of the environment variable. One of `RUN_TIME`, `BUILD_TIME`, or `RUN_AND_BUILD_TIME` (default).
  - `type` - The type of the environment variable, `GENERAL` or `SECRET`.
* `secret_env` - Describes a secret environment variable whose value is never stored in the Terraform state. It is sent to App Platform as a `SECRET` variable. Requires Terraform 1.11 or later.
  - `key` - (Required) The name of the environment variable. It can't also be set in `env`.
  - `value_wo` - (Required) The value of the environment variable, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state.
  - `value_wo_version` - (Required) An integer version of `value_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
  - `scope` - The visibility scope of the environment variable. One of `RUN_TIME`, `BUILD_TIME`, or `RUN_AND_BUILD_TIME` (default).
* `alert` - Describes an alert policy for the app.
  - `rule` - The type of the alert to configure. Top-level app alert policies can be: `DEPLOYMENT_CANCELLED`, `DEPLOYMENT_FAILED`, `DEPLOYMENT_LIVE`, `DEPLOYMENT_STARTED`, `DOMAIN_FAILED`, `DOMAIN_LIVE`, `AUTOSCALE_FAILED`, or `AUTOSCALE_SUCCEEDED`.
  - `disabled` - Determines whether the alert is disabled (default: `false`).
  - `destinations` - Specification for alert destination.
    - `emails` - Determines which emails receive alerts. The emails must be team members. If not set, the team's email is used by default.
    - `slack_webhooks` - Determines which slack channels or users receive alerts (optional).
* `egress` - Specification for app egress configurations.
  - `type` - The app egress type: `AUTOASSIGN`, `DEDICATED_IP`
* `maintenance` - Specification to configure maintenance settings for the app, such as maintenance mode and archiving the app.
  - `enabled` - Indicates whether maintenance mode should be enabled for the app.
  - `archive` - Indicates whether the app should be archived. Setting this to true implies that enabled is set to true.
  - `offline_page_url` - A custom offline page to display when maintenance mode is enabled or the app is archived.
* `ingress` - Specification for component routing, rewrites, and redirects.
  - `rule` - Rules for configuring HTTP ingress for component routes, CORS, rewrites, and redirects.
    - `component` - The component to route to. Only one of `component` or `redirect` may be set.
      - `name` - The name of the component to route to.
      - `preserve_path_prefix` - An optional boolean flag to preserve the path that is forwarded to the backend service. By default, the HTTP request path will be trimmed from the left when forwarded to the component.
      - `rewrite` - An optional field that will rewrite the path of the component to be what is specified here. This is mutually exclusive with `preserve_path_prefix`.
    - `match` - The match configuration for the rule
      - `path` - The path to match on.
        - `prefix` - Prefix-based match.
      - `authority` - The authority (domain) to match on.
        - `exact` - Exact match.
    - `redirect` - The redirect configuration for the rule. Only one of `component` or `redirect` may be set.
      - `uri` - An optional URI path to redirect to.
      - `authority` - The authority/host to redirect to. This can be a hostname or IP address.
      - `port` - The port to redirect to.
      - `scheme` - The scheme to redirect to. Supported values are `http` or `https`
      - `redirect_code` - The redirect code to use. Supported values are `300`, `301`, `302`, `303`, `304`, `307`, `308`.
    - `cors` - The [CORS](https://developer.mozilla.org/en-US/docs/Web/HTTP/CORS) policies of the app.
      - `allow_origins` - The `Access-Control-Allow-Origin` can be
        - `exact` - The `Access-Control-Allow-Origin` header will be set to the client's origin only if the client's origin exactly matches the value you provide.
        - `prefix` - The `Access-Control-Allow-Origin` header will be set to the client's origin if the beginning of the client's origin matches the value you provide.
        - `regex` - The `Access-Control-Allow-Origin` header will be set to the client's origin if the client’s origin matches the regex you provide, in [RE2 style syntax](https://github.com/google/re2/wiki/Syntax).
      - `allow_headers` - The set of allowed HTTP request headers. This configures the `Access-Control-Allow-Headers` header.
      - `max_age` - An optional duration specifying how long browsers can cache the results of a preflight request. This configures the Access-Control-Max-Age header. Example: `5h30m`.
      - `expose_headers` - The set of HTTP response headers that browsers are allowed to access. This configures the `Access-Control-Expose-Headers` header.
      - `allow_methods` - The set of allowed HTTP methods. This configures the `Access-Control-Allow-Methods` header.
      - `allow_credentials` - Whether browsers should expose the response to the client-side JavaScript code when the request's credentials mode is `include`. This configures the `Access-Control-Allow-Credentials` header.
* `vpc`: Specification for VPC.
  - `id`: The ID of the VPC.
- `project_id` - The ID of the project that the app is assigned to.

A spec can contain multiple components.

A `service` can contain:

- `name` - The name of the component
- `build_command` - An optional build command to run while building this component from source.
- `dockerfile_path` - The path to a Dockerfile relative to the root of the repo. If set, overrides usage of buildpacks.
- `source_dir` - An optional path to the working directory to use for the build.
- `run_command` - An optional run command to override the component's default.
- `environment_slug` - An environment slug describing the type of this app.
- `instance_size_slug` - The instance size to use for this component. This determines the plan (basic or professional) and the available CPU and memory. The list of available instance sizes can be [found with the API](https://docs.digitalocean.com/reference/api/digitalocean/#tag/Apps/operation/apps_list_instanceSizes) or using the [doctl CLI](https://docs.digitalocean.com/reference/doctl/) (`doctl apps tier instance-size list`). Default: `basic-xxs`
- `instance_count` - The amount of instances that this component should be scaled to.
- `http_port` - The internal port on which this service's run command will listen.
- `internal_ports` - A list of ports on which this service will listen for internal traffic.
- `git` - A Git repo to use as the component's source. The repository must be able to be cloned without authentication. Only one of `git`, `github` or `gitlab` may be set
  - `repo_clone_url` - The clone URL of the repo.
  - `branch` - The name of the branch to use.
- `github` - A GitHub repo to use as the component's source. DigitalOcean App Platform must have [access to the repository](https://cloud.digitalocean.com/apps/github/install). Only one of `git`, `github`, `gitlab`, or `image` may be set.
  - `repo` - The name of the repo in the format `owner/repo`.
  - `branch` - The name of the branch to use.
  - `deploy_on_push` - Whether to automatically deploy new commits made to the repo.
- `bitbucket` - A GitHub repo to use as the component's source. DigitalOcean App Platform must have [access to the repository](https://cloud.digitalocean.com/apps/bitbucket/install). Only one of `git`, `github`, `bitbucket`, `gitlab`, or `image` may be set.
  - `repo` - The name of the repo in the format `owner/repo`.
  - `branch` - The name of the branch to use.
  - `deploy_on_push` - Whether to automatically deploy new commits made to the repo.
- `gitlab` - A Gitlab repo to use as the component's source. DigitalOcean App Platform must have [access to the repository](https://cloud.digitalocean.com/apps/gitlab/install). Only one of `git`, `github`, `gitlab`, or `image` may be set.
  - `repo` - The name of the repo in the format `owner/repo`.
  - `branch` - The name of the branch to use.
  - `deploy_on_push` - Whether to automatically deploy new commits made to the repo.
- `image` - An image to use as the component's source. Only one of `git`, `github`, `gitlab`, or `image` may be set.
  - `registry_type` - The registry type. One of `DOCR` (DigitalOcean container registry) or `DOCKER_HUB`.
  - `registry` - The registry name. Must be left empty for the `DOCR` registry type. Required for the `DOCKER_HUB` registry type.
  - `repository` - The repository name.
  - `registry_credentials` - The credentials required to access a private Docker Hub or GitHub registry, in the following syntax `<username>:<token>`.
  - `tag` - The repository tag. Defaults to `latest` if not provided.
  - `digest` - The image digest. Cannot be specified if `tag` is provided.
  - `deploy_on_push` - Configures automatically deploying images pushed to DOCR.
    - `enabled` - Whether to automatically deploy images pushed to DOCR.
- `env` - Describes an environment variable made available to an app competent.
  - `key` - The name of the environment variable.
  - `value` - The value of the environment variable. Stored in the Terraform state, also for `SECRET` variables; use `secret_env` to avoid that.
  - `scope` - The visibility scope of the environment variable. One of `RUN_TIME`, `BUILD_TIME`, or `RUN_AND_BUILD_TIME` (default).
  - `type` - The type of the environment variable, `GENERAL` or `SECRET`.
- `secret_env` - Describes a secret environment variable whose value is never stored in the Terraform state. It is sent to App Platform as a `SECRET` variable. Requires Terraform 1.11 or later.
  - `key` - (Required) The name of the environment variable. It can't also be set in `env`.
  - `value_wo` - (Required) The value of the environment variable, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state.
  - `value_wo_version` - (Required) An integer version of `value_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
  - `scope` - The visibility scope of the environment variable. One of `RUN_TIME`, `BUILD_TIME`, or `RUN_AND_BUILD_TIME` (default).
- `routes` - (Deprecated - use `ingress`) An HTTP paths that should be routed to this component.
  - `path` - Paths must start with `/` and must be unique within the app.
  - `preserve_path_prefix` - An optional flag to preserve the path that is forwarded to the backend service.
- `health_check` - A health check to determine the availability of this component.
  - `http_path` - The route path used for the HTTP health check ping.
  - `initial_delay_seconds` - The number of seconds to wait before beginning health checks.
  - `period_seconds` - The number of seconds to wait between health checks.
  - `timeout_seconds` - The number of seconds after which the check times out.
  - `success_threshold` - The number of successful health checks before considered healthy.
  - `failure_threshold` - The number of failed health checks before considered unhealthy.
  - `port` - The health check will be performed on this port instead of component's HTTP port.
- `liveness_health_check` - A liveness health check to determine if the service should be restarted. Failing to respond will result in the component being restarted.
  - `http_path` - The route path used for the HTTP health check ping. If not set, the HTTP health check will be disabled and a TCP health check used instead.
  - `initial_delay_seconds` - The number of seconds to wait before beginning health checks.
  - `period_seconds` - The number of seconds to wait between health checks.
  - `timeout_seconds` - The number of seconds after which the check times out.
  - `success_threshold` - The number of successful health checks before considered healthy.
  - `failure_threshold` - The number of failed health checks before considered unhealthy.
  - `port` - The port on which the health check will be performed.
- `cors` - (Deprecated - use `ingress`) The [CORS](https://developer.mozilla.org/en-US/docs/Web/HTTP/CORS) policies of the app.
- `alert` - Describes an alert policy for the component.
  - `rule` - The type of the alert to configure. Component app alert policies can be: `CPU_UTILIZATION`, `MEM_UTILIZATION`, or `RESTART_COUNT`.
  - `value` - The threshold for the type of the warning.
  - `operator` - The operator to use. This is either of `GREATER_THAN` or `LESS_THAN`.
  - `window` - The time before alerts should be triggered. This is may be one of: `FIVE_MINUTES`, `TEN_MINUTES`, `THIRTY_MINUTES`, `ONE_HOUR`.
  - `disabled` - Determines whether the alert is disabled (default: `false`).
  - `destinations` - Specification for alert destination.
    - `emails` - Determines which emails receive alerts. The emails must be team members. If not set, the team's email is used by default.
    - `slack_webhooks` - Determines which slack channels or users receive alerts.
- `log_destination` - Describes a log forwarding destination.
  - `name` - Name of the log destination. Minimum length: 2. Maximum length: 42.
  - `papertrail` - Papertrail configuration.
      - `endpoint` - Papertrail syslog endpoint.
  - `datadog` - Datadog configuration.
      - `endpoint` - Datadog HTTP log intake endpoint.
      - `api_key` - Datadog API key. Stored in the Terraform state; use `api_key_wo` to avoid that. One of `api_key` or `api_key_wo` is required.
      - `api_key_wo` - Datadog API key, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state. Requires Terraform 1.11 or later and `api_key_wo_version`. Conflicts with `api_key`.
      - `api_key_wo_version` - (Required with `api_key_wo`) An integer version of `api_key_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
  - `logtail` - Logtail configuration.
      - `token` - Logtail token. Stored in the Terraform state; use `token_wo` to avoid that. One of `token` or `token_wo` is required.
      - `token_wo` - Logtail token, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state. Requires Terraform 1.11 or later and `token_wo_version`. Conflicts with `token`.
      - `token_wo_version` - (Required with `token_wo`) An integer version of `token_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
  - `opensearch` - OpenSearch configuration
      - `endpoint` - OpenSearch API Endpoint. Only HTTPS is supported. Format: https://<host>:<port>. 
      - `basic_auth` - OpenSearch basic auth
          - `user` - Username to authenticate with. Only required when endpoint is set. Defaults to `doadmin` when `cluster_name` is set.
          - `password` - Password for user defined in User. Is required when endpoint is set. Cannot be set if using a DigitalOcean DBaaS OpenSearch cluster. Stored in the Terraform state; use `password_wo` to avoid that.
          - `password_wo` - Password for user defined in User, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state. Requires Terraform 1.11 or later and `password_wo_version`. Conflicts with `password`.
          - `password_wo_version` - (Required with `password_wo`) An integer version of `password_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
      - `index_name` - The index name to use for the logs. If not set, the default index name is `logs`.
      - `cluster_name` - The name of a DigitalOcean DBaaS OpenSearch cluster to use as a log forwarding destination. Cannot be specified if endpoint is also specified.
- `insights` - Insights configuration for the component.
  - `logs` - Runtime logs shipped to Insights.
    - `enabled` - Whether runtime logs are collected for the component.
- `autoscaling` - Configuration for automatically scaling this component based on metrics.
  - `min_instance_count` - The minimum amount of instances for this component. Must be less than max_instance_count.
  - `max_instance_count` - The maximum amount of instances for this component. Must be more than min_instance_count.
  - `metrics` - The metrics that the component is scaled on.
    - `cpu` - Settings for scaling the component based on CPU utilization.
      - `percent` - The average target CPU utilization for the component.
- `termination` - Contains a component's termination parameters.
  - `grace_period_seconds` - The number of seconds to wait between sending a TERM signal to a container and issuing a KILL which causes immediate shutdown. Default: 120, Minimum 1, Maximum 600.
  - `drain_seconds` - The number of seconds to wait between selecting a container instance for termination and issuing the TERM signal. Selecting a container instance for termination begins an asynchronous drain of new requests on upstream load-balancers. Default: 15 seconds, Minimum 1, Maximum 110.

A `static_site` can contain:

- `name` - The name of the component.
- `build_command` - An optional build command to run while building this component from source.
- `dockerfile_path` - The path to a Dockerfile relative to the root of the repo. If set, overrides usage of buildpacks.
- `source_dir` - An optional path to the working directory to use for the build.
- `environment_slug` - An environment slug describing the type of this app.
- `output_dir` - An optional path to where the built assets will be located, relative to the build context. If not set, App Platform will automatically scan for these directory names: `_static`, `dist`, `public`.
- `index_document` - The name of the index document to use when serving this static site.
- `error_document` - The name of the error document to use when serving this static site.
- `catchall_document` - The name of the document to use as the fallback for any requests to documents that are not found when serving this static site.
- `git` - A Git repo to use as the component's source. The repository must be able to be cloned without authentication. Only one of `git`, `github` or `gitlab` may be set.
  - `repo_clone_url` - The clone URL of the repo.
  - `branch` - The name of the branch to use.
- `github` - A GitHub repo to use as the component's source. DigitalOcean App Platform must have [access to the repository](https://cloud.digitalocean.com/apps/github/install). Only one of `git`, `github`, `gitlab`, or `image` may be set.
  - `repo` - The name of the repo in the format `owner/repo`.
  - `branch` - The name of the branch to use.
  - `deploy_on_push` - Whether to automatically deploy new commits made to the repo.
- `bitbucket` - A GitHub repo to use as the component's source. DigitalOcean App Platform must have [access to the repository](https://cloud.digitalocean.com/apps/bitbucket/install). Only one of `git`, `github`, `bitbucket`, `gitlab`, or `image` may be set.
  - `repo` - The name of the repo in the format `owner/repo`.
  - `branch` - The name of the branch to use.
  - `deploy_on_push` - Whether to automatically deploy new commits made to the repo.
- `gitlab` - A Gitlab repo to use as the component's source. DigitalOcean App Platform must have [access to the repository](https://cloud.digitalocean.com/apps/gitlab/install). Only one of `git`, `github`, `gitlab`, or `image` may be set.
  - `repo` - The name of the repo in the format `owner/repo`.
  - `branch` - The name of the branch to use.
  - `deploy_on_push` - Whether to automatically deploy new commits made to the repo.
- `env` - Describes an environment variable made available to an app competent.
  - `key` - The name of the environment variable.
  - `value` - The value of the environment variable. Stored in the Terraform state, also for `SECRET` variables; use `secret_env` to avoid that.
  - `scope` - The visibility scope of the environment variable. One of `RUN_TIME`, `BUILD_TIME`, or `RUN_AND_BUILD_TIME` (default).
  - `type` - The type of the environment variable, `GENERAL` or `SECRET`.
- `secret_env` - Describes a secret environment variable whose value is never stored in the Terraform state. It is sent to App Platform as a `SECRET` variable. Requires Terraform 1.11 or later.
  - `key` - (Required) The name of the environment variable. It can't also be set in `env`.
  - `value_wo` - (Required) The value of the environment variable, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state.
  - `value_wo_version` - (Required) An integer version of `value_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
  - `scope` - The visibility scope of the environment variable. One of `RUN_TIME`, `BUILD_TIME`, or `RUN_AND_BUILD_TIME` (default).
- `routes` - (Deprecated - use `ingress`) An HTTP paths that should be routed to this component.
  - `path` - Paths must start with `/` and must be unique within the app.
  - `preserve_path_prefix` - An optional flag to preserve the path that is forwarded to the backend service.
- `cors` - (Deprecated - use `ingress`) The [CORS](https://developer.mozilla.org/en-US/docs/Web/HTTP/CORS) policies of the app.

A `worker` can contain:

- `name` - The name of the component
- `build_command` - An optional build command to run while building this component from source.
- `dockerfile_path` - The path to a Dockerfile relative to the root of the repo. If set, overrides usage of buildpacks.
- `source_dir` - An optional path to the working directory to use for the build.
- `run_command` - An optional run command to override the component's default.
- `environment_slug` - An environment slug describing the type of this app.
- `instance_size_slug` - The instance size to use for this component. This determines the plan (basic or professional) and the available CPU and memory. The list of available instance sizes can be [found with the API](https://docs.digitalocean.com/reference/api/digitalocean/#tag/Apps/operation/apps_list_instanceSizes) or using the [doctl CLI](https://docs.digitalocean.com/reference/doctl/) (`doctl apps tier instance-size list`). Default: `basic-xxs`
- `instance_count` - The amount of instances that this component should be scaled to.
- `liveness_health_check` - A liveness health check to determine if the worker should be restarted. Workers do not accept inbound traffic, so only HTTP liveness probes are supported (TCP is not).
  - `http_path` - The route path used for the HTTP health check ping.
  - `initial_delay_seconds` - The number of seconds to wait before beginning health checks.
  - `period_seconds` - The number of seconds to wait between health checks.
  - `timeout_seconds` - The number of seconds after which the check times out.
  - `success_threshold` - The number of successful health checks before considered healthy.
  - `failure_threshold` - The number of failed health checks before considered unhealthy.
  - `port` - The port on which the health check will be performed.
- `git` - A Git repo to use as the component's source. The repository must be able to be cloned without authentication. Only one of `git`, `github` or `gitlab` may be set
  - `repo_clone_url` - The clone URL of the repo.
  - `branch` - The name of the branch to use.
- `github` - A GitHub repo to use as the component's source. DigitalOcean App Platform must have [access to the repository](https://cloud.digitalocean.com/apps/github/install). Only one of `git`, `github`, `gitlab`, or `image` may be set.
  - `repo` - The name of the repo in the format `owner/repo`.
  - `branch` - The name of the branch to use.
  - `deploy_on_push` - Whether to automatically deploy new commits made to the repo.
- `bitbucket` - A GitHub repo to use as the component's source. DigitalOcean App Platform must have [access to the repository](https://cloud.digitalocean.com/apps/bitbucket/install). Only one of `git`, `github`, `bitbucket`, `gitlab`, or `image` may be set.
  - `repo` - The name of the repo in the format `owner/repo`.
  - `branch` - The name of the branch to use.
  - `deploy_on_push` - Whether to automatically deploy new commits made to the repo.
- `gitlab` - A Gitlab repo to use as the component's source. DigitalOcean App Platform must have [access to the repository](https://cloud.digitalocean.com/apps/gitlab/install). Only one of `git`, `github`, `gitlab`, or `image` may be set.
  - `repo` - The name of the repo in the format `owner/repo`.
  - `branch` - The name of the branch to use.
  - `deploy_on_push` - Whether to automatically deploy new commits made to the repo.
- `image` - An image to use as the component's source. Only one of `git`, `github`, `gitlab`, or `image` may be set.
  - `registry_type` - The registry type. One of `DOCR` (DigitalOcean container registry) or `DOCKER_HUB`.
  - `registry` - The registry name. Must be left empty for the `DOCR` registry type. Required for the `DOCKER_HUB` registry type.
  - `repository` - The repository name.
  - `registry_credentials` - The credentials required to access a private Docker Hub or GitHub registry, in the following syntax `<username>:<token>`.
  - `tag` - The repository tag. Defaults to `latest` if not provided.
  - `digest` - The image digest. Cannot be specified if `tag` is provided.
  - `deploy_on_push` - Configures automatically deploying images pushed to DOCR.
    - `enabled` - Whether to automatically deploy images pushed to DOCR.
- `env` - Describes an environment variable made available to an app competent.
  - `key` - The name of the environment variable.
  - `value` - The value of the environment variable. Stored in the Terraform state, also for `SECRET` variables; use `secret_env` to avoid that.
  - `scope` - The visibility scope of the environment variable. One of `RUN_TIME`, `BUILD_TIME`, or `RUN_AND_BUILD_TIME` (default).
  - `type` - The type of the environment variable, `GENERAL` or `SECRET`.
- `secret_env` - Describes a secret environment variable whose value is never stored in the Terraform state. It is sent to App Platform as a `SECRET` variable. Requires Terraform 1.11 or later.
  - `key` - (Required) The name of the environment variable. It can't also be set in `env`.
  - `value_wo` - (Required) The value of the environment variable, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state.
  - `value_wo_version` - (Required) An integer version of `value_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
  - `scope` - The visibility scope of the environment variable. One of `RUN_TIME`, `BUILD_TIME`, or `RUN_AND_BUILD_TIME` (default).
- `alert` - Describes an alert policy for the component.
  - `rule` - The type of the alert to configure. Component app alert policies can be: `CPU_UTILIZATION`, `MEM_UTILIZATION`, or `RESTART_COUNT`.
  - `value` - The threshold for the type of the warning.
  - `operator` - The operator to use. This is either of `GREATER_THAN` or `LESS_THAN`.
  - `window` - The time before alerts should be triggered. This is may be one of: `FIVE_MINUTES`, `TEN_MINUTES`, `THIRTY_MINUTES`, `ONE_HOUR`.
  - `disabled` - Determines whether or not the alert is disabled (default: `false`).
  - `destinations` - Specification for alert destination.
    - `emails` - Determines which emails receive alerts. The emails must be team members. If not set, the team's email is used by default.
    - `slack_webhooks` - Determines which slack channels or users receive alerts.
- `log_destination` - Describes a log forwarding destination.
  - `name` - Name of the log destination. Minimum length: 2. Maximum length: 42.
  - `papertrail` - Papertrail configuration.
      - `endpoint` - Papertrail syslog endpoint.
  - `datadog` - Datadog configuration.
      - `endpoint` - Datadog HTTP log intake endpoint.
      - `api_key` - Datadog API key. Stored in the Terraform state; use `api_key_wo` to avoid that. One of `api_key` or `api_key_wo` is required.
      - `api_key_wo` - Datadog API key, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state. Requires Terraform 1.11 or later and `api_key_wo_version`. Conflicts with `api_key`.
      - `api_key_wo_version` - (Required with `api_key_wo`) An integer version of `api_key_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
  - `logtail` - Logtail configuration.
      - `token` - Logtail token. Stored in the Terraform state; use `token_wo` to avoid that. One of `token` or `token_wo` is required.
      - `token_wo` - Logtail token, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state. Requires Terraform 1.11 or later and `token_wo_version`. Conflicts with `token`.
      - `token_wo_version` - (Required with `token_wo`) An integer version of `token_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
  - `opensearch` - OpenSearch configuration
      - `endpoint` - OpenSearch API Endpoint. Only HTTPS is supported. Format: https://<host>:<port>. 
      - `basic_auth` - OpenSearch basic auth
          - `user` - Username to authenticate with. Only required when endpoint is set. Defaults to `doadmin` when `cluster_name` is set.
          - `password` - Password for user defined in User. Is required when endpoint is set. Cannot be set if using a DigitalOcean DBaaS OpenSearch cluster. Stored in the Terraform state; use `password_wo` to avoid that.
          - `password_wo` - Password for user defined in User, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state. Requires Terraform 1.11 or later and `password_wo_version`. Conflicts with `password`.
          - `password_wo_version` - (Required with `password_wo`) An integer version of `password_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
      - `index_name` - The index name to use for the logs. If not set, the default index name is `logs`.
      - `cluster_name` - The name of a DigitalOcean DBaaS OpenSearch cluster to use as a log forwarding destination. Cannot be specified if endpoint is also specified.
- `insights` - Insights configuration for the component.
  - `logs` - Runtime logs shipped to Insights.
    - `enabled` - Whether runtime logs are collected for the component.
- `autoscaling` - Configuration for automatically scaling this component based on metrics.
  - `min_instance_count` - The minimum amount of instances for this component. Must be less than max_instance_count.
  - `max_instance_count` - The maximum amount of instances for this component. Must be more than min_instance_count.
  - `metrics` - The metrics that the component is scaled on.
    - `cpu` - Settings for scaling the component based on CPU utilization.
      - `percent` - The average target CPU utilization for the component.
- `termination` - Contains a component's termination parameters.
  - `grace_period_seconds` - The number of seconds to wait between sending a TERM signal to a container and issuing a KILL which causes immediate shutdown. Default: 120, Minimum 1, Maximum 600.

A `job` can contain:

- `name` - The name of the component
- `kind` - The type of job and when it will be run during the deployment process. It may be one of:
  - `UNSPECIFIED`: Default job type, will auto-complete to POST_DEPLOY kind.
  - `PRE_DEPLOY`: Indicates a job that runs before an app deployment.
  - `POST_DEPLOY`: Indicates a job that runs after an app deployment.
  - `FAILED_DEPLOY`: Indicates a job that runs after a component fails to deploy.
  - `SCHEDULED`: Indicates a job that runs periodically based on a cron expression. Requires a `schedule` block.
- `schedule` - The schedule for a job with a `kind` of `SCHEDULED`.
  - `cron` - The cron expression that defines when the scheduled job runs.
  - `time_zone` - The time zone in which the cron expression is evaluated, as a valid IANA time zone name (e.g. `America/New_York`). Defaults to UTC.
- `build_command` - An optional build command to run while building this component from source.
- `dockerfile_path` - The path to a Dockerfile relative to the root of the repo. If set, overrides usage of buildpacks.
- `source_dir` - An optional path to the working directory to use for the build.
- `run_command` - An optional run command to override the component's default.
- `environment_slug` - An environment slug describing the type of this app.
- `instance_size_slug` - The instance size to use for this component. This determines the plan (basic or professional) and the available CPU and memory. The list of available instance sizes can be [found with the API](https://docs.digitalocean.com/reference/api/digitalocean/#tag/Apps/operation/apps_list_instanceSizes) or using the [doctl CLI](https://docs.digitalocean.com/reference/doctl/) (`doctl apps tier instance-size list`). Default: `basic-xxs`
- `instance_count` - The amount of instances that this component should be scaled to.
- `git` - A Git repo to use as the component's source. The repository must be able to be cloned without authentication. Only one of `git`, `github` or `gitlab` may be set
  - `repo_clone_url` - The clone URL of the repo.
  - `branch` - The name of the branch to use.
- `github` - A GitHub repo to use as the component's source. DigitalOcean App Platform must have [access to the repository](https://cloud.digitalocean.com/apps/github/install). Only one of `git`, `github`, `gitlab`, or `image` may be set.
  - `repo` - The name of the repo in the format `owner/repo`.
  - `branch` - The name of the branch to use.
  - `deploy_on_push` - Whether to automatically deploy new commits made to the repo.
- `bitbucket` - A GitHub repo to use as the component's source. DigitalOcean App Platform must have [access to the repository](https://cloud.digitalocean.com/apps/bitbucket/install). Only one of `git`, `github`, `bitbucket`, `gitlab`, or `image` may be set.
  - `repo` - The name of the repo in the format `owner/repo`.
  - `branch` - The name of the branch to use.
  - `deploy_on_push` - Whether to automatically deploy new commits made to the repo.
- `gitlab` - A Gitlab repo to use as the component's source. DigitalOcean App Platform must have [access to the repository](https://cloud.digitalocean.com/apps/gitlab/install). Only one of `git`, `github`, `gitlab`, or `image` may be set.
  - `repo` - The name of the repo in the format `owner/repo`.
  - `branch` - The name of the branch to use.
  - `deploy_on_push` - Whether to automatically deploy new commits made to the repo.
- `image` - An image to use as the component's source. Only one of `git`, `github`, `gitlab`, or `image` may be set.
  - `registry_type` - The registry type. One of `DOCR` (DigitalOcean container registry) or `DOCKER_HUB`.
  - `registry` - The registry name. Must be left empty for the `DOCR` registry type. Required for the `DOCKER_HUB` registry type.
  - `repository` - The repository name.
  - `registry_credentials` - The credentials required to access a private Docker Hub or GitHub registry, in the following syntax `<username>:<token>`.
  - `tag` - The repository tag. Defaults to `latest` if not provided.
  - `digest` - The image digest. Cannot be specified if `tag` is provided.
  - `deploy_on_push` - Configures automatically deploying images pushed to DOCR.
    - `enabled` - Whether to automatically deploy images pushed to DOCR.
- `env` - Describes an environment variable made available to an app competent.
  - `key` - The name of the environment variable.
  - `value` - The value of the environment variable. Stored in the Terraform state, also for `SECRET` variables; use `secret_env` to avoid that.
  - `scope` - The visibility scope of the environment variable. One of `RUN_TIME`, `BUILD_TIME`, or `RUN_AND_BUILD_TIME` (default).
  - `type` - The type of the environment variable, `GENERAL` or `SECRET`.
- `secret_env` - Describes a secret environment variable whose value is never stored in the Terraform state. It is sent to App Platform as a `SECRET` variable. Requires Terraform 1.11 or later.
  - `key` - (Required) The name of the environment variable. It can't also be set in `env`.
  - `value_wo` - (Required) The value of the environment variable, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state.
  - `value_wo_version` - (Required) An integer version of `value_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
  - `scope` - The visibility scope of the environment variable. One of `RUN_TIME`, `BUILD_TIME`, or `RUN_AND_BUILD_TIME` (default).
- `alert` - Describes an alert policy for the component.
  - `rule` - The type of the alert to configure. Component app alert policies can be: `CPU_UTILIZATION`, `MEM_UTILIZATION`, or `RESTART_COUNT`.
  - `value` - The threshold for the type of the warning.
  - `operator` - The operator to use. This is either of `GREATER_THAN` or `LESS_THAN`.
  - `window` - The time before alerts should be triggered. This is may be one of: `FIVE_MINUTES`, `TEN_MINUTES`, `THIRTY_MINUTES`, `ONE_HOUR`.
  - `disabled` - Determines whether or not the alert is disabled (default: `false`).
  - `destinations` - Specification for alert destination.
    - `emails` - Determines which emails receive alerts. The emails must be team members. If not set, the team's email is used by default.
    - `slack_webhooks` - Determines which slack channels or users receive alerts.
- `log_destination` - Describes a log forwarding destination.
  - `name` - Name of the log destination. Minimum length: 2. Maximum length: 42.
  - `papertrail` - Papertrail configuration.
      - `endpoint` - Papertrail syslog endpoint.
  - `datadog` - Datadog configuration.
      - `endpoint` - Datadog HTTP log intake endpoint.
      - `api_key` - Datadog API key. Stored in the Terraform state; use `api_key_wo` to avoid that. One of `api_key` or `api_key_wo` is required.
      - `api_key_wo` - Datadog API key, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state. Requires Terraform 1.11 or later and `api_key_wo_version`. Conflicts with `api_key`.
      - `api_key_wo_version` - (Required with `api_key_wo`) An integer version of `api_key_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
  - `logtail` - Logtail configuration.
      - `token` - Logtail token. Stored in the Terraform state; use `token_wo` to avoid that. One of `token` or `token_wo` is required.
      - `token_wo` - Logtail token, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state. Requires Terraform 1.11 or later and `token_wo_version`. Conflicts with `token`.
      - `token_wo_version` - (Required with `token_wo`) An integer version of `token_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
  - `opensearch` - OpenSearch configuration
      - `endpoint` - OpenSearch API Endpoint. Only HTTPS is supported. Format: https://<host>:<port>. 
      - `basic_auth` - OpenSearch basic auth
          - `user` - Username to authenticate with. Only required when endpoint is set. Defaults to `doadmin` when `cluster_name` is set.
          - `password` - Password for user defined in User. Is required when endpoint is set. Cannot be set if using a DigitalOcean DBaaS OpenSearch cluster. Stored in the Terraform state; use `password_wo` to avoid that.
          - `password_wo` - Password for user defined in User, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state. Requires Terraform 1.11 or later and `password_wo_version`. Conflicts with `password`.
          - `password_wo_version` - (Required with `password_wo`) An integer version of `password_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
      - `index_name` - The index name to use for the logs. If not set, the default index name is `logs`.
      - `cluster_name` - The name of a DigitalOcean DBaaS OpenSearch cluster to use as a log forwarding destination. Cannot be specified if endpoint is also specified.
- `insights` - Insights configuration for the component.
  - `logs` - Runtime logs shipped to Insights.
    - `enabled` - Whether runtime logs are collected for the component.
- `termination` - Contains a component's termination parameters.
  - `grace_period_seconds` - The number of seconds to wait between sending a TERM signal to a container and issuing a KILL which causes immediate shutdown. Default: 120, Minimum 1, Maximum 600.

A `function` component can contain:

- `name` - The name of the component.
- `source_dir` - An optional path to the working directory to use for the build.
- `git` - A Git repo to use as the component's source. The repository must be able to be cloned without authentication. Only one of `git`, `github` or `gitlab` may be set.
  - `repo_clone_url` - The clone URL of the repo.
  - `branch` - The name of the branch to use.
- `github` - A GitHub repo to use as the component's source. DigitalOcean App Platform must have [access to the repository](https://cloud.digitalocean.com/apps/github/install). Only one of `git`, `github`, `gitlab`, or `image` may be set.
  - `repo` - The name of the repo in the format `owner/repo`.
  - `branch` - The name of the branch to use.
  - `deploy_on_push` - Whether to automatically deploy new commits made to the repo.
- `bitbucket` - A GitHub repo to use as the component's source. DigitalOcean App Platform must have [access to the repository](https://cloud.digitalocean.com/apps/bitbucket/install). Only one of `git`, `github`, `bitbucket`, `gitlab`, or `image` may be set.
  - `repo` - The name of the repo in the format `owner/repo`.
  - `branch` - The name of the branch to use.
  - `deploy_on_push` - Whether to automatically deploy new commits made to the repo.
- `gitlab` - A Gitlab repo to use as the component's source. DigitalOcean App Platform must have [access to the repository](https://cloud.digitalocean.com/apps/gitlab/install). Only one of `git`, `github`, `gitlab`, or `image` may be set.
  - `repo` - The name of the repo in the format `owner/repo`.
  - `branch` - The name of the branch to use.
  - `deploy_on_push` - Whether to automatically deploy new commits made to the repo.
- `env` - Describes an environment variable made available to an app competent.
  - `key` - The name of the environment variable.
  - `value` - The value of the environment variable. Stored in the Terraform state, also for `SECRET` variables; use `secret_env` to avoid that.
  - `scope` - The visibility scope of the environment variable. One of `RUN_TIME`, `BUILD_TIME`, or `RUN_AND_BUILD_TIME` (default).
  - `type` - The type of the environment variable, `GENERAL` or `SECRET`.
- `secret_env` - Describes a secret environment variable whose value is never stored in the Terraform state. It is sent to App Platform as a `SECRET` variable. Requires Terraform 1.11 or later.
  - `key` - (Required) The name of the environment variable. It can't also be set in `env`.
  - `value_wo` - (Required) The value of the environment variable, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state.
  - `value_wo_version` - (Required) An integer version of `value_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
  - `scope` - The visibility scope of the environment variable. One of `RUN_TIME`, `BUILD_TIME`, or `RUN_AND_BUILD_TIME` (default).
- `routes` - (Deprecated - use `ingress`) An HTTP paths that should be routed to this component.
  - `path` - Paths must start with `/` and must be unique within the app.
  - `preserve_path_prefix` - An optional flag to preserve the path that is forwarded to the backend service.
- `cors` - (Deprecated - use `ingress`) The [CORS](https://developer.mozilla.org/en-US/docs/Web/HTTP/CORS) policies of the app.
- `alert` - Describes an alert policy for the component.
  - `rule` - The type of the alert to configure. Component app alert policies can be: `CPU_UTILIZATION`, `MEM_UTILIZATION`, or `RESTART_COUNT`.
  - `value` - The threshold for the type of the warning.
  - `operator` - The operator to use. This is either of `GREATER_THAN` or `LESS_THAN`.
  - `window` - The time before alerts should be triggered. This is may be one of: `FIVE_MINUTES`, `TEN_MINUTES`, `THIRTY_MINUTES`, `ONE_HOUR`.
  - `disabled` - Determines whether or not the alert is disabled (default: `false`).
  - `destinations` - Specification for alert destination.
    - `emails` - Determines which emails receive alerts. The emails must be team members. If not set, the team's email is used by default.
    - `slack_webhooks` - Determines which slack channels or users receive alerts.
- `log_destination` - Describes a log forwarding destination.
  - `name` - Name of the log destination. Minimum length: 2. Maximum length: 42.
  - `papertrail` - Papertrail configuration.
      - `endpoint` - Papertrail syslog endpoint.
  - `datadog` - Datadog configuration.
      - `endpoint` - Datadog HTTP log intake endpoint.
      - `api_key` - Datadog API key. Stored in the Terraform state; use `api_key_wo` to avoid that. One of `api_key` or `api_key_wo` is required.
      - `api_key_wo` - Datadog API key, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state. Requires Terraform 1.11 or later and `api_key_wo_version`. Conflicts with `api_key`.
      - `api_key_wo_version` - (Required with `api_key_wo`) An integer version of `api_key_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
  - `logtail` - Logtail configuration.
      - `token` - Logtail token. Stored in the Terraform state; use `token_wo` to avoid that. One of `token` or `token_wo` is required.
      - `token_wo` - Logtail token, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state. Requires Terraform 1.11 or later and `token_wo_version`. Conflicts with `token`.
      - `token_wo_version` - (Required with `token_wo`) An integer version of `token_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
  - `opensearch` - OpenSearch configuration
      - `endpoint` - OpenSearch API Endpoint. Only HTTPS is supported. Format: https://<host>:<port>. 
      - `basic_auth` - OpenSearch basic auth
          - `user` - Username to authenticate with. Only required when endpoint is set. Defaults to `doadmin` when `cluster_name` is set.
          - `password` - Password for user defined in User. Is required when endpoint is set. Cannot be set if using a DigitalOcean DBaaS OpenSearch cluster. Stored in the Terraform state; use `password_wo` to avoid that.
          - `password_wo` - Password for user defined in User, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the Terraform state. Requires Terraform 1.11 or later and `password_wo_version`. Conflicts with `password`.
          - `password_wo_version` - (Required with `password_wo`) An integer version of `password_wo`. Terraform cannot detect changes to write-only values, so change this value to send a new one.
      - `index_name` - The index name to use for the logs. If not set, the default index name is `logs`.
      - `cluster_name` - The name of a DigitalOcean DBaaS OpenSearch cluster to use as a log forwarding destination. Cannot be specified if endpoint is also specified.


A `database` can contain:

- `name` - The name of the component.
- `engine` - The database engine to use (`MYSQL`, `PG`, `REDIS`, `MONGODB`, `KAFKA`, or `OPENSEARCH`).
- `version` - The version of the database engine.
- `production` - Whether this is a production or dev database.
- `cluster_name` - The name of the underlying DigitalOcean DBaaS cluster. This is required for production databases. For dev databases, if `cluster_name` is not set, a new cluster will be provisioned.
- `db_name` - The name of the MySQL or PostgreSQL database to configure.
- `db_user` - The name of the MySQL or PostgreSQL user to configure.

This resource supports [customized create timeouts](https://www.terraform.io/docs/language/resources/syntax.html#operation-timeouts). The default timeout is 30 minutes.

## Attributes Reference

In addition to the above attributes, the following are exported:

- `id` - The ID of the app.
- `default_ingress` - The default URL to access the app.
- `live_url` - The live URL of the app.
- `live_domain` - The live domain of the app.
- `active_deployment_id` - The ID the app's currently active deployment.
- `urn` - The uniform resource identifier for the app.
- `updated_at` - The date and time of when the app was last updated.
- `created_at` - The date and time of when the app was created.
- `deployment_per_page` - (Optional) Controls how many deployments are requested per API page when listing deployments during create/update waits. Defaults to `20`. Reduce this value (for example `5`) if you experience API timeouts when listing deployments.

## Import

An app can be imported using its `id`, e.g.

```
terraform import digitalocean_app.myapp fb06ad00-351f-45c8-b5eb-13523c438661
```
