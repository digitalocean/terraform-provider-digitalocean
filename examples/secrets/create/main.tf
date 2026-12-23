# Writes a secret. The values are write-only, so neither the generated password
# nor the username is stored in the plan or the state.
#
# To read the secret back from another configuration, see ../read.

terraform {
  # Write-only arguments need Terraform 1.11 or later.
  required_version = ">= 1.11"

  required_providers {
    digitalocean = {
      source = "digitalocean/digitalocean"
    }
    random = {
      source  = "hashicorp/random"
      version = ">= 3.7.0" # ephemeral random_password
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

# Generated for this run only. Terraform does not store ephemeral values.
ephemeral "random_password" "db" {
  length = 32
}

# Terraform cannot see a change to a write-only value. To rotate the secret,
# change values_wo and increase values_wo_version.
resource "digitalocean_secret" "db" {
  name   = "example/db-credentials"
  region = var.region

  values_wo = {
    username = "app"
    password = ephemeral.random_password.db.result
  }
  values_wo_version = 1
}
