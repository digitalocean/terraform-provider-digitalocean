---
page_title: "DigitalOcean: digitalocean_secret"
subcategory: "Secrets Manager"
---

# digitalocean\_secret

Provides a DigitalOcean [Secrets Manager](https://docs.digitalocean.com/products/secrets-manager/) secret resource. A secret is a named set of key/value pairs that is stored in a region and versioned: every change to its values creates a new version.

The values are a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only). Terraform sends them to the API when the secret is created or rotated and never stores them in the plan or the state. To read a secret back without storing it, use the [`digitalocean_secret` ephemeral resource](../ephemeral-resources/secret).

~> **Note:** This resource requires Terraform 1.11 or later, the first version that supports write-only arguments.

~> **Warning:** Do not write secret values as literals in `values_wo`. A literal in a `.tf` file is checked in with the rest of your configuration and stays in version control. Take the values from an [ephemeral resource](https://developer.hashicorp.com/terraform/language/resources/ephemeral) or an [ephemeral input variable](https://developer.hashicorp.com/terraform/language/values/variables#exclude-values-from-state), as in the examples below.

## Example Usage

```hcl
ephemeral "random_password" "db" {
  length = 32
}

resource "digitalocean_secret" "db" {
  name   = "production/db-credentials"
  region = "nyc3"

  values_wo = {
    username = "app"
    password = ephemeral.random_password.db.result
  }
  values_wo_version = 1
}
```

The values can come from any source that Terraform does not persist, such as an [ephemeral resource](https://developer.hashicorp.com/terraform/language/resources/ephemeral) or an [ephemeral input variable](https://developer.hashicorp.com/terraform/language/values/variables#exclude-values-from-state):

```hcl
variable "api_key" {
  type      = string
  ephemeral = true
}

resource "digitalocean_secret" "api_key" {
  name   = "production/api-key"
  region = "nyc3"

  values_wo         = { api_key = var.api_key }
  values_wo_version = 1
}
```

### Rotating a secret

Terraform cannot tell when a write-only value changes, because it keeps no copy to compare against. Changing `values_wo` on its own does nothing. To write the current `values_wo` as a new version of the secret, increase `values_wo_version`:

```hcl
resource "digitalocean_secret" "api_key" {
  name   = "production/api-key"
  region = "nyc3"

  values_wo         = { api_key = var.api_key }
  values_wo_version = 2 # was 1
}
```

The secret keeps its name and region and gets a new version. The API keeps the earlier versions in the secret's version history.

## Argument Reference

The following arguments are supported:

* `name` - (Required) The name of the secret. The API requires 1 to 512 characters, beginning with a letter, using only letters, digits, `-`, `_`, `.`, and `/`. A `/` separates path-like segments, so a name cannot contain `..` or an empty segment. Changing this replaces the secret.
* `region` - (Required) The slug of the region the secret is stored in, for example `nyc3`. Changing this replaces the secret.
* `values_wo` - (Required, Sensitive) A map of strings holding the secret's key/value pairs, as a [write-only argument](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only) that is never stored in the plan or state. It needs at least one key, and the API limits the combined size of all keys and values to 512 KiB. It must be set on every run, because Terraform does not keep it. Do not write secret values as literals here, because a literal is checked in with your configuration; use an ephemeral resource or an ephemeral input variable. Requires Terraform 1.11 or later.
* `values_wo_version` - (Required) The version of `values_wo`. Increase it to write the current `values_wo` as a new version of the secret.

## Attributes Reference

In addition to the above arguments, the following attributes are exported:

* `id` - The ID of the secret, in the form `region,name`.
* `version` - The current version of the secret, as reported by the API. This is the API's own counter and is not the same as `values_wo_version`.
* `created_at` - When the secret was created.
* `updated_at` - When the secret was last updated.

## Behavior

* **Changes made outside Terraform.** Terraform holds no copy of the values, so it cannot detect that they were changed elsewhere. It can only see that the API's `version` moved on.
* **Writes replace the current version.** When `values_wo_version` changes, Terraform reads the secret's current version and writes the new values on top of it, so a change made outside Terraform is overwritten without a warning. The API rejects a write only if the secret changes in the moment between that read and the write. The apply then fails and does not retry, and running `terraform apply` again writes the values.
* **Destroying a secret.** The API soft-deletes the secret. Its name stays reserved until the secret is purged, and the values are no longer readable.
* **Creating a secret whose name is reserved.** If you create a secret with the name of a soft-deleted one, for example by destroying and then applying again, the apply fails and explains that the secret is scheduled for deletion. Terraform does not restore it automatically, because that would bring back the old values. Restore the secret with the Secrets API, or choose a different name.
* **Creating a secret that already exists.** The apply fails and shows the `terraform import` command to use.
* **Replacing a secret under the same name.** `terraform apply -replace`, `terraform taint`, and `create_before_destroy` cannot succeed for a secret that keeps its name. Destroying the old secret soft-deletes it and the name stays reserved, so the create that follows fails with the scheduled-for-deletion error, and the old secret has already left the state. With `create_before_destroy`, the create runs first and fails because the name is still in use. To replace a secret, give the new one a different `name`.
* **Permission to read.** The provider reads a secret's details with the same API call that returns its values, so the API token Terraform uses needs permission to read the secret whenever Terraform plans, refreshes, or applies it, not only when it creates it. The provider discards the values and never logs them.

## Import

A secret can be imported using its region and name, separated by a comma, e.g.

```
terraform import digitalocean_secret.db nyc3,production/db-credentials
```

The provider never stores a secret's values, so an imported secret has neither `values_wo` nor `values_wo_version` in state. After an import, set both in your configuration. The first plan shows `values_wo_version` being set, and applying it writes the configured `values_wo` as a new version of the secret.
