---
page_title: "DigitalOcean: digitalocean_vpc_subnet"
subcategory: "Networking"
---

# digitalocean_vpc_subnet

Provides a [DigitalOcean VPC subnet](https://docs.digitalocean.com/products/networking/vpc/how-to/manage-subnets/) resource.

VPC subnets add named IP ranges to a VPC. A subnet does not divide the VPC's
existing range. Each VPC has a default subnet that covers the range chosen when
the VPC was created. Subnets created with this resource are additional ranges.

## Example Usage

```hcl
resource "digitalocean_vpc" "example" {
  name     = "example-network"
  region   = "nyc3"
  ip_range = "10.10.0.0/16"
}

resource "digitalocean_vpc_subnet" "example" {
  vpc_uuid = digitalocean_vpc.example.id
  name     = "app-tier"
  ip_range = "10.20.0.0/24"
}
```

### Resource Assignment

Load balancers, Kubernetes clusters, and VPC NAT gateways can be placed in a
subnet by referencing its `id`. For example:

```hcl
resource "digitalocean_vpc" "example" {
  name     = "example-network"
  region   = "nyc3"
  ip_range = "10.10.0.0/16"
}

resource "digitalocean_vpc_subnet" "example" {
  vpc_uuid = digitalocean_vpc.example.id
  name     = "app-tier"
  ip_range = "10.20.0.0/24"
}

resource "digitalocean_loadbalancer" "example" {
  name   = "example-lb"
  region = "nyc3"
  size   = "lb-small"

  forwarding_rule {
    entry_port     = 80
    entry_protocol = "http"

    target_port     = 80
    target_protocol = "http"
  }

  vpc_uuid    = digitalocean_vpc.example.id
  subnet_uuid = digitalocean_vpc_subnet.example.id
}
```

## Argument Reference

The following arguments are supported:

* `vpc_uuid` - (Required) The ID of the VPC to which the subnet belongs. Changing this forces a new subnet.
* `name` - (Required) A name for the VPC subnet. Must be 1-255 characters and contain only letters, numbers, underscores, and hyphens.
* `ip_range` - (Optional) The range of IP addresses for the subnet in CIDR notation. Must be an RFC1918 network address with a prefix length between `/16` and `/24`, and must not overlap another network on the team. When omitted, DigitalOcean assigns a range. Changing this forces a new subnet.

## Attributes Reference

In addition to the above arguments, the following attributes are exported:

* `id` - The unique identifier for the VPC subnet.
* `urn` - The uniform resource name (URN) for the VPC subnet.
* `region` - The DigitalOcean region slug for the VPC subnet's location.
* `default` - A boolean indicating whether or not the subnet is the default one for the VPC. Subnets created by this resource are not default subnets.
* `type` - The type of the VPC subnet. One of `REGULAR`, `MANAGED`, or `OVERLAY`. Subnets created by this resource are `REGULAR`.
* `created_at` - The date and time of when the VPC subnet was created.

## Import

A VPC subnet can be imported using the VPC ID and subnet ID joined with a comma, e.g.

```
terraform import digitalocean_vpc_subnet.example 506f78a4-e098-11e5-ad9f-000f53306ae1,4de7ac8b-495b-4884-9a69-1050c6793cd6
```

The default subnet created with a VPC is not managed by this resource. Delete member resources before destroying a subnet.
