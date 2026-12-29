---
page_title: "DigitalOcean: digitalocean_vpc_subnets"
subcategory: "Networking"
---

# digitalocean_vpc_subnets

Retrieve information about all subnets in a VPC, with the ability to filter and sort the results.
If no filters are specified, all subnets in the VPC are returned, including the default subnet.

## Example Usage

Get the non-default subnets in a VPC:

```hcl
data "digitalocean_vpc" "example" {
  name = "example-network"
}

data "digitalocean_vpc_subnets" "example" {
  vpc_uuid = data.digitalocean_vpc.example.id

  filter {
    key    = "default"
    values = ["false"]
  }
}

output "subnet_ranges" {
  value = data.digitalocean_vpc_subnets.example.subnets[*].ip_range
}
```

## Argument Reference

The following arguments are supported:

* `vpc_uuid` - (Required) The ID of the VPC whose subnets will be listed.

* `filter` - (Optional) Filter the results.
  The `filter` block is documented below.

* `sort` - (Optional) Sort the results.
  The `sort` block is documented below.

`filter` supports the following arguments:

* `key` - (Required) Filter the subnets by this key. This may be one of `id`, `vpc_uuid`, `name`, `ip_range`, `urn`, `region`, `default`, `type`, or `created_at`.

* `values` - (Required) A list of values to match against the `key` field. Only retrieves subnets where the `key` field takes on one or more of the values provided here.

* `match_by` - (Optional) One of `exact` (default), `re`, or `substring`. For string-typed fields, specify `re` to match by using the `values` as regular expressions, or specify `substring` to match by treating the `values` as substrings to find within the string field.

* `all` - (Optional) Set to `true` to require that a field match all of the `values` instead of just one or more of them.

`sort` supports the following arguments:

* `key` - (Required) Sort the subnets by this key. This may be one of `id`, `vpc_uuid`, `name`, `ip_range`, `urn`, `region`, `default`, `type`, or `created_at`.
* `direction` - (Required) The sort direction. This may be either `asc` or `desc`.

## Attributes Reference

* `subnets` - A list of VPC subnets satisfying any `filter` and `sort` criteria. Each subnet exports the following attributes:
  * `id` - The unique identifier for the VPC subnet.
  * `vpc_uuid` - The ID of the VPC to which the subnet belongs.
  * `name` - The name of the VPC subnet.
  * `ip_range` - The range of IP addresses for the VPC subnet in CIDR notation.
  * `urn` - The uniform resource name (URN) for the VPC subnet.
  * `region` - The DigitalOcean region slug for the VPC subnet's location.
  * `default` - A boolean indicating whether or not the subnet is the default one for the VPC.
  * `type` - The type of the VPC subnet. One of `REGULAR`, `MANAGED`, or `OVERLAY`.
  * `created_at` - The date and time of when the VPC subnet was created.
