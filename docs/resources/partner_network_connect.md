---
page_title: "DigitalOcean: digitalocean_partner_attachment"
subcategory: "Networking"
---

# digitalocean_partner_attachment

Provides a [DigitalOcean Partner Attachment](#digitalocean_partner_attachment) resource.

Partner Attachments enable private connectivity between VPC networks across different cloud providers via a supported service provider.

## Example Usage

```hcl
resource "digitalocean_partner_attachment" "foobar" {
  name                         = "example-partner-attachment"
  connection_bandwidth_in_mbps = 1000
  region                       = "nyc"
  naas_provider                = "MEGAPORT"
  vpc_ids = [
    digitalocean_vpc.vpc1.id,
    digitalocean_vpc.vpc2.id
  ]
  bgp {
    local_router_ip = "169.254.100.1/29"
    peer_router_asn = 133937
    peer_router_ip  = "169.254.100.6/29"
    auth_key        = "BGPAu7hK3y!"
  }
}
```

### With a write-only BGP authentication key

With Terraform 1.11 or later, set `bgp_auth_key_wo` instead of `bgp.auth_key` to keep the key out of state. See [write-only arguments](https://developer.hashicorp.com/terraform/language/manage-sensitive-data/write-only).

```hcl
resource "digitalocean_partner_attachment" "foobar" {
  name                         = "example-partner-attachment"
  connection_bandwidth_in_mbps = 1000
  region                       = "nyc"
  naas_provider                = "MEGAPORT"
  vpc_ids                      = [digitalocean_vpc.vpc1.id]
  bgp {
    local_router_ip = "169.254.100.1/29"
    peer_router_asn = 133937
    peer_router_ip  = "169.254.100.6/29"
  }
  bgp_auth_key_wo = var.bgp_auth_key
}
```

## Argument Reference

The following arguments are supported and are mutually exclusive:

* `name` - (Required) The name of an existing Partner Attachment.
* `connection_bandwidth_in_mbps` - (Required) The bandwidth in megabits per second of the connection.
* `region` - (Required) The region where the Partner Attachment is located.
* `naas_provider` - (Required) The network as a service provider for the Partner Attachment.
* `vpc_ids` - (Required) The list of VPC IDs involved in the Partner Attachment.
* `bgp` - (Optional) The BGP configuration for the Partner Attachment.
    * `local_router_ip` - The local router IP address in CIDR notation.
    * `peer_router_asn` - The peer autonomous system number.
    * `peer_router_ip` - The peer router IP address in CIDR notation.
    * `auth_key` - The authentication key for the BGP session. This value is stored in state; use `bgp_auth_key_wo` to avoid that.
* `bgp_auth_key_wo` - (Optional) The authentication key for the BGP session as a write-only argument that is never stored in state. Requires a `bgp` block, conflicts with `bgp.auth_key`, and is only sent when the Partner Attachment is created, so changing it later has no effect; to use a new key, replace the resource (for example `terraform apply -replace=digitalocean_partner_attachment.foobar`). Requires Terraform 1.11 or later.
* `redundancy_zone` - (Optional) The redundancy zone of the Partner Attachment.
* `parent_uuid` - (Optional) The UUID of the parent Partner Attachment HA.

## Attributes Reference

* `id` - The unique identifier of an existing Partner Attachment.
* `state` - The state of the Partner Attachment.
* `created_at` - The date and time of when the Partner Attachment was created.
