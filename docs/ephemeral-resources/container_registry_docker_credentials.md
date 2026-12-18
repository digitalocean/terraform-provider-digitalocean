---
page_title: "DigitalOcean: digitalocean_container_registry_docker_credentials"
subcategory: "Container Registry"
---

# digitalocean\_container\_registry\_docker\_credentials

Fetches Docker credentials for a DigitalOcean container registry as an [ephemeral resource](https://developer.hashicorp.com/terraform/language/resources/ephemeral). The credentials are generated on each Terraform run and are never stored in the plan or state, unlike the [`digitalocean_container_registry_docker_credentials`](/providers/digitalocean/digitalocean/latest/docs/resources/container_registry_docker_credentials) resource.

~> **Note:** Ephemeral resources require Terraform 1.10 or later.

This ephemeral resource is meant for credentials used during a Terraform run, such as configuring the Docker provider to build or push images. New credentials are generated on every run and are not revoked afterwards; they expire after `expiry_seconds`. For long-lived credentials, such as a Kubernetes image pull secret, set `expiry_seconds` to match how long they must stay valid, or use the `digitalocean_container_registry_docker_credentials` resource.

## Example Usage

```hcl
data "digitalocean_container_registry" "example" {
  name = "example"
}

ephemeral "digitalocean_container_registry_docker_credentials" "example" {
  registry_name = data.digitalocean_container_registry.example.name
}

provider "docker" {
  host = "unix:///var/run/docker.sock"

  registry_auth {
    address             = data.digitalocean_container_registry.example.server_url
    config_file_content = ephemeral.digitalocean_container_registry_docker_credentials.example.docker_credentials
  }
}
```

## Argument Reference

The following arguments are supported:

* `registry_name` - (Required) The name of the container registry.
* `write` - (Optional) Allow write access to the container registry. Defaults to false.
* `expiry_seconds` - (Optional) The number of seconds the credentials are valid for, between 1 and 1576800000. Defaults to 3600 (one hour).

## Attributes Reference

The following attributes are exported:

* `docker_credentials` - The Docker config JSON containing the registry credentials.
* `credential_expiration_time` - The date and time when the credentials expire.
