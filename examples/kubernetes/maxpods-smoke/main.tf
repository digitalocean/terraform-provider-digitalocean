terraform {
  required_providers {
    digitalocean = {
      source = "digitalocean/digitalocean"
    }
  }
}

provider "digitalocean" {}

variable "cluster_name" {
  type    = string
  default = "tf-smoke-maxpods"
}

variable "region" {
  type    = string
  default = "sgp1"
}

variable "k8s_version" {
  type    = string
  default = "1.36.5-do.3"
}

variable "max_pods_per_node" {
  type    = number
  default = null
}

resource "digitalocean_kubernetes_cluster" "smoke" {
  name              = var.cluster_name
  region            = var.region
  version           = var.k8s_version
  max_pods_per_node = var.max_pods_per_node

  node_pool {
    name       = "pool-a"
    size       = "s-1vcpu-2gb"
    node_count = 1
  }
}

data "digitalocean_kubernetes_cluster" "smoke" {
  name = digitalocean_kubernetes_cluster.smoke.name
}

output "resource_max_pods_per_node" {
  value = digitalocean_kubernetes_cluster.smoke.max_pods_per_node
}

output "datasource_max_pods_per_node" {
  value = data.digitalocean_kubernetes_cluster.smoke.max_pods_per_node
}
