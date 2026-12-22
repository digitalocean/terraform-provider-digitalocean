---
page_title: "DigitalOcean: digitalocean_vpc_subnet"
subcategory: "Networking"
---

# digitalocean_vpc_subnet

Retrieve information about a VPC subnet for use in other resources.

This data source provides the subnet's properties as configured on your
DigitalOcean account. This is useful if the subnet is not managed by Terraform.

A subnet is looked up within a VPC by `id` or `name`.

## Example Usage

### VPC Subnet by ID

```hcl
data "digitalocean_vpc_subnet" "example" {
  vpc_uuid = data.digitalocean_vpc.example.id
  id       = "4de7ac8b-495b-4884-9a69-1050c6793cd6"
}
```

### VPC Subnet by Name

```hcl
data "digitalocean_vpc" "example" {
  name = "example-network"
}

data "digitalocean_vpc_subnet" "example" {
  vpc_uuid = data.digitalocean_vpc.example.id
  name     = "app-tier"
}

resource "digitalocean_kubernetes_cluster" "example" {
  name     = "example-cluster"
  region   = "nyc3"
  version  = "latest"
  vpc_uuid = data.digitalocean_vpc.example.id

  worker_subnet_uuid = data.digitalocean_vpc_subnet.example.id

  node_pool {
    name       = "worker-pool"
    size       = "s-2vcpu-2gb"
    node_count = 3
  }
}
```

## Argument Reference

The following arguments are supported:

* `vpc_uuid` - (Required) The ID of the VPC to which the subnet belongs.
* `id` - (Optional) The unique identifier of an existing VPC subnet. Required if `name` is not set.
* `name` - (Optional) The name of an existing VPC subnet. Required if `id` is not set. `id` and `name` are mutually exclusive.

## Attributes Reference

The following attributes are exported:

* `id` - The unique identifier for the VPC subnet.
* `vpc_uuid` - The ID of the VPC to which the subnet belongs.
* `name` - The name of the VPC subnet.
* `ip_range` - The range of IP addresses for the VPC subnet in CIDR notation.
* `urn` - The uniform resource name (URN) for the VPC subnet.
* `region` - The DigitalOcean region slug for the VPC subnet's location.
* `default` - A boolean indicating whether or not the subnet is the default one for the VPC.
* `type` - The type of the VPC subnet. One of `REGULAR`, `MANAGED`, or `OVERLAY`.
* `created_at` - The date and time of when the VPC subnet was created.
