---
page_title: "DigitalOcean: digitalocean_container_registry_docker_credentials"
subcategory: "Container Registry"
---

# digitalocean\_container\_registry\_docker\_credentials

Fetches Docker credentials for a DigitalOcean container registry as an [ephemeral resource](https://developer.hashicorp.com/terraform/language/resources/ephemeral). The credentials are generated on each Terraform run and are never stored in the plan or state, unlike the `digitalocean_container_registry_docker_credentials` resource.

~> **Note:** Ephemeral resources require Terraform 1.10 or later.

## Example Usage

```hcl
data "digitalocean_container_registry" "example" {
  name = "example"
}

ephemeral "digitalocean_container_registry_docker_credentials" "example" {
  registry_name = "example"
}

provider "docker" {
  host = "unix://var/run/docker.sock"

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
* `expiry_seconds` - (Optional) The number of seconds the credentials are valid for, between 1 and 1576800000. Defaults to 3600 (one hour). New credentials are generated on every Terraform run, so keep this short.

## Attributes Reference

The following attributes are exported:

* `docker_credentials` - The Docker config JSON containing the registry credentials.
* `credential_expiration_time` - The date and time when the credentials expire.
