---
page_title: "DigitalOcean: digitalocean_microvm_checkpoint"
subcategory: "MicroVMs"
---

# digitalocean_microvm_checkpoint

Provides a DigitalOcean MicroVM checkpoint resource. A checkpoint captures the
memory and disk state of a running MicroVM, or holds a container image that was
pulled and unpacked but not started. Either kind can be used as the source of a
new [`digitalocean_microvm`](microvm).

-> **Note:** MicroVMs are in public preview.

## Example Usage

```hcl
resource "digitalocean_microvm" "web" {
  name   = "example-microvm"
  region = "nyc3"

  size {
    cpu    = 2
    memory = 4096
  }

  source {
    oci_ref = "docker.io/library/nginx:latest"
  }
}

resource "digitalocean_microvm_checkpoint" "web" {
  microvm_id = digitalocean_microvm.web.id
  name       = "web-checkpoint"
}
```

## Example Usage: from an image

A checkpoint prepared from an image fixes the image, region, and size. Each
MicroVM created from it starts the container with no image pull, and sets its
own environment, entrypoint, command, and ports.

```hcl
resource "digitalocean_microvm_checkpoint" "app" {
  name   = "app-v1"
  region = "nyc3"

  size {
    cpu    = 2
    memory = 4096
  }

  source {
    oci_ref = "registry.example.com/app:v1"

    registry_credential {
      username    = "robot"
      password_wo = var.registry_password
    }
  }
}

resource "digitalocean_microvm" "app" {
  name = "app-1"

  source {
    checkpoint_id = digitalocean_microvm_checkpoint.app.id
  }
}
```

## Argument Reference

The following arguments are supported. Exactly one of `microvm_id` or `source` must be set.

* `microvm_id` - (Optional) The ID of the running MicroVM to checkpoint. Changing this forces a new checkpoint.
* `source` - (Optional) The container image to prepare the checkpoint from. The image is pulled and unpacked but not started.
  - `oci_ref` - (Required) The OCI reference of the image. Changing this forces a new checkpoint.
  - `registry_credential` - (Optional) The login for a private image in a registry other than DigitalOcean Container Registry. It is used for the one image pull and is never returned by the API, so changing it does not replace the checkpoint and an imported checkpoint has none.
    - `username` - (Required) The registry user name.
    - `password_wo` - (Required, Sensitive, Write-only) The registry password or token. It is sent once when the checkpoint is created and is never stored in the Terraform state or plan. Write-only arguments require Terraform 1.11 or later.
* `region` - (Optional) The slug of the region to prepare the checkpoint in, such as `nyc3`. Required with `source`, and not allowed with `microvm_id`. Changing this forces a new checkpoint.
* `size` - (Optional) The size MicroVMs created from the checkpoint get. Required with `source`, and not allowed with `microvm_id`. Changing this forces a new checkpoint.
  - `cpu` - (Required) The number of vCPUs.
  - `memory` - (Required) The amount of memory in MiB.
* `name` - (Optional) A name for the checkpoint. Changing this forces a new checkpoint.

## Attributes Reference

In addition to the above arguments, the following attributes are exported:

* `id` - The ID of the checkpoint.
* `microvm_name` - The name of the MicroVM the checkpoint was captured from. Empty for a checkpoint prepared from an image.
* `oci_ref` - The image the checkpoint was prepared from. Empty for a checkpoint captured from a MicroVM.
* `failure_reason` - Why the checkpoint failed. Set only when `status` is `CHECKPOINT_FAILED`; the same reason is shown in the error when a create fails.
* `region` - The slug of the region the checkpoint is stored in.
* `status` - The status of the checkpoint, such as `CHECKPOINT_AVAILABLE`.
* `size` - The size a MicroVM restored from this checkpoint inherits. Empty when the checkpoint does not record one, in which case the restored MicroVM must set `size`.
  - `cpu` - The number of vCPUs.
  - `memory` - The amount of memory in MiB.
  - `disk` - The size of the disk in GB.
* `memory_bytes` - The size of the persisted memory image in bytes.
* `disk_bytes` - The size of the persisted disk image in bytes.
* `created_at` - The date and time the checkpoint was created.

## Import

A MicroVM checkpoint can be imported using its `id`, e.g.

```
terraform import digitalocean_microvm_checkpoint.web 506f78a4-e098-11e5-ad9f-000f53306ae1
```
