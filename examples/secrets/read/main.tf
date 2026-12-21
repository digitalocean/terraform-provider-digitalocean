# Reads an existing secret ephemerally and passes it to a write-only argument.
#
# The secret must already exist when Terraform plans, because ephemeral
# resources are opened during the plan. Create it first, for example with the
# configuration in ../create, and apply that before this one.

terraform {
  # Ephemeral resources need Terraform 1.10 or later, and write-only arguments
  # need 1.11 or later.
  required_version = ">= 1.11"

  required_providers {
    digitalocean = {
      source = "digitalocean/digitalocean"
    }
  }
}

provider "digitalocean" {
  # Set DIGITALOCEAN_TOKEN in your environment.
}

variable "region" {
  type    = string
  default = "nyc3"
}

# The latest version of the secret, read on every plan and apply and never
# stored in the plan or the state.
ephemeral "digitalocean_secret" "db" {
  name   = "example/db-credentials"
  region = var.region
}

# Ephemeral values can only go to places Terraform does not persist, such as
# another write-only argument or provider configuration.
resource "digitalocean_action_gateway_provider_credential" "example" {
  tool_provider      = "linear"
  kind               = "api_key"
  display_name       = "Example key"
  api_key_wo         = ephemeral.digitalocean_secret.db.values["password"]
  api_key_wo_version = 1
}
